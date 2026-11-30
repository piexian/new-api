package cloudflare

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/relay/channel"
	"github.com/QuantumNous/new-api/relay/channel/openai"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/constant"
	dto "github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/types"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

type Adaptor struct {
}

func (a *Adaptor) ConvertGeminiRequest(*gin.Context, *relaycommon.RelayInfo, *dto.GeminiChatRequest) (any, error) {
	return nil, errors.New("gemini request is not supported by the cloudflare channel")
}

func (a *Adaptor) ConvertClaudeRequest(*gin.Context, *relaycommon.RelayInfo, *dto.ClaudeRequest) (any, error) {
	return nil, errors.New("claude request is not supported by the cloudflare channel")
}

func (a *Adaptor) Init(info *relaycommon.RelayInfo) {
}

func (a *Adaptor) GetRequestURL(info *relaycommon.RelayInfo) (string, error) {
	switch info.RelayMode {
	case constant.RelayModeChatCompletions:
		return fmt.Sprintf("%s/client/v4/accounts/%s/ai/v1/chat/completions", info.ChannelBaseUrl, info.ApiVersion), nil
	case constant.RelayModeEmbeddings:
		return fmt.Sprintf("%s/client/v4/accounts/%s/ai/v1/embeddings", info.ChannelBaseUrl, info.ApiVersion), nil
	case constant.RelayModeResponses:
		return fmt.Sprintf("%s/client/v4/accounts/%s/ai/v1/responses", info.ChannelBaseUrl, info.ApiVersion), nil
	default:
		return fmt.Sprintf("%s/client/v4/accounts/%s/ai/run/%s", info.ChannelBaseUrl, info.ApiVersion, info.UpstreamModelName), nil
	}
}

func (a *Adaptor) SetupRequestHeader(c *gin.Context, req *http.Header, info *relaycommon.RelayInfo) error {
	channel.SetupApiRequestHeader(info, c, req)
	req.Set("Authorization", fmt.Sprintf("Bearer %s", info.ApiKey))
	return nil
}

// ConvertOpenAIRequest 把 Body 原样交给 OpenAI 兼容端点。
// Workers AI 只提供 OpenAI 兼容的 Chat Completions / Embeddings / Responses,
// 没有 legacy completions 端点, 这里直接指引客户端改用 chat。
func (a *Adaptor) ConvertOpenAIRequest(c *gin.Context, info *relaycommon.RelayInfo, request *dto.GeneralOpenAIRequest) (any, error) {
	if request == nil {
		return nil, errors.New("request is nil")
	}
	if info != nil && info.RelayMode == constant.RelayModeCompletions {
		return nil, errors.New("legacy completions endpoint is not supported by the cloudflare channel, use /v1/chat/completions")
	}
	return request, nil
}

// ConvertOpenAIResponsesRequest 只在 gpt-oss 且非流式时直传原生 /ai/v1/responses。
// 其余情况返回错误, 由渠道级 Responses→Chat 降级路径处理: 上游 Responses 仅支持
// gpt-oss, 且流式请求会被上游丢弃连接。
func (a *Adaptor) ConvertOpenAIResponsesRequest(c *gin.Context, info *relaycommon.RelayInfo, request dto.OpenAIResponsesRequest) (any, error) {
	if info != nil {
		if info.IsStream {
			return nil, errors.New("cloudflare responses api supports non-streaming requests only")
		}
		if !IsResponsesModel(request.Model) {
			return nil, fmt.Errorf("cloudflare responses api supports only gpt-oss models, got %q", request.Model)
		}
		info.FinalRequestRelayFormat = types.RelayFormatOpenAIResponses
	}
	return request, nil
}

func (a *Adaptor) DoRequest(c *gin.Context, info *relaycommon.RelayInfo, requestBody io.Reader) (any, error) {
	if info != nil && info.RelayMode == constant.RelayModeTypeSafeNative {
		body, err := io.ReadAll(requestBody)
		if err != nil {
			return nil, err
		}
		body, err = normalizeSystemOneModel(body)
		if err != nil {
			return nil, err
		}
		return channel.DoApiRequest(a, c, info, bytes.NewReader(body))
	}
	return channel.DoApiRequest(a, c, info, requestBody)
}

// ConvertRerankRequest 把 OpenAI 风格的 documents 映射为 bge-reranker 的 contexts。
func (a *Adaptor) ConvertRerankRequest(c *gin.Context, relayMode int, request dto.RerankRequest) (any, error) {
	contexts := make([]CfRerankContext, 0, len(request.Documents))
	for _, document := range request.Documents {
		switch value := document.(type) {
		case string:
			contexts = append(contexts, CfRerankContext{Text: value})
		case map[string]any:
			if text, ok := value["text"].(string); ok {
				contexts = append(contexts, CfRerankContext{Text: text})
			}
		}
	}
	if len(contexts) == 0 {
		return nil, errors.New("rerank requires documents with text")
	}
	return &CfRerankRequest{
		Query:    request.Query,
		Contexts: contexts,
		TopK:     request.TopN,
	}, nil
}

