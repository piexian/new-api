package controller

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	dto "github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	"github.com/QuantumNous/new-api/relay"
	"github.com/QuantumNous/new-api/relay/channel/cloudflare"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relay/helper"
	kitdto "github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/QuantumNous/new-api/types"

	"github.com/samber/lo"
	"github.com/tidwall/gjson"

	"github.com/gin-gonic/gin"
)

type testResult struct {
	context       *gin.Context
	localErr      error
	newAPIError   *types.NewAPIError
	upstreamModel string
	skipped       bool
}

func normalizeChannelTestEndpoint(channel *model.Channel, modelName, endpointType string) string {
	normalized := strings.TrimSpace(endpointType)
	if normalized != "" {
		return normalized
	}
	if channel != nil && channel.Type == constant.ChannelTypeXunfeiMaaSImage {
		return string(constant.EndpointTypeImageGeneration)
	}
	if channel != nil && channel.Type == constant.ChannelTypeCohere {
		if common.IsCohereRerankModel(modelName) {
			return string(constant.EndpointTypeCohereRerank)
		}
		if common.IsCohereEmbeddingModel(modelName) {
			return string(constant.EndpointTypeCohereEmbeddings)
		}
		return string(constant.EndpointTypeCohereChat)
	}
	if strings.HasSuffix(modelName, ratio_setting.CompactModelSuffix) {
		return string(constant.EndpointTypeOpenAIResponseCompact)
	}
	if channel != nil && channel.Type == constant.ChannelTypeTypeSafe {
		return string(constant.EndpointTypeTypeSafe)
	}
	if channel != nil && channel.Type == constant.ChannelCloudflare {
		return string(cloudflare.EndpointTypeForModel(modelName))
	}
	if channel != nil && channel.Type == constant.ChannelTypeCodex {
		return string(constant.EndpointTypeOpenAIResponse)
	}
	if channel != nil && channel.Type == constant.ChannelTypeMiniMaxCode {
		return string(constant.EndpointTypeAnthropic)
	}
	if channel != nil && channel.Type == constant.ChannelTypeKimiCode {
		return string(constant.EndpointTypeOpenAI)
	}
	if channel != nil && (channel.Type == constant.ChannelTypeOpenCode || channel.Type == constant.ChannelTypeFishAudio) {
		endpointTypes := common.GetEndpointTypesByChannelType(channel.Type, modelName)
		if len(endpointTypes) > 0 {
			return string(endpointTypes[0])
		}
	}
	if channel != nil && channel.Type == constant.ChannelTypeVolcEngine {
		if common.IsVolcEngineContentGenerationTaskModel(modelName) {
			return string(constant.EndpointTypeOpenAIVideo)
		}
		if common.IsVolcEngineImageGenerationModel(modelName) {
			return string(constant.EndpointTypeImageGeneration)
		}
		if common.IsVolcEngineEmbeddingModel(modelName) {
			return string(constant.EndpointTypeEmbeddings)
		}
	}
	if common.IsOpenAIDecisionsModel(modelName) {
		return string(constant.EndpointTypeOpenAIDecisions)
	}
	if channel != nil && (channel.Type == constant.ChannelTypeGemini || channel.Type == constant.ChannelTypeGeminiInteractions) && kitdto.IsGeminiDecisionsModel(modelName) {
		return string(constant.EndpointTypeGeminiDecisions)
	}
	// 原生协议渠道的媒体端点不是 OpenAI 形状，按模型族改端点会落到适配器不支持的分支
	if channel != nil && relaycommon.NativeChannelProtocol(channel.Type, channel.GetBaseURL(), channel.GetSetting()) != "" {
		return ""
	}
	if inferred := inferMediaTestEndpoint(modelName); inferred != "" {
		return inferred
	}
	return ""
}

// inferMediaTestEndpoint 按模型族推断媒体端点，供只配置了媒体模型的渠道自动测试使用。
func inferMediaTestEndpoint(modelName string) string {
	name := strings.ToLower(strings.TrimSpace(modelName))
	switch {
	case name == "":
		return ""
	case strings.Contains(name, "rerank"):
		return string(constant.EndpointTypeJinaRerank)
	case strings.Contains(name, "embedding"), strings.Contains(name, "bge-"), strings.Contains(name, "embed"):
		return string(constant.EndpointTypeEmbeddings)
	case strings.Contains(name, "whisper"), strings.Contains(name, "transcri"):
		return string(constant.EndpointTypeAudioTranscription)
	case strings.Contains(name, "aura-"), strings.Contains(name, "tts"):
		return string(constant.EndpointTypeAudioSpeech)
	case strings.Contains(name, "flux"), strings.Contains(name, "image"), strings.Contains(name, "dall-e"),
		strings.Contains(name, "sdxl"), strings.Contains(name, "stable-diffusion"), strings.Contains(name, "lucid-origin"),
		strings.Contains(name, "phoenix"):
		return string(constant.EndpointTypeImageGeneration)
	}
	return ""
}

func channelTestEndpointRelayFormat(endpointType constant.EndpointType) types.RelayFormat {
	var relayFormat types.RelayFormat
	switch endpointType {
	case constant.EndpointTypeOpenAI, constant.EndpointTypeOpenAIDecisions, constant.EndpointTypeCohereChat:
		relayFormat = types.RelayFormatOpenAI
	case constant.EndpointTypeTypeSafe:
		relayFormat = types.RelayFormatTypeSafe
	case constant.EndpointTypeOpenAIResponse:
		relayFormat = types.RelayFormatOpenAIResponses
	case constant.EndpointTypeOpenAIResponseCompact:
		relayFormat = types.RelayFormatOpenAIResponsesCompaction
	case constant.EndpointTypeAnthropic:
		relayFormat = types.RelayFormatClaude
	case constant.EndpointTypeGemini, constant.EndpointTypeGeminiInteractions, constant.EndpointTypeGeminiDecisions:
		relayFormat = types.RelayFormatGemini
	case constant.EndpointTypeJinaRerank, constant.EndpointTypeCohereRerank:
		relayFormat = types.RelayFormatRerank
	case constant.EndpointTypeImageGeneration, constant.EndpointTypeImageEdit:
		relayFormat = types.RelayFormatOpenAIImage
	case constant.EndpointTypeEmbeddings, constant.EndpointTypeCohereEmbeddings:
		relayFormat = types.RelayFormatEmbedding
	case constant.EndpointTypeGeminiEmbeddings:
		relayFormat = types.RelayFormatEmbedding
	case constant.EndpointTypeOpenAIVideo, constant.EndpointTypeVideoEdit, constant.EndpointTypeVideoExtension:
		relayFormat = types.RelayFormatTask
	case constant.EndpointTypeAudioSpeech, constant.EndpointTypeAudioTranscription, constant.EndpointTypeAudioTranslation, constant.EndpointTypeModerations:
		relayFormat = types.RelayFormatOpenAI
	default:
		relayFormat = types.RelayFormatOpenAI
	}
	return relayFormat
}

func resolveChannelTestUserID(c *gin.Context) (int, error) {
	if c != nil {
		if userID := c.GetInt("id"); userID > 0 {
			return userID, nil
		}
	}

	var rootUser model.User
	if err := model.DB.Select("id").Where("role = ?", common.RoleRootUser).First(&rootUser).Error; err != nil {
		return 0, fmt.Errorf("failed to resolve channel test user: %w", err)
	}
	if rootUser.Id == 0 {
		return 0, errors.New("failed to resolve channel test user")
	}
	return rootUser.Id, nil
}

