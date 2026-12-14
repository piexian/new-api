package constant

import "strings"

const (
	FishAudioDefaultBaseURL = "https://api.fish.audio"
	fishAudioModelPrefix    = "fish-audio/"
)

// FishAudioSpeechModels 列出 Fish Audio 原生 /v1/tts 支持的模型。
var FishAudioSpeechModels = []string{
	"s3-pro",
	"s3-pro-free",
	"drama-3",
	"s2.1-pro",
	"s2.1-pro-free",
	"s2-pro",
	"s1",
}

// FishAudioTranscriptionModels 列出 Fish Audio 原生 /v1/asr 支持的模型。
var FishAudioTranscriptionModels = []string{
	"transcribe-2-pro",
	"transcribe-1-pro",
	"transcribe-1",
}

// NormalizeFishAudioModelName 清理首尾空白并剥离 compat 目录常见的 fish-audio/ 前缀。
func NormalizeFishAudioModelName(modelName string) string {
	trimmed := strings.TrimSpace(modelName)
	if len(trimmed) > len(fishAudioModelPrefix) && strings.EqualFold(trimmed[:len(fishAudioModelPrefix)], fishAudioModelPrefix) {
		return trimmed[len(fishAudioModelPrefix):]
	}
	return trimmed
}

// IsFishAudioTranscriptionModel reports whether modelName belongs to Fish Audio ASR.
func IsFishAudioTranscriptionModel(modelName string) bool {
	normalized := strings.ToLower(NormalizeFishAudioModelName(modelName))
	return strings.HasPrefix(normalized, "transcribe-")
}

// IsFishAudioSpeechModel reports whether modelName is a built-in Fish Audio TTS model.
func IsFishAudioSpeechModel(modelName string) bool {
	normalized := strings.ToLower(NormalizeFishAudioModelName(modelName))
	for _, m := range FishAudioSpeechModels {
		if normalized == m {
			return true
		}
	}
	return false
}
