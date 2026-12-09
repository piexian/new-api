package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
)

func withMiniMaxCodeOAuthTestServer(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(handler)
	previousOrigin := miniMaxCodeOAuthOrigin
	miniMaxCodeOAuthOrigin = func(string) string { return server.URL }
	t.Cleanup(func() {
		miniMaxCodeOAuthOrigin = previousOrigin
		server.Close()
	})
	return server
}

func writeMiniMaxCodeOAuthTestJSON(t *testing.T, w http.ResponseWriter, status int, payload any) {
	t.Helper()
	raw, err := common.Marshal(payload)
	if err != nil {
		t.Errorf("marshal oauth response: %v", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if _, err := w.Write(raw); err != nil {
		t.Errorf("write oauth response: %v", err)
	}
}

func TestStartMiniMaxCodeDeviceFlowPrefersCompleteURL(t *testing.T) {
	withMiniMaxCodeOAuthTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != minimaxCodeDeviceCodePath {
			t.Errorf("path = %q", r.URL.Path)
		}
		writeMiniMaxCodeOAuthTestJSON(t, w, http.StatusOK, map[string]any{
			"user_code":                 "actual-code",
			"device_code":               "device-code",
			"verification_uri":          "https://account.example/verify",
			"verification_uri_complete": "https://account.example/complete?client_id=server-client&user_code=server-code&client_surface=mobile&client_surface=duplicate&keep=one#approve",
			"expires_in":                600,
			"interval":                  2,
		})
	})

	flow, result, err := StartMiniMaxCodeDeviceFlow(context.Background(), "", "cn")
	if err != nil {
		t.Fatalf("start device flow: %v", err)
	}
	if flow.DeviceCode != "device-code" || result.VerificationURL != "https://account.example/verify" {
		t.Fatalf("unexpected base flow: %+v", result)
	}
	completeURL, err := url.Parse(result.VerificationURLComplete)
	if err != nil {
		t.Fatalf("parse complete url: %v", err)
	}
	if completeURL.Path != "/complete" || completeURL.Fragment != "approve" {
		t.Fatalf("server complete url was not preferred: %q", result.VerificationURLComplete)
	}
	query := completeURL.Query()
	if got := query.Get("client_id"); got != "server-client" {
		t.Fatalf("client_id = %q", got)
	}
	if got := query.Get("user_code"); got != "server-code" {
		t.Fatalf("user_code = %q", got)
	}
	if got := query["client_surface"]; len(got) != 1 || got[0] != "desktop" {
		t.Fatalf("client_surface = %#v", got)
	}
	if got := query["download_source"]; len(got) != 1 || got[0] != "default" {
		t.Fatalf("download_source = %#v", got)
	}
	if query.Get("keep") != "one" {
		t.Fatalf("existing query was not preserved: %q", completeURL.RawQuery)
	}
}

func TestStartMiniMaxCodeDeviceFlowLegacyURLFallback(t *testing.T) {
	const baseURL = "https://account.example/legacy?client_id=old&client_id=older&user_code=old&keep=a%20b#fragment"
	withMiniMaxCodeOAuthTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		writeMiniMaxCodeOAuthTestJSON(t, w, http.StatusOK, map[string]any{
			"user_code":        "actual-code",
			"device_code":      "device-code",
			"verification_uri": baseURL,
			"expires_in":       600,
		})
	})

	_, result, err := StartMiniMaxCodeDeviceFlow(context.Background(), "", "cn")
	if err != nil {
		t.Fatalf("start device flow: %v", err)
	}
	if result.VerificationURL != baseURL {
		t.Fatalf("base url changed: %q", result.VerificationURL)
	}
	completeURL, err := url.Parse(result.VerificationURLComplete)
	if err != nil {
		t.Fatalf("parse complete url: %v", err)
	}
	query := completeURL.Query()
	if got := query["client_id"]; len(got) != 1 || got[0] != MiniMaxCodeOAuthClientID {
		t.Fatalf("client_id = %#v", got)
	}
	if got := query["user_code"]; len(got) != 1 || got[0] != "actual-code" {
		t.Fatalf("user_code = %#v", got)
	}
	if got := query["client_surface"]; len(got) != 1 || got[0] != "desktop" {
		t.Fatalf("client_surface = %#v", got)
	}
	if got := query["download_source"]; len(got) != 1 || got[0] != "default" {
		t.Fatalf("download_source = %#v", got)
	}
	if query.Get("keep") != "a b" || completeURL.Fragment != "fragment" {
		t.Fatalf("legacy url components were not preserved: %q", result.VerificationURLComplete)
	}
}

