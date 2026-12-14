package helper

import (
	"errors"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	dto "github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	kitdto "github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/types"
	"github.com/samber/lo"

	"github.com/gin-gonic/gin"
)

func GetAndValidateRequest(c *gin.Context, format types.RelayFormat) (request kitdto.Request, err error) {
	relayMode := relayconstant.Path2RelayMode(c.Request.URL.Path)

	switch format {
	case types.RelayFormatOpenAI:
		if relayMode == relayconstant.RelayModeDeepSeekTools {
			request, err = GetAndValidateDeepSeekToolsRequest(c)
		} else if relayMode == relayconstant.RelayModeOpenAIDecisions {
			request, err = GetAndValidateOpenAIDecisionsRequest(c)
		} else {
			request, err = GetAndValidateTextRequest(c, relayMode)
		}
	case types.RelayFormatGemini:
		if relayMode == relayconstant.RelayModeGeminiInteractions {
			request, err = GetAndValidateGeminiInteractionsRequest(c)
		} else if relayMode == relayconstant.RelayModeDecisions {
			request, err = GetAndValidateGeminiDecisionsRequest(c)
		} else if strings.Contains(c.Request.URL.Path, ":embedContent") {
			request, err = GetAndValidateGeminiEmbeddingRequest(c)
		} else if strings.Contains(c.Request.URL.Path, ":batchEmbedContents") {
			request, err = GetAndValidateGeminiBatchEmbeddingRequest(c)
		} else {
			request, err = GetAndValidateGeminiRequest(c)
		}
	case types.RelayFormatClaude:
		request, err = GetAndValidateClaudeRequest(c)
	case types.RelayFormatOpenAIResponses:
		request, err = GetAndValidateResponsesRequest(c)
	case types.RelayFormatOpenAIResponsesCompaction:
		request, err = GetAndValidateResponsesCompactionRequest(c)

	case types.RelayFormatOpenAIImage:
		request, err = GetAndValidOpenAIImageRequest(c, relayMode)
	case types.RelayFormatEmbedding:
		request, err = GetAndValidateEmbeddingRequest(c, relayMode)
	case types.RelayFormatRerank:
		request, err = GetAndValidateRerankRequest(c)
	case types.RelayFormatOCR:
		request, err = GetAndValidateOCRRequest(c)
	case types.RelayFormatOpenAIAudio:
		request, err = GetAndValidAudioRequest(c, relayMode)
	case types.RelayFormatOpenAIRealtime:
		request = &kitdto.BaseRequest{}
	case types.RelayFormatMiniMax:
		request, err = GetAndValidateMiniMaxRequest(c, relayMode)
	case types.RelayFormatXAI, types.RelayFormatXAIRealtime:
		request = &kitdto.BaseRequest{}
	case types.RelayFormatMoarkNative:
		request = &kitdto.BaseRequest{}
	case types.RelayFormatStepFunNative:
		request = &kitdto.BaseRequest{}
	case types.RelayFormatCohereNative:
		request = &dto.CohereNativeRequest{}
		if err = common.UnmarshalBodyReusable(c, request); err == nil && request.(*dto.CohereNativeRequest).Model == "" {
			err = errors.New("model is required")
		}
	case types.RelayFormatTypeSafe:
		request, err = GetAndValidateSystemOneRequest(c)
	case types.RelayFormatStepFunWss:
		request = &kitdto.BaseRequest{}
	default:
		return nil, fmt.Errorf("unsupported relay format: %s", format)
	}
	return request, err
}

func GetAndValidateOCRRequest(c *gin.Context) (*dto.OCRRequest, error) {
	request := &dto.OCRRequest{}
	if err := common.UnmarshalBodyReusable(c, request); err != nil {
		return nil, err
	}
	if request.Model == "" {
		return nil, errors.New("model is required")
	}
	if len(request.Document) == 0 {
		return nil, errors.New("document is required")
	}
	return request, nil
}

