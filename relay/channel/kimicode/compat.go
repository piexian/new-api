package kimicode

import (
	"strings"

	"github.com/QuantumNous/new-api/common"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	dto "github.com/QuantumNous/new-api/relaykit/dto"
)

type kimiModelFamily int

const (
	kimiModelUnknown kimiModelFamily = iota
	kimiModelK25
	kimiModelK26
	kimiModelK27
	kimiModelK3
)

const kimiK3MaxCompletionTokens = 1_048_576

func getUpstreamModelName(info *relaycommon.RelayInfo, fallback string) string {
	if info != nil && info.ChannelMeta != nil && info.UpstreamModelName != "" {
		return info.UpstreamModelName
	}
	return fallback
}

func normalizeKimiOpenAIRequest(info *relaycommon.RelayInfo, request *dto.GeneralOpenAIRequest) kimiModelFamily {
	if request == nil || relaycommon.IsRequestPassThroughEnabled(info) {
		return kimiModelUnknown
	}
	model := getUpstreamModelName(info, request.Model)
	family := classifyKimiModel(model, true)
	if family == kimiModelUnknown {
		return family
	}

	removeConflictingKimiSamplingParameters(request)
	switch family {
	case kimiModelK3:
		normalizeKimiK3Request(request)
		if info != nil {
			info.ReasoningEffort = request.ReasoningEffort
		}
	case kimiModelK27:
		normalizeKimiK27Request(request)
	}
	return family
}

// classifyKimiModel 同时识别官方 coding 模型 ID（不带 kimi- 前缀）与兼容前缀 ID。
func classifyKimiModel(model string, kimiCodingBase bool) kimiModelFamily {
	model = strings.ToLower(strings.TrimSpace(model))
	switch {
	case model == "kimi-k3" || strings.HasPrefix(model, "kimi-k3-") || strings.HasPrefix(model, "kimi-k3.") ||
		strings.HasPrefix(model, "k3.") || strings.HasPrefix(model, "kimi-k2.8") || model == "kimi-for-coding" ||
		(kimiCodingBase && (model == "k3" || model == "k3-256k" || strings.HasPrefix(model, "k3-"))):
		return kimiModelK3
	case model == "kimi-for-coding-highspeed" || strings.HasPrefix(model, "kimi-k2.7-code"):
		return kimiModelK27
	case strings.HasPrefix(model, "kimi-k2.6"):
		return kimiModelK26
	case strings.HasPrefix(model, "kimi-k2.5"):
		return kimiModelK25
	default:
		return kimiModelUnknown
	}
}

func removeConflictingKimiSamplingParameters(request *dto.GeneralOpenAIRequest) {
	if request.Temperature != nil && *request.Temperature != 1.0 {
		request.Temperature = nil
	}
	if request.TopP != nil && *request.TopP != 0.95 {
		request.TopP = nil
	}
	if request.N != nil && *request.N != 1 {
		request.N = nil
	}
	if request.PresencePenalty != nil && *request.PresencePenalty != 0 {
		request.PresencePenalty = nil
	}
	if request.FrequencyPenalty != nil && *request.FrequencyPenalty != 0 {
		request.FrequencyPenalty = nil
	}
}

func normalizeKimiK3Request(request *dto.GeneralOpenAIRequest) {
	request.THINKING = nil
	request.Reasoning = nil
	request.ReasoningEffort = normalizeKimiK3Effort(request.ReasoningEffort)
	if request.MaxCompletionTokens == nil {
		request.MaxCompletionTokens = request.MaxTokens
	}
	request.MaxTokens = nil
	if request.MaxCompletionTokens != nil && (*request.MaxCompletionTokens == 0 || *request.MaxCompletionTokens > kimiK3MaxCompletionTokens) {
		request.MaxCompletionTokens = nil
	}
}

func normalizeKimiK3Effort(effort string) string {
	switch strings.ToLower(strings.TrimSpace(effort)) {
	case "low", "minimal", "minimum", "light":
		return "low"
	case "medium", "high":
		return "high"
	case "xhigh", "ultra", "max":
		return "max"
	case "none", "off", "disabled":
		return "none"
	default:
		return ""
	}
}

func normalizeKimiResponsesRequest(info *relaycommon.RelayInfo, request *dto.OpenAIResponsesRequest) {
	if request == nil {
		return
	}
	model := getUpstreamModelName(info, request.Model)
	switch classifyKimiModel(model, true) {
	case kimiModelK3:
		if request.Reasoning != nil && request.Reasoning.Effort != "" {
			request.Reasoning.Effort = normalizeKimiResponsesEffort(request.Reasoning.Effort)
			if info != nil {
				info.ReasoningEffort = request.Reasoning.Effort
			}
		}
	case kimiModelK27:
		request.Reasoning = nil
	}
}

func normalizeKimiResponsesEffort(effort string) string {
	if normalized := normalizeKimiK3Effort(effort); normalized != "" {
		return normalized
	}
	return effort
}

func normalizeKimiK27Request(request *dto.GeneralOpenAIRequest) {
	request.ReasoningEffort = ""
	request.Reasoning = nil
	request.THINKING = normalizeKimiK27Thinking(request.THINKING)
	request.ToolChoice = normalizeKimiK27ToolChoice(request.ToolChoice)
}

func normalizeKimiK27Thinking(raw []byte) []byte {
	if len(raw) == 0 {
		return nil
	}
	var thinking map[string]any
	if err := common.Unmarshal(raw, &thinking); err != nil {
		return nil
	}
	if !strings.EqualFold(common.Interface2String(thinking["type"]), "enabled") {
		return nil
	}
	normalized := map[string]any{"type": "enabled"}
	if strings.EqualFold(common.Interface2String(thinking["keep"]), "all") {
		normalized["keep"] = "all"
	}
	data, err := common.Marshal(normalized)
	if err != nil {
		return nil
	}
	return data
}

func normalizeKimiK27ToolChoice(toolChoice any) any {
	value, ok := toolChoice.(string)
	if !ok {
		return nil
	}
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "auto":
		return "auto"
	case "none":
		return "none"
	default:
		return nil
	}
}