func testChannel(ctx context.Context, channel *model.Channel, testUserID int, testModel string, endpointType string, isStream bool) testResult {
	if ctx == nil {
		ctx = context.Background()
	}
	tik := time.Now()
	var unsupportedTestChannelTypes = []int{
		constant.ChannelTypeMidjourney,
		constant.ChannelTypeMidjourneyPlus,
		constant.ChannelTypeSunoAPI,
		constant.ChannelTypeKling,
		constant.ChannelTypeJimeng,
		constant.ChannelTypeDoubaoVideo,
		constant.ChannelTypeVidu,
	}
	if lo.Contains(unsupportedTestChannelTypes, channel.Type) {
		channelTypeName := constant.GetChannelTypeName(channel.Type)
		return testResult{
			localErr: fmt.Errorf("%s channel test is not supported", channelTypeName),
		}
	}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	testModel = strings.TrimSpace(testModel)
	if testModel == "" && channel.TestModel != nil {
		testModel = strings.TrimSpace(*channel.TestModel)
	}
	if testModel == "" {
		models := channel.GetModels()
		testModel = common.SelectChannelTestModel(models)
		if testModel == "" && len(models) > 0 {
			// 渠道只配了媒体模型时保留首个模型，端点由模型族推断
			testModel = strings.TrimSpace(models[0])
		}
	}
	if testModel == "" {
		return testResult{
			context:  c,
			skipped:  true,
			localErr: errors.New("channel has no model configured, test skipped"),
		}
	}

	endpointType = normalizeChannelTestEndpoint(channel, testModel, endpointType)
	if endpointType == string(constant.EndpointTypeTypeSafe) ||
		endpointType == string(constant.EndpointTypeOpenAIDecisions) ||
		endpointType == string(constant.EndpointTypeGeminiDecisions) {
		isStream = false
	}

	// TypeSafe 渠道只支持 typesafe 端点测试,显式指定其他端点时本地拦截并给出明确错误
	if channel.Type == constant.ChannelTypeTypeSafe && constant.EndpointType(endpointType) != constant.EndpointTypeTypeSafe {
		return testResult{
			localErr: fmt.Errorf("TypeSafe channel only supports the typesafe (/v1/systemone) endpoint, got endpoint_type %q", endpointType),
		}
	}
	if channel.Type == constant.ChannelTypeFishAudio &&
		constant.EndpointType(endpointType) != constant.EndpointTypeAudioSpeech &&
		constant.EndpointType(endpointType) != constant.EndpointTypeAudioTranscription {
		return testResult{
			localErr: fmt.Errorf("Fish Audio channel only supports audio-speech (/v1/audio/speech) and audio-transcription (/v1/audio/transcriptions) endpoints, got endpoint_type %q", endpointType),
		}
	}
	// Gemini Interactions 独立渠道自动走 interactions 端点
	if endpointType == "" && channel.Type == constant.ChannelTypeGeminiInteractions {
		endpointType = string(constant.EndpointTypeGeminiInteractions)
	}

	requestPath := "/v1/chat/completions"

	// 如果指定了端点类型，使用指定的端点类型
	if endpointType != "" {
		if endpointInfo, ok := common.GetDefaultEndpointInfo(constant.EndpointType(endpointType)); ok {
			requestPath = endpointInfo.Path
		}
	} else {
		// 如果没有指定端点类型，使用原有的自动检测逻辑

		if strings.Contains(strings.ToLower(testModel), "rerank") {
			requestPath = "/v1/rerank"
		}

		// 先判断是否为 Embedding 模型
		if strings.Contains(strings.ToLower(testModel), "embedding") ||
			strings.HasPrefix(testModel, "m3e") || // m3e 系列模型
			strings.Contains(testModel, "bge-") || // bge 系列模型
			strings.Contains(testModel, "embed") ||
			channel.Type == constant.ChannelTypeMokaAI { // 其他 embedding 模型
			requestPath = "/v1/embeddings" // 修改请求路径
		}

		// image-generation only channels
		if channel.Type == constant.ChannelTypeXunfeiMaaSImage {
			requestPath = "/v1/images/generations"
		}

		// VolcEngine 图像生成模型
		if channel.Type == constant.ChannelTypeVolcEngine && common.IsVolcEngineImageGenerationModel(testModel) {
			requestPath = "/v1/images/generations"
		}

		// VolcEngine 视频/3D 生成模型
		if channel.Type == constant.ChannelTypeVolcEngine && common.IsVolcEngineContentGenerationTaskModel(testModel) {
			requestPath = "/v1/videos"
		}

		// responses-only models
		if strings.Contains(strings.ToLower(testModel), "codex") {
			requestPath = "/v1/responses"
		}

		// responses compaction models (must use /v1/responses/compact)
		if strings.HasSuffix(testModel, ratio_setting.CompactModelSuffix) {
			requestPath = "/v1/responses/compact"
		}
	}
	if strings.HasPrefix(requestPath, "/v1/responses/compact") {
		testModel = ratio_setting.WithCompactModelSuffix(testModel)
	}

	c.Request = httptest.NewRequestWithContext(ctx, http.MethodPost, requestPath, nil)
	if endpointType == string(constant.EndpointTypeAudioTranscription) || endpointType == string(constant.EndpointTypeAudioTranslation) {
		c.Request = buildTestAudioRequest(ctx, requestPath, testModel)
	}

	cache, err := model.GetUserCache(testUserID)
	if err != nil {
		return testResult{
			localErr:    err,
			newAPIError: nil,
		}
	}
	cache.WriteContext(c)
	c.Set("id", testUserID)

	//c.Request.Header.Set("Authorization", "Bearer "+channel.Key)
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("channel", channel.Type)
	c.Set("base_url", channel.GetBaseURL())
	group, _ := model.GetUserGroup(testUserID, false)
	if group == "" {
		group = cache.Group
	}
	c.Set("group", group)

	common.SetContextKey(c, constant.ContextKeyIsChannelTest, true)
	newAPIError := middleware.SetupContextForSelectedChannel(c, channel, testModel)
	if newAPIError != nil {
		return testResult{
			context:     c,
			localErr:    newAPIError,
			newAPIError: newAPIError,
		}
	}

	// Determine relay format based on endpoint type or request path
	var relayFormat types.RelayFormat
	if endpointType != "" {
		relayFormat = channelTestEndpointRelayFormat(constant.EndpointType(endpointType))
	} else {
		// 根据请求路径自动检测
		relayFormat = types.RelayFormatOpenAI
		if c.Request.URL.Path == "/v1/embeddings" {
			relayFormat = types.RelayFormatEmbedding
		}
		if c.Request.URL.Path == "/v1/images/generations" {
			relayFormat = types.RelayFormatOpenAIImage
		}
		if c.Request.URL.Path == "/v1/messages" {
			relayFormat = types.RelayFormatClaude
		}
		if strings.Contains(c.Request.URL.Path, ":embedContent") {
			relayFormat = types.RelayFormatEmbedding
		} else if strings.Contains(c.Request.URL.Path, "/v1beta/models") {
			relayFormat = types.RelayFormatGemini
		}
		if c.Request.URL.Path == "/v1/rerank" || c.Request.URL.Path == "/rerank" {
			relayFormat = types.RelayFormatRerank
		}
		if c.Request.URL.Path == "/v1/responses" {
			relayFormat = types.RelayFormatOpenAIResponses
		}
		if strings.HasPrefix(c.Request.URL.Path, "/v1/responses/compact") {
			relayFormat = types.RelayFormatOpenAIResponsesCompaction
		}
		if c.Request.URL.Path == "/v1/videos" {
			relayFormat = types.RelayFormatTask
		}
	}

	request := buildTestRequest(testModel, endpointType, channel, isStream)

	info, err := relaycommon.GenRelayInfo(c, relayFormat, request, nil)

	if err != nil {
		return testResult{
			context:     c,
			localErr:    err,
			newAPIError: types.NewError(err, types.ErrorCodeGenRelayInfoFailed),
		}
	}

	info.IsChannelTest = true
	info.InitChannelMeta(c)

	err = attachTestBillingRequestInput(info, request)
	if err != nil {
		return testResult{
			context:     c,
			localErr:    err,
			newAPIError: types.NewError(err, types.ErrorCodeJsonMarshalFailed),
		}
	}

	err = helper.ModelMappedHelper(c, info, request)
	if err != nil {
		return testResult{
			context:     c,
			localErr:    err,
			newAPIError: types.NewError(err, types.ErrorCodeChannelModelMappedError),
		}
	}

	testModel = info.UpstreamModelName
	// 更新请求中的模型名称
	request.SetModelName(testModel)

	if info.RelayMode == relayconstant.RelayModeVideoSubmit {
		return testChannelVideoSubmit(c, channel, info, request, tik)
	}

	apiType, _ := common.ChannelType2APIType(channel.Type)
	if info.RelayMode == relayconstant.RelayModeResponsesCompact &&
		apiType != constant.APITypeOpenAI &&
		apiType != constant.APITypeCodex &&
		apiType != constant.APITypeXai {
		return testResult{
			context:     c,
			localErr:    fmt.Errorf("responses compaction test only supports openai/codex/xai channels, got api type %d", apiType),
			newAPIError: types.NewError(fmt.Errorf("unsupported api type: %d", apiType), types.ErrorCodeInvalidApiType),
		}
	}
	adaptor := relay.GetAdaptor(apiType)
	if adaptor == nil {
		return testResult{
			context:     c,
			localErr:    fmt.Errorf("invalid api type: %d, adaptor is nil", apiType),
			newAPIError: types.NewError(fmt.Errorf("invalid api type: %d, adaptor is nil", apiType), types.ErrorCodeInvalidApiType),
		}
	}

	//// 创建一个用于日志的 info 副本，移除 ApiKey
	//logInfo := info
	//logInfo.ApiKey = ""
	common.SysLog(fmt.Sprintf("testing channel %d with model %s , info %+v ", channel.Id, testModel, info.ToString()))

	priceData, err := helper.ModelPriceHelper(c, info, 0, request.GetTokenCountMeta())
	if err != nil {
		return testResult{
			context:     c,
			localErr:    err,
			newAPIError: types.NewError(err, types.ErrorCodeModelPriceError, types.ErrOptionWithStatusCode(http.StatusBadRequest)),
		}
	}

	adaptor.Init(info)

	var convertedRequest any
	// 根据 RelayMode 选择正确的转换函数
	switch info.RelayMode {
	case relayconstant.RelayModeEmbeddings:
		// Embedding 请求 - request 已经是正确的类型
		if embeddingReq, ok := request.(*kitdto.EmbeddingRequest); ok {
			convertedRequest, err = adaptor.ConvertEmbeddingRequest(c, info, *embeddingReq)
		} else {
			return testResult{
				context:     c,
				localErr:    errors.New("invalid embedding request type"),
				newAPIError: types.NewError(errors.New("invalid embedding request type"), types.ErrorCodeConvertRequestFailed),
			}
		}
	case relayconstant.RelayModeImagesGenerations, relayconstant.RelayModeImagesEdits:
		// 图像生成请求 - request 已经是正确的类型
		if imageReq, ok := request.(*kitdto.ImageRequest); ok {
			convertedRequest, err = adaptor.ConvertImageRequest(c, info, *imageReq)
		} else {
			return testResult{
				context:     c,
				localErr:    errors.New("invalid image request type"),
				newAPIError: types.NewError(errors.New("invalid image request type"), types.ErrorCodeConvertRequestFailed),
			}
		}
	case relayconstant.RelayModeRerank:
		// Rerank 请求 - request 已经是正确的类型
		if rerankReq, ok := request.(*kitdto.RerankRequest); ok {
			convertedRequest, err = adaptor.ConvertRerankRequest(c, info.RelayMode, *rerankReq)
		} else {
			return testResult{
				context:     c,
				localErr:    errors.New("invalid rerank request type"),
				newAPIError: types.NewError(errors.New("invalid rerank request type"), types.ErrorCodeConvertRequestFailed),
			}
		}
	case relayconstant.RelayModeAudioSpeech, relayconstant.RelayModeAudioTranscription, relayconstant.RelayModeAudioTranslation:
		if audioReq, ok := request.(*kitdto.AudioRequest); ok {
			convertedRequest, err = adaptor.ConvertAudioRequest(c, info, *audioReq)
		} else {
			return testResult{
				context:     c,
				localErr:    errors.New("invalid audio request type"),
				newAPIError: types.NewError(errors.New("invalid audio request type"), types.ErrorCodeConvertRequestFailed),
			}
		}
	case relayconstant.RelayModeResponses:
		// Response 请求 - request 已经是正确的类型
		if responseReq, ok := request.(*kitdto.OpenAIResponsesRequest); ok {
			convertedRequest, err = adaptor.ConvertOpenAIResponsesRequest(c, info, *responseReq)
		} else {
			return testResult{
				context:     c,
				localErr:    errors.New("invalid response request type"),
				newAPIError: types.NewError(errors.New("invalid response request type"), types.ErrorCodeConvertRequestFailed),
			}
		}
	case relayconstant.RelayModeResponsesCompact:
		// Response compaction request - convert to OpenAIResponsesRequest before adapting
		switch req := request.(type) {
		case *kitdto.OpenAIResponsesCompactionRequest:
			convertedRequest, err = adaptor.ConvertOpenAIResponsesRequest(c, info, kitdto.OpenAIResponsesRequest{
				Model:              req.Model,
				Input:              req.Input,
				Instructions:       req.Instructions,
				PreviousResponseID: req.PreviousResponseID,
			})
		case *kitdto.OpenAIResponsesRequest:
			convertedRequest, err = adaptor.ConvertOpenAIResponsesRequest(c, info, *req)
		default:
			return testResult{
				context:     c,
				localErr:    errors.New("invalid response compaction request type"),
				newAPIError: types.NewError(errors.New("invalid response compaction request type"), types.ErrorCodeConvertRequestFailed),
			}
		}
	case relayconstant.RelayModeGeminiInteractions:
		// 原生 interactions 测试请求直接透传,与入站 relay 行为一致
		if interactionsReq, ok := request.(*dto.GeminiInteractionsRequest); ok {
			convertedRequest = interactionsReq
		} else {
			return testResult{
				context:     c,
				localErr:    errors.New("invalid gemini interactions request type"),
				newAPIError: types.NewError(errors.New("invalid gemini interactions request type"), types.ErrorCodeConvertRequestFailed),
			}
		}
	case relayconstant.RelayModeOpenAIDecisions:
		// 原生 decisions 测试请求直接透传,与入站 relay 行为一致
		if decisionsReq, ok := request.(*kitdto.OpenAIDecisionsRequest); ok {
			convertedRequest = decisionsReq
		} else {
			return testResult{
				context:     c,
				localErr:    errors.New("invalid openai decisions request type"),
				newAPIError: types.NewError(errors.New("invalid openai decisions request type"), types.ErrorCodeConvertRequestFailed),
			}
		}
	case relayconstant.RelayModeDecisions:
		// 原生 decisions 测试请求直接透传,与入站 relay 行为一致
		if decisionsReq, ok := request.(*kitdto.GeminiDecisionsRequest); ok {
			convertedRequest = decisionsReq
		} else {
			return testResult{
				context:     c,
				localErr:    errors.New("invalid gemini decisions request type"),
				newAPIError: types.NewError(errors.New("invalid gemini decisions request type"), types.ErrorCodeConvertRequestFailed),
			}
		}
	case relayconstant.RelayModeTypeSafeNative:
		// 原生 systemone 测试请求直接透传,与入站 relay 行为一致
		if systemOneReq, ok := request.(*dto.SystemOneRequest); ok {
			convertedRequest = systemOneReq
		} else {
			return testResult{
				context:     c,
				localErr:    errors.New("invalid typesafe systemone request type"),
				newAPIError: types.NewError(errors.New("invalid typesafe systemone request type"), types.ErrorCodeConvertRequestFailed),
			}
		}
	case relayconstant.RelayModeGemini:
		// gemini / gemini-embeddings 端点测试路径为 /v1beta/models/...,RelayMode 同为 Gemini
		switch req := request.(type) {
		case *kitdto.EmbeddingRequest:
			convertedRequest, err = adaptor.ConvertEmbeddingRequest(c, info, *req)
		case *kitdto.GeneralOpenAIRequest:
			convertedRequest, err = adaptor.ConvertOpenAIRequest(c, info, req)
		default:
			return testResult{
				context:     c,
				localErr:    errors.New("invalid gemini request type"),
				newAPIError: types.NewError(errors.New("invalid gemini request type"), types.ErrorCodeConvertRequestFailed),
			}
		}
	default:
		// Chat/Completion 等其他请求类型
		if generalReq, ok := request.(*kitdto.GeneralOpenAIRequest); ok {
			convertedRequest, err = adaptor.ConvertOpenAIRequest(c, info, generalReq)
		} else {
			return testResult{
				context:     c,
				localErr:    errors.New("invalid general request type"),
				newAPIError: types.NewError(errors.New("invalid general request type"), types.ErrorCodeConvertRequestFailed),
			}
		}
	}

	if err != nil {
		return testResult{
			context:     c,
			localErr:    err,
			newAPIError: types.NewError(err, types.ErrorCodeConvertRequestFailed),
		}
	}
	var jsonData []byte
	var requestBody io.Reader
	if reader, ok := convertedRequest.(io.Reader); ok {
		requestBody = reader
	} else {
		jsonData, err = common.Marshal(convertedRequest)
		if err != nil {
			return testResult{
				context:     c,
				localErr:    err,
				newAPIError: types.NewError(err, types.ErrorCodeJsonMarshalFailed),
			}
		}
		if len(info.ParamOverride) > 0 {
			jsonData, err = relaycommon.ApplyParamOverrideWithRelayInfo(jsonData, info)
			if err != nil {
				if fixedErr, ok := relaycommon.AsParamOverrideReturnError(err); ok {
					return testResult{context: c, localErr: fixedErr, newAPIError: relaycommon.NewAPIErrorFromParamOverride(fixedErr)}
				}
				return testResult{context: c, localErr: err, newAPIError: types.NewError(err, types.ErrorCodeChannelParamOverrideInvalid)}
			}
		}
		requestBody = bytes.NewBuffer(jsonData)
		c.Request.Body = io.NopCloser(bytes.NewBuffer(jsonData))
	}
	resp, err := adaptor.DoRequest(c, info, requestBody)
	if err != nil {
		return testResult{
			context:     c,
			localErr:    err,
			newAPIError: types.NewOpenAIError(err, types.ErrorCodeDoRequestFailed, http.StatusInternalServerError),
		}
	}
	var httpResp *http.Response
	if resp != nil {
		httpResp = resp.(*http.Response)
		if httpResp.StatusCode != http.StatusOK {
			err := service.RelayErrorHandler(c.Request.Context(), httpResp, true)
			common.SysError(fmt.Sprintf(
				"channel test bad response: channel_id=%d name=%s type=%d model=%s endpoint_type=%s status=%d err=%v",
				channel.Id,
				channel.Name,
				channel.Type,
				testModel,
				endpointType,
				httpResp.StatusCode,
				err,
			))
			return testResult{
				context:     c,
				localErr:    err,
				newAPIError: types.NewOpenAIError(err, types.ErrorCodeBadResponse, http.StatusInternalServerError),
			}
		}
	}
	upstreamCapture := wrapTestUpstreamResponse(httpResp)
	usageA, respErr := adaptor.DoResponse(c, httpResp, info)
	if respErr != nil {
		return testResult{
			context:     c,
			localErr:    respErr,
			newAPIError: respErr,
		}
	}
	usage, usageErr := coerceTestUsage(usageA, isStream, info.GetEstimatePromptTokens())
	if usageErr != nil {
		return testResult{
			context:     c,
			localErr:    usageErr,
			newAPIError: types.NewOpenAIError(usageErr, types.ErrorCodeBadResponseBody, http.StatusInternalServerError),
		}
	}
	result := w.Result()
	respBody, err := readTestResponseBody(result.Body, isStream)
	if err != nil {
		return testResult{
			context:     c,
			localErr:    err,
			newAPIError: types.NewOpenAIError(err, types.ErrorCodeReadResponseBodyFailed, http.StatusInternalServerError),
		}
	}
	if bodyErr := validateTestResponseBody(respBody, isStream); bodyErr != nil {
		return testResult{
			context:     c,
			localErr:    bodyErr,
			newAPIError: types.NewOpenAIError(bodyErr, types.ErrorCodeBadResponseBody, http.StatusInternalServerError),
		}
	}
	info.SetEstimatePromptTokens(usage.PromptTokens)

	quota, tieredResult := settleTestQuota(info, priceData, usage)
	tok := time.Now()
	milliseconds := tok.Sub(tik).Milliseconds()
	consumedTime := float64(milliseconds) / 1000.0
	other := buildTestLogOther(c, info, priceData, usage, tieredResult)
	model.RecordConsumeLog(c, testUserID, model.RecordConsumeLogParams{
		ChannelId:        channel.Id,
		PromptTokens:     usage.PromptTokens,
		CompletionTokens: usage.CompletionTokens,
		ModelName:        info.OriginModelName,
		TokenName:        "模型测试",
		Quota:            quota,
		Content:          "模型测试",
		UseTimeSeconds:   int(consumedTime),
		IsStream:         info.IsStream,
		Group:            info.UsingGroup,
		Other:            other,
	})
	common.SysLog(fmt.Sprintf("testing channel #%d, response: \n%s", channel.Id, string(respBody)))
	return testResult{
		context:       c,
		localErr:      nil,
		newAPIError:   nil,
		upstreamModel: extractTestUpstreamModel(upstreamCapture.Bytes()),
	}
}

