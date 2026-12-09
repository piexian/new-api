package service

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
)

func newMiniMaxCodeRefreshTestKey(region, refreshToken, name string) *MiniMaxCodeOAuthKey {
	return &MiniMaxCodeOAuthKey{
		AccessToken:  "access-" + name,
		RefreshToken: refreshToken,
		TokenType:    "Bearer",
		Scope:        "scope-" + name,
		Subject:      "subject-" + name,
		AccountID:    "account-" + name,
		Email:        name + "@example.test",
		UserName:     "user-" + name,
		Region:       region,
		GroupID:      "group-" + name,
		UserID:       "user-id-" + name,
		LastRefresh:  "2026-01-01T00:00:00Z",
		Expired:      time.Now().Add(-time.Hour).UTC().Format(time.RFC3339),
		Type:         "minimax_code",
	}
}

func createMiniMaxCodeRefreshTestChannel(t *testing.T, name string, oauthKey *MiniMaxCodeOAuthKey, multiKey bool) *model.Channel {
	t.Helper()
	encoded, err := oauthKey.Marshal()
	if err != nil {
		t.Fatalf("marshal channel key: %v", err)
	}
	ch := &model.Channel{
		Type:        constant.ChannelTypeMiniMaxCode,
		Name:        name,
		Key:         encoded,
		Status:      common.ChannelStatusEnabled,
		ChannelInfo: model.ChannelInfo{IsMultiKey: multiKey},
	}
	if err := model.DB.Create(ch).Error; err != nil {
		t.Fatalf("create channel: %v", err)
	}
	t.Cleanup(func() {
		if err := model.DB.Delete(&model.Channel{}, ch.Id).Error; err != nil {
			t.Errorf("delete channel %d: %v", ch.Id, err)
		}
	})
	return ch
}

func loadMiniMaxCodeRefreshTestKey(t *testing.T, channelID int) (*model.Channel, *MiniMaxCodeOAuthKey) {
	t.Helper()
	ch, err := model.GetChannelById(channelID, true)
	if err != nil {
		t.Fatalf("load channel %d: %v", channelID, err)
	}
	oauthKey, err := ParseMiniMaxCodeOAuthKey(ch.Key)
	if err != nil {
		t.Fatalf("parse channel %d key: %v", channelID, err)
	}
	return ch, oauthKey
}

func miniMaxCodeRefreshTestAccessToken(t *testing.T, subject, accountID, scope string) string {
	t.Helper()
	payload, err := common.Marshal(map[string]any{"sub": subject, "account_id": accountID, "scope": scope})
	if err != nil {
		t.Fatalf("marshal access token claims: %v", err)
	}
	return base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none"}`)) + "." +
		base64.RawURLEncoding.EncodeToString(payload) + ".signature"
}

func assertMiniMaxCodeRefreshTestMetadata(t *testing.T, got, want *MiniMaxCodeOAuthKey) {
	t.Helper()
	if got.Region != want.Region || got.GroupID != want.GroupID || got.UserID != want.UserID ||
		got.UserName != want.UserName || got.Email != want.Email {
		t.Fatalf("channel metadata changed: got %+v, want region=%q group=%q user=%q", got, want.Region, want.GroupID, want.UserID)
	}
}