func GetAndValidateMiniMaxRequest(c *gin.Context, relayMode int) (kitdto.Request, error) {
	switch relayMode {
	case relayconstant.RelayModeMiniMaxMusicGeneration:
		request := &dto.MiniMaxMusicGenerationRequest{}
		if err := common.UnmarshalBodyReusable(c, request); err != nil {
			return nil, err
		}
		if request.Model == "" {
			return nil, errors.New("model is required")
		}
		return request, nil
	case relayconstant.RelayModeMiniMaxMusicCoverPreprocess:
		request := &dto.MiniMaxMusicCoverPreprocessRequest{}
		if err := common.UnmarshalBodyReusable(c, request); err != nil {
			return nil, err
		}
		if request.Model == "" {
			return nil, errors.New("model is required")
		}
		if request.AudioURL == "" && request.AudioBase64 == "" {
			return nil, errors.New("audio_url or audio_base64 is required")
		}
		return request, nil
	case relayconstant.RelayModeMiniMaxLyricsGeneration:
		request := &dto.MiniMaxLyricsGenerationRequest{}
		if err := common.UnmarshalBodyReusable(c, request); err != nil {
			return nil, err
		}
		if request.Mode == "" {
			return nil, errors.New("mode is required")
		}
		return request, nil
	default:
		return nil, fmt.Errorf("unsupported minimax relay mode: %d", relayMode)
	}
}

func GetAndValidAudioRequest(c *gin.Context, relayMode int) (*kitdto.AudioRequest, error) {
	audioRequest := &kitdto.AudioRequest{}
	err := common.UnmarshalBodyReusable(c, audioRequest)
	if err != nil {
		return nil, err
	}
	switch relayMode {
	case relayconstant.RelayModeAudioSpeech:
		if audioRequest.Model == "" {
			return nil, errors.New("model is required")
		}
	default:
		if audioRequest.Model == "" {
			return nil, errors.New("model is required")
		}
		if audioRequest.ResponseFormat == "" {
			audioRequest.ResponseFormat = "json"
		}
	}
	return audioRequest, nil
}

func GetAndValidateRerankRequest(c *gin.Context) (*kitdto.RerankRequest, error) {
	var rerankRequest *kitdto.RerankRequest
	err := common.UnmarshalBodyReusable(c, &rerankRequest)
	if err != nil {
		logger.LogError(c, fmt.Sprintf("getAndValidateTextRequest failed: %s", err.Error()))
		return nil, types.NewError(err, types.ErrorCodeInvalidRequest, types.ErrOptionWithSkipRetry())
	}

	if rerankRequest.Query == "" {
		return nil, types.NewError(fmt.Errorf("query is empty"), types.ErrorCodeInvalidRequest, types.ErrOptionWithSkipRetry())
	}
	if len(rerankRequest.Documents) == 0 {
		return nil, types.NewError(fmt.Errorf("documents is empty"), types.ErrorCodeInvalidRequest, types.ErrOptionWithSkipRetry())
	}
	return rerankRequest, nil
}

func GetAndValidateEmbeddingRequest(c *gin.Context, relayMode int) (*kitdto.EmbeddingRequest, error) {
	var embeddingRequest *kitdto.EmbeddingRequest
	err := common.UnmarshalBodyReusable(c, &embeddingRequest)
	if err != nil {
		logger.LogError(c, fmt.Sprintf("getAndValidateTextRequest failed: %s", err.Error()))
		return nil, types.NewError(err, types.ErrorCodeInvalidRequest, types.ErrOptionWithSkipRetry())
	}

	if embeddingRequest.Input == nil {
		return nil, fmt.Errorf("input is empty")
	}
	if relayMode == relayconstant.RelayModeModerations && embeddingRequest.Model == "" {
		embeddingRequest.Model = "omni-moderation-latest"
	}
	if relayMode == relayconstant.RelayModeEmbeddings && embeddingRequest.Model == "" {
		embeddingRequest.Model = c.Param("model")
	}
	return embeddingRequest, nil
}

// maxTokensLimit bounds user-supplied max token fields. These values feed
// pre-consume quota math (preConsumedTokens * ratio); an unbounded value can
// overflow the conversion and corrupt billing.
const maxTokensLimit = math.MaxInt32 / 2

func exceedsMaxTokensLimit(values ...*uint) bool {
	for _, v := range values {
		if lo.FromPtrOr(v, uint(0)) > maxTokensLimit {
			return true
		}
	}
	return false
}

func GetAndValidateResponsesRequest(c *gin.Context) (*kitdto.OpenAIResponsesRequest, error) {
	request := &kitdto.OpenAIResponsesRequest{}
	err := common.UnmarshalBodyReusable(c, request)
	if err != nil {
		return nil, err
	}
	if request.Model == "" {
		return nil, errors.New("model is required")
	}
	if request.Input == nil {
		return nil, errors.New("input is required")
	}
	if exceedsMaxTokensLimit(request.MaxOutputTokens) {
		return nil, errors.New("max_output_tokens is invalid")
	}
	if common.IsOpenAIResponseCompactModel(request.Model) {
		return nil, fmt.Errorf("model %q must be used with /v1/responses/compact", request.Model)
	}
	return request, nil
}