func attachTestBillingRequestInput(info *relaycommon.RelayInfo, request kitdto.Request) error {
	if info == nil {
		return nil
	}

	input, err := helper.BuildBillingExprRequestInputFromRequest(request, info.RequestHeaders)
	if err != nil {
		return err
	}
	info.BillingRequestInput = &input
	return nil
}

func settleTestQuota(info *relaycommon.RelayInfo, priceData types.PriceData, usage *kitdto.Usage) (int, *billingexpr.TieredResult) {
	if usage != nil && info != nil && info.TieredBillingSnapshot != nil {
		isClaudeUsageSemantic := usage.UsageSemantic == "anthropic" || info.GetFinalRequestRelayFormat() == types.RelayFormatClaude
		usedVars := billingexpr.UsedVars(info.TieredBillingSnapshot.ExprString)
		if ok, quota, result := service.TryTieredSettle(info, service.BuildTieredTokenParams(usage, isClaudeUsageSemantic, usedVars)); ok {
			return quota, result
		}
	}

	quota := 0
	if !priceData.UsePrice {
		quota = usage.PromptTokens + int(math.Round(float64(usage.CompletionTokens)*priceData.CompletionRatio))
		quota = int(math.Round(float64(quota) * priceData.ModelRatio))
		if priceData.ModelRatio != 0 && quota <= 0 {
			quota = 1
		}
		return quota, nil
	}

	return int(priceData.ModelPrice * common.QuotaPerUnit), nil
}

