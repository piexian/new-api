package controller

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
)

const (
	kimiCodingPlanBaseURL   = "kimi-coding-plan"
	kimiCodingPlanQuotaPath = "/usages"
	kimiCodingPlanFallback  = "https://api.kimi.com/coding/v1"
	kimiUsageMaxBodyBytes   = 4 << 20
	kimiUsageHTTPTimeout    = 15 * time.Second
)

type kimiCodingPlanExtraUsage struct {
	BalanceCents              int64  `json:"balance_cents"`
	TotalCents                int64  `json:"total_cents"`
	MonthlyChargeLimitEnabled bool   `json:"monthly_charge_limit_enabled"`
	MonthlyChargeLimitCents   int64  `json:"monthly_charge_limit_cents"`
	MonthlyUsedCents          int64  `json:"monthly_used_cents"`
	Currency                  string `json:"currency"`
	Enabled                   *bool  `json:"enabled,omitempty"`
}

type kimiCodingPlanUsageItem struct {
	UsedRatio float64  `json:"used_ratio"`
	ResetTime string   `json:"reset_time,omitempty"`
	KimiRatio *float64 `json:"kimi_ratio,omitempty"`
	CodeRatio *float64 `json:"code_ratio,omitempty"`
}

type kimiCodingPlanUsagePayload struct {
	BoosterWallet      *kimiCodingPlanBoosterWallet `json:"boosterWallet"`
	BoosterWalletSnake *kimiCodingPlanBoosterWallet `json:"booster_wallet"`
}

type kimiCodingPlanBoosterWallet struct {
	Balance                   *kimiCodingPlanBoosterBalance `json:"balance"`
	MonthlyChargeLimit        *kimiCodingPlanMoney          `json:"monthlyChargeLimit"`
	MonthlyUsed               *kimiCodingPlanMoney          `json:"monthlyUsed"`
	MonthlyChargeLimitEnabled bool                          `json:"monthlyChargeLimitEnabled"`
	Status                    string                        `json:"status"`
}

type kimiCodingPlanBoosterBalance struct {
	Type       string                 `json:"type"`
	Amount     *kimiCodingPlanInteger `json:"amount"`
	AmountLeft *kimiCodingPlanInteger `json:"amountLeft"`
}

type kimiCodingPlanMoney struct {
	PriceInCents *kimiCodingPlanInteger `json:"priceInCents"`
	Currency     string                 `json:"currency"`
}

type kimiCodingPlanInteger int64

func (value *kimiCodingPlanInteger) UnmarshalJSON(data []byte) error {
	text := strings.TrimSpace(string(data))
	if len(text) >= 2 && text[0] == '"' && text[len(text)-1] == '"' {
		var decoded string
		if err := common.Unmarshal(data, &decoded); err != nil {
			*value = 0
			return nil
		}
		text = strings.TrimSpace(decoded)
	}
	if text == "" || text == "null" {
		*value = 0
		return nil
	}

	if parsed, err := strconv.ParseInt(text, 10, 64); err == nil {
		*value = kimiCodingPlanInteger(parsed)
		return nil
	}

	parsed, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) || parsed >= float64(math.MaxInt64) || parsed <= float64(math.MinInt64) {
		*value = 0
		return nil
	}
	*value = kimiCodingPlanInteger(math.Trunc(parsed))
	return nil
}

// GetKimiCodingPlanUsage 返回官方 /usages 的白名单解析结果（严禁下发原始 data）。
func GetKimiCodingPlanUsage(c *gin.Context) {
	channelID, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiErrorI18n(c, i18n.MsgChannelIdFormatError)
		return
	}
	ch, err := model.GetChannelById(channelID, true)
	if err != nil || ch == nil {
		common.ApiErrorI18n(c, i18n.MsgChannelNotExists)
		return
	}

	switch ch.Type {
	case constant.ChannelTypeKimiCode:
		getKimiCodeChannelUsage(c, ch)
	case constant.ChannelTypeMoonshot:
		getMoonshotKimiCodingPlanUsage(c, ch)
	default:
		common.ApiErrorI18n(c, i18n.MsgChannelTypeNotMatched)
	}
}

