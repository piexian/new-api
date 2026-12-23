package kimicode

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/relay/channel"
	"github.com/QuantumNous/new-api/relay/channel/claude"
	"github.com/QuantumNous/new-api/relay/channel/openai"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	dto "github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/service/responsescompat"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
)

type Adaptor struct{}

func (a *Adaptor) Init(info *relaycommon.RelayInfo) {}

func (a *Adaptor) GetRequestURL(info *relaycommon.RelayInfo) (string, error) {
	if info == nil {
		return "", errors.New("relay info is nil")
	}
	switch info.RelayMode {
	case relayconstant.RelayModeEmbeddings, relayconstant.RelayModeRerank,
		relayconstant.RelayModeAudioSpeech, relayconstant.RelayModeAudioTranscription, relayconstant.RelayModeAudioTranslation,
		relayconstant.RelayModeImagesGenerations, relayconstant.RelayModeImagesEdits,
		relayconstant.RelayModeCompletions, relayconstant.RelayModeResponsesCompact, relayconstant.RelayModeResponsesInputTokens,
		relayconstant.RelayModeClaudeCountTokens:
		return "", fmt.Errorf("kimicode does not support relay mode %d", info.RelayMode)
	}

	baseURL := ""
	if info.ChannelMeta != nil {
		baseURL = info.ChannelBaseUrl
	}
	root := service.NormalizeKimiCodeBaseURL(baseURL)

	switch info.GetFinalRequestRelayFormat() {
	case types.RelayFormatClaude:
		return root + "/v1/messages", nil
	case types.RelayFormatOpenAIResponses:
		return root + "/v1/responses", nil
	}
	if info.RelayMode == relayconstant.RelayModeResponses {
		return root + "/v1/responses", nil
	}
	return root + "/v1/chat/completions", nil
}

func (a *Adaptor) ConvertClaudeRequest(c *gin.Context, info *relaycommon.RelayInfo, req *dto.ClaudeRequest) (any, error) {
	if req == nil {
		return nil, errors.New("request is nil")
	}
	if info != nil && info.RelayMode == relayconstant.RelayModeClaudeCountTokens {
		return nil, errors.New("kimi code does not support the count_tokens endpoint")
	}
	// kimi-for-coding-highspeed 思考恒开且无 effort 档位，剥离 output_config 防上游 400。
	model := strings.ToLower(strings.TrimSpace(getUpstreamModelName(info, req.Model)))
	if model == "kimi-for-coding-highspeed" {
		req.OutputConfig = nil
		for i := range req.Messages {
			req.Messages[i].OutputConfig = nil
		}
	}
	adaptor := claude.Adaptor{}
	converted, err := adaptor.ConvertClaudeRequest(c, info, req)
	if err != nil {
		return nil, err
	}
	if info != nil {
		info.FinalRequestRelayFormat = types.RelayFormatClaude
	}
	return converted, nil
}

func (a *Adaptor) ConvertOpenAIRequest(c *gin.Context, info *relaycommon.RelayInfo, request *dto.GeneralOpenAIRequest) (any, error) {
	if request == nil {
		return nil, errors.New("request is nil")
	}
	normalizeKimiOpenAIRequest(info, request)
	if info != nil {
		info.FinalRequestRelayFormat = types.RelayFormatOpenAI
	}
	return request, nil
}

func supportsNativeKimiResponses(info *relaycommon.RelayInfo) bool {
	return info != nil
}

func (a *Adaptor) ConvertOpenAIResponsesRequest(c *gin.Context, info *relaycommon.RelayInfo, request dto.OpenAIResponsesRequest) (any, error) {
	if info != nil && (info.RelayMode == relayconstant.RelayModeResponsesCompact || info.RelayMode == relayconstant.RelayModeResponsesInputTokens) {
		return nil, errors.New("kimicode does not support responses compaction or input_tokens endpoint")
	}
	if supportsNativeKimiResponses(info) {
		normalizeKimiResponsesRequest(info, &request)
		info.FinalRequestRelayFormat = types.RelayFormatOpenAIResponses
		return request, nil
	}
	chatRequest, err := responsescompat.ConvertToOpenAIChatRequest(request)
	if err != nil {
		return nil, err
	}
	normalizeKimiOpenAIRequest(info, chatRequest)
	if info != nil {
		info.FinalRequestRelayFormat = types.RelayFormatOpenAI
	}
	return chatRequest, nil
}

func (a *Adaptor) ConvertGeminiRequest(*gin.Context, *relaycommon.RelayInfo, *dto.GeminiChatRequest) (any, error) {
	return nil, errors.New("kimicode does not support the gemini protocol")
}

