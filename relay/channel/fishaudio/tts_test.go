package fishaudio

import (
	"bytes"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	dto "github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/samber/lo"
	"github.com/stretchr/testify/require"

	"github.com/gin-gonic/gin"
)

func newJSONAudioContext(t *testing.T, body string) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/audio/speech", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	return c, w
}

func newAudioRelayInfo(mode int, modelName string) *relaycommon.RelayInfo {
	return &relaycommon.RelayInfo{
		RelayMode:       mode,
		OriginModelName: modelName,
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelBaseUrl:    "https://api.fish.audio",
			ApiKey:            "test-fish-key",
			UpstreamModelName: modelName,
		},
	}
}

func TestConvertTTSRequestMapsOpenAIFieldsAndDropsOpenAIPresets(t *testing.T) {
	t.Parallel()

	rawBody := `{"model":"s3-pro","input":"Hello world","voice":"alloy","response_format":"mp3","speed":3.5,"instructions":"whisper","temperature":0.7,"normalize":false}`
	c, _ := newJSONAudioContext(t, rawBody)
	info := newAudioRelayInfo(relayconstant.RelayModeAudioSpeech, "s3-pro")

	req := dto.AudioRequest{
		Model:          "s3-pro",
		Input:          "Hello world",
		Voice:          "alloy",
		ResponseFormat: "mp3",
		Speed:          lo.ToPtr(3.5),
		Instructions:   "whisper",
	}
	reader, err := (&Adaptor{}).ConvertAudioRequest(c, info, req)
	require.NoError(t, err)

	outBytes, err := io.ReadAll(reader)
	require.NoError(t, err)

	var got map[string]any
	require.NoError(t, common.Unmarshal(outBytes, &got))

	require.Equal(t, "[whisper] Hello world", got["text"])
	require.Equal(t, "mp3", got["format"])
	require.Equal(t, 0.7, got["temperature"])
	require.Equal(t, false, got["normalize"])
	require.NotContains(t, got, "reference_id")
	require.NotContains(t, got, "model")
	require.NotContains(t, got, "voice")
	require.NotContains(t, got, "input")
	require.NotContains(t, got, "instructions")

	prosody, ok := got["prosody"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, 2.0, prosody["speed"])
}

func TestConvertTTSRequestS1DoesNotPrefixBracketInstructions(t *testing.T) {
	t.Parallel()

	c, _ := newJSONAudioContext(t, `{"model":"s1","input":"Hello","voice":"7f92f8afb8ec43bf81429cc1c9199cb1","instructions":"happy"}`)
	info := newAudioRelayInfo(relayconstant.RelayModeAudioSpeech, "s1")

	reader, err := (&Adaptor{}).ConvertAudioRequest(c, info, dto.AudioRequest{
		Model:        "s1",
		Input:        "Hello",
		Voice:        "7f92f8afb8ec43bf81429cc1c9199cb1",
		Instructions: "happy",
	})
	require.NoError(t, err)

	var got map[string]any
	outBytes, _ := io.ReadAll(reader)
	require.NoError(t, common.Unmarshal(outBytes, &got))
	require.Equal(t, "Hello", got["text"])
	require.Equal(t, "7f92f8afb8ec43bf81429cc1c9199cb1", got["reference_id"])
}

func TestConvertTTSRequestVoiceArrayAndPCM16AndMetadata(t *testing.T) {
	t.Parallel()

	body := `{"model":"drama-3","input":"<|speaker:0|>Hi <|speaker:1|>Hey","voice":"v1, v2","response_format":"pcm16","metadata":{"latency":"balanced","opus_bitrate":-1000}}`
	c, _ := newJSONAudioContext(t, body)
	info := newAudioRelayInfo(relayconstant.RelayModeAudioSpeech, "drama-3")

	reader, err := (&Adaptor{}).ConvertAudioRequest(c, info, dto.AudioRequest{
		Model:          "drama-3",
		Input:          "<|speaker:0|>Hi <|speaker:1|>Hey",
		Voice:          "v1, v2",
		ResponseFormat: "pcm16",
		Metadata:       []byte(`{"latency":"balanced","opus_bitrate":-1000}`),
	})
	require.NoError(t, err)

	var got map[string]any
	outBytes, _ := io.ReadAll(reader)
	require.NoError(t, common.Unmarshal(outBytes, &got))
	require.Equal(t, "pcm", got["format"])
	require.Equal(t, float64(24000), got["sample_rate"])
	require.Equal(t, "balanced", got["latency"])
	require.Equal(t, []any{"v1", "v2"}, got["reference_id"])
}

