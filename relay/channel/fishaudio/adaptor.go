package fishaudio

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/relay/channel"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	dto "github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/types"

	"github.com/gin-gonic/gin"
)

type Adaptor struct {
	ResponseFormat string
}

func (a *Adaptor) Init(info *relaycommon.RelayInfo) {}

// NormalizeBaseURL 归一化 Fish Audio 基址，移除末尾斜杠及误填的 /compat/v1 或 /v1 后缀。
func NormalizeBaseURL(baseURL string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	trimmed = strings.TrimSuffix(trimmed, "/compat/v1")
	trimmed = strings.TrimSuffix(trimmed, "/v1")
	if trimmed == "" {
		return constant.FishAudioDefaultBaseURL
	}
	return trimmed
}

func fishModelName(info *relaycommon.RelayInfo, fallback ...string) string {
	if info != nil {
		if info.UpstreamModelName != "" {
			return info.UpstreamModelName
		}
		if info.OriginModelName != "" {
			return info.OriginModelName
		}
	}
	for _, m := range fallback {
		if strings.TrimSpace(m) != "" {
			return m
		}
	}
	return ""
}

func (a *Adaptor) GetRequestURL(info *relaycommon.RelayInfo) (string, error) {
	if info == nil {
		return "", errors.New("relay info is nil")
	}
	base := NormalizeBaseURL(info.ChannelBaseUrl)
	modelName := constant.NormalizeFishAudioModelName(fishModelName(info))

	switch info.RelayMode {
	case relayconstant.RelayModeAudioSpeech:
		if constant.IsFishAudioTranscriptionModel(modelName) {
			return "", fmt.Errorf("transcription model %q must use /v1/audio/transcriptions", modelName)
		}
		return base + "/v1/tts", nil
	case relayconstant.RelayModeAudioTranscription:
		if constant.IsFishAudioSpeechModel(modelName) {
			return "", fmt.Errorf("speech model %q must use /v1/audio/speech", modelName)
		}
		return base + "/v1/asr", nil
	case relayconstant.RelayModeAudioTranslation:
		return "", errors.New("fish audio does not support /v1/audio/translations; use /v1/audio/transcriptions instead")
	default:
		return "", errors.New("fish audio channel only supports /v1/audio/speech and /v1/audio/transcriptions")
	}
}

func (a *Adaptor) SetupRequestHeader(c *gin.Context, req *http.Header, info *relaycommon.RelayInfo) error {
	channel.SetupApiRequestHeader(info, c, req)

	hasAuthOverride := false
	hasModelOverride := false
	if info != nil && len(info.HeadersOverride) > 0 {
		for k := range info.HeadersOverride {
			if strings.EqualFold(k, "Authorization") {
				hasAuthOverride = true
			}
			if strings.EqualFold(k, "model") {
				hasModelOverride = true
			}
		}
	}
	if !hasAuthOverride && info != nil {
		req.Set("Authorization", "Bearer "+info.ApiKey)
	}

	modelName := constant.NormalizeFishAudioModelName(fishModelName(info))
	if !hasModelOverride && modelName != "" {
		req.Set("model", modelName)
	}

	if info != nil && info.RelayMode == relayconstant.RelayModeAudioSpeech {
		req.Set("Content-Type", "application/json")
		req.Set("Accept", "*/*")
	} else if info != nil && info.RelayMode == relayconstant.RelayModeAudioTranscription && c != nil {
		if ct := c.GetString(fishASRContentTypeContextKey); ct != "" {
			req.Set("Content-Type", ct)
		}
	}
	return nil
}

func (a *Adaptor) BlockedInboundRoutes() []string {
	return []string{"/v1/responses", "/v1/responses/compact"}
}

func (a *Adaptor) ConvertOpenAIRequest(*gin.Context, *relaycommon.RelayInfo, *dto.GeneralOpenAIRequest) (any, error) {
	return nil, errors.New("fish audio does not support chat completions")
}

func (a *Adaptor) ConvertRerankRequest(*gin.Context, int, dto.RerankRequest) (any, error) {
	return nil, errors.New("fish audio does not support rerank")
}

func (a *Adaptor) ConvertEmbeddingRequest(*gin.Context, *relaycommon.RelayInfo, dto.EmbeddingRequest) (any, error) {
	return nil, errors.New("fish audio does not support embeddings")
}

func (a *Adaptor) ConvertAudioRequest(c *gin.Context, info *relaycommon.RelayInfo, request dto.AudioRequest) (io.Reader, error) {
	if info == nil {
		return nil, errors.New("relay info is nil")
	}
	a.ResponseFormat = request.ResponseFormat
	switch info.RelayMode {
	case relayconstant.RelayModeAudioSpeech:
		return convertTTSRequest(c, info, request)
	case relayconstant.RelayModeAudioTranscription:
		return convertASRRequest(c, info, request)
	case relayconstant.RelayModeAudioTranslation:
		return nil, errors.New("fish audio does not support /v1/audio/translations; use /v1/audio/transcriptions instead")
	default:
		return nil, fmt.Errorf("unsupported audio relay mode: %d", info.RelayMode)
	}
}

func (a *Adaptor) ConvertImageRequest(*gin.Context, *relaycommon.RelayInfo, dto.ImageRequest) (any, error) {
	return nil, errors.New("fish audio does not support image generation")
}

func (a *Adaptor) ConvertOpenAIResponsesRequest(*gin.Context, *relaycommon.RelayInfo, dto.OpenAIResponsesRequest) (any, error) {
	return nil, errors.New("fish audio does not support responses")
}

func (a *Adaptor) ConvertClaudeRequest(*gin.Context, *relaycommon.RelayInfo, *dto.ClaudeRequest) (any, error) {
	return nil, errors.New("fish audio does not support claude messages")
}

func (a *Adaptor) ConvertGeminiRequest(*gin.Context, *relaycommon.RelayInfo, *dto.GeminiChatRequest) (any, error) {
	return nil, errors.New("fish audio does not support gemini")
}

func (a *Adaptor) DoRequest(c *gin.Context, info *relaycommon.RelayInfo, requestBody io.Reader) (any, error) {
	if info != nil && info.RelayMode == relayconstant.RelayModeAudioTranscription {
		return channel.DoFormRequest(a, c, info, requestBody)
	}
	return channel.DoApiRequest(a, c, info, requestBody)
}

func (a *Adaptor) DoResponse(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo) (usage any, err *types.NewAPIError) {
	if info == nil {
		return nil, types.NewError(errors.New("relay info is nil"), types.ErrorCodeInvalidRequest)
	}
	switch info.RelayMode {
	case relayconstant.RelayModeAudioSpeech:
		return handleTTSResponse(c, resp, info)
	case relayconstant.RelayModeAudioTranscription:
		return handleASRResponse(c, resp, info, a.ResponseFormat)
	default:
		return nil, types.NewError(errors.New("fish audio channel only supports audio speech and transcription"), types.ErrorCodeInvalidRequest)
	}
}

func (a *Adaptor) GetModelList() []string {
	return ModelList
}

func (a *Adaptor) GetChannelName() string {
	return ChannelName
}
