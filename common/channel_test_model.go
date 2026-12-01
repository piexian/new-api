package common

import "strings"

// nonChatModelMarkers 标记不能用于对话端点测试的模型族，自动测试选模型时会跳过它们。
var nonChatModelMarkers = []string{
	"embedding", "embed", "bge-", "rerank", "reranker",
	"whisper", "transcrib", "tts", "speech", "voice", "audio", "aura-",
	"image", "flux", "dall-e", "sdxl", "stable-diffusion",
	"video", "sora", "veo",
	"moderation", "ocr", "resnet", "smart-turn",
}

// nonChatModelExceptions 是名字命中上面的标记但仍可对话的模型族。
var nonChatModelExceptions = []string{
	"*-audio-preview",
	"*-realtime",
	"*-chat-audio",
}

// IsChatTestableModel 判断模型是否适合用对话端点测试。
func IsChatTestableModel(model string) bool {
	name := strings.ToLower(strings.TrimSpace(model))
	if name == "" {
		return false
	}
	for _, exception := range nonChatModelExceptions {
		if matchChatModelException(exception, name) {
			return true
		}
	}
	for _, marker := range nonChatModelMarkers {
		if strings.Contains(name, marker) {
			return false
		}
	}
	return true
}
func matchChatModelException(pattern, name string) bool {
	prefix, suffix, _ := strings.Cut(pattern, "*")
	return strings.HasPrefix(name, prefix) && strings.HasSuffix(name, suffix)
}

// SelectChannelTestModel 从渠道模型清单里挑自动测试用的模型，优先对话模型。
// 返回空表示清单里没有对话模型，调用方应改用媒体模型或跳过本次测试。
func SelectChannelTestModel(models []string) string {
	for _, model := range models {
		name := strings.TrimSpace(model)
		if IsChatTestableModel(name) {
			return name
		}
	}
	return ""
}