func TestMiniMaxCodeCredentialRefreshPropagatesAuthorizationGroup(t *testing.T) {
	const (
		oldRefreshToken = "propagate-old"
		newRefreshToken = "propagate-new"
	)
	firstKey := newMiniMaxCodeRefreshTestKey("global", oldRefreshToken, "first")
	secondKey := newMiniMaxCodeRefreshTestKey("io", oldRefreshToken, "second")
	secondKey.AuthRequired = true
	secondKey.Type = ""
	otherKey := newMiniMaxCodeRefreshTestKey("global", "other-refresh", "other")
	cnKey := newMiniMaxCodeRefreshTestKey("cn", oldRefreshToken, "cn")
	multiKey := newMiniMaxCodeRefreshTestKey("global", oldRefreshToken, "multi")
	first := createMiniMaxCodeRefreshTestChannel(t, "first", firstKey, false)
	second := createMiniMaxCodeRefreshTestChannel(t, "second", secondKey, false)
	other := createMiniMaxCodeRefreshTestChannel(t, "other", otherKey, false)
	cn := createMiniMaxCodeRefreshTestChannel(t, "cn", cnKey, false)
	multi := createMiniMaxCodeRefreshTestChannel(t, "multi", multiKey, true)

	accessToken := miniMaxCodeRefreshTestAccessToken(t, "shared-subject", "shared-account", MiniMaxCodeOAuthScope)
	var calls atomic.Int32
	withMiniMaxCodeOAuthTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse refresh form: %v", err)
		}
		if r.Form.Get("grant_type") != "refresh_token" || r.Form.Get("refresh_token") != oldRefreshToken ||
			r.Form.Get("client_id") != MiniMaxCodeOAuthClientID || r.Form.Get("scope") != MiniMaxCodeOAuthScope ||
			r.Form.Get("audience") != MiniMaxCodeOAuthAudience {
			t.Errorf("refresh form parameters changed")
		}
		writeMiniMaxCodeOAuthTestJSON(t, w, http.StatusOK, map[string]any{
			"access_token":  accessToken,
			"refresh_token": newRefreshToken,
			"token_type":    "Bearer",
			"scope":         MiniMaxCodeOAuthScope,
			"expires_in":    3600,
		})
	})

	returnedKey, returnedChannel, err := RefreshMiniMaxCodeChannelCredential(context.Background(), first.Id, MiniMaxCodeCredentialRefreshOptions{})
	if err != nil {
		t.Fatalf("refresh credential: %v", err)
	}
	if returnedChannel.Id != first.Id || returnedKey.RefreshToken != newRefreshToken {
		t.Fatalf("unexpected caller result: channel=%d key=%+v", returnedChannel.Id, returnedKey)
	}

	_, storedFirst := loadMiniMaxCodeRefreshTestKey(t, first.Id)
	_, storedSecond := loadMiniMaxCodeRefreshTestKey(t, second.Id)
	for channelID, key := range map[int]*MiniMaxCodeOAuthKey{first.Id: storedFirst, second.Id: storedSecond} {
		if key.AccessToken != accessToken || key.RefreshToken != newRefreshToken || key.Scope != MiniMaxCodeOAuthScope ||
			key.Subject != "shared-subject" || key.AccountID != "shared-account" {
			t.Fatalf("channel %d did not receive the rotated grant: %+v", channelID, key)
		}
		if key.AuthRequired || key.LastRefresh == "2026-01-01T00:00:00Z" || key.Expired == "" {
			t.Fatalf("channel %d refresh state was not updated: %+v", channelID, key)
		}
	}
	if storedFirst.LastRefresh != storedSecond.LastRefresh || storedFirst.Expired != storedSecond.Expired {
		t.Fatalf("authorization group timestamps differ")
	}
	if storedSecond.Type != "minimax_code" {
		t.Fatalf("credential type was not restored: %q", storedSecond.Type)
	}
	assertMiniMaxCodeRefreshTestMetadata(t, storedFirst, firstKey)
	assertMiniMaxCodeRefreshTestMetadata(t, storedSecond, secondKey)

	_, storedOther := loadMiniMaxCodeRefreshTestKey(t, other.Id)
	_, storedCN := loadMiniMaxCodeRefreshTestKey(t, cn.Id)
	_, storedMulti := loadMiniMaxCodeRefreshTestKey(t, multi.Id)
	if storedOther.RefreshToken != otherKey.RefreshToken || storedOther.AccessToken != otherKey.AccessToken {
		t.Fatalf("different credentials were overwritten: %+v", storedOther)
	}
	if storedCN.RefreshToken != oldRefreshToken || storedCN.AccessToken != cnKey.AccessToken {
		t.Fatalf("different region was overwritten: %+v", storedCN)
	}
	if storedMulti.RefreshToken != oldRefreshToken || storedMulti.AccessToken != multiKey.AccessToken {
		t.Fatalf("multi-key channel was overwritten: %+v", storedMulti)
	}
	if calls.Load() != 1 {
		t.Fatalf("upstream calls = %d, want 1", calls.Load())
	}
}

