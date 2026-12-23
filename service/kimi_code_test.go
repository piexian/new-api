package service

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
)

func withKimiCodeTestOAuthServer(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(handler)
	previousOverride := kimiCodeOAuthHostOverrideForTest
	previousBackoff := kimiCodeRefreshBackoff
	kimiCodeOAuthHostOverrideForTest = server.URL
	kimiCodeRefreshBackoff = func(attempt int) time.Duration { return 0 }
	t.Cleanup(func() {
		kimiCodeOAuthHostOverrideForTest = previousOverride
		kimiCodeRefreshBackoff = previousBackoff
		server.Close()
	})
	return server
}

func writeKimiCodeTestJSON(t *testing.T, w http.ResponseWriter, status int, payload any) {
	t.Helper()
	raw, err := common.Marshal(payload)
	if err != nil {
		t.Errorf("marshal payload: %v", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if _, err := w.Write(raw); err != nil {
		t.Errorf("write response: %v", err)
	}
}

func cleanKimiCodeTestChannels(t *testing.T) {
	t.Helper()
	clean := func() {
		model.DB.Where("type = ?", constant.ChannelTypeKimiCode).Delete(&model.Channel{})
	}
	clean()
	t.Cleanup(clean)
}

func createKimiCodeTestChannel(t *testing.T, name string, key *KimiCodeOAuthKey) *model.Channel {
	t.Helper()
	encoded, err := key.Marshal()
	if err != nil {
		t.Fatalf("marshal key: %v", err)
	}
	baseURL := DefaultKimiCodeBaseURL(key.Region)
	ch := &model.Channel{
		Type:    constant.ChannelTypeKimiCode,
		Name:    name,
		Key:     encoded,
		BaseURL: &baseURL,
		Status:  common.ChannelStatusEnabled,
		Models:  "k3.2-flash",
		Group:   "default",
	}
	if err := model.DB.Create(ch).Error; err != nil {
		t.Fatalf("create channel: %v", err)
	}
	return ch
}

func loadKimiCodeTestChannelKey(t *testing.T, id int) (*model.Channel, *KimiCodeOAuthKey) {
	t.Helper()
	ch, err := model.GetChannelById(id, true)
	if err != nil {
		t.Fatalf("get channel %d: %v", id, err)
	}
	key, err := ParseKimiCodeOAuthKey(ch.Key)
	if err != nil {
		t.Fatalf("parse channel %d key: %v", id, err)
	}
	return ch, key
}

func TestKimiCodeBaseURLNormalization(t *testing.T) {
	cases := []struct {
		raw     string
		root    string
		apiBase string
		wantOK  bool
		region  string
	}{
		{raw: "", root: "https://api.kimi.com/coding", apiBase: "https://api.kimi.com/coding/v1", wantOK: true, region: "cn"},
		{raw: "https://api.kimi.com/coding/v1/", root: "https://api.kimi.com/coding", apiBase: "https://api.kimi.com/coding/v1", wantOK: true, region: "cn"},
		{raw: "https://api.kimi.ai", root: "https://api.kimi.ai/coding", apiBase: "https://api.kimi.ai/coding/v1", wantOK: true, region: "global"},
		{raw: "https://api.kimi.ai/coding/v1", root: "https://api.kimi.ai/coding", apiBase: "https://api.kimi.ai/coding/v1", wantOK: true, region: "global"},
		{raw: "https://proxy.example.com/coding/v1/messages", root: "https://proxy.example.com/coding", apiBase: "https://proxy.example.com/coding/v1", wantOK: true, region: "cn"},
		{raw: "https://proxy.example.com/custom/v1/chat/completions", root: "https://proxy.example.com/custom", apiBase: "https://proxy.example.com/custom/v1", wantOK: true, region: "cn"},
	}
	for _, tc := range cases {
		if got := NormalizeKimiCodeBaseURL(tc.raw); got != tc.root {
			t.Errorf("NormalizeKimiCodeBaseURL(%q) = %q, want %q", tc.raw, got, tc.root)
		}
		apiBase, ok := KimiCodeAPIBase(tc.raw)
		if ok != tc.wantOK || apiBase != tc.apiBase {
			t.Errorf("KimiCodeAPIBase(%q) = (%q, %v), want (%q, %v)", tc.raw, apiBase, ok, tc.apiBase, tc.wantOK)
		}
		if region := RegionFromKimiCodeBaseURL(tc.raw, ""); region != tc.region {
			t.Errorf("RegionFromKimiCodeBaseURL(%q) = %q, want %q", tc.raw, region, tc.region)
		}
	}
	for _, bad := range []string{"ftp://example.com/coding", "not-a-url", "http://"} {
		if _, ok := KimiCodeAPIBase(bad); ok {
			t.Errorf("KimiCodeAPIBase(%q) should fail", bad)
		}
	}
	if RegionFromKimiCodeBaseURL("https://api.kimi.ai/coding", "cn") != "cn" {
		t.Errorf("explicit keyRegion should take precedence")
	}
}

func TestKimiCodeParseKeyAndThreshold(t *testing.T) {
	official := `{"access_token":"at-1","refresh_token":"rt-1","token_type":"Bearer","scope":"kimi-code","expires_in":900,"expires_at":1798030000}`
	key, err := ParseKimiCodeOAuthKey(official)
	if err != nil || key.AccessToken != "at-1" || key.RefreshToken != "rt-1" {
		t.Fatalf("official kimi-code.json parse failed: key=%+v err=%v", key, err)
	}
	for _, bad := range []string{"", "not json", `{"refresh_token":"rt"}`} {
		if _, err := ParseKimiCodeOAuthKey(bad); err == nil {
			t.Errorf("ParseKimiCodeOAuthKey(%q) should fail", bad)
		}
	}

	if got := KimiCodeRefreshThresholdSeconds(900); got != 450 {
		t.Errorf("threshold(900) = %d, want 450", got)
	}
	if got := KimiCodeRefreshThresholdSeconds(1200); got != 600 {
		t.Errorf("threshold(1200) = %d, want 600", got)
	}
	if got := KimiCodeRefreshThresholdSeconds(0); got != 300 {
		t.Errorf("threshold(0) = %d, want 300", got)
	}

	now := time.Now()
	if ShouldRefreshKimiCodeToken(&KimiCodeOAuthKey{ExpiresAt: 0}, now) {
		t.Errorf("ExpiresAt=0 should not trigger refresh")
	}
	if !ShouldRefreshKimiCodeToken(&KimiCodeOAuthKey{ExpiresAt: now.Unix() + 200, ExpiresIn: 900}, now) {
		t.Errorf("token within threshold should refresh")
	}
	if ShouldRefreshKimiCodeToken(&KimiCodeOAuthKey{ExpiresAt: now.Unix() + 600, ExpiresIn: 900}, now) {
		t.Errorf("token outside threshold should not refresh")
	}
}

func TestKimiCodeStartDeviceFlowRequestAndParsing(t *testing.T) {
	mode := "string-interval"
	withKimiCodeTestOAuthServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/oauth/device_authorization" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/x-www-form-urlencoded") {
			t.Errorf("content-type = %q", ct)
		}
		if r.Header.Get("User-Agent") != "kimi-code-cli/2.11.0" || r.Header.Get("X-Msh-Platform") != "kimi_code_cli" || r.Header.Get("X-Msh-Version") != "2.11.0" {
			t.Errorf("missing CLI identity headers: %v", r.Header)
		}
		if r.Header.Get("X-Msh-Device-Id") == "" {
			t.Errorf("missing X-Msh-Device-Id")
		}
		if err := r.ParseForm(); err != nil || r.Form.Get("client_id") != constant.KimiCodeOAuthClientID {
			t.Errorf("client_id form mismatch: %v %v", r.Form, err)
		}
		if mode == "error" {
			writeKimiCodeTestJSON(t, w, http.StatusBadRequest, map[string]any{"error_description": "invalid device client"})
			return
		}
		payload := map[string]any{
			"user_code":        "UC-1234",
			"device_code":      "dev-code-xyz",
			"verification_uri": "https://www.kimi.com/code/authorize_device",
			"expires_in":       1800,
		}
		if mode == "string-interval" {
			payload["interval"] = "3"
		}
		writeKimiCodeTestJSON(t, w, http.StatusOK, payload)
	})

	flow, err := StartKimiCodeDeviceFlow(context.Background(), "", "cn", "device-fixed-1")
	if err != nil {
		t.Fatalf("start device flow: %v", err)
	}
	if flow.IntervalMs != 3000 || flow.UserCode != "UC-1234" || flow.DeviceCode != "dev-code-xyz" {
		t.Fatalf("unexpected flow: %+v", flow)
	}
	if flow.VerificationURLComplete != flow.VerificationURL || flow.ExpiresIn != 1800 || flow.DeviceID != "device-fixed-1" {
		t.Fatalf("unexpected verification fallback: %+v", flow)
	}

	mode = "default-interval"
	flow2, err := StartKimiCodeDeviceFlow(context.Background(), "", "cn", "")
	if err != nil || flow2.IntervalMs != 5000 || flow2.DeviceID == "" {
		t.Fatalf("default interval flow failed: %+v err=%v", flow2, err)
	}

	mode = "error"
	_, err = StartKimiCodeDeviceFlow(context.Background(), "", "cn", "")
	if err == nil || !strings.Contains(err.Error(), "invalid device client") {
		t.Fatalf("expected extracted upstream error detail, got %v", err)
	}
}

