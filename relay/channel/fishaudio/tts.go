package fishaudio

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	dto "github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/types"

	"github.com/gin-gonic/gin"
)

const (
	fishTTSMinSpeed     = 0.5
	fishTTSMaxSpeed     = 2.0
	fishTTSSSEChunkSize = 12 * 1024 // 12 KiB (multiple of 3 for clean base64 framing)
	fishTTSRawChunkSize = 32 * 1024
	fishDefaultPCM16Hz  = 24000
)

// fishTTSAllowedFields 限定可下发到 Fish Audio POST /v1/tts 的原生字段，避免 OpenAI 私有字段导致上游校验拒绝。
var fishTTSAllowedFields = map[string]struct{}{
	"text":                         {},
	"temperature":                  {},
	"top_p":                        {},
	"reference_id":                 {},
	"references":                   {},
	"chunk_length":                 {},
	"normalize":                    {},
	"format":                       {},
	"sample_rate":                  {},
	"mp3_bitrate":                  {},
	"opus_bitrate":                 {},
	"latency":                      {},
	"prosody":                      {},
	"max_new_tokens":               {},
	"repetition_penalty":           {},
	"min_chunk_length":             {},
	"condition_on_previous_chunks": {},
	"early_stop_threshold":         {},
	"features":                     {},
	"pronunciation_dictionary":     {},
	"language":                     {},
}

func convertTTSRequest(c *gin.Context, info *relaycommon.RelayInfo, request dto.AudioRequest) (io.Reader, error) {
	modelName := constant.NormalizeFishAudioModelName(fishModelName(info, request.Model))
	if constant.IsFishAudioTranscriptionModel(modelName) {
		return nil, fmt.Errorf("transcription model %q must use /v1/audio/transcriptions", modelName)
	}
	if request.Input == "" {
		return nil, errors.New("input is required")
	}

	payload := make(map[string]any, 12)
	original, hasOriginal := rawJSONFields(c)

	// 按优先级合并 Fish 原生扩展字段：先原始 JSON 白名单，再 metadata 里的 Fish 扩展字段。
	if hasOriginal {
		mergeAllowedFieldsFromRaw(payload, original)
	}
	if len(request.Metadata) > 0 {
		var metadataFields map[string]json.RawMessage
		if err := common.Unmarshal(request.Metadata, &metadataFields); err != nil {
			return nil, fmt.Errorf("invalid metadata JSON: %w", err)
		}
		mergeAllowedFieldsFromRaw(payload, metadataFields)
	}

	// OpenAI dto 字段兜底语言与 max_new_tokens（当原始 JSON 未被更内层逻辑覆盖时）。
	if _, exists := payload["language"]; !exists && len(request.Language) > 0 && string(bytes.TrimSpace(request.Language)) != "null" {
		var lang any
		if err := common.Unmarshal(request.Language, &lang); err == nil {
			payload["language"] = lang
		}
	}
	if _, exists := payload["max_new_tokens"]; !exists && len(request.MaxNewTokens) > 0 && string(bytes.TrimSpace(request.MaxNewTokens)) != "null" {
		var maxTokens any
		if err := common.Unmarshal(request.MaxNewTokens, &maxTokens); err == nil {
			payload["max_new_tokens"] = maxTokens
		}
	}

	// instructions 在 S3/S2/Drama-3 模型中以内联 [tag] 形式写入 text；已退役的 s1 不支持方括号指令。
	instructions := strings.TrimSpace(request.Instructions)
	if instructions == "" && hasOriginal {
		instructions = rawStringField(original, "instructions")
	}
	text := formatFishTTSText(request.Input, instructions, modelName)
	payload["text"] = text

	// 映射格式；pcm16 默认补充 24000 Hz 以对齐 OpenAI 客户端期望。
	fishFormat, isPCM16 := normalizeFishSpeechFormat(request.ResponseFormat)
	if explicitFormat, ok := payload["format"].(string); ok && strings.TrimSpace(explicitFormat) != "" {
		fishFormat, isPCM16 = normalizeFishSpeechFormat(explicitFormat)
	}
	payload["format"] = fishFormat
	if isPCM16 {
		if _, hasSR := payload["sample_rate"]; !hasSR {
			payload["sample_rate"] = fishDefaultPCM16Hz
		}
	}

	// 若调用方未在原生字段中显式传入 reference_id / references，则从 OpenAI voice 解析音色。
	_, hasRefID := payload["reference_id"]
	_, hasRefs := payload["references"]
	if !hasRefID && !hasRefs {
		if ref := resolveVoiceReferenceID(request.Voice); ref != nil {
			payload["reference_id"] = ref
		}
	}

	// OpenAI speed 映射到 prosody.speed（并钳位到 Fish 支持的 [0.5, 2.0]）。
	if request.Speed != nil {
		prosody := ensureProsodyMap(payload)
		if _, hasSpeed := prosody["speed"]; !hasSpeed {
			prosody["speed"] = clampFishSpeed(*request.Speed)
		}
	}

	if c != nil {
		c.Set(fishTTSFormatContextKey, fishFormat)
		c.Set(fishTTSUTF8BytesContextKey, len(text))
	}

	body, err := common.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal fish audio tts request: %w", err)
	}
	return bytes.NewReader(body), nil
}

