package cloudflare

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	appdto "github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	dto "github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/types"

	"github.com/gin-gonic/gin"
)

// convertCf2SpeechRequest 把 OpenAI /v1/audio/speech 入参映射为 Aura 系列入参。
func convertCf2SpeechRequest(request dto.AudioRequest) (io.Reader, error) {
	if strings.TrimSpace(request.Input) == "" {
		return nil, fmt.Errorf("input is required")
	}
	body := CfTTSRequest{
		Text:      request.Input,
		Speaker:   normalizeSpeechSpeaker(request.Voice),
		Encoding:  normalizeSpeechEncoding(request.ResponseFormat),
		Container: "none",
	}
	data, err := common.Marshal(body)
	if err != nil {
		return nil, err
	}
	return strings.NewReader(string(data)), nil
}

// normalizeSpeechEncoding 把 OpenAI 的 response_format 映射到 Aura 的 encoding 枚举。
func normalizeSpeechEncoding(responseFormat string) string {
	format := strings.ToLower(strings.TrimSpace(responseFormat))
	switch format {
	case "aac", "flac", "opus", "mp3", "mulaw", "alaw", "linear16":
		return format
	case "wav", "pcm":
		return "linear16"
	default:
		return "mp3"
	}
}

func cfSTTHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (*types.NewAPIError, *dto.Usage) {
	var cfResp CfAudioResponse
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return types.NewError(err, types.ErrorCodeBadResponseBody), nil
	}
	service.CloseResponseBodyGracefully(resp)
	if err = common.Unmarshal(responseBody, &cfResp); err != nil {
		return types.NewError(err, types.ErrorCodeBadResponseBody), nil
	}

	audioResp := &dto.AudioResponse{
		Text: cfResp.Result.Text,
	}

	jsonResponse, err := common.Marshal(audioResp)
	if err != nil {
		return types.NewError(err, types.ErrorCodeBadResponseBody), nil
	}
	c.Writer.Header().Set("Content-Type", "application/json")
	c.Writer.WriteHeader(resp.StatusCode)
	_, _ = c.Writer.Write(jsonResponse)

	usage := service.ResponseText2Usage(c, cfResp.Result.Text, info.UpstreamModelName, info.GetEstimatePromptTokens())
	return nil, usage
}

func cfRerankHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (any, *types.NewAPIError) {
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, types.NewError(err, types.ErrorCodeBadResponseBody)
	}
	service.CloseResponseBodyGracefully(resp)

	var cfResp CfRerankResponse
	if err = common.Unmarshal(responseBody, &cfResp); err != nil {
		return nil, types.NewError(err, types.ErrorCodeBadResponseBody)
	}

	results := make([]dto.RerankResponseResult, 0, len(cfResp.Result.Response))
	for _, item := range cfResp.Result.Response {
		results = append(results, dto.RerankResponseResult{
			Index:          item.ID,
			RelevanceScore: item.Score,
		})
	}

	jsonResponse, err := common.Marshal(dto.RerankResponse{Results: results})
	if err != nil {
		return nil, types.NewError(err, types.ErrorCodeBadResponseBody)
	}
	c.Writer.Header().Set("Content-Type", "application/json")
	c.Writer.WriteHeader(resp.StatusCode)
	_, _ = c.Writer.Write(jsonResponse)

	return &dto.Usage{}, nil
}

func cfImageHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (any, *types.NewAPIError) {
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, types.NewError(err, types.ErrorCodeBadResponseBody)
	}
	service.CloseResponseBodyGracefully(resp)

	var cfResp CfImageResponse
	if err = common.Unmarshal(responseBody, &cfResp); err != nil {
		return nil, types.NewError(err, types.ErrorCodeBadResponseBody)
	}
	if cfResp.Result.Image == "" {
		return nil, types.NewError(fmt.Errorf("upstream returned an empty image"), types.ErrorCodeBadResponseBody)
	}

	imageData := dto.ImageData{B64Json: cfResp.Result.Image}
	if request, ok := info.Request.(*dto.ImageRequest); ok && strings.EqualFold(request.ResponseFormat, "url") {
		// 上游只回 base64, 客户端要 url 时给出等价的 data URI。
		imageData.Url = "data:image/png;base64," + cfResp.Result.Image
	}

	jsonResponse, err := common.Marshal(dto.ImageResponse{
		Data:    []dto.ImageData{imageData},
		Created: time.Now().Unix(),
	})
	if err != nil {
		return nil, types.NewError(err, types.ErrorCodeBadResponseBody)
	}
	c.Writer.Header().Set("Content-Type", "application/json")
	c.Writer.WriteHeader(resp.StatusCode)
	_, _ = c.Writer.Write(jsonResponse)

	return &dto.Usage{}, nil
}

// cfSystemOneHandler 把 /ai/run 的 result 信封还原为 TypeSafe System One 响应形状,
// answers 原样透传 (含 clairic 的 span/confidence 元数据), 计费用 input/output tokens。
func cfSystemOneHandler(c *gin.Context, info *relaycommon.RelayInfo, resp *http.Response) (any, *types.NewAPIError) {
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, types.NewError(err, types.ErrorCodeBadResponseBody)
	}
	service.CloseResponseBodyGracefully(resp)

	var envelope struct {
		Result appdto.SystemOneResponse `json:"result"`
	}
	if err = common.Unmarshal(responseBody, &envelope); err != nil {
		return nil, types.NewError(err, types.ErrorCodeBadResponseBody)
	}

	jsonResponse, err := common.Marshal(envelope.Result)
	if err != nil {
		return nil, types.NewError(err, types.ErrorCodeBadResponseBody)
	}
	c.Writer.Header().Set("Content-Type", "application/json")
	c.Writer.WriteHeader(resp.StatusCode)
	_, _ = c.Writer.Write(jsonResponse)

	usage := &dto.Usage{}
	if envelope.Result.Usage != nil {
		usage.PromptTokens = envelope.Result.Usage.InputTokens
		usage.CompletionTokens = envelope.Result.Usage.OutputTokens
		usage.TotalTokens = usage.PromptTokens + usage.CompletionTokens
	}
	return usage, nil
}

// openAISpeechVoices 是 OpenAI /v1/audio/speech 的内置音色, Aura 不认这些名字。
var openAISpeechVoices = map[string]struct{}{
	"alloy": {}, "ash": {}, "ballad": {}, "coral": {}, "echo": {}, "fable": {},
	"nova": {}, "onyx": {}, "sage": {}, "shimmer": {}, "verse": {},
}

// normalizeSpeechSpeaker 只透传上游认识的音色, OpenAI 内置音色交给上游默认值。
func normalizeSpeechSpeaker(voice string) string {
	normalized := strings.ToLower(strings.TrimSpace(voice))
	if normalized == "" {
		return ""
	}
	if _, ok := openAISpeechVoices[normalized]; ok {
		return ""
	}
	return normalized
}