func getKimiCodeChannelUsage(c *gin.Context, ch *model.Channel) {
	if ch.ChannelInfo.IsMultiKey {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": i18n.T(c, i18n.MsgChannelMultiKeyUnsupported)})
		return
	}
	oauthKey, err := service.ParseKimiCodeOAuthKey(ch.Key)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": i18n.T(c, i18n.MsgKimiCodeKeyInvalid)})
		return
	}
	if oauthKey.AuthRequired {
		c.JSON(http.StatusOK, gin.H{
			"success":       false,
			"message":       i18n.T(c, i18n.MsgKimiCodeReauthRequired),
			"auth_required": true,
		})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), kimiUsageHTTPTimeout)
	defer cancel()
	freshKey, _, err := service.EnsureFreshKimiCodeChannelCredential(ctx, ch.Id, ch.Key)
	if err != nil {
		common.SysError(fmt.Sprintf("failed to ensure kimi code credential for usage: channel_id=%d error=%v", ch.Id, err))
		if errors.Is(err, service.ErrKimiCodeAuthRequired) {
			c.JSON(http.StatusOK, gin.H{
				"success":       false,
				"message":       i18n.T(c, i18n.MsgKimiCodeReauthRequired),
				"auth_required": true,
			})
		} else {
			c.JSON(http.StatusOK, gin.H{"success": false, "message": i18n.T(c, i18n.MsgKimiCodeRefreshFailed)})
		}
		return
	}

	client, err := newKimiCodeUsageHTTPClient(ch.GetSetting().Proxy)
	if err != nil {
		common.SysError("failed to build kimi code usage http client: " + err.Error())
		c.JSON(http.StatusOK, gin.H{"success": false, "message": i18n.T(c, i18n.MsgKimiCodeUsageFetchFailed)})
		return
	}
	statusCode, body, requestURL, err := doKimiCodeOAuthUsageRequest(ctx, client, ch.GetBaseURL(), freshKey)
	if err != nil {
		common.SysError(fmt.Sprintf("failed to fetch kimi code usage: channel_id=%d error=%v", ch.Id, err))
		c.JSON(http.StatusOK, gin.H{"success": false, "message": i18n.T(c, i18n.MsgKimiCodeUsageFetchFailed)})
		return
	}

	keyMeta := kimiCodeSingleKeyResponseMeta(ch)
	writeKimiCodingPlanUsageResponse(c, keyMeta, statusCode, body, requestURL)
}

func getMoonshotKimiCodingPlanUsage(c *gin.Context, ch *model.Channel) {
	keySelection, err := resolveChannelUsageKeySelection(ch, c.Query("key_index"))
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": err.Error()})
		return
	}
	if _, ok := kimiCodingPlanAPIBase(ch.GetBaseURL()); !ok {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": i18n.T(c, i18n.MsgChannelCodingPlanOnly)})
		return
	}
	client, err := newKimiCodeUsageHTTPClient(ch.GetSetting().Proxy)
	if err != nil {
		common.SysError("failed to build kimi coding plan http client: " + err.Error())
		c.JSON(http.StatusOK, gin.H{"success": false, "message": i18n.T(c, i18n.MsgKimiCodeUsageFetchFailed)})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), kimiUsageHTTPTimeout)
	defer cancel()
	statusCode, body, requestURL, err := fetchKimiCodingPlanUsage(ctx, client, ch, keySelection.Key)
	if err != nil {
		common.SysError("failed to fetch kimi coding plan usage: " + err.Error())
		c.JSON(http.StatusOK, gin.H{"success": false, "message": i18n.T(c, i18n.MsgKimiCodeUsageFetchFailed)})
		return
	}

	keyMeta := gin.H{
		"multi_key":       ch.ChannelInfo.IsMultiKey,
		"key_index":       keySelection.KeyIndex,
		"key_count":       keySelection.KeyCount,
		"key_label":       keySelection.KeyLabel,
		"key_status":      keySelection.KeyStatus,
		"disabled_reason": keySelection.DisabledReason,
		"disabled_time":   keySelection.DisabledTime,
	}
	writeKimiCodingPlanUsageResponse(c, keyMeta, statusCode, body, requestURL)
}