func TestMiniMaxCodeCredentialRefreshDoesNotOverwriteChangedChannel(t *testing.T) {
	const oldRefreshToken = "changed-old"
	first := createMiniMaxCodeRefreshTestChannel(t, "changed-first", newMiniMaxCodeRefreshTestKey("global", oldRefreshToken, "changed-first"), false)
	second := createMiniMaxCodeRefreshTestChannel(t, "changed-second", newMiniMaxCodeRefreshTestKey("global", oldRefreshToken, "changed-second"), false)

	started := make(chan struct{})
	release := make(chan struct{})
	var startOnce sync.Once
	var releaseOnce sync.Once
	releaseUpstream := func() { releaseOnce.Do(func() { close(release) }) }
	var calls atomic.Int32
	withMiniMaxCodeOAuthTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		startOnce.Do(func() { close(started) })
		<-release
		writeMiniMaxCodeOAuthTestJSON(t, w, http.StatusOK, map[string]any{
			"access_token":  "changed-new-access",
			"refresh_token": "changed-new-refresh",
			"token_type":    "Bearer",
			"expires_in":    3600,
		})
	})
	t.Cleanup(releaseUpstream)

	done := make(chan error, 1)
	go func() {
		_, _, err := RefreshMiniMaxCodeChannelCredential(context.Background(), first.Id, MiniMaxCodeCredentialRefreshOptions{})
		done <- err
	}()
	<-started

	replacement := newMiniMaxCodeRefreshTestKey("global", "replacement-refresh", "replacement")
	replacementRaw, err := replacement.Marshal()
	if err != nil {
		t.Fatalf("marshal replacement: %v", err)
	}
	updated, err := model.UpdateSingleChannelKey(second.Id, replacementRaw)
	if err != nil || !updated {
		t.Fatalf("replace second channel credential: updated=%v err=%v", updated, err)
	}
	releaseUpstream()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("refresh credential: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("refresh did not finish")
	}

	_, storedFirst := loadMiniMaxCodeRefreshTestKey(t, first.Id)
	_, storedSecond := loadMiniMaxCodeRefreshTestKey(t, second.Id)
	if storedFirst.RefreshToken != "changed-new-refresh" {
		t.Fatalf("source channel was not refreshed: %+v", storedFirst)
	}
	if storedSecond.RefreshToken != replacement.RefreshToken || storedSecond.AccessToken != replacement.AccessToken {
		t.Fatalf("changed channel was overwritten: %+v", storedSecond)
	}
	assertMiniMaxCodeRefreshTestMetadata(t, storedSecond, replacement)
	if calls.Load() != 1 {
		t.Fatalf("upstream calls = %d, want 1", calls.Load())
	}
}