func buildTestLogOther(c *gin.Context, info *relaycommon.RelayInfo, priceData types.PriceData, usage *kitdto.Usage, tieredResult *billingexpr.TieredResult) map[string]interface{} {
	other := service.GenerateTextOtherInfo(c, info, priceData.ModelRatio, priceData.GroupRatioInfo.GroupRatio, priceData.CompletionRatio,
		usage.PromptTokensDetails.CachedTokens, priceData.CacheRatio, priceData.ModelPrice, priceData.GroupRatioInfo.GroupSpecialRatio)
	if tieredResult != nil {
		service.InjectTieredBillingInfo(other, info, tieredResult)
	}
	return other
}

func testChannelVideoSubmit(c *gin.Context, channel *model.Channel, info *relaycommon.RelayInfo, request kitdto.Request, startedAt time.Time) testResult {
	taskAdaptor := relay.GetTaskAdaptor(constant.TaskPlatform(strconv.Itoa(channel.Type)))
	if taskAdaptor == nil {
		err := fmt.Errorf("invalid task api platform: %d", channel.Type)
		return testResult{
			context:     c,
			localErr:    err,
			newAPIError: types.NewError(err, types.ErrorCodeInvalidApiType),
		}
	}

	taskAdaptor.Init(info)
	if info.PublicTaskID == "" {
		info.PublicTaskID = model.GenerateTaskID()
	}

	requestData, err := common.Marshal(request)
	if err != nil {
		return testResult{
			context:     c,
			localErr:    err,
			newAPIError: types.NewError(err, types.ErrorCodeJsonMarshalFailed),
		}
	}
	c.Request.Body = io.NopCloser(bytes.NewBuffer(requestData))

	if taskErr := taskAdaptor.ValidateRequestAndSetAction(c, info); taskErr != nil {
		err := taskErrorAsError(taskErr)
		return testResult{
			context:     c,
			localErr:    err,
			newAPIError: taskErrorAsNewAPIError(taskErr),
		}
	}

	requestBody, err := taskAdaptor.BuildRequestBody(c, info)
	if err != nil {
		return testResult{
			context:     c,
			localErr:    err,
			newAPIError: types.NewError(err, types.ErrorCodeConvertRequestFailed),
		}
	}

	resp, err := taskAdaptor.DoRequest(c, info, requestBody)
	if err != nil {
		return testResult{
			context:     c,
			localErr:    err,
			newAPIError: types.NewOpenAIError(err, types.ErrorCodeDoRequestFailed, http.StatusInternalServerError),
		}
	}
	if resp != nil && resp.StatusCode != http.StatusOK {
		err := service.RelayErrorHandler(c.Request.Context(), resp, true)
		common.SysError(fmt.Sprintf(
			"channel video test bad response: channel_id=%d name=%s type=%d model=%s status=%d err=%v",
			channel.Id,
			channel.Name,
			channel.Type,
			info.UpstreamModelName,
			resp.StatusCode,
			err,
		))
		return testResult{
			context:     c,
			localErr:    err,
			newAPIError: types.NewOpenAIError(err, types.ErrorCodeBadResponse, http.StatusInternalServerError),
		}
	}

	taskUpstreamCapture := wrapTestUpstreamResponse(resp)
	taskID, taskData, taskErr := taskAdaptor.DoResponse(c, resp, info)
	if taskErr != nil {
		err := taskErrorAsError(taskErr)
		return testResult{
			context:     c,
			localErr:    err,
			newAPIError: taskErrorAsNewAPIError(taskErr),
		}
	}

	common.SysLog(fmt.Sprintf(
		"testing video channel #%d with model %s, task_id: %s, response: \n%s, duration: %.2fs",
		channel.Id,
		info.UpstreamModelName,
		taskID,
		string(taskData),
		time.Since(startedAt).Seconds(),
	))
	return testResult{
		context:       c,
		localErr:      nil,
		newAPIError:   nil,
		upstreamModel: extractTestUpstreamModel(taskUpstreamCapture.Bytes()),
	}
}