func writeKimiCodingPlanUsageResponse(c *gin.Context, keyMeta gin.H, statusCode int, body []byte, requestURL string) {
	success := statusCode >= http.StatusOK && statusCode < http.StatusMultipleChoices
	message := ""
	if !success {
		message = extractKimiCodingPlanUpstreamMessage(body)
		if message == "" {
			if statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden {
				message = i18n.T(c, i18n.MsgKimiCodeUsageAuthFailed)
			} else {
				message = i18n.T(c, i18n.MsgKimiCodeUsageFetchFailed)
			}
		}
	}

	response := gin.H{
		"success":         success,
		"message":         message,
		"upstream_status": statusCode,
		"request_url":     requestURL,
	}
	for k, v := range keyMeta {
		response[k] = v
	}
	if success {
		// 只输出白名单 usages / extra_usage，绝不回传原始 body（可能含 userId / wallet id）。
		response["usages"] = parseKimiCodingPlanUsages(body)
		if extraUsage := parseKimiCodingPlanExtraUsage(body); extraUsage != nil {
			response["extra_usage"] = extraUsage
		}
	}
	c.JSON(http.StatusOK, response)
}

func kimiCodeSingleKeyResponseMeta(ch *model.Channel) gin.H {
	keyStatus := common.ChannelStatusEnabled
	keyLabel := "Key #1"
	keyCount := 1
	disabledReason := ""
	var disabledTime int64
	if selection, err := resolveChannelUsageKeySelection(ch, "0"); err == nil && selection != nil {
		keyStatus = selection.KeyStatus
		keyLabel = selection.KeyLabel
		keyCount = selection.KeyCount
		disabledReason = selection.DisabledReason
		disabledTime = selection.DisabledTime
	}
	return gin.H{
		"multi_key":       false,
		"key_index":       0,
		"key_count":       keyCount,
		"key_label":       keyLabel,
		"key_status":      keyStatus,
		"disabled_reason": disabledReason,
		"disabled_time":   disabledTime,
	}
}

func newKimiCodeUsageHTTPClient(proxyURL string) (*http.Client, error) {
	client, err := service.GetHttpClientWithProxy(strings.TrimSpace(proxyURL))
	if err != nil {
		return nil, err
	}
	if client == nil {
		return &http.Client{Timeout: kimiUsageHTTPTimeout}, nil
	}
	clientCopy := *client
	clientCopy.Timeout = kimiUsageHTTPTimeout
	return &clientCopy, nil
}

func fetchKimiCodingPlanUsage(ctx context.Context, client *http.Client, channel *model.Channel, apiKey string) (statusCode int, body []byte, requestURL string, err error) {
	requestURL, err = kimiCodingPlanRequestURL(channel)
	if err != nil {
		return 0, nil, "", err
	}
	statusCode, body, err = doKimiCodingPlanUsageRequest(ctx, client, requestURL, apiKey)
	if err != nil {
		return 0, nil, requestURL, err
	}
	return statusCode, body, requestURL, nil
}

func doKimiCodeOAuthUsageRequest(ctx context.Context, client *http.Client, baseURL string, oauthKey *service.KimiCodeOAuthKey) (statusCode int, body []byte, requestURL string, err error) {
	if oauthKey == nil || strings.TrimSpace(oauthKey.AccessToken) == "" {
		return 0, nil, "", errors.New("missing kimi code access_token")
	}
	apiBase, ok := service.KimiCodeAPIBase(baseURL)
	if !ok {
		return 0, nil, "", errors.New("invalid kimi code base_url")
	}
	requestURL = strings.TrimRight(apiBase, "/") + kimiCodingPlanQuotaPath
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
	if err != nil {
		return 0, nil, requestURL, err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(oauthKey.AccessToken))
	req.Header.Set("Accept", "application/json")
	for name, value := range service.KimiCodeDeviceHeaders(oauthKey.DeviceID) {
		if name == "X-Msh-Client-Metadata" {
			continue
		}
		req.Header.Set(name, value)
	}
	statusCode, body, err = doKimiUsageHTTPGet(client, req)
	return statusCode, body, requestURL, err
}