func formatFishTTSText(input, instructions, modelName string) string {
	if instructions == "" || strings.EqualFold(modelName, "s1") {
		return input
	}
	trimmedInput := strings.TrimSpace(input)
	if strings.HasPrefix(trimmedInput, "[") {
		return input
	}
	tag := instructions
	if !strings.HasPrefix(tag, "[") || !strings.HasSuffix(tag, "]") {
		tag = "[" + strings.Trim(tag, "[] ") + "]"
	}
	return tag + " " + input
}

func resolveVoiceReferenceID(voice string) any {
	trimmed := strings.TrimSpace(voice)
	if trimmed == "" || isOpenAIPresetOrDefaultVoice(trimmed) {
		return nil
	}
	if strings.Contains(trimmed, ",") {
		parts := strings.Split(trimmed, ",")
		ids := make([]string, 0, len(parts))
		for _, part := range parts {
			id := strings.TrimSpace(part)
			if id != "" {
				ids = append(ids, id)
			}
		}
		if len(ids) == 0 {
			return nil
		}
		if len(ids) == 1 {
			return ids[0]
		}
		return ids
	}
	return trimmed
}

func clampFishSpeed(speed float64) float64 {
	if math.IsNaN(speed) || math.IsInf(speed, 0) {
		return 1.0
	}
	if speed < fishTTSMinSpeed {
		return fishTTSMinSpeed
	}
	if speed > fishTTSMaxSpeed {
		return fishTTSMaxSpeed
	}
	return speed
}

func ensureProsodyMap(payload map[string]any) map[string]any {
	if existing, ok := payload["prosody"].(map[string]any); ok && existing != nil {
		return existing
	}
	m := make(map[string]any, 2)
	payload["prosody"] = m
	return m
}

func mergeAllowedFieldsFromRaw(dst map[string]any, src map[string]json.RawMessage) {
	for key, raw := range src {
		if _, allowed := fishTTSAllowedFields[key]; !allowed || len(raw) == 0 {
			continue
		}
		trimmed := bytes.TrimSpace(raw)
		if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
			continue
		}
		var value any
		if err := common.Unmarshal(trimmed, &value); err == nil {
			dst[key] = value
		}
	}
}

func rawJSONFields(c *gin.Context) (map[string]json.RawMessage, bool) {
	if c == nil || c.Request == nil || c.Request.Body == nil || c.Request.Body == http.NoBody {
		return nil, false
	}
	if !strings.Contains(strings.ToLower(c.Request.Header.Get("Content-Type")), "application/json") {
		return nil, false
	}
	storage, err := common.GetBodyStorage(c)
	if err != nil {
		return nil, false
	}
	data, err := storage.Bytes()
	if err != nil || len(data) == 0 {
		return nil, false
	}
	var fields map[string]json.RawMessage
	if err := common.Unmarshal(data, &fields); err != nil || len(fields) == 0 {
		return nil, false
	}
	return fields, true
}

func rawStringField(fields map[string]json.RawMessage, key string) string {
	raw, ok := fields[key]
	if !ok || len(raw) == 0 {
		return ""
	}
	var value string
	if err := common.Unmarshal(raw, &value); err != nil {
		return ""
	}
	return strings.TrimSpace(value)
}

