package xai

// 官方 2026-11 docs.x.ai 模型页与迁移公告口径:4.7 为当前旗舰,
// grok-4 及更早文本模型已在 2026-05-15 退役并统一重定向到 grok-4.3。
// -search 后缀由 adaptor 对任意模型通用支持,不再逐一列出。
var ModelList = []string{
	// 文本模型
	"grok-4.7", "grok-4.6", "grok-4.5", "grok-4.3",
	"grok-4.20-reasoning", "grok-4.20-non-reasoning", "grok-4.20-multi-agent",
	"grok-4.20-0309-reasoning", "grok-4.20-0309-non-reasoning", "grok-4.20-multi-agent-0309",
	// 图像
	"grok-imagine-image-2.0", "grok-imagine-image",
	// 视频
	"grok-imagine-video-1.5", "grok-imagine-video-1.5-lite", "grok-imagine-video",
	// 语音:grok-voice-2.0 已 deprecated,grok-voice-latest 当前指向 3.0
	"grok-voice-latest", "grok-voice-3.0", "grok-voice-2.0",
	"grok-voice-transcribe-2.0",
	// 向量
	"grok-embedding-small",
}

var ChannelName = "xai"
