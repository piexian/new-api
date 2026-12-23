package kimicode

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	dto "github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
)

func ptr[T any](v T) *T { return &v }

func newKimiCodeTestRelayInfo(baseURL, apiKey string, format types.RelayFormat, mode int) *relaycommon.RelayInfo {
	return &relaycommon.RelayInfo{
		RelayMode:   mode,
		RelayFormat: format,
		ChannelMeta: &relaycommon.ChannelMeta{
			ChannelType:    constant.ChannelTypeKimiCode,
			ChannelId:      0,
			ChannelBaseUrl: baseURL,
			ApiType:        constant.APITypeKimiCode,
			ApiKey:         apiKey,
		},
	}
}

func TestKimiCodeGetRequestURL(t *testing.T) {
	a := &Adaptor{}
	cases := []struct {
		baseURL string
		format  types.RelayFormat
		mode    int
		want    string
	}{
		{"https://api.kimi.com/coding", types.RelayFormatOpenAI, relayconstant.RelayModeChatCompletions, "https://api.kimi.com/coding/v1/chat/completions"},
		{"https://api.kimi.com/coding/v1/", types.RelayFormatOpenAIResponses, relayconstant.RelayModeResponses, "https://api.kimi.com/coding/v1/responses"},
		{"", types.RelayFormatClaude, relayconstant.RelayModeUnknown, "https://api.kimi.com/coding/v1/messages"},
		{"https://proxy.example.com/coding/v1", types.RelayFormatOpenAI, relayconstant.RelayModeUnknown, "https://proxy.example.com/coding/v1/chat/completions"},
	}
	for _, tc := range cases {
		info := newKimiCodeTestRelayInfo(tc.baseURL, "", tc.format, tc.mode)
		got, err := a.GetRequestURL(info)
		if err != nil || got != tc.want {
			t.Errorf("GetRequestURL(%q, %s, mode=%d) = (%q, %v), want %q", tc.baseURL, tc.format, tc.mode, got, err, tc.want)
		}
	}
	for _, mode := range []int{relayconstant.RelayModeEmbeddings, relayconstant.RelayModeRerank, relayconstant.RelayModeImagesGenerations, relayconstant.RelayModeClaudeCountTokens} {
		if _, err := a.GetRequestURL(newKimiCodeTestRelayInfo("", "", types.RelayFormatOpenAI, mode)); err == nil {
			t.Errorf("unsupported mode %d should return error", mode)
		}
	}
	// count_tokens 上游无原生端点，即使格式留空也必须在 GetRequestURL 拒绝，防请求透传绕过。
	for _, format := range []types.RelayFormat{"", types.RelayFormatClaude} {
		info := newKimiCodeTestRelayInfo("https://api.kimi.com/coding", "", format, relayconstant.RelayModeClaudeCountTokens)
		if got, err := a.GetRequestURL(info); err == nil {
			t.Errorf("count_tokens GetRequestURL with format %q must fail before upstream, got %q", format, got)
		}
	}
}

func TestKimiCodeSetupRequestHeaderAndProtected(t *testing.T) {
	gin.SetMode(gin.TestMode)
	keyJSON, _ := (&service.KimiCodeOAuthKey{
		AccessToken: "oauth-at-123", RefreshToken: "oauth-rt-123", DeviceID: "device-uuid-9", Region: "cn",
	}).Marshal()

	a := &Adaptor{}
	info := newKimiCodeTestRelayInfo("https://api.kimi.com/coding", keyJSON, types.RelayFormatClaude, relayconstant.RelayModeUnknown)
	info.IsStream = true
	reqHeaders := http.Header{
		"x-api-key":     []string{"stale-key"},
		"Authorization": []string{"Bearer stale"},
	}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	c.Request.Header.Set("X-Claude-Code-Session-Id", "sess-abc")
	c.Request.Header.Set("Authorization", "Bearer client-inbound-token")

	if err := a.SetupRequestHeader(c, &reqHeaders, info); err != nil {
		t.Fatalf("SetupRequestHeader: %v", err)
	}
	if reqHeaders.Get("Authorization") != "Bearer oauth-at-123" || len(reqHeaders.Values("Authorization")) != 1 {
		t.Errorf("Authorization header wrong: %v", reqHeaders.Values("Authorization"))
	}
	if reqHeaders.Get("x-api-key") != "" {
		t.Errorf("x-api-key must be removed")
	}
	if reqHeaders.Get("User-Agent") != "kimi-code-cli/2.11.0" || reqHeaders.Get("X-Msh-Platform") != "kimi_code_cli" {
		t.Errorf("UA/X-Msh headers wrong: %v", reqHeaders)
	}
	if reqHeaders.Get("X-Msh-Device-Id") != "device-uuid-9" {
		t.Errorf("X-Msh-Device-Id = %q, want from oauth key", reqHeaders.Get("X-Msh-Device-Id"))
	}
	if reqHeaders.Get("anthropic-version") != "2023-06-01" || reqHeaders.Get("Accept") != "text/event-stream" {
		t.Errorf("claude/stream headers wrong: %v", reqHeaders)
	}
	if reqHeaders.Get("X-Claude-Code-Session-Id") != "sess-abc" {
		t.Errorf("session affinity header missing")
	}

	protected := a.ProtectedRequestHeaders(info)
	for _, name := range []string{"Authorization", "x-api-key", "User-Agent", "X-Msh-Platform", "X-Msh-Version", "X-Msh-Device-Name", "X-Msh-Device-Model", "X-Msh-Os-Version", "X-Msh-Device-Id", "X-Msh-Client-Metadata"} {
		found := false
		for _, p := range protected {
			if strings.EqualFold(p, name) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("ProtectedRequestHeaders missing %s", name)
		}
	}

	// AuthRequired JSON key 拒绝请求。
	badJSON, _ := (&service.KimiCodeOAuthKey{AccessToken: "at-x", AuthRequired: true}).Marshal()
	if err := a.SetupRequestHeader(c, &reqHeaders, newKimiCodeTestRelayInfo("", badJSON, types.RelayFormatOpenAI, relayconstant.RelayModeChatCompletions)); !errors.Is(err, service.ErrKimiCodeAuthRequired) {
		t.Errorf("expected ErrKimiCodeAuthRequired, got %v", err)
	}
}

