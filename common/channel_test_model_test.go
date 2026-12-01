package common

import "testing"

func TestIsChatTestableModel(t *testing.T) {
	cases := []struct {
		model string
		want  bool
	}{
		{"@cf/zai-org/glm-5.3", true},
		{"gpt-4o-mini", true},
		{"claude-sonnet-4-6", true},
		{"gpt-4o-audio-preview", true},
		{"@cf/baai/bge-m3", false},
		{"text-embedding-3-large", false},
		{"@cf/baai/bge-reranker-base", false},
		{"@cf/openai/whisper", false},
		{"@cf/deepgram/aura-1", false},
		{"gpt-image-2", false},
		{"@cf/black-forest-labs/flux-1-schnell", false},
		{"", false},
	}

	for _, tc := range cases {
		if got := IsChatTestableModel(tc.model); got != tc.want {
			t.Errorf("IsChatTestableModel(%q) = %v, want %v", tc.model, got, tc.want)
		}
	}
}

func TestSelectChannelTestModel(t *testing.T) {
	models := []string{"@cf/baai/bge-m3", "@cf/zai-org/glm-5.3", "gpt-4o-mini"}
	if got := SelectChannelTestModel(models); got != "@cf/zai-org/glm-5.3" {
		t.Fatalf("SelectChannelTestModel = %q, want the first chat model", got)
	}

	if got := SelectChannelTestModel([]string{"gpt-image-2"}); got != "" {
		t.Fatalf("SelectChannelTestModel = %q, want empty when only media models exist", got)
	}
}
