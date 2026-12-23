package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/google/uuid"
)

const (
	kimiCodeDeviceGrantType       = "urn:ietf:params:oauth:grant-type:device_code"
	kimiCodeDeviceAuthPath        = "/api/oauth/device_authorization"
	kimiCodeOAuthTokenPath        = "/api/oauth/token"
	kimiCodeOAuthRequestTimeout   = 20 * time.Second
	kimiCodeRefreshMaxAttempts    = 3
	kimiCodeOAuthMaxResponseBytes = 1 << 20
)

var (
	kimiCodeOAuthHostOverrideForTest string
	kimiCodeRefreshBackoff           = func(attempt int) time.Duration { return time.Second << attempt }
)

type KimiCodeTokenGrant struct {
	AccessToken  string
	RefreshToken string
	TokenType    string
	Scope        string
	ExpiresIn    int64
	ExpiresAt    int64
}

type KimiCodeDeviceFlow struct {
	Region                  string
	DeviceCode              string
	UserCode                string
	VerificationURL         string
	VerificationURLComplete string
	IntervalMs              int64
	ExpiresIn               int64
	ExpiresAt               int64
	DeviceID                string
}

type KimiCodePollStatus struct {
	Status     string // pending | denied | expired | ready
	IntervalMs int64
	Key        *KimiCodeOAuthKey
}

type KimiCodeOAuthError struct {
	HTTPStatus   int
	Code         string
	Message      string
	Retryable    bool
	Unauthorized bool
}

func (e *KimiCodeOAuthError) Error() string {
	if e == nil {
		return "kimi code oauth error"
	}
	msg := "kimi code oauth error"
	if e.HTTPStatus != 0 {
		msg = fmt.Sprintf("%s (http %d)", msg, e.HTTPStatus)
	}
	if e.Code != "" {
		msg += ": code=" + SanitizeKimiCodeErrorDetail(e.Code)
	}
	if detail := SanitizeKimiCodeErrorDetail(e.Message); detail != "" && detail != e.Code {
		msg += " " + detail
	}
	return msg
}

func IsKimiCodeOAuthUnauthorized(err error) bool {
	var oauthErr *KimiCodeOAuthError
	return errors.As(err, &oauthErr) && oauthErr.Unauthorized
}

// StartKimiCodeDeviceFlow 发起官方设备码授权，单次请求不阻塞轮询。
func StartKimiCodeDeviceFlow(ctx context.Context, proxyURL, region, deviceID string) (*KimiCodeDeviceFlow, error) {
	region = normalizeKimiCodeRegion(region)
	deviceID = SanitizeKimiCodeASCII(deviceID)
	if deviceID == "" {
		deviceID = uuid.NewString()
	}

	form := url.Values{}
	form.Set("client_id", constant.KimiCodeOAuthClientID)
	status, payload, err := doKimiCodeFormRequest(ctx, proxyURL, kimiCodeOAuthHost(region)+kimiCodeDeviceAuthPath, form, deviceID)
	if err != nil {
		return nil, &KimiCodeOAuthError{Message: err.Error(), Retryable: true}
	}
	if status != http.StatusOK {
		code := extractKimiCodeErrorCode(payload)
		return nil, &KimiCodeOAuthError{
			HTTPStatus:   status,
			Code:         code,
			Message:      extractKimiCodeErrorMessage(payload),
			Retryable:    status == http.StatusTooManyRequests || status >= 500,
			Unauthorized: status == http.StatusUnauthorized || status == http.StatusForbidden,
		}
	}

	userCode := kimiCodePayloadString(payload, "user_code")
	deviceCode := kimiCodePayloadString(payload, "device_code")
	if userCode == "" || deviceCode == "" {
		return nil, errors.New("kimi code device authorization response missing user_code or device_code")
	}
	verificationURL := kimiCodePayloadString(payload, "verification_uri")
	if verificationURL == "" {
		verificationURL = kimiCodePayloadString(payload, "verification_url")
	}
	verificationComplete := kimiCodePayloadString(payload, "verification_uri_complete")
	if verificationComplete == "" {
		verificationComplete = verificationURL
	}
	if verificationComplete == "" {
		return nil, errors.New("kimi code device authorization response missing verification uri")
	}

	expiresIn := kimiCodePositiveInt64(payload, "expires_in")
	if expiresIn <= 0 {
		expiresIn = 1800
	}
	interval := kimiCodePositiveInt64(payload, "interval")
	if interval < 1 {
		interval = 5
	}

	return &KimiCodeDeviceFlow{
		Region:                  region,
		DeviceCode:              deviceCode,
		UserCode:                userCode,
		VerificationURL:         verificationURL,
		VerificationURLComplete: verificationComplete,
		IntervalMs:              interval * 1000,
		ExpiresIn:               expiresIn,
		ExpiresAt:               time.Now().Unix() + expiresIn,
		DeviceID:                deviceID,
	}, nil
}