func TestMiniMaxCodeCredentialRefreshConcurrentCallersShareOneUpstream(t *testing.T) {
	const (
		oldRefreshToken   = "concurrent-old"
		firstRotatedToken = "concurrent-new-1"
		secondRotateToken = "concurrent-new-2"
	)
	firstKey := newMiniMaxCodeRefreshTestKey("global", oldRefreshToken, "concurrent-first")
	secondKey := newMiniMaxCodeRefreshTestKey("io", oldRefreshToken, "concurrent-second")
	first := createMiniMaxCodeRefreshTestChannel(t, "concurrent-first", firstKey, false)
	second := createMiniMaxCodeRefreshTestChannel(t, "concurrent-second", secondKey, false)

	entered := make(chan struct{})
	release := make(chan struct{})
	var enterOnce sync.Once
	var releaseOnce sync.Once
	releaseUpstream := func() { releaseOnce.Do(func() { close(release) }) }
	var calls atomic.Int32
	var receivedMu sync.Mutex
	var receivedTokens []string
	withMiniMaxCodeOAuthTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse refresh form: %v", err)
		}
		refreshToken := r.Form.Get("refresh_token")
		receivedMu.Lock()
		receivedTokens = append(receivedTokens, refreshToken)
		receivedMu.Unlock()
		if calls.Add(1) == 1 {
			enterOnce.Do(func() { close(entered) })
		}
		<-release
		switch refreshToken {
		case oldRefreshToken:
			writeMiniMaxCodeOAuthTestJSON(t, w, http.StatusOK, map[string]any{
				"access_token": "concurrent-access-1", "refresh_token": firstRotatedToken, "token_type": "Bearer", "expires_in": 3600,
			})
		case firstRotatedToken:
			writeMiniMaxCodeOAuthTestJSON(t, w, http.StatusOK, map[string]any{
				"access_token": "concurrent-access-2", "refresh_token": secondRotateToken, "token_type": "Bearer", "expires_in": 3600,
			})
		default:
			writeMiniMaxCodeOAuthTestJSON(t, w, http.StatusBadRequest, map[string]any{"error": "invalid_request"})
		}
	})
	t.Cleanup(releaseUpstream)

	type refreshResult struct {
		channelID int
		key       *MiniMaxCodeOAuthKey
		channel   *model.Channel
		err       error
	}
	results := make(chan refreshResult, 2)
	callRefresh := func(channelID int) {
		key, channel, err := RefreshMiniMaxCodeChannelCredential(context.Background(), channelID, MiniMaxCodeCredentialRefreshOptions{})
		results <- refreshResult{channelID: channelID, key: key, channel: channel, err: err}
	}
	go callRefresh(first.Id)
	<-entered
	go callRefresh(second.Id)
	select {
	case result := <-results:
		t.Fatalf("concurrent caller returned before upstream completed: channel=%d err=%v", result.channelID, result.err)
	case <-time.After(100 * time.Millisecond):
	}
	releaseUpstream()

	returned := make(map[int]refreshResult)
	for range 2 {
		select {
		case result := <-results:
			returned[result.channelID] = result
		case <-time.After(5 * time.Second):
			t.Fatal("concurrent refresh did not finish")
		}
	}
	for channelID, wantKey := range map[int]*MiniMaxCodeOAuthKey{first.Id: firstKey, second.Id: secondKey} {
		result := returned[channelID]
		if result.err != nil {
			t.Fatalf("channel %d refresh: %v", channelID, result.err)
		}
		if result.channel == nil || result.channel.Id != channelID || result.key == nil || result.key.RefreshToken != firstRotatedToken {
			t.Fatalf("channel %d received another caller's result: %+v", channelID, result)
		}
		assertMiniMaxCodeRefreshTestMetadata(t, result.key, wantKey)
	}
	if calls.Load() != 1 {
		t.Fatalf("concurrent upstream calls = %d, want 1", calls.Load())
	}

	secondReturnedKey, secondReturnedChannel, err := RefreshMiniMaxCodeChannelCredential(context.Background(), second.Id, MiniMaxCodeCredentialRefreshOptions{})
	if err != nil {
		t.Fatalf("second sequential refresh: %v", err)
	}
	if secondReturnedChannel.Id != second.Id || secondReturnedKey.RefreshToken != secondRotateToken {
		t.Fatalf("second sequential refresh did not rotate: %+v", secondReturnedKey)
	}
	if calls.Load() != 2 {
		t.Fatalf("upstream calls after sequential refresh = %d, want 2", calls.Load())
	}
	receivedMu.Lock()
	gotTokens := append([]string(nil), receivedTokens...)
	receivedMu.Unlock()
	if len(gotTokens) != 2 || gotTokens[0] != oldRefreshToken || gotTokens[1] != firstRotatedToken {
		t.Fatalf("upstream refresh token sequence = %#v", gotTokens)
	}
}