func TestConvertTTSRequestRejectsEmptyInputOrTranscriptionModel(t *testing.T) {
	t.Parallel()

	c, _ := newJSONAudioContext(t, `{}`)
	_, err := (&Adaptor{}).ConvertAudioRequest(c, newAudioRelayInfo(relayconstant.RelayModeAudioSpeech, "s3-pro"), dto.AudioRequest{Model: "s3-pro"})
	require.ErrorContains(t, err, "input is required")

	_, err = (&Adaptor{}).ConvertAudioRequest(c, newAudioRelayInfo(relayconstant.RelayModeAudioSpeech, "transcribe-2-pro"), dto.AudioRequest{Model: "transcribe-2-pro", Input: "hi"})
	require.ErrorContains(t, err, "/v1/audio/transcriptions")
}

func TestHandleTTSBinaryResponseAvoidsBrokenWAVDurationAndBillsUTF8Bytes(t *testing.T) {
	t.Parallel()

	// 构造含 Fish 占位 RIFF/data 大小（0xffffff24 / 0xffffff00）的 WAV 响应头。
	wav := append([]byte("RIFF\x24\xff\xff\xffWAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00\x44\xac\x00\x00\x88\x58\x01\x00\x02\x00\x10\x00data\x00\xff\xff\xff"), []byte{1, 2, 3, 4}...)
	c, w := newJSONAudioContext(t, `{}`)
	text := "你好hi" // 2*3 + 2 = 8 UTF-8 bytes
	c.Set(fishTTSUTF8BytesContextKey, len(text))

	info := newAudioRelayInfo(relayconstant.RelayModeAudioSpeech, "s3-pro")
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"audio/wav"}},
		Body:       io.NopCloser(bytes.NewReader(wav)),
	}

	usageAny, apiErr := (&Adaptor{}).DoResponse(c, resp, info)
	require.Nil(t, apiErr)
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "audio/wav", w.Header().Get("Content-Type"))
	require.Equal(t, wav, w.Body.Bytes())

	usage := usageAny.(*dto.Usage)
	require.True(t, common.GetContextKeyBool(c, constant.ContextKeyLocalCountTokens))
	require.Equal(t, 8, usage.PromptTokens)
	require.Equal(t, 0, usage.CompletionTokens)
	require.Equal(t, 0, usage.CompletionTokenDetails.AudioTokens)
	require.Equal(t, 8, usage.TotalTokens)
}

func TestHandleTTSStreamResponseEmitsOpenAISSEEvents(t *testing.T) {
	t.Parallel()

	audio := []byte("fake-mp3-audio-payload")
	c, w := newJSONAudioContext(t, `{}`)
	c.Set(fishTTSUTF8BytesContextKey, 12)

	info := newAudioRelayInfo(relayconstant.RelayModeAudioSpeech, "s3-pro")
	info.IsStream = true

	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"audio/mpeg"}},
		Body:       io.NopCloser(bytes.NewReader(audio)),
	}

	usageAny, apiErr := (&Adaptor{}).DoResponse(c, resp, info)
	require.Nil(t, apiErr)
	require.Equal(t, "text/event-stream", w.Header().Get("Content-Type"))

	body := w.Body.String()
	expectedDelta := `{"type":"speech.audio.delta","audio":"` + base64.StdEncoding.EncodeToString(audio) + `"}`
	require.Contains(t, body, "data: "+expectedDelta)
	require.Contains(t, body, `data: {"type":"speech.audio.done","usage":{"input_tokens":12,"output_tokens":0,"total_tokens":12}}`)

	usage := usageAny.(*dto.Usage)
	require.True(t, common.GetContextKeyBool(c, constant.ContextKeyLocalCountTokens))
	require.Equal(t, 12, usage.PromptTokens)
	require.Equal(t, 12, usage.TotalTokens)
}
