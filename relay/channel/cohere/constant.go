package cohere

var ModelList = []string{
	// Command 家族（docs.cohere.com/docs/models，/v1/models 实测同集合）
	"command-a-plus-05-2026",
	"command-a-03-2025",
	"command-a-reasoning-08-2025",
	"command-a-translate-08-2025",
	"command-a-vision-07-2025",
	"command-r7b-12-2024",
	"command-r7b-arabic-02-2025",
	"command-r-plus-08-2024",
	"command-r-08-2024",
	// North 家族
	"north-small-translate-1.0",
	"north-mini-code-1.0",
	// Aya 家族
	"c4ai-aya-expanse-32b",
	"c4ai-aya-vision-32b",
	"tiny-aya-global",
	"tiny-aya-earth",
	"tiny-aya-fire",
	"tiny-aya-water",
	// 官方标注 Deprecated 的旧 Command 模型与别名（2025-09-15 起，保留待迁移）
	"command-r-03-2024",
	"command-r-plus-04-2024",
	"command-r",
	"command-r-plus",
	"command",
	"command-light",
	"command-nightly",
	"command-light-nightly",
	// 音频转写
	"cohere-transcribe-03-2026",
	"cohere-transcribe-arabic-07-2026",
	// Parse
	"parse-v5.0",
	// Rerank
	"rerank-v5.0-pro",
	"rerank-v5.0-fast",
	"rerank-v4.0-pro",
	"rerank-v4.0-fast",
	"rerank-v3.5",
	"rerank-english-v3.0",
	"rerank-multilingual-v3.0",
	// Embed
	"embed-v5.0-pro",
	"embed-v5.0-fast",
	"embed-v4.0",
	"embed-english-v3.0",
	"embed-english-v3.0-image",
	"embed-english-light-v3.0",
	"embed-english-light-v3.0-image",
	"embed-multilingual-v3.0",
	"embed-multilingual-v3.0-image",
	"embed-multilingual-light-v3.0",
	"embed-multilingual-light-v3.0-image",
}

var ChannelName = "cohere"
