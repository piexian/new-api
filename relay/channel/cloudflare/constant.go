package cloudflare

// 上游 GET /client/v4/accounts/{account_id}/ai/models/search 的 task 名称。
const (
	TaskTextGeneration       = "Text Generation"
	TaskTextEmbeddings       = "Text Embeddings"
	TaskMultimodalEmbeddings = "Multimodal Embeddings"
	TaskTextToImage          = "Text-to-Image"
	TaskSpeechRecognition    = "Automatic Speech Recognition"
	TaskTextToSpeech         = "Text-to-Speech"
	TaskTextClassification   = "Text Classification"
	TaskTranslation          = "Translation"
	TaskImageToText          = "Image-to-Text"
	TaskImageClassification  = "Image Classification"
	TaskVoiceActivity        = "Voice Activity Detection"
)

// catalogGroup 是按 task 分组的模型快照, 同时供"填入所有模型"与测试端点推断使用。
type catalogGroup struct {
	Task   string
	Models []string
}

// catalogGroups 记录账号可用的活跃模型 (2026-11-30 快照), 完整目录通过渠道云同步获取。
var catalogGroups = []catalogGroup{
	{
		Task: TaskTextGeneration,
		Models: []string{
			"@cf/aisingapore/gemma-sea-lion-v4-27b-it",
			"@cf/cloudflare/clairic",
			"@cf/cloudflare/clairic-flash",
			"@cf/cloudflare/clef",
			"@cf/cloudflare/clef-flash",
			"@cf/cloudflare/clef-omni",
			"@cf/daily-co/phonellm-mini-alpha-2",
			"@cf/deepseek-ai/deepseek-v4.1-flash-1017",
			"@cf/google/gemma-4-26b-a4b-it",
			"@cf/ibm-granite/granite-4.0-h-micro",
			"@cf/meta/llama-3.2-11b-vision-instruct",
			"@cf/meta/llama-3.3-70b-instruct-fp8-fast",
			"@cf/meta/llama-4-scout-17b-16e-instruct",
			"@cf/meta/llama-guard-3-8b",
			"@cf/mistral/mistral-7b-instruct-v0.2-lora",
			"@cf/mistralai/mistral-small-3.1-24b-instruct",
			"@cf/openai/gpt-oss-120b",
			"@cf/openai/gpt-oss-20b",
			"@cf/qwen/qwen2.5-coder-32b-instruct",
			"@cf/qwen/qwen3.8-27b",
			"@cf/swiss-ai/apertus-v1.5-8b",
			"@cf/thinkingmachines/inkling-2-small",
			"@cf/utter-project/eurollm-9b-it",
			"@cf/zai-org/glm-4.7-flash",
			"@cf/zai-org/glm-5.3",
		},
	},
	{
		Task: TaskTextEmbeddings,
		Models: []string{
			"@cf/baai/bge-base-en-v1.5",
			"@cf/baai/bge-large-en-v1.5",
			"@cf/baai/bge-m3",
			"@cf/baai/bge-small-en-v1.5",
			"@cf/pfnet/plamo-embedding-1b",
			"@cf/qwen/qwen3-embedding-0.6b",
		},
	},
	{
		Task:   TaskMultimodalEmbeddings,
		Models: []string{"@cf/google/embeddinggemma-2"},
	},
	{
		Task: TaskTextToImage,
		Models: []string{
			"@cf/black-forest-labs/flux-1-schnell",
			"@cf/black-forest-labs/flux-2-dev",
			"@cf/black-forest-labs/flux-2-klein-4b",
			"@cf/black-forest-labs/flux-2-klein-9b",
			"@cf/leonardo/lucid-origin",
			"@cf/leonardo/phoenix-1.0",
		},
	},
	{
		Task: TaskSpeechRecognition,
		Models: []string{
			"@cf/deepgram/flux",
			"@cf/deepgram/nova-3",
			"@cf/openai/whisper",
			"@cf/openai/whisper-large-v3-turbo",
		},
	},
	{
		Task: TaskTextToSpeech,
		Models: []string{
			"@cf/deepgram/aura-1",
			"@cf/deepgram/aura-2-en",
			"@cf/deepgram/aura-2-es",
		},
	},
	{
		Task: TaskTextClassification,
		Models: []string{
			"@cf/baai/bge-reranker-base",
			"@cf/huggingface/distilbert-sst-2-int8",
		},
	},
	{
		Task: TaskTranslation,
		Models: []string{
			"@cf/ai4bharat/indictrans2-en-indic-1B",
			"@cf/meta/m2m100-1.2b",
		},
	},
	{
		Task:   TaskImageToText,
		Models: []string{"@cf/moondream/moondream3.1-9B-A2B"},
	},
	{
		Task:   TaskImageClassification,
		Models: []string{"@cf/microsoft/resnet-50"},
	},
	{
		Task:   TaskVoiceActivity,
		Models: []string{"@cf/pipecat-ai/smart-turn-v2"},
	},
}

// ModelList 为渠道"填入所有模型"按钮的预置清单。
var ModelList = buildModelList()

func buildModelList() []string {
	names := make([]string, 0, 64)
	for _, group := range catalogGroups {
		names = append(names, group.Models...)
	}
	return names
}

var ChannelName = "cloudflare"