func handleTTSResponse(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo) (*dto.Usage, *types.NewAPIError) {
	if resp == nil || resp.Body == nil {
		return nil, types.NewOpenAIError(errors.New("fish audio returned empty response"), types.ErrorCodeBadResponse, http.StatusBadGateway)
	}
	defer service.CloseResponseBodyGracefully(resp)

	if c != nil {
		common.SetContextKey(c, constant.ContextKeyLocalCountTokens, true)
	}

	promptTokens := resolveFishTTSUTF8Bytes(c, info)
	usage := &dto.Usage{
		PromptTokens:     promptTokens,
		CompletionTokens: 0,
		TotalTokens:      promptTokens,
		PromptTokensDetails: dto.InputTokenDetails{
			TextTokens: promptTokens,
		},
	}

	if info != nil && info.IsStream {
		return handleTTSStreamResponse(c, resp, info, usage), nil
	}

	return handleTTSBinaryResponse(c, resp, info, usage), nil
}

func resolveFishTTSUTF8Bytes(c *gin.Context, info *relaycommon.RelayInfo) int {
	if c != nil {
		if n := c.GetInt(fishTTSUTF8BytesContextKey); n > 0 {
			return n
		}
	}
	if info != nil {
		if req, ok := info.Request.(*dto.AudioRequest); ok && len(req.Input) > 0 {
			return len(req.Input)
		}
		if est := info.GetEstimatePromptTokens(); est > 0 {
			return est
		}
	}
	return 0
}

func handleTTSBinaryResponse(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo, usage *dto.Usage) *dto.Usage {
	for k, v := range resp.Header {
		if !service.ShouldCopyUpstreamHeader(c, k, v) {
			continue
		}
		c.Writer.Header().Set(k, v[0])
	}
	contentType := strings.TrimSpace(c.Writer.Header().Get("Content-Type"))
	if contentType == "" || strings.EqualFold(contentType, "application/octet-stream") {
		format := ""
		if c != nil {
			format = c.GetString(fishTTSFormatContextKey)
		}
		c.Writer.Header().Set("Content-Type", fishSpeechContentType(format))
	}
	c.Writer.WriteHeader(resp.StatusCode)

	buf := make([]byte, fishTTSRawChunkSize)
	firstChunk := true
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if firstChunk && info != nil {
				info.SetFirstResponseTime()
				firstChunk = false
			}
			if _, writeErr := c.Writer.Write(buf[:n]); writeErr != nil {
				logger.LogError(c, fmt.Sprintf("failed to write fish audio TTS response: %v", writeErr))
				return usage
			}
			_ = helper.FlushWriter(c)
		}
		if readErr != nil {
			if readErr != io.EOF {
				logger.LogError(c, fmt.Sprintf("failed to read fish audio TTS response: %v", readErr))
			}
			return usage
		}
	}
}

type speechAudioDeltaEvent struct {
	Type  string `json:"type"`
	Audio string `json:"audio"`
}

type speechAudioDoneEvent struct {
	Type  string              `json:"type"`
	Usage speechAudioSSEUsage `json:"usage"`
}

type speechAudioSSEUsage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
	TotalTokens  int `json:"total_tokens"`
}

func handleTTSStreamResponse(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo, usage *dto.Usage) *dto.Usage {
	helper.SetEventStreamHeaders(c)
	c.Writer.WriteHeader(resp.StatusCode)

	buf := make([]byte, fishTTSSSEChunkSize)
	firstChunk := true
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if firstChunk && info != nil {
				info.SetFirstResponseTime()
				firstChunk = false
			}
			event := speechAudioDeltaEvent{
				Type:  "speech.audio.delta",
				Audio: base64.StdEncoding.EncodeToString(buf[:n]),
			}
			data, marshalErr := common.Marshal(event)
			if marshalErr != nil {
				logger.LogError(c, fmt.Sprintf("failed to marshal fish audio SSE delta: %v", marshalErr))
				return usage
			}
			if writeErr := helper.StringData(c, string(data)); writeErr != nil {
				logger.LogError(c, fmt.Sprintf("failed to write fish audio SSE delta: %v", writeErr))
				return usage
			}
		}
		if readErr != nil {
			if readErr != io.EOF {
				logger.LogError(c, fmt.Sprintf("failed to read fish audio TTS stream: %v", readErr))
				return usage
			}
			break
		}
	}

	doneEvent := speechAudioDoneEvent{
		Type: "speech.audio.done",
		Usage: speechAudioSSEUsage{
			InputTokens:  usage.PromptTokens,
			OutputTokens: usage.CompletionTokens,
			TotalTokens:  usage.TotalTokens,
		},
	}
	if doneData, err := common.Marshal(doneEvent); err == nil {
		if writeErr := helper.StringData(c, string(doneData)); writeErr != nil {
			logger.LogError(c, fmt.Sprintf("failed to write fish audio SSE done: %v", writeErr))
		}
	}
	return usage
}
