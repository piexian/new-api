package controller

import (
	"context"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
)

func TestChannelTestFishAudioRejectsNonAudioEndpoint(t *testing.T) {
	channel := &model.Channel{
		Type:   constant.ChannelTypeFishAudio,
		Name:   "fishaudio-test",
		Models: "s3-pro,transcribe-2-pro",
	}

	for _, endpointType := range []string{"openai", "anthropic", "openai-response", "audio-translation"} {
		result := testChannel(context.Background(), channel, 1, "s3-pro", endpointType, false)
		if result.localErr == nil {
			t.Fatalf("endpoint_type %q: expected local error, got nil", endpointType)
		}
		if !strings.Contains(result.localErr.Error(), "only supports audio-speech (/v1/audio/speech) and audio-transcription (/v1/audio/transcriptions)") {
			t.Fatalf("endpoint_type %q: unexpected error %q", endpointType, result.localErr.Error())
		}
	}
}