// PollKimiCodeDeviceFlow 单次轮询令牌端点；intervalMs 为当前轮询间隔（毫秒）。
func PollKimiCodeDeviceFlow(ctx context.Context, proxyURL, region, deviceID, deviceCode string, intervalMs int64) (*KimiCodePollStatus, error) {
	deviceCode = strings.TrimSpace(deviceCode)
	if deviceCode == "" {
		return nil, errors.New("device_code is required")
	}
	region = normalizeKimiCodeRegion(region)
	if intervalMs <= 0 {
		intervalMs = 5000
	}

	form := url.Values{}
	form.Set("client_id", constant.KimiCodeOAuthClientID)
	form.Set("device_code", deviceCode)
	form.Set("grant_type", kimiCodeDeviceGrantType)
	status, payload, err := doKimiCodeFormRequest(ctx, proxyURL, kimiCodeOAuthHost(region)+kimiCodeOAuthTokenPath, form, deviceID)
	if err != nil {
		return nil, &KimiCodeOAuthError{Message: err.Error(), Retryable: true}
	}

	if status == http.StatusOK && kimiCodePayloadString(payload, "access_token") != "" {
		grant, grantErr := parseKimiCodeTokenGrant(payload)
		if grantErr != nil {
			return nil, grantErr
		}
		now := time.Now()
		key := &KimiCodeOAuthKey{
			AccessToken:  grant.AccessToken,
			RefreshToken: grant.RefreshToken,
			TokenType:    grant.TokenType,
			Scope:        grant.Scope,
			ExpiresAt:    grant.ExpiresAt,
			ExpiresIn:    grant.ExpiresIn,
			Region:       region,
			DeviceID:     SanitizeKimiCodeASCII(deviceID),
			LastRefresh:  now.Format(time.RFC3339),
			Type:         "kimi_code",
		}
		return &KimiCodePollStatus{Status: "ready", IntervalMs: intervalMs, Key: key}, nil
	}
	if status >= http.StatusInternalServerError {
		return nil, &KimiCodeOAuthError{
			HTTPStatus: status,
			Code:       extractKimiCodeErrorCode(payload),
			Message:    extractKimiCodeErrorMessage(payload),
			Retryable:  true,
		}
	}

	code := extractKimiCodeErrorCode(payload)
	switch code {
	case "authorization_pending":
		return &KimiCodePollStatus{Status: "pending", IntervalMs: intervalMs}, nil
	case "slow_down":
		return &KimiCodePollStatus{Status: "pending", IntervalMs: intervalMs + 5000}, nil
	case "expired_token", "invalid_grant":
		return &KimiCodePollStatus{Status: "expired"}, nil
	case "access_denied":
		return &KimiCodePollStatus{Status: "denied"}, nil
	default:
		message := extractKimiCodeErrorMessage(payload)
		if status == http.StatusOK && message == "" {
			message = "token response missing access_token"
		}
		return nil, &KimiCodeOAuthError{
			HTTPStatus: status,
			Code:       code,
			Message:    message,
			Retryable:  status == http.StatusTooManyRequests,
		}
	}
}