func TestKimiCodeParamNormalization(t *testing.T) {
	a := &Adaptor{}
	for _, modelName := range []string{"k3.2-flash", "k3.1-pro", "k3.1-pro-highspeed"} {
		info := newKimiCodeTestRelayInfo("", "", types.RelayFormatOpenAI, relayconstant.RelayModeChatCompletions)
		req := &dto.GeneralOpenAIRequest{
			Model:           modelName,
			Temperature:     ptr(0.7),
			TopP:            ptr(0.9),
			MaxTokens:       ptr(uint(4096)),
			ReasoningEffort: "minimal",
		}
		out, err := a.ConvertOpenAIRequest(nil, info, req)
		if err != nil || out != req {
			t.Fatalf("ConvertOpenAIRequest failed: %v", err)
		}
		if req.Temperature != nil || req.TopP != nil {
			t.Errorf("model %s: conflicting sampling params should be stripped: temp=%v topP=%v", modelName, req.Temperature, req.TopP)
		}
		if req.MaxTokens != nil || req.MaxCompletionTokens == nil || *req.MaxCompletionTokens != 4096 {
			t.Errorf("model %s: max_tokens should convert to max_completion_tokens: %+v", modelName, req)
		}
		if req.ReasoningEffort != "low" {
			t.Errorf("model %s: minimal effort should map to low, got %q", modelName, req.ReasoningEffort)
		}
	}

	// effort off->none, medium->high; 显式 0 / 超上限的 max_completion_tokens 置 nil。
	for effort, want := range map[string]string{"off": "none", "disabled": "none", "medium": "high", "xhigh": "max", "unknown": ""} {
		info := newKimiCodeTestRelayInfo("", "", types.RelayFormatOpenAI, relayconstant.RelayModeChatCompletions)
		req := &dto.GeneralOpenAIRequest{Model: "k3.2-flash", ReasoningEffort: effort, MaxTokens: ptr(uint(0))}
		if _, err := a.ConvertOpenAIRequest(nil, info, req); err != nil {
			t.Fatal(err)
		}
		if req.ReasoningEffort != want || req.MaxCompletionTokens != nil || req.MaxTokens != nil {
			t.Errorf("effort %q: got effort=%q maxComp=%v", effort, req.ReasoningEffort, req.MaxCompletionTokens)
		}
	}
	infoBig := newKimiCodeTestRelayInfo("", "", types.RelayFormatOpenAI, relayconstant.RelayModeChatCompletions)
	reqBig := &dto.GeneralOpenAIRequest{Model: "k3", MaxTokens: ptr(uint(2_000_000)), THINKING: []byte(`{"type":"enabled"}`), Reasoning: []byte(`{"effort":"high"}`)}
	if _, err := a.ConvertOpenAIRequest(nil, infoBig, reqBig); err != nil {
		t.Fatal(err)
	}
	if reqBig.MaxCompletionTokens != nil || reqBig.THINKING != nil || reqBig.Reasoning != nil {
		t.Errorf("oversized max_completion_tokens / thinking / reasoning should be stripped: %+v", reqBig)
	}

	// kimi-for-coding-highspeed 剥除 reasoning_effort 与冲突 temperature。
	hsInfo := newKimiCodeTestRelayInfo("", "", types.RelayFormatOpenAI, relayconstant.RelayModeChatCompletions)
	hsReq := &dto.GeneralOpenAIRequest{Model: "kimi-for-coding-highspeed", ReasoningEffort: "high", Temperature: ptr(0.5)}
	if _, err := a.ConvertOpenAIRequest(nil, hsInfo, hsReq); err != nil {
		t.Fatal(err)
	}
	if hsReq.ReasoningEffort != "" || hsReq.Temperature != nil {
		t.Errorf("highspeed request not cleaned: effort=%q temp=%v", hsReq.ReasoningEffort, hsReq.Temperature)
	}

	// 请求体透传开关开启时不改参数。
	ptInfo := newKimiCodeTestRelayInfo("", "", types.RelayFormatOpenAI, relayconstant.RelayModeChatCompletions)
	ptInfo.ChannelSetting.PassThroughBodyEnabled = true
	ptReq := &dto.GeneralOpenAIRequest{Model: "k3.2-flash", Temperature: ptr(0.7)}
	if _, err := a.ConvertOpenAIRequest(nil, ptInfo, ptReq); err != nil {
		t.Fatal(err)
	}
	if ptReq.Temperature == nil || *ptReq.Temperature != 0.7 {
		t.Errorf("pass-through body should not mutate request")
	}

	// Claude highspeed output_config 剥离 + FinalRequestRelayFormat。
	claudeInfo := newKimiCodeTestRelayInfo("", "", types.RelayFormatClaude, relayconstant.RelayModeUnknown)
	claudeReq := &dto.ClaudeRequest{Model: "kimi-for-coding-highspeed", OutputConfig: []byte(`{"effort":"max"}`)}
	claudeReq.Messages = append(claudeReq.Messages, dto.ClaudeMessage{Role: "user", OutputConfig: []byte(`{"effort":"high"}`)})
	converted, err := a.ConvertClaudeRequest(nil, claudeInfo, claudeReq)
	if err != nil || converted == nil || claudeReq.OutputConfig != nil || claudeReq.Messages[0].OutputConfig != nil {
		t.Errorf("Claude highspeed output_config should be stripped: req=%+v err=%v", claudeReq, err)
	}
	if claudeInfo.FinalRequestRelayFormat != types.RelayFormatClaude {
		t.Errorf("FinalRequestRelayFormat = %s", claudeInfo.FinalRequestRelayFormat)
	}

	// count_tokens 上游端点实测 404，ConvertClaudeRequest 直接拒绝不发往上游。
	ctInfo := newKimiCodeTestRelayInfo("", "", types.RelayFormatClaude, relayconstant.RelayModeClaudeCountTokens)
	ctReq := &dto.ClaudeRequest{Model: "k3.2-flash"}
	ctOut, ctErr := a.ConvertClaudeRequest(nil, ctInfo, ctReq)
	if ctErr == nil || !strings.Contains(ctErr.Error(), "count_tokens") || ctOut != nil {
		t.Errorf("count_tokens ConvertClaudeRequest must be rejected before upstream, got out=%v err=%v", ctOut, ctErr)
	}
}