func (a *Adaptor) ConvertEmbeddingRequest(c *gin.Context, info *relaycommon.RelayInfo, request dto.EmbeddingRequest) (any, error) {
	return request, nil
}

// ConvertAudioRequest 按模式分流: 语音合成出 JSON, 语音转写直接回传音频字节。
// whisper 系列接受裸音频字节; Deepgram 系列在 Workers AI 上是实时或多 part 端点, HTTP 转写暂不支持。
func (a *Adaptor) ConvertAudioRequest(c *gin.Context, info *relaycommon.RelayInfo, request dto.AudioRequest) (io.Reader, error) {
	if info.RelayMode == constant.RelayModeAudioSpeech {
		return convertCf2SpeechRequest(request)
	}
	if strings.HasPrefix(info.UpstreamModelName, "@cf/deepgram/") {
		return nil, errors.New("deepgram models on Workers AI are real-time endpoints, the HTTP transcription path is not supported")
	}
	file, _, err := c.Request.FormFile("file")
	if err != nil {
		return nil, errors.New("file is required")
	}
	defer file.Close()
	requestBody := &bytes.Buffer{}
	if _, err := io.Copy(requestBody, file); err != nil {
		return nil, err
	}
	return requestBody, nil
}

func (a *Adaptor) ConvertImageRequest(c *gin.Context, info *relaycommon.RelayInfo, request dto.ImageRequest) (any, error) {
	// flux-2 系列只收 multipart 图片编辑入参, 不接受纯 prompt 的文生图请求。
	if strings.HasPrefix(info.UpstreamModelName, "@cf/black-forest-labs/flux-2") {
		return nil, errors.New("flux-2 models accept multipart image editing requests only")
	}
	return &CfImageRequest{Prompt: request.Prompt}, nil
}

func (a *Adaptor) DoResponse(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo) (any, *types.NewAPIError) {
	var usage *dto.Usage
	var err *types.NewAPIError

	switch info.RelayMode {
	case constant.RelayModeChatCompletions:
		if info.IsStream {
			usage, err = openai.OaiStreamHandler(c, info, resp)
		} else {
			usage, err = openai.OpenaiHandler(c, info, resp)
		}
	case constant.RelayModeEmbeddings:
		usage, err = openai.OpenaiEmbeddingHandler(c, info, resp)
	case constant.RelayModeResponses:
		if info.IsStream {
			usage, err = openai.OaiResponsesStreamHandler(c, info, resp)
		} else {
			usage, err = openai.OaiResponsesHandler(c, info, resp)
		}
	case constant.RelayModeAudioSpeech:
		return openai.OpenaiTTSHandler(c, resp, info), nil
	case constant.RelayModeAudioTranslation:
		fallthrough
	case constant.RelayModeAudioTranscription:
		err, usage = cfSTTHandler(c, info, resp)
	case constant.RelayModeRerank:
		return cfRerankHandler(c, info, resp)
	case constant.RelayModeImagesGenerations:
		fallthrough
	case constant.RelayModeImagesEdits:
		return cfImageHandler(c, info, resp)
	case constant.RelayModeTypeSafeNative:
		return cfSystemOneHandler(c, info, resp)
	default:
		return &dto.Usage{}, nil
	}
	if usage == nil {
		usage = &dto.Usage{}
	}
	return usage, err
}

func (a *Adaptor) GetModelList() []string {
	return ModelList
}

func (a *Adaptor) GetChannelName() string {
	return ChannelName
}

// IsResponsesModel 判断模型是否支持 Workers AI 原生 Responses 端点。
func IsResponsesModel(model string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(model)), "@cf/openai/gpt-oss-")
}

// ShortModelName 取模型在请求体里的短名: @cf/cloudflare/clef -> clef。
// clef 系列的 schema 只接受短名, 全量 id 会被上游拒绝。
func ShortModelName(model string) string {
	model = strings.TrimSpace(model)
	if !strings.HasPrefix(model, "@cf/") {
		return model
	}
	if index := strings.LastIndex(model, "/"); index >= 0 {
		return model[index+1:]
	}
	return model
}

func normalizeSystemOneModel(body []byte) ([]byte, error) {
	current := gjson.GetBytes(body, "model").String()
	short := ShortModelName(current)
	if short == "" || short == current {
		return body, nil
	}
	return sjson.SetBytes(body, "model", short)
}