func GetAndValidateResponsesCompactionRequest(c *gin.Context) (*kitdto.OpenAIResponsesCompactionRequest, error) {
	request := &kitdto.OpenAIResponsesCompactionRequest{}
	if err := common.UnmarshalBodyReusable(c, request); err != nil {
		return nil, err
	}
	if request.Model == "" {
		return nil, errors.New("model is required")
	}
	return request, nil
}

func GetAndValidOpenAIImageRequest(c *gin.Context, relayMode int) (*kitdto.ImageRequest, error) {
	imageRequest := &kitdto.ImageRequest{}

	switch relayMode {
	case relayconstant.RelayModeImagesEdits:
		if strings.Contains(c.Request.Header.Get("Content-Type"), "multipart/form-data") {
			form, err := common.ParseMultipartFormReusable(c)
			if err != nil {
				return nil, fmt.Errorf("failed to parse image edit form request: %w", err)
			}
			formData := url.Values(form.Value)
			c.Request.MultipartForm = form
			c.Request.PostForm = formData
			imageRequest.Prompt = formData.Get("prompt")
			imageRequest.Model = formData.Get("model")
			if nValue := strings.TrimSpace(formData.Get("n")); nValue != "" {
				n, err := strconv.Atoi(nValue)
				if err != nil || n < 0 || n > kitdto.MaxImageN {
					return nil, fmt.Errorf("n must be an integer between 1 and %d", kitdto.MaxImageN)
				}
				imageRequest.N = common.GetPointer(uint(n))
			}
			imageRequest.Quality = formData.Get("quality")
			imageRequest.Size = formData.Get("size")
			if streamValue := strings.TrimSpace(formData.Get("stream")); streamValue != "" {
				stream, err := strconv.ParseBool(streamValue)
				if err != nil {
					return nil, fmt.Errorf("invalid stream value: %w", err)
				}
				imageRequest.Stream = common.GetPointer(stream)
			}
			if imageValue := formData.Get("image"); imageValue != "" {
				imageRequest.Image, _ = common.Marshal(imageValue)
			}

			if strings.HasPrefix(imageRequest.Model, "gpt-image-") {
				if imageRequest.Quality == "" {
					imageRequest.Quality = "auto"
				}
			}
			if imageRequest.N == nil || *imageRequest.N == 0 {
				imageRequest.N = common.GetPointer(uint(1))
			}

			hasWatermark := formData.Has("watermark")
			if hasWatermark {
				watermark := formData.Get("watermark") == "true"
				imageRequest.Watermark = &watermark
			}
			break
		}
		fallthrough
	default:
		err := common.UnmarshalBodyReusable(c, imageRequest)
		if err != nil {
			return nil, err
		}

		if imageRequest.Model == "" {
			//imageRequest.Model = "dall-e-3"
			return nil, errors.New("model is required")
		}

		if strings.Contains(imageRequest.Size, "×") {
			return nil, errors.New("size an unexpected error occurred in the parameter, please use 'x' instead of the multiplication sign '×'")
		}

		if imageRequest.N != nil && *imageRequest.N > kitdto.MaxImageN {
			return nil, fmt.Errorf("n must be an integer between 1 and %d", kitdto.MaxImageN)
		}

		// Not "256x256", "512x512", or "1024x1024"
		if imageRequest.Model == "dall-e-2" || imageRequest.Model == "dall-e" {
			if imageRequest.Size != "" && imageRequest.Size != "256x256" && imageRequest.Size != "512x512" && imageRequest.Size != "1024x1024" {
				return nil, errors.New("size must be one of 256x256, 512x512, or 1024x1024 for dall-e-2 or dall-e")
			}
			if imageRequest.Size == "" {
				imageRequest.Size = "1024x1024"
			}
		} else if imageRequest.Model == "dall-e-3" {
			if imageRequest.Size != "" && imageRequest.Size != "1024x1024" && imageRequest.Size != "1024x1792" && imageRequest.Size != "1792x1024" {
				return nil, errors.New("size must be one of 1024x1024, 1024x1792 or 1792x1024 for dall-e-3")
			}
			if imageRequest.Quality == "" {
				imageRequest.Quality = "standard"
			}
			if imageRequest.Size == "" {
				imageRequest.Size = "1024x1024"
			}
		} else if strings.HasPrefix(imageRequest.Model, "gpt-image-") {
			if imageRequest.Quality == "" {
				imageRequest.Quality = "auto"
			}
		}

		//if imageRequest.Prompt == "" {
		//	return nil, errors.New("prompt is required")
		//}

		if imageRequest.N == nil || *imageRequest.N == 0 {
			imageRequest.N = common.GetPointer(uint(1))
		}
	}

	return imageRequest, nil
}