func TestKimiCodePollDeviceFlowStateMachine(t *testing.T) {
	mode := ""
	withKimiCodeTestOAuthServer(t, func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse form: %v", err)
		}
		if r.Form.Get("grant_type") != kimiCodeDeviceGrantType || r.Form.Get("device_code") != "dc-1" {
			t.Errorf("unexpected poll form: %v", r.Form)
		}
		switch mode {
		case "pending":
			writeKimiCodeTestJSON(t, w, http.StatusBadRequest, map[string]any{"error": "authorization_pending"})
		case "slow_down":
			writeKimiCodeTestJSON(t, w, http.StatusBadRequest, map[string]any{"error": "slow_down"})
		case "denied":
			writeKimiCodeTestJSON(t, w, http.StatusBadRequest, map[string]any{"error": "access_denied"})
		case "expired":
			writeKimiCodeTestJSON(t, w, http.StatusBadRequest, map[string]any{"error": "expired_token"})
		case "invalid_grant":
			writeKimiCodeTestJSON(t, w, http.StatusBadRequest, map[string]any{"error": map[string]any{"code": "invalid_grant"}})
		case "missing_refresh":
			writeKimiCodeTestJSON(t, w, http.StatusOK, map[string]any{"access_token": "at-only", "expires_in": 900})
		case "http500":
			writeKimiCodeTestJSON(t, w, http.StatusInternalServerError, map[string]any{"error": "server_error"})
		case "ready":
			writeKimiCodeTestJSON(t, w, http.StatusOK, map[string]any{
				"access_token": "at-new", "refresh_token": "rt-new", "expires_in": "900", "token_type": "Bearer", "scope": "kimi-code",
			})
		}
	})

	cases := []struct {
		mode           string
		wantStatus     string
		wantIntervalMs int64
		wantErr        bool
	}{
		{"pending", "pending", 5000, false},
		{"slow_down", "pending", 10000, false},
		{"denied", "denied", 0, false},
		{"expired", "expired", 0, false},
		{"invalid_grant", "expired", 0, false},
		{"missing_refresh", "", 0, true},
		{"http500", "", 0, true},
		{"ready", "ready", 5000, false},
	}
	for _, tc := range cases {
		mode = tc.mode
		before := time.Now().Unix()
		res, err := PollKimiCodeDeviceFlow(context.Background(), "", "cn", "dev-1", "dc-1", 5000)
		if tc.wantErr {
			if err == nil {
				t.Errorf("mode %s: expected error, got %+v", tc.mode, res)
			}
			continue
		}
		if err != nil {
			t.Errorf("mode %s: unexpected error %v", tc.mode, err)
			continue
		}
		if res.Status != tc.wantStatus {
			t.Errorf("mode %s: status = %q, want %q", tc.mode, res.Status, tc.wantStatus)
		}
		if tc.wantStatus == "pending" && res.IntervalMs != tc.wantIntervalMs {
			t.Errorf("mode %s: interval_ms = %d, want %d", tc.mode, res.IntervalMs, tc.wantIntervalMs)
		}
		if tc.wantStatus == "ready" {
			if res.Key == nil || res.Key.AccessToken != "at-new" || res.Key.RefreshToken != "rt-new" ||
				res.Key.ExpiresAt < before+900 || res.Key.ExpiresAt > time.Now().Unix()+900 || res.Key.TokenType != "Bearer" {
				t.Errorf("ready key invalid: %+v", res.Key)
			}
		}
	}
}

