package fishaudio

import (
	"strings"

	"github.com/QuantumNous/new-api/constant"
)

const ChannelName = "fishaudio"

const (
	fishTTSFormatContextKey      = "fishaudio_tts_format"
	fishTTSUTF8BytesContextKey   = "fishaudio_tts_utf8_bytes"
	fishASRContentTypeContextKey = "fishaudio_asr_content_type"
	fishResponseFormatContextKey = "fishaudio_response_format"
)

// ModelList 为渠道“填入所有模型”预置的 Fish Audio 全量模型列表。
var ModelList = buildModelList()

func buildModelList() []string {
	models := make([]string, 0, len(constant.FishAudioSpeechModels)+len(constant.FishAudioTranscriptionModels))
	models = append(models, constant.FishAudioSpeechModels...)
	models = append(models, constant.FishAudioTranscriptionModels...)
	return models
}

// openAIPresetVoices 列出 OpenAI 预设音色名；Fish Audio 将 reference_id 留空以使用默认音色，
// 避免兼容层里把小写 "alloy" 等匹配到无关的社区音色或返回 Reference not found。
var openAIPresetVoices = map[string]struct{}{
	"default": {},
	"alloy":   {},
	"ash":     {},
	"ballad":  {},
	"coral":   {},
	"echo":    {},
	"fable":   {},
	"marin":   {},
	"cedar":   {},
	"nova":    {},
	"onyx":    {},
	"sage":    {},
	"shimmer": {},
	"verse":   {},
}

func isOpenAIPresetOrDefaultVoice(voice string) bool {
	_, ok := openAIPresetVoices[strings.ToLower(strings.TrimSpace(voice))]
	return ok
}

func normalizeFishSpeechFormat(format string) (fishFormat string, isPCM16 bool) {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "wav":
		return "wav", false
	case "pcm":
		return "pcm", false
	case "pcm16":
		return "pcm", true
	case "opus", "ogg":
		return "opus", false
	default:
		return "mp3", false
	}
}

func fishSpeechContentType(format string) string {
	switch format {
	case "wav":
		return "audio/wav"
	case "pcm":
		return "audio/pcm"
	case "opus":
		return "audio/opus"
	default:
		return "audio/mpeg"
	}
}
