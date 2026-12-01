package mistral

var ModelList = []string{
	// 旗舰 chat 模型（官方目录 generalist / ga）
	"mistral-large-4",
	"mistral-large-4-0",
	"mistral-large-latest",
	"mistral-small-2603",
	"mistral-small-latest",
	"ministral-14b-2512",
	"ministral-14b-latest",
	"ministral-8b-2512",
	"ministral-8b-latest",
	"ministral-3b-2512",
	"ministral-3b-latest",
	// 平台托管的第三方模型
	"zai-glm-5-3",
	"zai-glm-5",
	"zai-glm-latest",
	"zai-glm-5-3-flash",
	"deepseek-v4-1-flash-1017",
	// 官方标注 deprecated、2027-04-30 退役，保留待迁移
	"mistral-large-2512",
	"mistral-medium-3-5",
	"mistral-medium-latest",
	// 代码模型
	"codestral-2508",
	"codestral-latest",
	// embedding
	"codestral-embed-2505",
	"codestral-embed",
	"mistral-embed-2312",
	"mistral-embed",
	// moderation
	"mistral-moderation-2603",
	"mistral-moderation-latest",
	// OCR
	"mistral-ocr-4-1",
	"mistral-ocr-4",
	"mistral-ocr-latest",
	"mistral-ocr-2512",
	// 音频理解 / 转写
	"voxtral-small-2507",
	"voxtral-small-latest",
	"voxtral-mini-transcribe-3-0",
	"voxtral-mini-transcribe-3",
	"voxtral-mini-transcribe-latest",
	"voxtral-mini-transcribe-realtime-3-0",
	"voxtral-mini-transcribe-realtime-3",
	"voxtral-mini-transcribe-realtime-latest",
	"voxtral-small-transcribe-3-0",
	"voxtral-small-transcribe-3",
	"voxtral-small-transcribe-latest",
	// 官方标注 deprecated、2027-04-30 退役的音频模型
	"voxtral-mini-2602",
	"voxtral-mini-latest",
	"voxtral-mini-transcribe-realtime-2602",
	"voxtral-mini-realtime-latest",
	// TTS
	"voxtral-mini-tts-3-0",
	"voxtral-mini-tts-3",
	"voxtral-mini-tts-latest",
	// 官方标注 deprecated、2027-04-30 退役的 TTS 模型
	"voxtral-mini-tts-2603",
}

var ChannelName = "mistral"