func taskErrorAsError(taskErr *dto.TaskError) error {
	if taskErr == nil {
		return nil
	}
	if taskErr.Error != nil {
		return taskErr.Error
	}
	if strings.TrimSpace(taskErr.Message) != "" {
		return errors.New(taskErr.Message)
	}
	return errors.New("task request failed")
}

func taskErrorAsNewAPIError(taskErr *dto.TaskError) *types.NewAPIError {
	if taskErr == nil {
		return nil
	}
	statusCode := taskErr.StatusCode
	if statusCode == 0 {
		statusCode = http.StatusInternalServerError
	}
	return types.NewOpenAIError(taskErrorAsError(taskErr), types.ErrorCodeInvalidRequest, statusCode)
}

func coerceTestUsage(usageAny any, isStream bool, estimatePromptTokens int) (*kitdto.Usage, error) {
	switch u := usageAny.(type) {
	case *kitdto.Usage:
		return u, nil
	case kitdto.Usage:
		return &u, nil
	case nil:
		if !isStream {
			return nil, errors.New("usage is nil")
		}
		usage := &kitdto.Usage{
			PromptTokens: estimatePromptTokens,
		}
		usage.TotalTokens = usage.PromptTokens
		return usage, nil
	default:
		if !isStream {
			return nil, fmt.Errorf("invalid usage type: %T", usageAny)
		}
		usage := &kitdto.Usage{
			PromptTokens: estimatePromptTokens,
		}
		usage.TotalTokens = usage.PromptTokens
		return usage, nil
	}
}

func readTestResponseBody(body io.ReadCloser, isStream bool) ([]byte, error) {
	defer func() { _ = body.Close() }()
	const maxStreamLogBytes = 8 << 10
	if isStream {
		return io.ReadAll(io.LimitReader(body, maxStreamLogBytes))
	}
	return io.ReadAll(body)
}

