package fishaudio

import (
	"net/http"
	"testing"

	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	dto "github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/stretchr/testify/require"
)

func TestGetRequestURLAndModelNormalization(t *testing.T) {
	t.Parallel()

	adaptor := &Adaptor{}

	ttsURL, err := adaptor.GetRequestURL(&relaycommon.RelayInfo{
		RelayMode: relayconstant.RelayModeAudioSpeech,
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelBaseUrl:    "https://api.fish.audio/compat/v1/",
			UpstreamModelName: "fish-audio/s3-pro",
		},
	})
	require.NoError(t, err)
	require.Equal(t, "https://api.fish.audio/v1/tts", ttsURL)

	asrURL, err := adaptor.GetRequestURL(&relaycommon.RelayInfo{
		RelayMode: relayconstant.RelayModeAudioTranscription,
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelBaseUrl:    "https://api.fish.audio/v1",
			UpstreamModelName: "transcribe-2-pro",
		},
	})
	require.NoError(t, err)
	require.Equal(t, "https://api.fish.audio/v1/asr", asrURL)

	_, err = adaptor.GetRequestURL(&relaycommon.RelayInfo{
		RelayMode: relayconstant.RelayModeAudioSpeech,
		ChannelMeta: &relaycommon.ChannelMeta{
			UpstreamModelName: "transcribe-2-pro",
		},
	})
	require.ErrorContains(t, err, "/v1/audio/transcriptions")

	_, err = adaptor.GetRequestURL(&relaycommon.RelayInfo{
		RelayMode: relayconstant.RelayModeAudioTranscription,
		ChannelMeta: &relaycommon.ChannelMeta{
			UpstreamModelName: "s3-pro",
		},
	})
	require.ErrorContains(t, err, "/v1/audio/speech")

	_, err = adaptor.GetRequestURL(&relaycommon.RelayInfo{
		RelayMode:   relayconstant.RelayModeAudioTranslation,
		ChannelMeta: &relaycommon.ChannelMeta{},
	})
	require.ErrorContains(t, err, "translations")
}

func TestSetupRequestHeaderSetsAuthModelHeaderAndAccept(t *testing.T) {
	t.Parallel()

	c, _ := newJSONAudioContext(t, `{}`)
	c.Request.Header.Set("Accept", "text/event-stream")
	info := newAudioRelayInfo(relayconstant.RelayModeAudioSpeech, "fish-audio/s3-pro-free")
	info.IsStream = true

	hdr := http.Header{}
	require.NoError(t, (&Adaptor{}).SetupRequestHeader(c, &hdr, info))
	require.Equal(t, "Bearer test-fish-key", hdr.Get("Authorization"))
	require.Equal(t, "s3-pro-free", hdr.Get("model"))
	require.Equal(t, "application/json", hdr.Get("Content-Type"))
	require.Equal(t, "*/*", hdr.Get("Accept"))
}

func TestRejectsUnsupportedConversationalAndMediaModes(t *testing.T) {
	t.Parallel()

	adaptor := &Adaptor{}
	info := newAudioRelayInfo(relayconstant.RelayModeChatCompletions, "s3-pro")

	_, err := adaptor.ConvertOpenAIRequest(nil, info, &dto.GeneralOpenAIRequest{})
	require.Error(t, err)
	_, err = adaptor.ConvertClaudeRequest(nil, info, &dto.ClaudeRequest{})
	require.Error(t, err)
	_, err = adaptor.ConvertGeminiRequest(nil, info, &dto.GeminiChatRequest{})
	require.Error(t, err)
	_, err = adaptor.ConvertOpenAIResponsesRequest(nil, info, dto.OpenAIResponsesRequest{})
	require.Error(t, err)
	_, err = adaptor.ConvertEmbeddingRequest(nil, info, dto.EmbeddingRequest{})
	require.Error(t, err)
	_, err = adaptor.ConvertRerankRequest(nil, relayconstant.RelayModeRerank, dto.RerankRequest{})
	require.Error(t, err)
	_, err = adaptor.ConvertImageRequest(nil, info, dto.ImageRequest{})
	require.Error(t, err)

	require.Equal(t, []string{"/v1/responses", "/v1/responses/compact"}, adaptor.BlockedInboundRoutes())
	require.Equal(t, ChannelName, adaptor.GetChannelName())
	require.Contains(t, adaptor.GetModelList(), "s3-pro")
	require.Contains(t, adaptor.GetModelList(), "s3-pro-free")
	require.Contains(t, adaptor.GetModelList(), "transcribe-2-pro")
	require.True(t, constant.IsFishAudioTranscriptionModel("fish-audio/transcribe-1-pro"))
}