func GetAndValidateClaudeRequest(c *gin.Context) (textRequest *kitdto.ClaudeRequest, err error) {
	textRequest = &kitdto.ClaudeRequest{}
	err = common.UnmarshalBodyReusable(c, textRequest)
	if err != nil {
		return nil, err
	}
	if textRequest.Messages == nil || len(textRequest.Messages) == 0 {
		return nil, errors.New("field messages is required")
	}
	if textRequest.Model == "" {
		return nil, errors.New("field model is required")
	}
	if exceedsMaxTokensLimit(textRequest.MaxTokens, textRequest.MaxTokensToSample) {
		return nil, errors.New("max_tokens is invalid")
	}
	textRequest.RemoveAnthropicBillingHeaderSystemBlock()

	//if textRequest.Stream {
	//	relayInfo.IsStream = true
	//}

	return textRequest, nil
}

func GetAndValidateTextRequest(c *gin.Context, relayMode int) (*kitdto.GeneralOpenAIRequest, error) {
	textRequest := &kitdto.GeneralOpenAIRequest{}
	err := common.UnmarshalBodyReusable(c, textRequest)
	if err != nil {
		return nil, err
	}

	if relayMode == relayconstant.RelayModeModerations && textRequest.Model == "" {
		textRequest.Model = "text-moderation-latest"
	}
	if relayMode == relayconstant.RelayModeEmbeddings && textRequest.Model == "" {
		textRequest.Model = c.Param("model")
	}

	if exceedsMaxTokensLimit(textRequest.MaxTokens, textRequest.MaxCompletionTokens) {
		return nil, errors.New("max_tokens is invalid")
	}
	if textRequest.Model == "" {
		return nil, errors.New("model is required")
	}
	if common.IsOpenAIResponseCompactModel(textRequest.Model) {
		return nil, fmt.Errorf("model %q must be used with /v1/responses/compact", textRequest.Model)
	}
	if textRequest.WebSearchOptions != nil {
		if textRequest.WebSearchOptions.SearchContextSize != "" {
			validSizes := map[string]bool{
				"high":   true,
				"medium": true,
				"low":    true,
			}
			if !validSizes[textRequest.WebSearchOptions.SearchContextSize] {
				return nil, errors.New("invalid search_context_size, must be one of: high, medium, low")
			}
		} else {
			textRequest.WebSearchOptions.SearchContextSize = "medium"
		}
	}
	switch relayMode {
	case relayconstant.RelayModeCompletions:
		if textRequest.Prompt == "" {
			return nil, errors.New("field prompt is required")
		}
	case relayconstant.RelayModeChatCompletions:
		// For FIM (Fill-in-the-middle) requests with prefix/suffix, messages is optional
		// It will be filled by provider-specific adaptors if needed (e.g., SiliconFlow)。Or it is allowed by model vendor(s) (e.g., DeepSeek)
		if len(textRequest.Messages) == 0 && textRequest.Prefix == nil && textRequest.Suffix == nil {
			return nil, errors.New("field messages is required")
		}
	case relayconstant.RelayModeEmbeddings:
	case relayconstant.RelayModeModerations:
		if textRequest.Input == nil || textRequest.Input == "" {
			return nil, errors.New("field input is required")
		}
	case relayconstant.RelayModeEdits:
		if textRequest.Instruction == "" {
			return nil, errors.New("field instruction is required")
		}
	}
	return textRequest, nil
}

func GetAndValidateGeminiRequest(c *gin.Context) (*kitdto.GeminiChatRequest, error) {
	request := &kitdto.GeminiChatRequest{}
	err := common.UnmarshalBodyReusable(c, request)
	if err != nil {
		return nil, err
	}
	if len(request.Contents) == 0 && len(request.Requests) == 0 {
		return nil, errors.New("contents is required")
	}
	if exceedsMaxTokensLimit(request.GenerationConfig.MaxOutputTokens) {
		return nil, errors.New("maxOutputTokens is invalid")
	}

	//if c.Query("alt") == "sse" {
	//	relayInfo.IsStream = true
	//}

	return request, nil
}