func (a *Adaptor) ConvertAudioRequest(*gin.Context, *relaycommon.RelayInfo, dto.AudioRequest) (io.Reader, error) {
	return nil, errors.New("kimicode does not support audio endpoints")
}

func (a *Adaptor) ConvertImageRequest(*gin.Context, *relaycommon.RelayInfo, dto.ImageRequest) (any, error) {
	return nil, errors.New("kimicode does not support image endpoints")
}

func (a *Adaptor) ConvertRerankRequest(*gin.Context, int, dto.RerankRequest) (any, error) {
	return nil, errors.New("kimicode does not support rerank endpoints")
}

func (a *Adaptor) ConvertEmbeddingRequest(*gin.Context, *relaycommon.RelayInfo, dto.EmbeddingRequest) (any, error) {
	return nil, errors.New("kimicode does not support embedding endpoints")
}

func (a *Adaptor) SetupRequestHeader(c *gin.Context, req *http.Header, info *relaycommon.RelayInfo) error {
	if req == nil || info == nil || info.ChannelMeta == nil {
		return errors.New("channel meta is required")
	}
	rawKey := strings.TrimSpace(info.ApiKey)
	accessToken := ""
	deviceID := ""
	oauthKey, err := service.ParseKimiCodeOAuthKey(rawKey)
	if err == nil {
		if oauthKey.AuthRequired {
			return service.ErrKimiCodeAuthRequired
		}
		accessToken = strings.TrimSpace(oauthKey.AccessToken)
		deviceID = oauthKey.DeviceID
	} else if rawKey != "" && !strings.HasPrefix(rawKey, "{") {
		// 仅纯字符串调试/单测兜底；正式保存校验只接受 OAuth JSON。
		accessToken = rawKey
	} else {
		return err
	}
	if accessToken == "" {
		return service.ErrKimiCodeAuthRequired
	}

	isClaude := info.GetFinalRequestRelayFormat() == types.RelayFormatClaude
	setupKimiCodeHeaders(c, req, accessToken, deviceID, info.IsStream, isClaude)
	return nil
}

func (a *Adaptor) ProtectedRequestHeaders(info *relaycommon.RelayInfo) []string {
	return []string{
		"Authorization",
		"x-api-key",
		"User-Agent",
		"X-Msh-Platform",
		"X-Msh-Version",
		"X-Msh-Device-Name",
		"X-Msh-Device-Model",
		"X-Msh-Os-Version",
		"X-Msh-Device-Id",
		"X-Msh-Client-Metadata",
	}
}

func (a *Adaptor) DoRequest(c *gin.Context, info *relaycommon.RelayInfo, requestBody io.Reader) (any, error) {
	if c == nil || c.Request == nil || info == nil || info.ChannelMeta == nil {
		return nil, errors.New("request context and channel meta are required")
	}
	channelID := info.ChannelMeta.ChannelId
	if channelID == 0 {
		channelID = c.GetInt("channel_id")
	}
	key, marshaled, err := service.EnsureFreshKimiCodeChannelCredential(c.Request.Context(), channelID, info.ApiKey)
	if err != nil {
		return nil, fmt.Errorf("kimicode ensure fresh credential failed: %w", err)
	}
	if strings.TrimSpace(key.AccessToken) == "" {
		return nil, service.ErrKimiCodeAuthRequired
	}
	info.ApiKey = marshaled

	return channel.DoApiRequest(a, c, info, requestBody)
}

func (a *Adaptor) DoResponse(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo) (usage any, err *types.NewAPIError) {
	if info == nil || resp == nil {
		return nil, types.NewError(errors.New("invalid response"), types.ErrorCodeBadResponse)
	}

	finalFormat := info.GetFinalRequestRelayFormat()
	if finalFormat == types.RelayFormatClaude {
		adaptor := claude.Adaptor{}
		return adaptor.DoResponse(c, resp, info)
	}
	openaiAdaptor := openai.Adaptor{}
	if finalFormat == types.RelayFormatOpenAIResponses {
		if info.RelayMode == relayconstant.RelayModeResponses {
			return openaiAdaptor.DoResponse(c, resp, info)
		}
		if info.IsStream {
			return openai.OaiResponsesStreamHandler(c, info, resp)
		}
		return openai.OaiResponsesHandler(c, info, resp)
	}
	if info.RelayMode == relayconstant.RelayModeResponses && finalFormat == types.RelayFormatOpenAI {
		if info.IsStream {
			return openai.ChatCompletionResponsesStreamHandler(c, info, resp)
		}
		return openai.ChatCompletionResponsesHandler(c, info, resp)
	}
	return openaiAdaptor.DoResponse(c, resp, info)
}

func (a *Adaptor) GetModelList() []string {
	return ModelList
}

func (a *Adaptor) GetChannelName() string {
	return ChannelName
}