func TestKimiCodeRefreshTokenRetryAndUnauthorized(t *testing.T) {
	var calls atomic.Int32
	mode := "flaky"
	withKimiCodeTestOAuthServer(t, func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		switch mode {
		case "flaky":
			if n < 3 {
				if n == 1 {
					writeKimiCodeTestJSON(t, w, http.StatusTooManyRequests, map[string]any{"error": "rate_limited"})
				} else {
					writeKimiCodeTestJSON(t, w, http.StatusServiceUnavailable, map[string]any{"error": "unavailable"})
				}
				return
			}
			writeKimiCodeTestJSON(t, w, http.StatusOK, map[string]any{"access_token": "at-r", "refresh_token": "rt-r", "expires_in": 900})
		case "unauthorized":
			writeKimiCodeTestJSON(t, w, http.StatusBadRequest, map[string]any{"error": "invalid_grant", "error_description": "refresh token revoked"})
		case "unauthorized403":
			writeKimiCodeTestJSON(t, w, http.StatusForbidden, map[string]any{"error": "forbidden"})
		}
	})

	grant, err := RefreshKimiCodeToken(context.Background(), "", "cn", "rt-1", "dev-1")
	if err != nil || grant.AccessToken != "at-r" || calls.Load() != 3 {
		t.Fatalf("flaky retry failed: grant=%+v calls=%d err=%v", grant, calls.Load(), err)
	}

	mode = "unauthorized"
	calls.Store(0)
	_, err = RefreshKimiCodeToken(context.Background(), "", "cn", "rt-1", "dev-1")
	if err == nil || !IsKimiCodeOAuthUnauthorized(err) || calls.Load() != 1 {
		t.Fatalf("invalid_grant should be non-retryable unauthorized: calls=%d err=%v", calls.Load(), err)
	}

	mode = "unauthorized403"
	calls.Store(0)
	_, err = RefreshKimiCodeToken(context.Background(), "", "cn", "rt-1", "dev-1")
	if err == nil || !IsKimiCodeOAuthUnauthorized(err) || calls.Load() != 1 {
		t.Fatalf("403 should be non-retryable unauthorized: calls=%d err=%v", calls.Load(), err)
	}
}