func GetAndValidateGeminiInteractionsRequest(c *gin.Context) (*dto.GeminiInteractionsRequest, error) {
	request := &dto.GeminiInteractionsRequest{}
	if err := common.UnmarshalBodyReusable(c, request); err != nil {
		return nil, err
	}
	if request.Model == "" && request.Agent == "" {
		return nil, errors.New("model or agent is required")
	}
	if len(request.Input) == 0 {
		return nil, errors.New("input is required")
	}
	return request, nil
}

// GetAndValidateGeminiDecisionsRequest 校验 Gemini Decisions 原生请求,input/questions 保持原始 JSON 透传
func GetAndValidateGeminiDecisionsRequest(c *gin.Context) (*kitdto.GeminiDecisionsRequest, error) {
	request := &kitdto.GeminiDecisionsRequest{}
	if err := common.UnmarshalBodyReusable(c, request); err != nil {
		return nil, err
	}
	if request.Model == "" {
		return nil, errors.New("model is required")
	}
	if len(request.Input) == 0 {
		return nil, errors.New("input is required")
	}
	if len(request.Questions) == 0 {
		return nil, errors.New("questions is required")
	}
	return request, nil
}

// GetAndValidateDeepSeekToolsRequest 校验 /v1/tools/{search,fetch} 请求:
// model 必填;search 端点 query 必填,fetch 端点 url 必填
func GetAndValidateDeepSeekToolsRequest(c *gin.Context) (*kitdto.DeepSeekToolsRequest, error) {
	request := &kitdto.DeepSeekToolsRequest{}
	if err := common.UnmarshalBodyReusable(c, request); err != nil {
		return nil, err
	}
	if request.Model == "" {
		return nil, errors.New("model is required")
	}
	if strings.HasSuffix(c.Request.URL.Path, "/tools/search") {
		if strings.TrimSpace(request.Query) == "" {
			return nil, errors.New("query is required")
		}
	} else if strings.HasSuffix(c.Request.URL.Path, "/tools/fetch") {
		if strings.TrimSpace(request.URL) == "" {
			return nil, errors.New("url is required")
		}
	}
	return request, nil
}

// GetAndValidateOpenAIDecisionsRequest 校验 OpenAI Decisions 原生请求,input/questions 保持原始 JSON 透传
func GetAndValidateOpenAIDecisionsRequest(c *gin.Context) (*kitdto.OpenAIDecisionsRequest, error) {
	request := &kitdto.OpenAIDecisionsRequest{}
	if err := common.UnmarshalBodyReusable(c, request); err != nil {
		return nil, err
	}
	if request.Model == "" {
		return nil, errors.New("model is required")
	}
	if len(request.Input) == 0 && len(request.State) == 0 {
		return nil, errors.New("input or state is required")
	}
	if len(request.Questions) == 0 {
		return nil, errors.New("questions is required")
	}
	return request, nil
}

func GetAndValidateGeminiEmbeddingRequest(c *gin.Context) (*kitdto.GeminiEmbeddingRequest, error) {
	request := &kitdto.GeminiEmbeddingRequest{}
	err := common.UnmarshalBodyReusable(c, request)
	if err != nil {
		return nil, err
	}
	return request, nil
}

func GetAndValidateGeminiBatchEmbeddingRequest(c *gin.Context) (*kitdto.GeminiBatchEmbeddingRequest, error) {
	request := &kitdto.GeminiBatchEmbeddingRequest{}
	err := common.UnmarshalBodyReusable(c, request)
	if err != nil {
		return nil, err
	}
	return request, nil
}

// GetAndValidateSystemOneRequest 校验 TypeSafe /v1/systemone 原生请求, state/questions 保持原始 JSON 透传
func GetAndValidateSystemOneRequest(c *gin.Context) (*dto.SystemOneRequest, error) {
	request := &dto.SystemOneRequest{}
	if err := common.UnmarshalBodyReusable(c, request); err != nil {
		return nil, err
	}
	if request.Model == "" {
		return nil, errors.New("model is required")
	}
	hasQuestions := len(request.Questions) > 0 && string(request.Questions) != "{}"
	hasFields := len(request.Fields) > 0 && string(request.Fields) != "{}"
	switch {
	case !hasQuestions && !hasFields:
		return nil, errors.New("questions or fields is required")
	case hasQuestions && len(request.State) == 0:
		return nil, errors.New("state is required")
	}
	return request, nil
}