func TestKimiCodeDoRequestFreshTokenNoRefresh(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var upstreamCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamCalls.Add(1)
		if r.URL.Path != "/coding/v1/chat/completions" {
			t.Errorf("upstream path = %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer fresh-access-at" || r.Header.Get("User-Agent") != constant.KimiCodeUserAgent {
			t.Errorf("upstream auth/UA wrong: %v", r.Header)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"chatcmpl-1","object":"chat.completion","created":1,"model":"k3.2-flash","choices":[]}`))
	}))
	defer srv.Close()

	rawKey, _ := (&service.KimiCodeOAuthKey{
		AccessToken:  "fresh-access-at",
		RefreshToken: "fresh-refresh-rt",
		ExpiresAt:    time.Now().Unix() + 3600,
		ExpiresIn:    3600,
		DeviceID:     "dev-do-req",
		Region:       "cn",
	}).Marshal()

	info := newKimiCodeTestRelayInfo(srv.URL+"/coding", rawKey, types.RelayFormatOpenAI, relayconstant.RelayModeChatCompletions)
	info.ChannelMeta.UpstreamModelName = "k3.2-flash"
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)

	a := &Adaptor{}
	res, err := a.DoRequest(c, info, strings.NewReader(`{"model":"k3.2-flash","messages":[{"role":"user","content":"hi"}]}`))
	if err != nil {
		t.Fatalf("DoRequest failed: %v", err)
	}
	httpResp, ok := res.(*http.Response)
	if !ok || httpResp == nil {
		t.Fatalf("DoRequest result type = %T", res)
	}
	httpResp.Body.Close()
	if upstreamCalls.Load() != 1 {
		t.Fatalf("upstream calls = %d, want 1", upstreamCalls.Load())
	}
	parsed, parseErr := service.ParseKimiCodeOAuthKey(info.ApiKey)
	if parseErr != nil || parsed.AccessToken != "fresh-access-at" {
		t.Errorf("info.ApiKey should hold serialized oauth JSON: %v", parseErr)
	}

	// AuthRequired 凭证直接失败，不发上游请求。
	badJSON, _ := (&service.KimiCodeOAuthKey{AccessToken: "at-dead", AuthRequired: true}).Marshal()
	info2 := newKimiCodeTestRelayInfo(srv.URL+"/coding", badJSON, types.RelayFormatOpenAI, relayconstant.RelayModeChatCompletions)
	if _, err := a.DoRequest(c, info2, strings.NewReader(`{}`)); !errors.Is(err, service.ErrKimiCodeAuthRequired) {
		t.Fatalf("expected ErrKimiCodeAuthRequired from DoRequest, got %v", err)
	}
	if upstreamCalls.Load() != 1 {
		t.Errorf("AuthRequired must not send upstream inference request")
	}
}
