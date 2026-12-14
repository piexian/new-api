package controller

import (
	"testing"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
)

func TestNormalizeChannelTestEndpoint(t *testing.T) {
	cloudflareChannel := &model.Channel{Type: constant.ChannelCloudflare}
	openAIChannel := &model.Channel{Type: constant.ChannelTypeOpenAI}
	perplexityChannel := &model.Channel{Type: constant.ChannelTypePerplexity}
	geminiChannel := &model.Channel{Type: constant.ChannelTypeGemini}
	fishAudioChannel := &model.Channel{Type: constant.ChannelTypeFishAudio}

	cases := []struct {
		name         string
		channel      *model.Channel
		model        string
		endpointType string
		want         string
	}{
		{"cloudflare chat", cloudflareChannel, "@cf/zai-org/glm-5.3", "", string(constant.EndpointTypeOpenAI)},
		{"cloudflare embeddings", cloudflareChannel, "@cf/baai/bge-m3", "", string(constant.EndpointTypeEmbeddings)},
		{"cloudflare systemone", cloudflareChannel, "@cf/cloudflare/clef", "", string(constant.EndpointTypeTypeSafe)},
		{"cloudflare speech", cloudflareChannel, "@cf/deepgram/aura-1", "", string(constant.EndpointTypeAudioSpeech)},
		{"cloudflare transcription", cloudflareChannel, "@cf/openai/whisper", "", string(constant.EndpointTypeAudioTranscription)},
		{"cloudflare image", cloudflareChannel, "@cf/black-forest-labs/flux-1-schnell", "", string(constant.EndpointTypeImageGeneration)},
		{"cloudflare rerank", cloudflareChannel, "@cf/baai/bge-reranker-base", "", string(constant.EndpointTypeJinaRerank)},
		{"openai image family", openAIChannel, "gpt-image-2", "", string(constant.EndpointTypeImageGeneration)},
		{"openai embedding family", openAIChannel, "text-embedding-3-large", "", string(constant.EndpointTypeEmbeddings)},
		{"openai speech family", openAIChannel, "gpt-4o-mini-tts", "", string(constant.EndpointTypeAudioSpeech)},
		{"openai transcription family", openAIChannel, "whisper-1", "", string(constant.EndpointTypeAudioTranscription)},
		{"explicit endpoint wins", openAIChannel, "gpt-image-2", string(constant.EndpointTypeOpenAI), string(constant.EndpointTypeOpenAI)},
		{"openai decisions automatic", openAIChannel, "gpt-6-luna", "", string(constant.EndpointTypeOpenAIDecisions)},
		{"openai prefixed decisions automatic", perplexityChannel, "openai/gpt-6-luna", "", string(constant.EndpointTypeOpenAIDecisions)},
		{"nvidia decisions automatic", openAIChannel, "perplexity-ai/pplx-decider-v1.3", "", string(constant.EndpointTypeOpenAIDecisions)},
		{"nvidia decisions on perplexity", perplexityChannel, "perplexity-ai/pplx-decider-v1.3", "", string(constant.EndpointTypeOpenAIDecisions)},
		{"gemini decisions automatic", geminiChannel, "Gemini-Decision-1", "", string(constant.EndpointTypeGeminiDecisions)},
		{"gemini native speech keeps channel endpoint", geminiChannel, "gemini-3.8-flash-tts", "", ""},
		{"gemini native image keeps channel endpoint", geminiChannel, "gemini-3-pro-image", "", ""},
		{"gemini native embeddings keeps channel endpoint", geminiChannel, "gemini-embedding-2", "", ""},
		{"fish audio speech", fishAudioChannel, "s3-pro", "", string(constant.EndpointTypeAudioSpeech)},
		{"fish audio free speech", fishAudioChannel, "s3-pro-free", "", string(constant.EndpointTypeAudioSpeech)},
		{"fish audio drama speech", fishAudioChannel, "drama-3", "", string(constant.EndpointTypeAudioSpeech)},
		{"fish audio transcription", fishAudioChannel, "transcribe-2-pro", "", string(constant.EndpointTypeAudioTranscription)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := normalizeChannelTestEndpoint(tc.channel, tc.model, tc.endpointType); got != tc.want {
				t.Fatalf("normalizeChannelTestEndpoint(%q) = %q, want %q", tc.model, got, tc.want)
			}
		})
	}
}
