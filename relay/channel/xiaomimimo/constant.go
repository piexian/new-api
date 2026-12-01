package xiaomimimo

import "strings"

// https://platform.xiaomimimo.com/docs/zh-CN/api/chat/openai-api
// https://platform.xiaomimimo.com/docs/zh-CN/api/chat/anthropic-api
// https://platform.xiaomimimo.com/docs/zh-CN/usage-guide/speech-synthesis-v2.5
// https://platform.xiaomimimo.com/docs/zh-CN/usage-guide/speech-synthesis

var ModelList = []string{
	// Text models (OpenAI + Anthropic)
	"mimo-v2.6-pro",
	"mimo-v2.6-flash",
	"mimo-v2.6-pro-ultraspeed",
	// TTS V2.5
	"mimo-v2.5-tts",
	"mimo-v2.5-tts-voicedesign",
	"mimo-v2.5-tts-voiceclone",
	// ASR V2.5
	"mimo-v2.5-asr",
}

var ChannelName = "xiaomimimo"

func isMimoTTSModel(model string) bool {
	return strings.HasPrefix(model, "mimo-") && strings.Contains(model, "tts")
}

func NormalizeBaseURL(baseURL string) string {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	for _, suffix := range []string{"/v1", "/anthropic"} {
		baseURL = strings.TrimSuffix(baseURL, suffix)
	}
	if baseURL == "" {
		baseURL = "https://api.xiaomimimo.com"
	}
	return baseURL
}
