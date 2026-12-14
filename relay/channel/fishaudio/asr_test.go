package fishaudio

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	dto "github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/stretchr/testify/require"

	"github.com/gin-gonic/gin"
)

func newMultipartTranscriptionContext(t *testing.T, fields map[string]string, repeatFields map[string][]string, includeFile bool) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	for k, v := range fields {
		require.NoError(t, writer.WriteField(k, v))
	}
	for k, vals := range repeatFields {
		for _, v := range vals {
			require.NoError(t, writer.WriteField(k, v))
		}
	}
	if includeFile {
		part, err := writer.CreateFormFile("file", "sample.wav")
		require.NoError(t, err)
		_, err = part.Write([]byte("RIFF\x00\x00\x00\x00WAVEfmt "))
		require.NoError(t, err)
	}
	require.NoError(t, writer.Close())

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/audio/transcriptions", &buf)
	c.Request.Header.Set("Content-Type", writer.FormDataContentType())
	return c, w
}

func TestConvertASRRequestRewritesFileToAudioAndSetsIgnoreTimestampsFalse(t *testing.T) {
	t.Parallel()

	c, _ := newMultipartTranscriptionContext(t, map[string]string{
		"model":           "transcribe-2-pro",
		"language":        "en",
		"response_format": "verbose_json",
		"diarize":         "true",
	}, nil, true)

	info := newAudioRelayInfo(relayconstant.RelayModeAudioTranscription, "transcribe-2-pro")
	adaptor := &Adaptor{}
	reader, err := adaptor.ConvertAudioRequest(c, info, dto.AudioRequest{
		Model:          "transcribe-2-pro",
		ResponseFormat: "verbose_json",
	})
	require.NoError(t, err)

	bodyBytes, err := io.ReadAll(reader)
	require.NoError(t, err)

	ct := c.GetString(fishASRContentTypeContextKey)
	require.True(t, strings.HasPrefix(ct, "multipart/form-data; boundary="))
	boundary := strings.TrimPrefix(ct, "multipart/form-data; boundary=")
	form, err := multipart.NewReader(bytes.NewReader(bodyBytes), boundary).ReadForm(1 << 20)
	require.NoError(t, err)

	require.Empty(t, form.File["file"])
	require.Len(t, form.File["audio"], 1)
	require.Equal(t, "sample.wav", form.File["audio"][0].Filename)
	require.Equal(t, []string{"en"}, form.Value["language"])
	require.Equal(t, []string{"true"}, form.Value["diarize"])
	require.Equal(t, []string{"false"}, form.Value["ignore_timestamps"])
	require.NotContains(t, form.Value, "model")
	require.NotContains(t, form.Value, "response_format")
}

func TestHandleASRResponseFormatsJSONVerboseSRTVTTText(t *testing.T) {
	t.Parallel()

	upstreamJSON := `{"text":"Hello world. Next line.","duration":61.2,"language":"English","language_code":"en","segments":[{"text":"Hello world.","start":0.0,"end":1.5},{"text":"Next line.","start":1.5,"end":3.25}],"request_id":"req-1"}`

	for _, tc := range []struct {
		format      string
		contentType string
		contains    []string
	}{
		{"json", "application/json", []string{`"text":"Hello world. Next line."`}},
		{"text", "text/plain", []string{"Hello world. Next line."}},
		{"verbose_json", "application/json", []string{`"task":"transcribe"`, `"language":"en"`, `"duration":61.2`, `"text":"Hello world."`}},
		{"srt", "text/plain", []string{"1\n00:00:00,000 --> 00:00:01,500\nHello world.\n", "2\n00:00:01,500 --> 00:00:03,250\nNext line.\n"}},
		{"vtt", "text/vtt", []string{"WEBVTT\n\n00:00:00.000 --> 00:00:01.500\nHello world.\n"}},
	} {
		t.Run(tc.format, func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/audio/transcriptions", nil)
			c.Set(fishResponseFormatContextKey, tc.format)

			resp := &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(upstreamJSON)),
			}
			usageAny, apiErr := (&Adaptor{}).DoResponse(c, resp, newAudioRelayInfo(relayconstant.RelayModeAudioTranscription, "transcribe-2-pro"))
			require.Nil(t, apiErr)
			require.Contains(t, w.Header().Get("Content-Type"), tc.contentType)
			for _, sub := range tc.contains {
				require.Contains(t, w.Body.String(), sub)
			}
			usage := usageAny.(*dto.Usage)
			// ceil(61.2) = 62 -> round(62 / 60 * 1000) = 1033 tokens
			require.Equal(t, 1033, usage.PromptTokens)
			require.Equal(t, 1033, usage.TotalTokens)
		})
	}
}
