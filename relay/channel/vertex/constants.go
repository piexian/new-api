package vertex

// 仅列出平台自有 Llama MaaS 模型,Gemini 与 Claude 由 Adaptor.GetModelList 合并。
var ModelList = []string{
	"meta/llama-4-maverick-17b-128e-instruct-maas",
	"meta/llama-4-scout-17b-16e-instruct-maas",
}

var ChannelName = "vertex-ai"
