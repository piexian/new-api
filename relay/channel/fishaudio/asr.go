package fishaudio

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"path/filepath"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	dto "github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/types"

	"github.com/gin-gonic/gin"
)

// fishASRFormAllowedFields 列出可转发给 Fish Audio POST /v1/asr 的 multipart 表单字段。
var fishASRFormAllowedFields = map[string]struct{}{
	"language":          {},
	"ignore_timestamps": {},
	"tag_audio_events":  {},
	"diarize":           {},
	"num_speakers":      {},
	"min_speakers":      {},
	"max_speakers":      {},
	"text_format":       {},
	"verbatim":          {},
	"keyterms":          {},
}

type fishASRSegment struct {
	Text    string  `json:"text"`
	Start   float64 `json:"start"`
	End     float64 `json:"end"`
	Speaker string  `json:"speaker,omitempty"`
}

type fishASRResponse struct {
	Text         string           `json:"text"`
	Duration     float64          `json:"duration"`
	Segments     []fishASRSegment `json:"segments"`
	Language     string           `json:"language"`
	LanguageCode string           `json:"language_code"`
	RequestID    string           `json:"request_id"`
}

func convertASRRequest(c *gin.Context, info *relaycommon.RelayInfo, request dto.AudioRequest) (io.Reader, error) {
	modelName := constant.NormalizeFishAudioModelName(fishModelName(info, request.Model))
	if constant.IsFishAudioSpeechModel(modelName) {
		return nil, fmt.Errorf("speech model %q must use /v1/audio/speech", modelName)
	}

	formData, err := common.ParseMultipartFormReusable(c)
	if err != nil {
		return nil, fmt.Errorf("error parsing multipart form: %w", err)
	}

	fileHeaders := formData.File["file"]
	if len(fileHeaders) == 0 {
		fileHeaders = formData.File["audio"]
	}
	if len(fileHeaders) == 0 {
		return nil, errors.New("file is required")
	}
	fileHeader := fileHeaders[0]

	responseFormat := strings.ToLower(strings.TrimSpace(request.ResponseFormat))
	if vals := formData.Value["response_format"]; len(vals) > 0 && strings.TrimSpace(vals[0]) != "" {
		responseFormat = strings.ToLower(strings.TrimSpace(vals[0]))
	}
	if responseFormat == "" {
		responseFormat = "json"
	}

	var requestBody bytes.Buffer
	writer := multipart.NewWriter(&requestBody)

	hasIgnoreTimestamps := false
	for key, values := range formData.Value {
		if _, ok := fishASRFormAllowedFields[key]; !ok {
			continue
		}
		for _, val := range values {
			trimmed := strings.TrimSpace(val)
			if trimmed == "" {
				continue
			}
			if key == "ignore_timestamps" {
				hasIgnoreTimestamps = true
			}
			if err := writer.WriteField(key, trimmed); err != nil {
				return nil, fmt.Errorf("write form field %s: %w", key, err)
			}
		}
	}

	if !hasIgnoreTimestamps && needsASRTimestamps(responseFormat, formData.Value) {
		if err := writer.WriteField("ignore_timestamps", "false"); err != nil {
			return nil, fmt.Errorf("write ignore_timestamps: %w", err)
		}
	}

	file, err := fileHeader.Open()
	if err != nil {
		return nil, fmt.Errorf("error opening audio file: %w", err)
	}
	defer file.Close()

	partHeader := make(textproto.MIMEHeader)
	filename := fileHeader.Filename
	if filename == "" {
		filename = "audio"
	}
	partHeader.Set("Content-Disposition", fmt.Sprintf(`form-data; name="audio"; filename="%s"`, escapeMultipartQuote(filename)))
	partHeader.Set("Content-Type", detectAudioMIME(fileHeader))

	part, err := writer.CreatePart(partHeader)
	if err != nil {
		return nil, fmt.Errorf("create audio form part: %w", err)
	}
	if _, err := io.Copy(part, file); err != nil {
		return nil, fmt.Errorf("copy audio file: %w", err)
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}

	if c != nil {
		c.Set(fishASRContentTypeContextKey, writer.FormDataContentType())
		c.Set(fishResponseFormatContextKey, responseFormat)
	}
	return &requestBody, nil
}

func needsASRTimestamps(responseFormat string, values map[string][]string) bool {
	switch responseFormat {
	case "verbose_json", "srt", "vtt":
		return true
	}
	for _, key := range []string{"timestamp_granularities", "timestamp_granularities[]"} {
		for _, val := range values[key] {
			lower := strings.ToLower(strings.TrimSpace(val))
			if lower == "segment" || lower == "word" {
				return true
			}
		}
	}
	return false
}

func detectAudioMIME(fileHeader *multipart.FileHeader) string {
	if ct := strings.TrimSpace(fileHeader.Header.Get("Content-Type")); ct != "" && !strings.EqualFold(ct, "application/octet-stream") {
		return ct
	}
	switch strings.ToLower(filepath.Ext(fileHeader.Filename)) {
	case ".mp3":
		return "audio/mpeg"
	case ".wav":
		return "audio/wav"
	case ".flac":
		return "audio/flac"
	case ".ogg":
		return "audio/ogg"
	case ".opus":
		return "audio/opus"
	case ".m4a", ".mp4":
		return "audio/mp4"
	case ".webm":
		return "audio/webm"
	default:
		return "application/octet-stream"
	}
}