// RefreshKimiCodeToken 按官方策略刷新令牌：仅网络错误与 429/5xx 最多尝试 3 次。
func RefreshKimiCodeToken(ctx context.Context, proxyURL, region, refreshToken, deviceID string) (*KimiCodeTokenGrant, error) {
	refreshToken = strings.TrimSpace(refreshToken)
	if refreshToken == "" {
		return nil, errors.New("empty refresh_token")
	}
	region = normalizeKimiCodeRegion(region)
	endpoint := kimiCodeOAuthHost(region) + kimiCodeOAuthTokenPath
	form := url.Values{}
	form.Set("client_id", constant.KimiCodeOAuthClientID)
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", refreshToken)

	var lastErr error
	for attempt := 0; attempt < kimiCodeRefreshMaxAttempts; attempt++ {
		if attempt > 0 {
			if err := waitKimiCodeRefreshBackoff(ctx, kimiCodeRefreshBackoff(attempt-1)); err != nil {
				return nil, err
			}
		}
		status, payload, err := doKimiCodeFormRequest(ctx, proxyURL, endpoint, form, deviceID)
		if err != nil {
			lastErr = &KimiCodeOAuthError{Message: err.Error(), Retryable: true}
			if ctx.Err() != nil {
				return nil, lastErr
			}
			continue
		}

		code := extractKimiCodeErrorCode(payload)
		if status == http.StatusOK {
			grant, grantErr := parseKimiCodeTokenGrant(payload)
			if grantErr != nil {
				return nil, &KimiCodeOAuthError{HTTPStatus: status, Code: code, Message: grantErr.Error()}
			}
			return grant, nil
		}

		retryable := status == http.StatusTooManyRequests || status == http.StatusInternalServerError ||
			status == http.StatusBadGateway || status == http.StatusServiceUnavailable || status == http.StatusGatewayTimeout
		// 5xx 响应体偶发携带 invalid_grant 字样时不判死凭证，避免网关侧故障误标 reauth。
		businessRevoked := code == "REASON_BUSINESS_MEMBER_REMOVED" || code == "REASON_BUSINESS_MEMBER_DISABLED"
		unauthorized := status == http.StatusUnauthorized || status == http.StatusForbidden ||
			(!retryable && (code == "invalid_grant" || businessRevoked))

		oauthErr := &KimiCodeOAuthError{
			HTTPStatus:   status,
			Code:         code,
			Message:      extractKimiCodeErrorMessage(payload),
			Retryable:    retryable && !unauthorized,
			Unauthorized: unauthorized,
		}
		lastErr = oauthErr
		if unauthorized || !oauthErr.Retryable {
			return nil, oauthErr
		}
	}
	return nil, lastErr
}

func waitKimiCodeRefreshBackoff(ctx context.Context, delay time.Duration) error {
	if delay <= 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			return nil
		}
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func parseKimiCodeTokenGrant(payload map[string]any) (*KimiCodeTokenGrant, error) {
	accessToken := kimiCodePayloadString(payload, "access_token")
	refreshToken := kimiCodePayloadString(payload, "refresh_token")
	if accessToken == "" || refreshToken == "" {
		return nil, errors.New("token response missing access_token or refresh_token")
	}
	expiresIn := kimiCodePositiveFloat64(payload, "expires_in")
	if expiresIn <= 0 || math.IsNaN(expiresIn) || math.IsInf(expiresIn, 0) {
		return nil, errors.New("token response has invalid expires_in")
	}
	expiresInSec := int64(expiresIn)
	if expiresInSec <= 0 {
		expiresInSec = 1
	}
	tokenType := kimiCodePayloadString(payload, "token_type")
	if tokenType == "" {
		tokenType = "Bearer"
	}
	now := time.Now()
	return &KimiCodeTokenGrant{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		TokenType:    tokenType,
		Scope:        kimiCodePayloadString(payload, "scope"),
		ExpiresIn:    expiresInSec,
		ExpiresAt:    now.Unix() + expiresInSec,
	}, nil
}