func TestKimiCodeCredentialSharedRefreshConcurrent(t *testing.T) {
	cleanKimiCodeTestChannels(t)
	var refreshCalls atomic.Int32
	entered := make(chan struct{}, 4)
	withKimiCodeTestOAuthServer(t, func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse form: %v", err)
		}
		if r.Form.Get("refresh_token") != "shared-rt" || r.Form.Get("grant_type") != "refresh_token" {
			t.Errorf("unexpected refresh form: %v", r.Form)
		}
		refreshCalls.Add(1)
		select {
		case entered <- struct{}{}:
		default:
		}
		time.Sleep(80 * time.Millisecond)
		writeKimiCodeTestJSON(t, w, http.StatusOK, map[string]any{
			"access_token": "new-shared-at", "refresh_token": "rotated-shared-rt", "expires_in": 900, "token_type": "Bearer",
		})
	})

	now := time.Now()
	channels := make([]*model.Channel, 0, 3)
	keys := make([]string, 0, 3)
	for i := 0; i < 3; i++ {
		ch := createKimiCodeTestChannel(t, strings.Repeat("s", i+1), &KimiCodeOAuthKey{
			AccessToken:  "old-shared-at",
			RefreshToken: "shared-rt",
			TokenType:    "Bearer",
			ExpiresAt:    now.Unix() + 100,
			ExpiresIn:    900,
			Region:       "cn",
			DeviceID:     "device-shared",
		})
		channels = append(channels, ch)
		keys = append(keys, ch.Key)
	}

	// 同组内原本已标记 auth_required 的渠道在共享刷新成功时也会被组事务一并治愈。
	authHealCh := createKimiCodeTestChannel(t, "auth-heal-sibling", &KimiCodeOAuthKey{
		AccessToken:  "old-heal-at",
		RefreshToken: "shared-rt",
		TokenType:    "Bearer",
		ExpiresAt:    now.Unix() + 50,
		ExpiresIn:    900,
		Region:       "cn",
		AuthRequired: true,
	})
	otherCh := createKimiCodeTestChannel(t, "other-group", &KimiCodeOAuthKey{
		AccessToken:  "other-at",
		RefreshToken: "other-rt",
		TokenType:    "Bearer",
		ExpiresAt:    now.Unix() + 10,
		ExpiresIn:    900,
		Region:       "cn",
	})
	otherKeyBefore := otherCh.Key

	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make([]error, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			target := idx % 3
			key, _, err := EnsureFreshKimiCodeChannelCredential(context.Background(), channels[target].Id, keys[target])
			if err == nil && key.AccessToken != "new-shared-at" {
				err = errors.New("unexpected access token from ensure fresh")
			}
			errs[idx] = err
		}(i)
	}
	close(start)
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("goroutine %d failed: %v", i, err)
		}
	}
	if got := refreshCalls.Load(); got != 1 {
		t.Fatalf("expected upstream refresh called once, got %d", got)
	}
	for _, ch := range channels {
		_, dbKey := loadKimiCodeTestChannelKey(t, ch.Id)
		if dbKey.AccessToken != "new-shared-at" || dbKey.RefreshToken != "rotated-shared-rt" || dbKey.AuthRequired {
			t.Fatalf("channel %d DB key not rotated atomically: %+v", ch.Id, dbKey)
		}
	}
	_, healedKey := loadKimiCodeTestChannelKey(t, authHealCh.Id)
	if healedKey.AuthRequired || healedKey.AccessToken != "new-shared-at" || healedKey.RefreshToken != "rotated-shared-rt" {
		t.Fatalf("auth_required sibling should be healed by group refresh: %+v", healedKey)
	}
	_, otherAfter, _ := func() (*model.Channel, *KimiCodeOAuthKey, error) {
		ch, err := model.GetChannelById(otherCh.Id, true)
		if err != nil {
			return nil, nil, err
		}
		k, err := ParseKimiCodeOAuthKey(ch.Key)
		return ch, k, err
	}()
	if otherAfter == nil || otherAfter.AccessToken != "other-at" {
		t.Fatalf("unrelated channel changed: %+v", otherAfter)
	}
	if gotOtherCh, err := model.GetChannelById(otherCh.Id, true); err != nil || gotOtherCh.Key != otherKeyBefore {
		t.Fatalf("unrelated channel raw key changed: %v", err)
	}

	// 零网络快路径：刚刷新的 key 在阈值内不再打上游。
	refreshCalls.Store(0)
	if _, _, err := EnsureFreshKimiCodeChannelCredential(context.Background(), channels[0].Id, channels[0].Key); err != nil {
		t.Fatalf("fresh ensure failed: %v", err)
	}
	if refreshCalls.Load() != 0 {
		t.Fatalf("fresh token should skip upstream refresh, got %d calls", refreshCalls.Load())
	}
}