func escapeMultipartQuote(value string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\r", "", "\n", "")
	return replacer.Replace(value)
}

func handleASRResponse(c *gin.Context, resp *http.Response, info *relaycommon.RelayInfo, fallbackFormat string) (*dto.Usage, *types.NewAPIError) {
	if resp == nil || resp.Body == nil {
		return nil, types.NewOpenAIError(errors.New("fish audio returned empty asr response"), types.ErrorCodeBadResponse, http.StatusBadGateway)
	}
	defer service.CloseResponseBodyGracefully(resp)

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, types.NewOpenAIError(fmt.Errorf("read fish audio asr response: %w", err), types.ErrorCodeReadResponseBodyFailed, http.StatusInternalServerError)
	}

	var asrResp fishASRResponse
	if err := common.Unmarshal(body, &asrResp); err != nil {
		return nil, types.NewOpenAIError(fmt.Errorf("parse fish audio asr response: %w", err), types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}

	responseFormat := ""
	if c != nil {
		responseFormat = c.GetString(fishResponseFormatContextKey)
	}
	if responseFormat == "" {
		responseFormat = fallbackFormat
	}
	if responseFormat == "" {
		responseFormat = "json"
	}

	if err := writeOpenAITranscriptionResponse(c, resp.StatusCode, responseFormat, &asrResp); err != nil {
		return nil, types.NewOpenAIError(fmt.Errorf("encode transcription response: %w", err), types.ErrorCodeBadResponseBody, http.StatusInternalServerError)
	}

	promptTokens := resolveFishASRUsageTokens(info, asrResp.Duration)
	usage := &dto.Usage{
		PromptTokens:     promptTokens,
		CompletionTokens: 0,
		TotalTokens:      promptTokens,
	}
	return usage, nil
}

func resolveFishASRUsageTokens(info *relaycommon.RelayInfo, durationSeconds float64) int {
	if durationSeconds > 0 {
		tokens := common.QuotaRound(math.Ceil(durationSeconds) / 60.0 * 1000)
		if tokens > 0 {
			return tokens
		}
	}
	if info != nil && info.GetEstimatePromptTokens() > 0 {
		return info.GetEstimatePromptTokens()
	}
	return 1
}

func writeOpenAITranscriptionResponse(c *gin.Context, statusCode int, responseFormat string, asrResp *fishASRResponse) error {
	switch strings.ToLower(strings.TrimSpace(responseFormat)) {
	case "text":
		c.Data(statusCode, "text/plain; charset=utf-8", []byte(asrResp.Text))
		return nil
	case "srt":
		c.Data(statusCode, "text/plain; charset=utf-8", []byte(formatASRCues(asrResp, true)))
		return nil
	case "vtt":
		c.Data(statusCode, "text/vtt; charset=utf-8", []byte("WEBVTT\n\n"+formatASRCues(asrResp, false)))
		return nil
	case "verbose_json":
		lang := strings.TrimSpace(asrResp.LanguageCode)
		if lang == "" {
			lang = strings.TrimSpace(asrResp.Language)
		}
		segments := make([]dto.Segment, 0, len(asrResp.Segments))
		for i, seg := range asrResp.Segments {
			segments = append(segments, dto.Segment{
				Id:    i,
				Start: seg.Start,
				End:   seg.End,
				Text:  seg.Text,
			})
		}
		verbose := dto.WhisperVerboseJSONResponse{
			Task:     "transcribe",
			Language: lang,
			Duration: asrResp.Duration,
			Text:     asrResp.Text,
			Segments: segments,
		}
		data, err := common.Marshal(verbose)
		if err != nil {
			return err
		}
		c.Data(statusCode, "application/json; charset=utf-8", data)
		return nil
	default:
		out := dto.AudioResponse{Text: asrResp.Text}
		data, err := common.Marshal(out)
		if err != nil {
			return err
		}
		c.Data(statusCode, "application/json; charset=utf-8", data)
		return nil
	}
}

func formatASRCues(asrResp *fishASRResponse, isSRT bool) string {
	var b strings.Builder
	segments := asrResp.Segments
	if len(segments) == 0 && strings.TrimSpace(asrResp.Text) != "" {
		segments = []fishASRSegment{{
			Text:  asrResp.Text,
			Start: 0,
			End:   asrResp.Duration,
		}}
	}
	for i, seg := range segments {
		if isSRT {
			fmt.Fprintf(&b, "%d\n", i+1)
		}
		fmt.Fprintf(&b, "%s --> %s\n", formatASRTimestamp(seg.Start, isSRT), formatASRTimestamp(seg.End, isSRT))
		b.WriteString(strings.TrimSpace(seg.Text))
		b.WriteString("\n\n")
	}
	return b.String()
}

func formatASRTimestamp(seconds float64, useComma bool) string {
	if seconds < 0 || math.IsNaN(seconds) || math.IsInf(seconds, 0) {
		seconds = 0
	}
	totalMillis := int64(math.Round(seconds * 1000))
	hours := totalMillis / 3600000
	totalMillis %= 3600000
	minutes := totalMillis / 60000
	totalMillis %= 60000
	secs := totalMillis / 1000
	millis := totalMillis % 1000
	sep := "."
	if useComma {
		sep = ","
	}
	return fmt.Sprintf("%02d:%02d:%02d%s%03d", hours, minutes, secs, sep, millis)
}
