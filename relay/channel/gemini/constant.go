package gemini

// 官方 2026-11 models / pricing / deprecations 口径:未公布下线日期的模型与
// 已公告下线但仍可调用的 preview 模型;已 Shut down 项(veo 全系、imagen-4.0-*-001、
// 各 *-preview 快照、gemma-3 系)已移除。
var ModelList = []string{
	// Gemini 4
	"gemini-4-carbon", "gemini-4-argon", "gemini-4-hydrogen", "gemini-4-neon",
	// Gemini 3.x GA
	"gemini-3.8-flash", "gemini-3.6-flash",
	"gemini-3.5-flash-lite", "gemini-3.1-flash-lite",
	// 端点保留但已自动路由:gemini-3.7-flash 走 3.8-flash,gemini-3.5-flash 走 3.6-flash
	"gemini-3.7-flash", "gemini-3.5-flash",
	// latest 别名
	"gemini-flash-latest", "gemini-flash-lite-latest", "gemini-pro-latest",
	// preview
	"gemini-3.1-pro-preview", "gemini-3.1-pro-preview-customtools",
	"gemini-3-flash-preview", "gemini-3.1-flash-live-preview",
	"gemini-3.1-flash-tts-preview", "gemini-3.5-live-translate-preview",
	// 图像
	"gemini-3-pro-image", "gemini-3.1-flash-image", "gemini-3.1-flash-lite-image",
	"gemini-nano-banana-2.1", "gemini-2.5-flash-image",
	"imagen-4.0-generate",
	// 语音与实时
	"gemini-3.8-flash-tts", "gemini-3.8-flash-lite-tts",
	"gemini-3.8-live", "gemini-3.8-live-extended-thinking",
	"gemini-3.5-transcribe", "gemini-3.5-transcribe-live",
	// 已公告下线、当前仍可调用:tts 系列 2026-12-18,2.5 live 2027-03-31,
	// gemini-2.5-flash 与 gemini-2.5-pro 自 2026-12-01 起自动路由到 3.x。
	"gemini-2.5-flash-preview-tts", "gemini-2.5-pro-preview-tts",
	"gemini-2.5-flash-native-audio-preview-12-2025",
	"gemini-2.5-flash", "gemini-2.5-pro",
	// 2.5-flash-lite 未公布下线日期
	"gemini-2.5-flash-lite",
	// 视频与音乐
	"gemini-omni-1.2-flash", "gemini-omni-1.1-flash",
	"lyria-3.5", "lyria-3-clip-preview", "lyria-3-pro-preview", "lyria-realtime-exp",
	// 向量与机器人
	"gemini-embedding-2", "gemini-embedding-001",
	"gemini-robotics-er-2", "gemini-robotics-er-2-preview", "gemini-robotics-er-2-streaming-preview",
	// 开源模型
	"gemma-4-26b-a4b-it",
	// 决策与托管 agent
	"gemini-decision-1", "genie-4",
	"deep-research-preview-04-2026", "deep-research-max-preview-04-2026",
	"antigravity-preview-09-2026",
}

var SafetySettingList = []string{
	"HARM_CATEGORY_HARASSMENT",
	"HARM_CATEGORY_HATE_SPEECH",
	"HARM_CATEGORY_SEXUALLY_EXPLICIT",
	"HARM_CATEGORY_DANGEROUS_CONTENT",
	//"HARM_CATEGORY_CIVIC_INTEGRITY", This item is deprecated!
}

var ChannelName = "google gemini"