func TestKimiCodeCredentialInvalidGrantMarksGroup(t *testing.T) {
	cleanKimiCodeTestChannels(t)
	var refreshCalls atomic.Int32
	withKimiCodeTestOAuthServer(t, func(w http.ResponseWriter, r *http.Request) {
		refreshCalls.Add(1)
		writeKimiCodeTestJSON(t, w, http.StatusBadRequest, map[string]any{"error": "invalid_grant"})
	})

	now := time.Now()
	var ids []int
	for i := 0; i < 2; i++ {
		ch := createKimiCodeTestChannel(t, "shared-invalid-"+string(rune('a'+i)), &KimiCodeOAuthKey{
			AccessToken:  "at-before",
			RefreshToken: "rt-dead",
			ExpiresAt:    now.Unix() + 50,
			ExpiresIn:    900,
			Region:       "cn",
		})
		ids = append(ids, ch.Id)
	}
	_, _, err := EnsureFreshKimiCodeChannelCredential(context.Background(), ids[0], "")
	if !errors.Is(err, ErrKimiCodeAuthRequired) {
		t.Fatalf("expected ErrKimiCodeAuthRequired, got %v", err)
	}
	if refreshCalls.Load() != 1 {
		t.Fatalf("invalid_grant should not retry, calls=%d", refreshCalls.Load())
	}
	for _, id := range ids {
		_, key := loadKimiCodeTestChannelKey(t, id)
		if !key.AuthRequired || key.RefreshToken != "rt-dead" || key.AccessToken != "at-before" {
			t.Fatalf("channel %d expected auth_required=true with original tokens kept: %+v", id, key)
		}
	}

	// 已标记 AuthRequired 后请求路径直接失败，不再打上游刷新。
	for _, id := range ids {
		if _, _, err := EnsureFreshKimiCodeChannelCredential(context.Background(), id, ""); !errors.Is(err, ErrKimiCodeAuthRequired) {
			t.Fatalf("channel %d expected cached AuthRequired error, got %v", id, err)
		}
	}
	if refreshCalls.Load() != 1 {
		t.Fatalf("AuthRequired channels must not hit upstream again, calls=%d", refreshCalls.Load())
	}
}

