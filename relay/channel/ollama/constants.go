package ollama

// ModelList 为官方模型库（https://ollama.com/library）默认热门排序的前 20 个；
// 自建实例实际可用的模型以其 /api/tags 为准，渠道内可用“获取上游模型”填充。
var ModelList = []string{
	"llama3.1",
	"nomic-embed-text",
	"deepseek-r1",
	"llama3.2",
	"qwen2.5",
	"qwen3",
	"gemma3",
	"gemma2",
	"mistral",
	"gemma4",
	"qwen3.5",
	"llama3",
	"qwen2.5-coder",
	"phi3",
	"mxbai-embed-large",
	"gpt-oss",
	"llava",
	"qwen3-coder",
	"glm-ocr",
	"bge-m3",
}

var ChannelName = "ollama"
