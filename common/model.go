package common

import "strings"

const openAICompactModelSuffix = "-openai-compact"

var (
	// OpenAIResponseOnlyModels is a list of models that are only available for OpenAI responses.
	OpenAIResponseOnlyModels = []string{
		"o3-pro",
		"o3-deep-research",
		"o4-mini-deep-research",
	}
	GrokModels = []string{
		"grok-",
	}
	ImageGenerationModels = []string{
		"dall-e-3",
		"dall-e-2",
		"gpt-image-1",
		"prefix:imagen-",
		"prefix:hy-image-",
		"flux-",
		"flux.1-",
	}
	OpenAITextModels = []string{
		"gpt-",
		"o1",
		"o3",
		"o4",
		"chatgpt",
	}
)

// IsOpenAIDecisionsModel 判断模型是否使用 OpenAI 兼容的 Decisions 端点。
func IsOpenAIDecisionsModel(modelName string) bool {
	normalized := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(modelName)), "openai/")
	return normalized == "gpt-6-luna" || IsOpenAIDecisionsStateModel(normalized)
}

// IsOpenAIDecisionsStateModel 判断模型是否使用 state 与具名 questions 的 Decisions 协议。
func IsOpenAIDecisionsStateModel(modelName string) bool {
	return strings.Contains(strings.ToLower(strings.TrimSpace(modelName)), "pplx-decider")
}

func IsOpenAIResponseOnlyModel(modelName string) bool {
	for _, m := range OpenAIResponseOnlyModels {
		if strings.Contains(modelName, m) {
			return true
		}
	}
	return false
}

func IsGrokModel(modelName string) bool {
	modelName = strings.ToLower(strings.TrimSpace(modelName))
	for _, m := range GrokModels {
		if strings.Contains(modelName, m) {
			return true
		}
	}
	return false
}

func IsOpenAIResponseCompactModel(modelName string) bool {
	return strings.HasSuffix(strings.TrimSpace(modelName), openAICompactModelSuffix)
}

func IsImageGenerationModel(modelName string) bool {
	modelName = strings.ToLower(modelName)
	for _, m := range ImageGenerationModels {
		if strings.Contains(modelName, m) {
			return true
		}
		if strings.HasPrefix(m, "prefix:") && strings.HasPrefix(modelName, strings.TrimPrefix(m, "prefix:")) {
			return true
		}
	}
	return false
}

func IsOpenAITextModel(modelName string) bool {
	modelName = strings.ToLower(modelName)
	for _, m := range OpenAITextModels {
		if strings.Contains(modelName, m) {
			return true
		}
	}
	return false
}

func IsCohereRerankModel(modelName string) bool {
	modelName = strings.ToLower(strings.TrimSpace(modelName))
	return strings.Contains(modelName, "rerank")
}

func IsCohereEmbeddingModel(modelName string) bool {
	modelName = strings.ToLower(strings.TrimSpace(modelName))
	return strings.Contains(modelName, "embed") || strings.Contains(modelName, "embedding")
}