func detectErrorFromTestResponseBody(respBody []byte) error {
	b := bytes.TrimSpace(respBody)
	if len(b) == 0 {
		return nil
	}
	if message := detectErrorMessageFromJSONBytes(b); message != "" {
		return fmt.Errorf("upstream error: %s", message)
	}

	for _, line := range bytes.Split(b, []byte{'\n'}) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		if !bytes.HasPrefix(line, []byte("data:")) {
			continue
		}
		payload := bytes.TrimSpace(bytes.TrimPrefix(line, []byte("data:")))
		if len(payload) == 0 || bytes.Equal(payload, []byte("[DONE]")) {
			continue
		}
		if message := detectErrorMessageFromJSONBytes(payload); message != "" {
			return fmt.Errorf("upstream error: %s", message)
		}
	}

	return nil
}

func validateStreamTestResponseBody(respBody []byte) error {
	b := bytes.TrimSpace(respBody)
	if len(b) == 0 {
		return errors.New("stream response body is empty")
	}

	for _, line := range bytes.Split(b, []byte{'\n'}) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 || !bytes.HasPrefix(line, []byte("data:")) {
			continue
		}
		payload := bytes.TrimSpace(bytes.TrimPrefix(line, []byte("data:")))
		if len(payload) == 0 || bytes.Equal(payload, []byte("[DONE]")) {
			continue
		}

		return nil
	}

	return errors.New("stream response body does not contain a valid stream event")
}

func validateTestResponseBody(respBody []byte, isStream bool) error {
	if bodyErr := detectErrorFromTestResponseBody(respBody); bodyErr != nil {
		return bodyErr
	}
	if isStream {
		return validateStreamTestResponseBody(respBody)
	}
	return nil
}

func shouldUseStreamForAutomaticChannelTest(channel *model.Channel) bool {
	return channel != nil && channel.Type == constant.ChannelTypeCodex
}

func detectErrorMessageFromJSONBytes(jsonBytes []byte) string {
	if len(jsonBytes) == 0 {
		return ""
	}
	if jsonBytes[0] != '{' && jsonBytes[0] != '[' {
		return ""
	}
	errVal := gjson.GetBytes(jsonBytes, "error")
	if !errVal.Exists() || errVal.Type == gjson.Null {
		return ""
	}

	message := gjson.GetBytes(jsonBytes, "error.message").String()
	if message == "" {
		message = gjson.GetBytes(jsonBytes, "error.error.message").String()
	}
	if message == "" && errVal.Type == gjson.String {
		message = errVal.String()
	}
	if message == "" {
		message = errVal.Raw
	}
	message = strings.TrimSpace(message)
	if message == "" {
		return "upstream returned error payload"
	}
	return message
}