func TestMiniMaxCodeCredentialRefreshInvalidGrantMarksGroupAndStopsRetries(t *testing.T) {
	const oldRefreshToken = "invalid-old"
	firstKey := newMiniMaxCodeRefreshTestKey("global", oldRefreshToken, "invalid-first")
	secondKey := newMiniMaxCodeRefreshTestKey("io", oldRefreshToken, "invalid-second")
	first := createMiniMaxCodeRefreshTestChannel(t, "invalid-first", firstKey, false)
	second := createMiniMaxCodeRefreshTestChannel(t, "invalid-second", secondKey, false)

	var calls atomic.Int32
	withMiniMaxCodeOAuthTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		writeMiniMaxCodeOAuthTestJSON(t, w, http.StatusBadRequest, map[string]any{"error": "invalid_grant"})
	})

	_, _, err := RefreshMiniMaxCodeChannelCredential(context.Background(), first.Id, MiniMaxCodeCredentialRefreshOptions{})
	if !isMiniMaxCodeInvalidGrant(err) {
		t.Fatalf("refresh error = %v, want HTTP 400 invalid_grant", err)
	}
	for channelID, original := range map[int]*MiniMaxCodeOAuthKey{first.Id: firstKey, second.Id: secondKey} {
		_, stored := loadMiniMaxCodeRefreshTestKey(t, channelID)
		if !stored.AuthRequired || stored.RefreshToken != oldRefreshToken || stored.AccessToken != original.AccessToken {
			t.Fatalf("channel %d invalid grant state = %+v", channelID, stored)
		}
		assertMiniMaxCodeRefreshTestMetadata(t, stored, original)
	}

	_, _, err = RefreshMiniMaxCodeChannelCredential(context.Background(), second.Id, MiniMaxCodeCredentialRefreshOptions{})
	if !errors.Is(err, errMiniMaxCodeAuthRequired) {
		t.Fatalf("second refresh error = %v, want auth required", err)
	}
	runMiniMaxCodeCredentialAutoRefreshOnce()
	if calls.Load() != 1 {
		t.Fatalf("invalid grant triggered another upstream call: %d", calls.Load())
	}
}

func TestMiniMaxCodeCredentialRefreshOtherFailuresDoNotRequireAuth(t *testing.T) {
	testCases := []struct {
		name        string
		httpStatus  int
		payload     map[string]any
		closeServer bool
	}{
		{name: "server error with invalid grant code", httpStatus: http.StatusInternalServerError, payload: map[string]any{"error": "invalid_grant"}},
		{name: "other oauth error", httpStatus: http.StatusBadRequest, payload: map[string]any{"error": "temporarily_unavailable"}},
		{name: "network error", closeServer: true},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			ch := createMiniMaxCodeRefreshTestChannel(t, testCase.name, newMiniMaxCodeRefreshTestKey("global", "failure-"+testCase.name, "failure"), false)
			server := withMiniMaxCodeOAuthTestServer(t, func(w http.ResponseWriter, r *http.Request) {
				writeMiniMaxCodeOAuthTestJSON(t, w, testCase.httpStatus, testCase.payload)
			})
			if testCase.closeServer {
				server.Close()
			}
			_, _, err := RefreshMiniMaxCodeChannelCredential(context.Background(), ch.Id, MiniMaxCodeCredentialRefreshOptions{})
			if err == nil {
				t.Fatal("refresh unexpectedly succeeded")
			}
			if isMiniMaxCodeInvalidGrant(err) {
				t.Fatalf("error incorrectly classified as invalid grant: %v", err)
			}
			_, stored := loadMiniMaxCodeRefreshTestKey(t, ch.Id)
			if stored.AuthRequired {
				t.Fatalf("non-invalid-grant failure marked auth required: %+v", stored)
			}
		})
	}
}
