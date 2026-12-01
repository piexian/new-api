package openai

// 官方 2026-11 models/all 与 deprecations 口径:在售模型 + 已公告下线但仍可调用的 Deprecated 模型;
// 已 Shut down 项(gpt-4o-2024-05-13、gpt-5-chat-latest、dall-e-2/3、sora-2 系、10-06 快照等)已移除。
var ModelList = []string{
	// GPT-6.2 为当前旗舰,6.1/6 为上一代在售模型
	"gpt-6.2-astra", "gpt-6.2-sol",
	"gpt-6-astra", "gpt-6-sol", "gpt-6-cyber",
	"gpt-6.1-sol", "gpt-6.1-terra", "gpt-6-luna",
	"gpt-5.6-sol", "gpt-5.6-terra", "gpt-5.6-luna", "gpt-5.6-cyber",
	"gpt-5.5", "gpt-5.5-pro",
	"gpt-5.4", "gpt-5.4-2026-03-05", "gpt-5.4-pro", "gpt-5.4-pro-2026-03-05",
	"gpt-5.4-mini", "gpt-5.4-mini-2026-03-17",
	"gpt-5.2", "gpt-5.2-2025-12-11", "gpt-5.2-pro", "gpt-5.2-pro-2025-12-11",
	// 已公告下线、当前仍可调用:gpt-5.3-codex 与 gpt-5.4-nano 2027-04-01,
	// 5.1/5/o3 系 2026-12-11,旧对话模型 2027-01-14
	"gpt-5.3-codex",
	"gpt-5.4-nano", "gpt-5.4-nano-2026-03-17",
	"gpt-5.1", "gpt-5.1-2025-11-13",
	"gpt-5", "gpt-5-2025-08-07", "gpt-5-mini", "gpt-5-mini-2025-08-07",
	"gpt-5-nano", "gpt-5-nano-2025-08-07", "gpt-5-pro", "gpt-5-pro-2025-10-06",
	"o3", "o3-2025-04-16", "o3-pro", "o3-pro-2025-06-10",
	"gpt-4o", "gpt-4o-2024-08-06", "gpt-4o-2024-11-20",
	"gpt-4o-mini", "gpt-4o-mini-2024-07-18",
	"gpt-4.1", "gpt-4.1-2025-04-14", "gpt-4.1-mini", "gpt-4.1-mini-2025-04-14",
	"gpt-5-search-api",
	"chat-latest",
	// 受限访问(GPT-5.5 Cyber Preview 已公告 2027-02-01 下线)
	"gpt-5.5-cyber-preview",
	"gpt-rosalind-research", "gpt-rosalind-discovery", "gpt-6-rosalind",
	// 音频与实时
	"gpt-audio-1.5", "gpt-audio", "gpt-audio-2025-08-28",
	"gpt-audio-mini", "gpt-audio-mini-2025-12-15",
	"gpt-realtime-2.1", "gpt-realtime-2.1-mini", "gpt-realtime-2", "gpt-realtime-1.5",
	"gpt-realtime", "gpt-realtime-2025-08-28",
	"gpt-realtime-mini", "gpt-realtime-mini-2025-12-15",
	"gpt-realtime-whisper", "gpt-realtime-translate",
	"gpt-live-1", "gpt-live-1.1",
	"gpt-transcribe", "gpt-live-transcribe",
	"gpt-4o-transcribe", "gpt-4o-transcribe-diarize",
	"gpt-4o-mini-transcribe", "gpt-4o-mini-transcribe-2025-03-20", "gpt-4o-mini-transcribe-2025-12-15",
	"gpt-4o-mini-tts", "gpt-4o-mini-tts-2025-03-20", "gpt-4o-mini-tts-2025-12-15",
	"tts-1", "tts-1-hd", "whisper-1",
	// 图像
	"gpt-image-2.6-sunburst", "gpt-image-2.6-flare",
	"gpt-image-2.5-sunburst", "gpt-image-2.5-flare",
	"gpt-image-2", "gpt-image-1.5", "gpt-image-1-mini", "chatgpt-image-latest",
	// 向量与审核
	"text-embedding-3-large", "text-embedding-3-small", "text-embedding-ada-002",
	"omni-moderation-latest", "omni-moderation-2024-09-26", "omni-moderation-csam-latest",
}

var ChannelName = "openai"