func buildTestAudioRequest(ctx context.Context, path, model string) *http.Request {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("model", model)
	file, err := writer.CreateFormFile("file", "channel-test.wav")
	if err == nil {
		// 写入短 PCM 静音 WAV，确保上游能解析渠道测试音频。
		wavHeader := []byte("RIFF$\x06\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00\x44\xac\x00\x00\x88\x58\x01\x00\x02\x00\x10\x00data\x00\x06\x00\x00")
		_, _ = file.Write(append(wavHeader, make([]byte, 1536)...))
	}
	_ = writer.Close()
	request := httptest.NewRequestWithContext(ctx, http.MethodPost, path, &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	return request
}

func buildTestRequest(model string, endpointType string, channel *model.Channel, isStream bool) kitdto.Request {
	testResponsesInput := json.RawMessage(`[{"role":"user","content":"hi"}]`)

	// 根据端点类型构建不同的测试请求
	if endpointType != "" {
		switch constant.EndpointType(endpointType) {
		case constant.EndpointTypeEmbeddings, constant.EndpointTypeCohereEmbeddings:
			// 返回 EmbeddingRequest
			return &kitdto.EmbeddingRequest{
				Model: model,
				Input: []any{"hello world"},
			}
		case constant.EndpointTypeImageGeneration:
			// 返回 ImageRequest
			imageRequest := &kitdto.ImageRequest{
				Model:  model,
				Prompt: "a cute cat",
				N:      lo.ToPtr(uint(1)),
				Size:   "1024x1024",
			}
			if channel != nil && channel.Type == constant.ChannelTypeVolcEngine && common.IsVolcEngineImageGenerationModel(model) {
				imageRequest.Size = "2K"
				if strings.Contains(strings.ToLower(model), "seededit") {
					imageRequest.Image = json.RawMessage(`"https://upload.wikimedia.org/wikipedia/commons/thumb/3/3f/JPEG_example_flower.jpg/320px-JPEG_example_flower.jpg"`)
				}
			}
			return imageRequest
		case constant.EndpointTypeImageEdit:
			return &kitdto.ImageRequest{
				Model:  model,
				Prompt: "make the image brighter",
				Images: json.RawMessage(`["https://upload.wikimedia.org/wikipedia/commons/thumb/3/3f/JPEG_example_flower.jpg/320px-JPEG_example_flower.jpg"]`),
			}
		case constant.EndpointTypeGeminiEmbeddings:
			return &kitdto.EmbeddingRequest{Model: model, Input: []any{"hello world"}}
		case constant.EndpointTypeGeminiInteractions:
			return &dto.GeminiInteractionsRequest{Model: model, Input: json.RawMessage(`"Hi"`)}
		case constant.EndpointTypeOpenAIDecisions:
			if common.IsOpenAIDecisionsStateModel(model) {
				return &kitdto.OpenAIDecisionsRequest{
					Model:     model,
					State:     json.RawMessage(`"Hi"`),
					Questions: json.RawMessage(`{"greeting":{"type":"noul","instructions":"Is the user greeting someone?"}}`),
				}
			}
			return &kitdto.OpenAIDecisionsRequest{
				Model:     model,
				Input:     json.RawMessage(`"Hi"`),
				Questions: json.RawMessage(`[{"type":"predicate","name":"greeting","instructions":"Is the user greeting someone?"}]`),
			}
		case constant.EndpointTypeGeminiDecisions:
			return &kitdto.GeminiDecisionsRequest{Model: model, Input: json.RawMessage(`"Hi"`), Questions: json.RawMessage(`{"ok":{"type":"noul","instructions":"Is the user greeting someone?"}}`)}
		case constant.EndpointTypeOpenAIVideo:
			return buildTestVideoRequest(model, channel)
		case constant.EndpointTypeVideoEdit, constant.EndpointTypeVideoExtension:
			return &relaycommon.TaskSubmitReq{
				Model:          model,
				Prompt:         "make a short edited test video",
				InputReference: "https://example.com/test-video.mp4",
				Seconds:        "5",
			}
		case constant.EndpointTypeAudioSpeech:
			return &kitdto.AudioRequest{Model: model, Input: "This is a channel test.", Voice: "alloy", ResponseFormat: "mp3"}
		case constant.EndpointTypeAudioTranscription, constant.EndpointTypeAudioTranslation:
			return &kitdto.AudioRequest{Model: model, ResponseFormat: "json"}
		case constant.EndpointTypeModerations:
			return &kitdto.GeneralOpenAIRequest{Model: model, Input: json.RawMessage(`"This is a harmless channel test."`)}
		case constant.EndpointTypeJinaRerank, constant.EndpointTypeCohereRerank:
			// 返回 RerankRequest
			return &kitdto.RerankRequest{
				Model:     model,
				Query:     "What is Deep Learning?",
				Documents: []any{"Deep Learning is a subset of machine learning.", "Machine learning is a field of artificial intelligence."},
				TopN:      lo.ToPtr(2),
			}
		case constant.EndpointTypeOpenAIResponse:
			// 返回 OpenAIResponsesRequest
			return &kitdto.OpenAIResponsesRequest{
				Model:  model,
				Input:  json.RawMessage(`[{"role":"user","content":"hi"}]`),
				Stream: lo.ToPtr(isStream),
			}
		case constant.EndpointTypeOpenAIResponseCompact:
			// 返回 OpenAIResponsesCompactionRequest
			return &kitdto.OpenAIResponsesCompactionRequest{
				Model: model,
				Input: testResponsesInput,
			}
		case constant.EndpointTypeAnthropic, constant.EndpointTypeGemini, constant.EndpointTypeOpenAI, constant.EndpointTypeCohereChat:
			// 返回 GeneralOpenAIRequest
			maxTokens := uint(16)
			if constant.EndpointType(endpointType) == constant.EndpointTypeGemini {
				maxTokens = 3000
			}
			req := &kitdto.GeneralOpenAIRequest{
				Model:  model,
				Stream: lo.ToPtr(isStream),
				Messages: []kitdto.Message{
					{
						Role:    "user",
						Content: "hi",
					},
				},
				MaxTokens: lo.ToPtr(maxTokens),
			}
			if isStream {
				req.StreamOptions = &kitdto.StreamOptions{IncludeUsage: true}
			}
			return req
		case constant.EndpointTypeTypeSafe:
			// TypeSafe System One 原生评估请求, 与上游 /v1/systemone 报文一致
			if cloudflare.IsClairicModel(model) {
				// clairic 收类型化字段表, 不接受题面表
				return &dto.SystemOneRequest{
					Model:  model,
					State:  json.RawMessage(`"The channel test total is 42."`),
					Fields: json.RawMessage(`{"amount":{"type":"number","instructions":"the amount mentioned in the state"}}`),
				}
			}
			return &dto.SystemOneRequest{
				Model:     model,
				State:     json.RawMessage(`"This is a harmless channel test."`),
				Questions: json.RawMessage(`{"is_urgent":{"type":"noul","instructions":"Does this state convey urgency?"}}`),
			}
		}
	}

	// 自动检测逻辑（保持原有行为）
	if strings.Contains(strings.ToLower(model), "rerank") {
		return &kitdto.RerankRequest{
			Model:     model,
			Query:     "What is Deep Learning?",
			Documents: []any{"Deep Learning is a subset of machine learning.", "Machine learning is a field of artificial intelligence."},
			TopN:      lo.ToPtr(2),
		}
	}

	// 先判断是否为 Embedding 模型
	if strings.Contains(strings.ToLower(model), "embedding") ||
		strings.HasPrefix(model, "m3e") ||
		strings.Contains(model, "bge-") {
		// 返回 EmbeddingRequest
		return &kitdto.EmbeddingRequest{
			Model: model,
			Input: []any{"hello world"},
		}
	}

	if channel != nil && channel.Type == constant.ChannelTypeVolcEngine && common.IsVolcEngineContentGenerationTaskModel(model) {
		return buildTestVideoRequest(model, channel)
	}

	// Responses compaction models (must use /v1/responses/compact)
	if strings.HasSuffix(model, ratio_setting.CompactModelSuffix) {
		return &kitdto.OpenAIResponsesCompactionRequest{
			Model: model,
			Input: testResponsesInput,
		}
	}

	// Responses-only models (e.g. codex series)
	if strings.Contains(strings.ToLower(model), "codex") {
		return &kitdto.OpenAIResponsesRequest{
			Model:  model,
			Input:  json.RawMessage(`[{"role":"user","content":"hi"}]`),
			Stream: lo.ToPtr(isStream),
		}
	}

	// Chat/Completion 请求 - 返回 GeneralOpenAIRequest
	testRequest := &kitdto.GeneralOpenAIRequest{
		Model:  model,
		Stream: lo.ToPtr(isStream),
		Messages: []kitdto.Message{
			{
				Role:    "user",
				Content: "hi",
			},
		},
	}
	if isStream {
		testRequest.StreamOptions = &kitdto.StreamOptions{IncludeUsage: true}
	}

	if kitdto.IsOpenAIReasoningOModel(model) {
		testRequest.MaxCompletionTokens = lo.ToPtr(uint(16))
	} else if strings.Contains(model, "thinking") {
		if !strings.Contains(model, "claude") {
			testRequest.MaxTokens = lo.ToPtr(uint(50))
		}
	} else if strings.Contains(model, "gemini") {
		testRequest.MaxTokens = lo.ToPtr(uint(3000))
	} else {
		testRequest.MaxTokens = lo.ToPtr(uint(16))
	}

	return testRequest
}

func buildTestVideoRequest(modelName string, channel *model.Channel) kitdto.Request {
	req := &relaycommon.TaskSubmitReq{
		Model:    modelName,
		Prompt:   "Create a short test video.",
		Duration: 5,
		Seconds:  "5",
		Size:     "1280x720",
	}
	if channel == nil || channel.Type != constant.ChannelTypeVolcEngine {
		return req
	}

	lowerModel := strings.ToLower(strings.TrimSpace(modelName))
	switch {
	case common.IsVolcEngine3DGenerationModel(modelName):
		req.Prompt = "Create a simple 3D model from the reference image."
		req.Image = "https://upload.wikimedia.org/wikipedia/commons/thumb/3/3f/JPEG_example_flower.jpg/320px-JPEG_example_flower.jpg"
	case strings.Contains(lowerModel, "flf2v"):
		req.Images = []string{
			"https://upload.wikimedia.org/wikipedia/commons/thumb/3/3f/JPEG_example_flower.jpg/320px-JPEG_example_flower.jpg",
			"https://upload.wikimedia.org/wikipedia/commons/thumb/a/a9/Example.jpg/320px-Example.jpg",
		}
	case strings.Contains(lowerModel, "i2v"):
		req.Image = "https://upload.wikimedia.org/wikipedia/commons/thumb/3/3f/JPEG_example_flower.jpg/320px-JPEG_example_flower.jpg"
	}
	return req
}

func TestChannel(c *gin.Context) {
	channelId, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	channel, err := model.CacheGetChannel(channelId)
	if err != nil {
		channel, err = model.GetChannelById(channelId, true)
		if err != nil {
			common.ApiError(c, err)
			return
		}
	}
	//defer func() {
	//	if channel.ChannelInfo.IsMultiKey {
	//		go func() { _ = channel.SaveChannelInfo() }()
	//	}
	//}()
	testModel := c.Query("model")
	endpointType := c.Query("endpoint_type")
	isStream, _ := strconv.ParseBool(c.Query("stream"))
	testUserID, err := resolveChannelTestUserID(c)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	tik := time.Now()
	requestCtx := context.Background()
	if c.Request != nil {
		requestCtx = c.Request.Context()
	}
	result := testChannel(requestCtx, channel, testUserID, testModel, endpointType, isStream)
	if result.skipped {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": i18n.T(c, i18n.MsgChannelNoTestModel),
			"time":    0.0,
		})
		return
	}
	if result.localErr != nil {
		resp := gin.H{
			"success": false,
			"message": result.localErr.Error(),
			"time":    0.0,
		}
		if result.newAPIError != nil {
			resp["error_code"] = result.newAPIError.GetErrorCode()
		}
		c.JSON(http.StatusOK, resp)
		return
	}
	tok := time.Now()
	milliseconds := tok.Sub(tik).Milliseconds()
	go channel.UpdateResponseTime(milliseconds)
	consumedTime := float64(milliseconds) / 1000.0
	if result.newAPIError != nil {
		c.JSON(http.StatusOK, gin.H{
			"success":    false,
			"message":    result.newAPIError.Error(),
			"time":       consumedTime,
			"error_code": result.newAPIError.GetErrorCode(),
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success":        true,
		"message":        "",
		"time":           consumedTime,
		"upstream_model": result.upstreamModel,
	})
}

