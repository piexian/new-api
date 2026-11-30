package cloudflare

// CfImageRequest 是文生图模型在 /ai/run/{model} 上的请求体。
type CfImageRequest struct {
	Prompt string `json:"prompt"`
	Steps  *int   `json:"steps,omitempty"`
}

type CfImageResponse struct {
	Result struct {
		Image string `json:"image"`
	} `json:"result"`
}

// CfRerankRequest 对齐 @cf/baai/bge-reranker-base 的入参。
type CfRerankRequest struct {
	Query    string            `json:"query"`
	Contexts []CfRerankContext `json:"contexts"`
	TopK     *int              `json:"top_k,omitempty"`
}

type CfRerankContext struct {
	Text string `json:"text"`
}

type CfRerankResponse struct {
	Result struct {
		Response []struct {
			ID    int     `json:"id"`
			Score float64 `json:"score"`
		} `json:"response"`
	} `json:"result"`
}

// CfTTSRequest 对齐 Deepgram Aura 系列在 /ai/run/{model} 上的入参。
type CfTTSRequest struct {
	Text       string `json:"text"`
	Speaker    string `json:"speaker,omitempty"`
	Encoding   string `json:"encoding,omitempty"`
	Container  string `json:"container,omitempty"`
	SampleRate *int   `json:"sample_rate,omitempty"`
	BitRate    *int   `json:"bit_rate,omitempty"`
}

type CfAudioResponse struct {
	Result CfSTTResult `json:"result"`
}

type CfSTTResult struct {
	Text string `json:"text"`
}