func TestPollMiniMaxCodeDeviceFlowStatuses(t *testing.T) {
	testCases := []struct {
		name             string
		httpStatus       int
		payload          map[string]any
		wantStatus       string
		wantIntervalMs   int64
		wantFlowInterval time.Duration
	}{
		{name: "200 pending", httpStatus: http.StatusOK, payload: map[string]any{"status": "pending", "interval_ms": 6000}, wantStatus: "pending", wantIntervalMs: 6000, wantFlowInterval: 6 * time.Second},
		{name: "200 slow down", httpStatus: http.StatusOK, payload: map[string]any{"status": "slow_down", "interval_ms": 11000}, wantStatus: "pending", wantIntervalMs: 11000, wantFlowInterval: 11 * time.Second},
		{name: "200 denied", httpStatus: http.StatusOK, payload: map[string]any{"status": "denied"}, wantStatus: "denied"},
		{name: "200 access denied", httpStatus: http.StatusOK, payload: map[string]any{"status": "access_denied"}, wantStatus: "denied"},
		{name: "200 expired", httpStatus: http.StatusOK, payload: map[string]any{"status": "expired"}, wantStatus: "expired"},
		{name: "200 expired token", httpStatus: http.StatusOK, payload: map[string]any{"status": "expired_token"}, wantStatus: "expired"},
		{name: "oauth pending", httpStatus: http.StatusOK, payload: map[string]any{"error": "authorization_pending"}, wantStatus: "pending", wantIntervalMs: 5000, wantFlowInterval: 5 * time.Second},
		{name: "oauth slow down", httpStatus: http.StatusBadRequest, payload: map[string]any{"error": "slow_down", "interval_ms": 15000}, wantStatus: "pending", wantIntervalMs: 15000, wantFlowInterval: 15 * time.Second},
		{name: "oauth slow down default increment", httpStatus: http.StatusBadRequest, payload: map[string]any{"error": "slow_down"}, wantStatus: "pending", wantIntervalMs: 10000, wantFlowInterval: 10 * time.Second},
		{name: "oauth access denied", httpStatus: http.StatusOK, payload: map[string]any{"error": "access_denied"}, wantStatus: "denied"},
		{name: "oauth denied", httpStatus: http.StatusBadRequest, payload: map[string]any{"error": "denied"}, wantStatus: "denied"},
		{name: "oauth expired", httpStatus: http.StatusOK, payload: map[string]any{"error": "expired"}, wantStatus: "expired"},
		{name: "oauth expired token", httpStatus: http.StatusBadRequest, payload: map[string]any{"error": "expired_token"}, wantStatus: "expired"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			withMiniMaxCodeOAuthTestServer(t, func(w http.ResponseWriter, r *http.Request) {
				if err := r.ParseForm(); err != nil {
					t.Errorf("parse poll form: %v", err)
				}
				if r.Form.Get("grant_type") != minimaxCodeDeviceGrantType || r.Form.Get("device_code") != "device-code" {
					t.Errorf("unexpected poll form: %#v", r.Form)
				}
				writeMiniMaxCodeOAuthTestJSON(t, w, testCase.httpStatus, testCase.payload)
			})
			flow := &MiniMaxCodeDeviceFlow{
				DeviceCode: "device-code",
				Verifier:   "verifier",
				Interval:   5 * time.Second,
				ExpiresAt:  time.Now().Add(time.Hour),
			}
			result, err := PollMiniMaxCodeDeviceFlow(context.Background(), "", "cn", flow)
			if err != nil {
				t.Fatalf("poll device flow: %v", err)
			}
			if result.Status != testCase.wantStatus || result.IntervalMs != testCase.wantIntervalMs {
				t.Fatalf("poll result = %+v, want status=%q interval=%d", result, testCase.wantStatus, testCase.wantIntervalMs)
			}
			if testCase.wantFlowInterval > 0 && flow.Interval != testCase.wantFlowInterval {
				t.Fatalf("flow interval = %s, want %s", flow.Interval, testCase.wantFlowInterval)
			}
		})
	}
}