// channelTestSummary records the outcome of one channel test cycle so the
// system task can persist a per-run result for history.
type channelTestSummary struct {
	Tested    int `json:"tested"`
	Succeeded int `json:"succeeded"`
	Failed    int `json:"failed"`
	Disabled  int `json:"disabled"`
	Enabled   int `json:"enabled"`
	Skipped   int `json:"skipped"`
}

// performChannelTests runs the channel test loop synchronously, honoring ctx
// cancellation so a system-task runner that loses its lease stops promptly. When
// report is non-nil it is called after each channel with (processed, total) so
// the system task can surface progress.
func performChannelTests(ctx context.Context, channels []*model.Channel, testUserID int, allowDisable bool, report func(processed, total int)) channelTestSummary {
	summary := channelTestSummary{}
	var disableThreshold = int64(common.ChannelDisableThreshold * 1000)
	if disableThreshold == 0 {
		disableThreshold = 10000000 // a impossible value
	}

	total := len(channels)
	for index, channel := range channels {
		if ctx != nil && ctx.Err() != nil {
			break
		}
		if report != nil {
			report(index, total) // channels completed before this one
		}
		if channel.Status == common.ChannelStatusManuallyDisabled {
			continue
		}
		isChannelEnabled := channel.Status == common.ChannelStatusEnabled
		tik := time.Now()
		result := testChannel(ctx, channel, testUserID, "", "", shouldUseStreamForAutomaticChannelTest(channel))
		tok := time.Now()
		milliseconds := tok.Sub(tik).Milliseconds()
		if ctx != nil && ctx.Err() != nil {
			break
		}

		if result.skipped {
			summary.Skipped++
			continue
		}
		summary.Tested++

		shouldBanChannel := false
		newAPIError := result.newAPIError
		// request error disables the channel
		if newAPIError != nil {
			shouldBanChannel = service.ShouldDisableChannel(result.newAPIError)
		}

		// 当错误检查通过，才检查响应时间
		if common.AutomaticDisableChannelEnabled && !shouldBanChannel {
			if milliseconds > disableThreshold {
				err := fmt.Errorf("响应时间 %.2fs 超过阈值 %.2fs", float64(milliseconds)/1000.0, float64(disableThreshold)/1000.0)
				newAPIError = types.NewOpenAIError(err, types.ErrorCodeChannelResponseTimeExceeded, http.StatusRequestTimeout)
				shouldBanChannel = true
			}
		}

		if newAPIError == nil {
			summary.Succeeded++
		} else {
			summary.Failed++
		}

		// disable channel
		if allowDisable && isChannelEnabled && shouldBanChannel && channel.GetAutoBan() {
			processChannelError(result.context, *types.NewChannelError(channel.Id, channel.Type, channel.Name, channel.ChannelInfo.IsMultiKey, common.GetContextKeyString(result.context, constant.ContextKeyChannelKey), channel.GetAutoBan()), newAPIError)
			summary.Disabled++
		}

		// enable channel
		if result.localErr == nil && !isChannelEnabled && service.ShouldEnableChannel(newAPIError, channel.Status) {
			service.EnableChannel(channel.Id, channel.Type, common.GetContextKeyString(result.context, constant.ContextKeyChannelKey), channel.Name)
			summary.Enabled++
		}

		channel.UpdateResponseTime(milliseconds)
		if common.RequestInterval > 0 {
			if ctx == nil {
				time.Sleep(common.RequestInterval)
			} else {
				select {
				case <-ctx.Done():
					return summary
				case <-time.After(common.RequestInterval):
				}
			}
		}
	}
	if report != nil && (ctx == nil || ctx.Err() == nil) {
		report(total, total) // mark complete only when the full set was tested
	}
	return summary
}

// runChannelTestTask runs one synchronous channel test cycle for the system task
// runner (both the scheduled job and the manual "test all channels" trigger go
// through here). It honors ctx cancellation so a runner that loses its lease
// stops promptly. mode selects the channel set: an empty mode falls back to the
// configured monitor ChannelTestMode (scheduled behavior), while a manual
// trigger passes ChannelTestModeScheduledAll to test every channel. When notify
// is set the root user is notified on completion. Cross-instance execution is
// guarded by the system task per-type lock, so no process-local guard is needed.
func runChannelTestTask(ctx context.Context, mode string, notify bool, report func(processed, total int)) (channelTestSummary, error) {
	testUserID, err := resolveChannelTestUserID(nil)
	if err != nil {
		return channelTestSummary{}, err
	}
	channels, err := model.GetAllChannels(0, 0, true, false)
	if err != nil {
		return channelTestSummary{}, err
	}
	if strings.TrimSpace(mode) == "" {
		mode = operation_setting.GetMonitorSetting().ChannelTestMode
	}
	selected := selectChannelsForAutomaticTest(channels, mode)
	allowDisable := mode != operation_setting.ChannelTestModePassiveRecovery
	summary := performChannelTests(ctx, selected, testUserID, allowDisable, report)
	// notify 由触发方式决定（手动=是/计划=否），开关再给管理员一道总闸
	if notify && operation_setting.GetNotifySetting().ChannelTestResult && (ctx == nil || ctx.Err() == nil) {
		service.NotifyRootUserWithEmailTemplate(
			kitdto.NotifyTypeChannelTest,
			"通道测试完成",
			"所有通道测试已完成",
			service.EmailTemplateEventChannelTestResult,
			map[string]string{
				"test_mode":          mode,
				"tested_channels":    strconv.Itoa(summary.Tested),
				"succeeded_channels": strconv.Itoa(summary.Succeeded),
				"failed_channels":    strconv.Itoa(summary.Failed),
				"disabled_channels":  strconv.Itoa(summary.Disabled),
				"enabled_channels":   strconv.Itoa(summary.Enabled),
			},
		)
	}
	return summary, nil
}

func selectChannelsForAutomaticTest(channels []*model.Channel, mode string) []*model.Channel {
	selected := make([]*model.Channel, 0, len(channels))
	for _, channel := range channels {
		if channel.Status == common.ChannelStatusManuallyDisabled {
			continue
		}
		if mode == operation_setting.ChannelTestModePassiveRecovery && channel.Status != common.ChannelStatusAutoDisabled {
			continue
		}
		selected = append(selected, channel)
	}
	return selected
}

// TestAllChannels enqueues a channel_test system task instead of running the
// test loop inline. If any channel_test task is already active, the manual run is
// rejected so the caller does not mistake a scheduled run for this manual one.
func TestAllChannels(c *gin.Context) {
	task, created, err := service.EnqueueSystemTask(model.SystemTaskTypeChannelTest, channelTestTaskPayload{
		Mode:   operation_setting.ChannelTestModeScheduledAll,
		Notify: true,
	})
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if !created {
		c.JSON(http.StatusConflict, gin.H{
			"success": false,
			"message": "已有通道测试任务正在运行或等待中，不能启动本次手动任务",
			"data": gin.H{
				"task_id": task.TaskID,
				"status":  task.Status,
				"type":    task.Type,
			},
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": gin.H{
			"task_id": task.TaskID,
			"status":  task.Status,
		},
	})
}
