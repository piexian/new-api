package moonshot

import (
	"testing"

	relaycommon "github.com/QuantumNous/new-api/relay/common"
	dto "github.com/QuantumNous/new-api/relaykit/dto"
)

func TestMoonshotClassifyBareKimiCodingModels(t *testing.T) {
	k3Models := []string{"k3.2-flash", "k3.1-pro", "k3.1-pro-highspeed", "k3", "k3-256k", "kimi-k3.2-flash", "kimi-k3.1-pro", "kimi-for-coding"}
	for _, model := range k3Models {
		if got := classifyKimiModel(model, true); got != kimiModelK3 {
			t.Errorf("classifyKimiModel(%q, true) = %v, want K3", model, got)
		}
	}
	k27Models := []string{"kimi-for-coding-highspeed", "kimi-k2.7-code", "kimi-k2.7-code-highspeed"}
	for _, model := range k27Models {
		if got := classifyKimiModel(model, true); got != kimiModelK27 {
			t.Errorf("classifyKimiModel(%q, true) = %v, want K27", model, got)
		}
	}

	// 不带 kimi- 前缀的 K3 模型在 coding base 上也必须做冲突参数与 max_completion_tokens 清洗。
	temp := 0.7
	maxTokens := uint(2048)
	info := &relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelBaseUrl: "kimi-coding-plan",
		},
	}
	for _, model := range []string{"k3.2-flash", "k3.1-pro"} {
		req := &dto.GeneralOpenAIRequest{
			Model:           model,
			Temperature:     &temp,
			MaxTokens:       &maxTokens,
			ReasoningEffort: "medium",
		}
		normalizeKimiOpenAIRequest(info, req)
		if req.Temperature != nil || req.MaxTokens != nil || req.MaxCompletionTokens == nil || *req.MaxCompletionTokens != 2048 || req.ReasoningEffort != "high" {
			t.Errorf("model %s normalization failed: %+v", model, req)
		}
	}
}