func TestKimiCodeCredentialInvalidGrantRecoversRotatedDB(t *testing.T) {
	cleanKimiCodeTestChannels(t)
	now := time.Now()
	ch := createKimiCodeTestChannel(t, "rotated-elsewhere", &KimiCodeOAuthKey{
		AccessToken:  "old-at",
		RefreshToken: "rt-before-other-instance",
		ExpiresAt:    now.Unix() + 50,
		ExpiresIn:    900,
		Region:       "cn",
	})

	var calls atomic.Int32
	withKimiCodeTestOAuthServer(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		// 模拟另一个实例在本实例刷新途中已完成轮换并写入 DB。
		otherKey := &KimiCodeOAuthKey{
			AccessToken:  "other-instance-at",
			RefreshToken: "rt-after-other-instance",
			ExpiresAt:    time.Now().Unix() + 900,
			ExpiresIn:    900,
			Region:       "cn",
		}
		encoded, err := otherKey.Marshal()
		if err != nil {
			t.Errorf("marshal other key: %v", err)
		}
		if err := model.DB.Model(&model.Channel{}).Where("id = ?", ch.Id).Update("key", encoded).Error; err != nil {
			t.Errorf("update rotated key in DB: %v", err)
		}
		writeKimiCodeTestJSON(t, w, http.StatusBadRequest, map[string]any{"error": "invalid_grant"})
	})

	got, _, err := EnsureFreshKimiCodeChannelCredential(context.Background(), ch.Id, ch.Key)
	if err != nil {
		t.Fatalf("expected recovery from rotated DB key, got %v", err)
	}
	if got.AccessToken != "other-instance-at" || calls.Load() != 1 {
		t.Fatalf("expected recovered access token, got %+v (calls=%d)", got, calls.Load())
	}
	_, dbKey := loadKimiCodeTestChannelKey(t, ch.Id)
	if dbKey.AuthRequired {
		t.Fatalf("recovered channel must not be marked auth_required")
	}
}

func TestKimiCodeCredentialFallbackAndMissingRefreshToken(t *testing.T) {
	cleanKimiCodeTestChannels(t)
	// 先拿到一个不可连接的本地端口地址作为 OAuth host，制造真实网络连接失败。
	closedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	closedURL := closedSrv.URL
	closedSrv.Close()

	prevOverride := kimiCodeOAuthHostOverrideForTest
	prevBackoff := kimiCodeRefreshBackoff
	kimiCodeOAuthHostOverrideForTest = closedURL
	kimiCodeRefreshBackoff = func(int) time.Duration { return 0 }
	t.Cleanup(func() {
		kimiCodeOAuthHostOverrideForTest = prevOverride
		kimiCodeRefreshBackoff = prevBackoff
	})

	now := time.Now()
	ch := createKimiCodeTestChannel(t, "network-fallback", &KimiCodeOAuthKey{
		AccessToken:  "still-valid-at",
		RefreshToken: "rt-net",
		ExpiresAt:    now.Unix() + 120, // 在刷新阈值内，但仍比 30s 安全余量多
		ExpiresIn:    900,
		Region:       "cn",
	})
	got, _, err := EnsureFreshKimiCodeChannelCredential(context.Background(), ch.Id, ch.Key)
	if err != nil || got.AccessToken != "still-valid-at" {
		t.Fatalf("network failure should fall back to unexpired token: key=%+v err=%v", got, err)
	}

	// 已过期 access_token 不允许回退，直接报错。
	expiredCh := createKimiCodeTestChannel(t, "network-expired", &KimiCodeOAuthKey{
		AccessToken:  "expired-at",
		RefreshToken: "rt-net-expired",
		ExpiresAt:    now.Unix() - 10,
		ExpiresIn:    900,
		Region:       "cn",
	})
	if _, _, err := EnsureFreshKimiCodeChannelCredential(context.Background(), expiredCh.Id, expiredCh.Key); err == nil {
		t.Fatalf("expired access token must return error on network failure")
	}

	// 200 但缺 refresh_token：属于临时异常而非凭证失效，不覆盖原凭证、不标 auth_required。
	withKimiCodeTestOAuthServer(t, func(w http.ResponseWriter, r *http.Request) {
		writeKimiCodeTestJSON(t, w, http.StatusOK, map[string]any{"access_token": "partial-at", "expires_in": 900})
	})
	partialCh := createKimiCodeTestChannel(t, "missing-refresh", &KimiCodeOAuthKey{
		AccessToken:  "orig-at",
		RefreshToken: "rt-orig",
		ExpiresAt:    now.Unix() + 120,
		ExpiresIn:    900,
		Region:       "cn",
	})
	fallbackKey, _, err := EnsureFreshKimiCodeChannelCredential(context.Background(), partialCh.Id, partialCh.Key)
	if err != nil || fallbackKey.AccessToken != "orig-at" {
		t.Fatalf("missing refresh_token should fall back to unexpired access token: %+v err=%v", fallbackKey, err)
	}
	_, dbKey := loadKimiCodeTestChannelKey(t, partialCh.Id)
	if dbKey.AuthRequired || dbKey.RefreshToken != "rt-orig" {
		t.Fatalf("missing refresh_token must not mark auth_required or overwrite token: %+v", dbKey)
	}
}