func doKimiCodingPlanUsageRequest(ctx context.Context, client *http.Client, requestURL string, apiKey string) (statusCode int, body []byte, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(apiKey))
	req.Header.Set("Accept", "application/json")
	return doKimiUsageHTTPGet(client, req)
}

func doKimiUsageHTTPGet(client *http.Client, req *http.Request) (statusCode int, body []byte, err error) {
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	body, err = io.ReadAll(io.LimitReader(resp.Body, kimiUsageMaxBodyBytes))
	if err != nil {
		return resp.StatusCode, nil, err
	}
	return resp.StatusCode, body, nil
}

func kimiCodingPlanRequestURL(channel *model.Channel) (string, error) {
	apiBase, ok := kimiCodingPlanAPIBase(channel.GetBaseURL())
	if !ok {
		return "", fmt.Errorf("no kimi coding plan api base for %q", channel.GetBaseURL())
	}
	return strings.TrimRight(apiBase, "/") + kimiCodingPlanQuotaPath, nil
}

// kimiCodingPlanAPIBase resolves the OpenAI-compatible base URL for legacy Moonshot coding-plan channels.
func kimiCodingPlanAPIBase(baseURL string) (string, bool) {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if trimmed == "" {
		return "", false
	}
	if trimmed == kimiCodingPlanBaseURL {
		if plan, ok := constant.ChannelSpecialBases[kimiCodingPlanBaseURL]; ok && plan.OpenAIBaseURL != "" {
			return plan.OpenAIBaseURL, true
		}
		return kimiCodingPlanFallback, true
	}

	normalized := strings.ToLower(trimmed)
	if strings.HasSuffix(normalized, "/coding/v1") {
		return trimmed, true
	}
	if strings.HasSuffix(normalized, "/coding") {
		return trimmed + "/v1", true
	}
	return "", false
}

func kimiUsedRatioValue(value any) (float64, bool) {
	switch v := value.(type) {
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return 0, false
		}
		return v, true
	case string:
		text := strings.TrimSpace(v)
		if text == "" {
			return 0, false
		}
		parsed, err := strconv.ParseFloat(text, 64)
		if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
			return 0, false
		}
		return parsed, true
	default:
		return 0, false
	}
}

func kimiClamp01(value float64) float64 {
	if value < 0 {
		return 0
	}
	if value > 1 {
		return 1
	}
	return value
}

func parseKimiCodingPlanUsages(body []byte) map[string]kimiCodingPlanUsageItem {
	result := make(map[string]kimiCodingPlanUsageItem)
	var payload struct {
		Usages map[string]map[string]any `json:"usages"`
	}
	if err := common.Unmarshal(body, &payload); err != nil || payload.Usages == nil {
		return result
	}
	for _, key := range []string{"limit_5h", "limit_7d", "limit_month_total"} {
		rawEntry, exists := payload.Usages[key]
		if !exists || rawEntry == nil {
			continue
		}
		ratio, ok := kimiUsedRatioValue(rawEntry["used_ratio"])
		if !ok {
			continue
		}
		item := kimiCodingPlanUsageItem{UsedRatio: ratio}
		if resetTime, ok := rawEntry["reset_time"].(string); ok && strings.TrimSpace(resetTime) != "" {
			item.ResetTime = strings.TrimSpace(resetTime)
		}
		if key == "limit_month_total" {
			codeRatio := 0.0
			if codeRaw, ok := payload.Usages["limit_month_code"]; ok && codeRaw != nil {
				if cr, valid := kimiUsedRatioValue(codeRaw["used_ratio"]); valid {
					codeRatio = kimiClamp01(cr)
				}
			}
			kimiRatio := kimiClamp01(math.Round((ratio-codeRatio)*1e6) / 1e6)
			codeRatioClamped := kimiClamp01(codeRatio)
			item.KimiRatio = &kimiRatio
			item.CodeRatio = &codeRatioClamped
		}
		result[key] = item
	}
	return result
}