func doKimiCodeFormRequest(ctx context.Context, proxyURL, endpoint string, form url.Values, deviceID string) (int, map[string]any, error) {
	client, err := GetHttpClientWithProxy(strings.TrimSpace(proxyURL))
	if err != nil {
		return 0, nil, err
	}
	if client == nil {
		client = &http.Client{Timeout: kimiCodeOAuthRequestTimeout}
	} else {
		clientCopy := *client
		clientCopy.Timeout = kimiCodeOAuthRequestTimeout
		client = &clientCopy
	}

	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, body)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	for name, value := range KimiCodeDeviceHeaders(deviceID) {
		if name == "X-Msh-Client-Metadata" {
			continue
		}
		req.Header.Set(name, SanitizeKimiCodeASCII(value))
	}

	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, kimiCodeOAuthMaxResponseBytes))
	if err != nil {
		return resp.StatusCode, nil, err
	}
	var payload map[string]any
	if len(raw) > 0 && common.Unmarshal(raw, &payload) == nil {
		return resp.StatusCode, payload, nil
	}
	return resp.StatusCode, nil, nil
}

func kimiCodePayloadString(payload map[string]any, key string) string {
	if payload == nil {
		return ""
	}
	if s, ok := payload[key].(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

func kimiCodePositiveFloat64(payload map[string]any, key string) float64 {
	if payload == nil {
		return 0
	}
	switch v := payload[key].(type) {
	case float64:
		if v > 0 && !math.IsNaN(v) && !math.IsInf(v, 0) {
			return v
		}
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err == nil && parsed > 0 && !math.IsNaN(parsed) && !math.IsInf(parsed, 0) {
			return parsed
		}
	}
	return 0
}

func kimiCodePositiveInt64(payload map[string]any, key string) int64 {
	v := kimiCodePositiveFloat64(payload, key)
	if v <= 0 || v > float64(math.MaxInt64) {
		return 0
	}
	return int64(v)
}

func extractKimiCodeErrorCode(payload map[string]any) string {
	if payload == nil {
		return ""
	}
	if s := kimiCodePayloadString(payload, "error"); s != "" {
		return s
	}
	if errObj, ok := payload["error"].(map[string]any); ok {
		if s := kimiCodePayloadString(errObj, "code"); s != "" {
			return s
		}
		if s := kimiCodePayloadString(errObj, "type"); s != "" {
			return s
		}
	}
	return kimiCodePayloadString(payload, "code")
}

func extractKimiCodeErrorMessage(payload map[string]any) string {
	if payload == nil {
		return ""
	}
	for _, key := range []string{"error_description", "message", "detail"} {
		if s := kimiCodePayloadString(payload, key); s != "" {
			return SanitizeKimiCodeErrorDetail(s)
		}
	}
	if errObj, ok := payload["error"].(map[string]any); ok {
		for _, key := range []string{"message", "error_description", "detail", "code", "type"} {
			if s := kimiCodePayloadString(errObj, key); s != "" {
				return SanitizeKimiCodeErrorDetail(s)
			}
		}
	}
	for _, key := range []string{"code", "type"} {
		if s := kimiCodePayloadString(payload, key); s != "" {
			return SanitizeKimiCodeErrorDetail(s)
		}
	}
	if s := kimiCodePayloadString(payload, "error"); s != "" {
		return SanitizeKimiCodeErrorDetail(s)
	}
	if errs, ok := payload["errors"].([]any); ok && len(errs) > 0 {
		switch first := errs[0].(type) {
		case string:
			return SanitizeKimiCodeErrorDetail(first)
		case map[string]any:
			if s := kimiCodePayloadString(first, "message"); s != "" {
				return SanitizeKimiCodeErrorDetail(s)
			}
		}
	}
	return ""
}