func TestKimiCodeAutoRefreshTaskDedupesGroup(t *testing.T) {
	cleanKimiCodeTestChannels(t)
	var calls atomic.Int32
	withKimiCodeTestOAuthServer(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		writeKimiCodeTestJSON(t, w, http.StatusOK, map[string]any{
			"access_token": "task-at", "refresh_token": "rt-task-rotated", "expires_in": 3600,
		})
	})
	now := time.Now()
	for i := 0; i < 2; i++ {
		createKimiCodeTestChannel(t, "task-shared", &KimiCodeOAuthKey{
			AccessToken:  "task-old-at",
			RefreshToken: "rt-task-shared",
			ExpiresAt:    now.Unix() + 100,
			ExpiresIn:    900,
			Region:       "cn",
		})
	}
	// 不需要刷新的渠道不触发上游。
	createKimiCodeTestChannel(t, "task-fresh", &KimiCodeOAuthKey{
		AccessToken:  "task-fresh-at",
		RefreshToken: "rt-task-fresh",
		ExpiresAt:    now.Unix() + 3600,
		ExpiresIn:    3600,
		Region:       "cn",
	})
	// auth_required 的渠道不触发上游。
	authCh := createKimiCodeTestChannel(t, "task-authreq", &KimiCodeOAuthKey{
		AccessToken:  "authreq-at",
		RefreshToken: "rt-task-authreq",
		ExpiresAt:    now.Unix() + 100,
		ExpiresIn:    900,
		Region:       "cn",
		AuthRequired: true,
	})
	_ = authCh

	runKimiCodeCredentialAutoRefreshOnce()
	if calls.Load() != 1 {
		t.Fatalf("expected deduplicated single upstream refresh, got %d", calls.Load())
	}

	calls.Store(0)
	runKimiCodeCredentialAutoRefreshOnce()
	if calls.Load() != 0 {
		t.Fatalf("second round after rotation should refresh nothing, got %d calls", calls.Load())
	}
}

func TestFetchKimiCodeModelsEndpoint(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/coding/v1/models" || r.Header.Get("Authorization") != "Bearer model-at" {
			t.Errorf("unexpected models request: %s %s auth=%q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
		}
		if r.Header.Get("User-Agent") != constant.KimiCodeUserAgent {
			t.Errorf("unexpected UA: %s", r.Header.Get("User-Agent"))
		}
		if r.URL.Query().Get("fail") == "1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		writeKimiCodeTestJSON(t, w, http.StatusOK, map[string]any{
			"data": []map[string]any{{"id": "k3.2-flash"}, {"id": "k3"}, {"id": "k3"}, {"id": ""}},
		})
	}))
	defer srv.Close()

	models, err := FetchKimiCodeModels(context.Background(), "", srv.URL+"/coding/v1", "model-at")
	if err != nil || len(models) != 2 || models[0] != "k3.2-flash" || models[1] != "k3" {
		t.Fatalf("FetchKimiCodeModels = %v, err=%v", models, err)
	}
}