func parseKimiCodingPlanExtraUsage(body []byte) *kimiCodingPlanExtraUsage {
	var payload kimiCodingPlanUsagePayload
	if err := common.Unmarshal(body, &payload); err != nil {
		return nil
	}
	if extra := kimiExtraUsageFromWallet(payload.BoosterWallet); extra != nil {
		return extra
	}
	return kimiExtraUsageFromWallet(payload.BoosterWalletSnake)
}

func kimiExtraUsageFromWallet(wallet *kimiCodingPlanBoosterWallet) *kimiCodingPlanExtraUsage {
	if wallet == nil || wallet.Balance == nil {
		return nil
	}
	balance := wallet.Balance
	if balance.Type != "BOOSTER" || balance.Amount == nil || int64(*balance.Amount) <= 0 {
		return nil
	}
	monthlyLimitCents, monthlyLimitCurrency := kimiCodingPlanMoneyValue(wallet.MonthlyChargeLimit)
	monthlyUsedCents, monthlyUsedCurrency := kimiCodingPlanMoneyValue(wallet.MonthlyUsed)
	currency := firstNonEmptyString(monthlyLimitCurrency, monthlyUsedCurrency, "USD")
	balanceCents := int64(0)
	if balance.AmountLeft != nil {
		balanceCents = kimiCodingPlanFixedPointToCents(int64(*balance.AmountLeft))
	}

	extra := &kimiCodingPlanExtraUsage{
		BalanceCents:              balanceCents,
		TotalCents:                kimiCodingPlanFixedPointToCents(int64(*balance.Amount)),
		MonthlyChargeLimitEnabled: wallet.MonthlyChargeLimitEnabled,
		MonthlyChargeLimitCents:   monthlyLimitCents,
		MonthlyUsedCents:          monthlyUsedCents,
		Currency:                  currency,
	}
	if status := strings.TrimSpace(wallet.Status); status != "" {
		enabled := status == "STATUS_ENABLED"
		extra.Enabled = &enabled
	}
	return extra
}

func kimiCodingPlanMoneyValue(money *kimiCodingPlanMoney) (int64, string) {
	if money == nil || money.PriceInCents == nil {
		return 0, ""
	}
	return int64(*money.PriceInCents), strings.TrimSpace(money.Currency)
}

func kimiCodingPlanFixedPointToCents(value int64) int64 {
	cents := float64(value) / 1_000_000
	if cents > 0 && cents < 1 {
		return 1
	}
	return int64(math.Round(cents))
}

func extractKimiCodingPlanUpstreamMessage(body []byte) string {
	var payload map[string]any
	if common.Unmarshal(body, &payload) != nil || payload == nil {
		return ""
	}
	if errObj, ok := payload["error"].(map[string]any); ok {
		if s, ok := errObj["message"].(string); ok && strings.TrimSpace(s) != "" {
			return service.SanitizeKimiCodeErrorDetail(s)
		}
	}
	if s, ok := payload["error_description"].(string); ok && strings.TrimSpace(s) != "" {
		return service.SanitizeKimiCodeErrorDetail(s)
	}
	if s, ok := payload["detail"].(string); ok && strings.TrimSpace(s) != "" {
		return service.SanitizeKimiCodeErrorDetail(s)
	}
	if s, ok := payload["message"].(string); ok && strings.TrimSpace(s) != "" {
		return service.SanitizeKimiCodeErrorDetail(s)
	}
	if s, ok := payload["error"].(string); ok && strings.TrimSpace(s) != "" {
		return service.SanitizeKimiCodeErrorDetail(s)
	}
	return ""
}

// ---- 套餐限流冷却辅助 ----

const kimiQuotaExhaustedCode = "exceeded_current_quota_error"

func isKimiCodeQuotaExhaustedError(err *types.NewAPIError) bool {
	if err == nil || err.StatusCode != http.StatusTooManyRequests {
		return false
	}
	if strings.Contains(strings.ToLower(err.Error()), kimiQuotaExhaustedCode) {
		return true
	}
	if strings.Contains(strings.ToLower(string(err.GetErrorCode())), kimiQuotaExhaustedCode) {
		return true
	}
	if len(err.Metadata) > 0 && kimiJSONValueHasQuotaCode(err.Metadata, 0) {
		return true
	}
	if err.RelayError != nil {
		if encoded, marshalErr := common.Marshal(err.RelayError); marshalErr == nil && kimiJSONValueHasQuotaCode(encoded, 0) {
			return true
		}
	}
	return false
}

func kimiJSONValueHasQuotaCode(raw []byte, depth int) bool {
	if depth > 3 || len(raw) == 0 {
		return false
	}
	var value any
	if common.Unmarshal(raw, &value) != nil {
		return false
	}
	return kimiDecodedValueHasQuotaCode(value, depth)
}

func kimiDecodedValueHasQuotaCode(value any, depth int) bool {
	if depth > 3 {
		return false
	}
	switch v := value.(type) {
	case map[string]any:
		for _, key := range []string{"code", "type", "error", "message"} {
			if s, ok := v[key].(string); ok && strings.Contains(strings.ToLower(s), kimiQuotaExhaustedCode) {
				return true
			}
		}
		for _, child := range v {
			switch child.(type) {
			case map[string]any, []any:
				if kimiDecodedValueHasQuotaCode(child, depth+1) {
					return true
				}
			}
		}
	case []any:
		for _, child := range v {
			if kimiDecodedValueHasQuotaCode(child, depth+1) {
				return true
			}
		}
	}
	return false
}

// kimiCodeCooldownUntilFromUsages 在已打满（used_ratio>=1）的窗口中取最晚的未来 reset_time。
func kimiCodeCooldownUntilFromUsages(usages map[string]kimiCodingPlanUsageItem, now time.Time) (int64, bool) {
	var latest int64
	for _, key := range []string{"limit_5h", "limit_7d", "limit_month_total"} {
		item, ok := usages[key]
		if !ok || item.UsedRatio < 1-1e-9 || strings.TrimSpace(item.ResetTime) == "" {
			continue
		}
		resetAt, err := time.Parse(time.RFC3339, strings.TrimSpace(item.ResetTime))
		if err != nil || !resetAt.After(now) {
			continue
		}
		if resetAt.Unix() > latest {
			latest = resetAt.Unix()
		}
	}
	return latest, latest > now.Unix()
}

func resolveAndLimitKimiCodeQuotaCooldown(channelError types.ChannelError, reason string, modelName string) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	fallbackRegex := func() bool {
		if until, ok := service.ParsePlanQuotaResetUntil(reason, time.Now()); ok && until > time.Now().Unix() {
			service.DisableChannelUntil(channelError, reason, until)
			return true
		}
		return false
	}

	ch, err := model.GetChannelById(channelError.ChannelId, true)
	if err != nil || ch == nil || ch.Type != constant.ChannelTypeKimiCode {
		fallbackRegex()
		return
	}
	oauthKey, _, err := service.EnsureFreshKimiCodeChannelCredential(ctx, ch.Id, ch.Key)
	if err != nil {
		common.SysError(fmt.Sprintf("kimi code cooldown credential ensure failed: channel_id=%d error=%v", ch.Id, err))
		fallbackRegex()
		return
	}
	client, err := newKimiCodeUsageHTTPClient(ch.GetSetting().Proxy)
	if err != nil {
		fallbackRegex()
		return
	}
	statusCode, body, _, err := doKimiCodeOAuthUsageRequest(ctx, client, ch.GetBaseURL(), oauthKey)
	if err != nil || statusCode < http.StatusOK || statusCode >= http.StatusMultipleChoices {
		common.SysLog(fmt.Sprintf("kimi code cooldown usage query unavailable: channel_id=%d status=%d err=%v", ch.Id, statusCode, err))
		fallbackRegex()
		return
	}
	now := time.Now()
	usages := parseKimiCodingPlanUsages(body)
	if until, ok := kimiCodeCooldownUntilFromUsages(usages, now); ok {
		service.DisableChannelUntil(channelError, reason, until)
		return
	}
	if !fallbackRegex() {
		common.SysLog(fmt.Sprintf("Kimi Code 429 未进入套餐冷却（未发现已打满窗口且无明确重置时间）: channel_id=%d, model=%s", ch.Id, modelName))
	}
}