func TestKimiCodeCredentialInvalidGrantDoesNotUseOtherChannelReauth(t *testing.T) {
	cleanKimiCodeTestChannels(t)
	withKimiCodeTestOAuthServer(t, func(w http.ResponseWriter, r *http.Request) {
		writeKimiCodeTestJSON(t, w, http.StatusBadRequest, map[string]any{"error": "invalid_grant"})
	})

	now := time.Now()
	sharedRT := "rt-shared-dead"
	chA := createKimiCodeTestChannel(t, "kimi-dead-a", &KimiCodeOAuthKey{
		AccessToken:  "at-a-dead",
		RefreshToken: sharedRT,
		ExpiresAt:    now.Unix() + 30,
		ExpiresIn:    900,
		Region:       "cn",
	})
	chC := createKimiCodeTestChannel(t, "kimi-dead-c", &KimiCodeOAuthKey{
		AccessToken:  "at-c-dead",
		RefreshToken: sharedRT,
		ExpiresAt:    now.Unix() + 30,
		ExpiresIn:    900,
		Region:       "cn",
	})
	// 渠道 B 曾经共享同一 refresh_token，但刚通过重新 OAuth 换成了全新授权。
	chB := createKimiCodeTestChannel(t, "kimi-reauthed-b", &KimiCodeOAuthKey{
		AccessToken:  "at-b-reauthed",
		RefreshToken: "rt-b-brand-new",
		ExpiresAt:    now.Unix() + 30,
		ExpiresIn:    900,
		Region:       "cn",
	})

	_, _, err := EnsureFreshKimiCodeChannelCredential(context.Background(), chA.Id, chA.Key)
	if !errors.Is(err, ErrKimiCodeAuthRequired) {
		t.Fatalf("expected ErrKimiCodeAuthRequired, got %v", err)
	}

	_, keyA := loadKimiCodeTestChannelKey(t, chA.Id)
	_, keyC := loadKimiCodeTestChannelKey(t, chC.Id)
	_, keyB := loadKimiCodeTestChannelKey(t, chB.Id)
	if !keyA.AuthRequired || !keyC.AuthRequired {
		t.Fatalf("channels still holding dead refresh_token must be marked auth_required: A=%+v C=%+v", keyA, keyC)
	}
	if keyB.AuthRequired || keyB.RefreshToken != "rt-b-brand-new" || keyB.AccessToken != "at-b-reauthed" {
		t.Fatalf("reauthorized channel B must stay untouched: %+v", keyB)
	}
}

func TestKimiCodeParseKeyJWTExpiryFallback(t *testing.T) {
	payload, err := common.Marshal(map[string]any{"exp": 1799000000, "user_id": "u-test"})
	if err != nil {
		t.Fatal(err)
	}
	jwtToken := "eyJhbGciOiJub25lIn0." + base64.RawURLEncoding.EncodeToString(payload) + ".sig"
	rawJWT, err := common.Marshal(map[string]any{"access_token": jwtToken, "refresh_token": "rt-jwt"})
	if err != nil {
		t.Fatal(err)
	}
	key, err := ParseKimiCodeOAuthKey(string(rawJWT))
	if err != nil || key.ExpiresAt != 1799000000 {
		t.Fatalf("expected expires_at from JWT exp, got key=%+v err=%v", key, err)
	}

	rawOpaque, _ := common.Marshal(map[string]any{"access_token": "opaque-token", "refresh_token": "rt-opaque"})
	keyOpaque, err := ParseKimiCodeOAuthKey(string(rawOpaque))
	if err != nil || keyOpaque.ExpiresAt != 0 {
		t.Fatalf("non-JWT token without expires_at must keep 0: key=%+v err=%v", keyOpaque, err)
	}
}

func TestKimiCodeEnsureFreshFastPathAvoidsDB(t *testing.T) {
	now := time.Now()
	fresh := &KimiCodeOAuthKey{
		AccessToken:  "at-fresh-hot-path",
		RefreshToken: "rt-hot-path",
		ExpiresAt:    now.Unix() + 3600,
		ExpiresIn:    900,
		Region:       "cn",
	}
	raw, err := fresh.Marshal()
	if err != nil {
		t.Fatal(err)
	}

	prevDB := model.DB
	model.DB = nil
	t.Cleanup(func() { model.DB = prevDB })

	got, _, err := EnsureFreshKimiCodeChannelCredential(context.Background(), 987654, raw)
	if err != nil || got == nil || got.AccessToken != fresh.AccessToken {
		t.Fatalf("fresh token fast path should not touch DB: got=%+v err=%v", got, err)
	}
}
