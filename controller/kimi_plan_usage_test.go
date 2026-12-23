package controller

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestKimiCodingPlanAPIBase(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		baseURL string
		want    string
		ok      bool
	}{
		{name: "special base", baseURL: "kimi-coding-plan", want: "https://api.kimi.com/coding/v1", ok: true},
		{name: "custom coding base", baseURL: "https://example.com/coding", want: "https://example.com/coding/v1", ok: true},
		{name: "custom coding base with slash", baseURL: "https://example.com/coding/", want: "https://example.com/coding/v1", ok: true},
		{name: "custom coding v1 base", baseURL: "https://example.com/coding/v1", want: "https://example.com/coding/v1", ok: true},
		{name: "regular moonshot base", baseURL: "https://api.moonshot.cn", ok: false},
		{name: "empty base", baseURL: "", ok: false},
	}

	for _, testCase := range testCases {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			got, ok := kimiCodingPlanAPIBase(testCase.baseURL)
			if ok != testCase.ok || got != testCase.want {
				t.Fatalf("kimiCodingPlanAPIBase(%q) = (%q, %v), want (%q, %v)", testCase.baseURL, got, ok, testCase.want, testCase.ok)
			}
		})
	}
}

func TestParseKimiCodingPlanExtraUsage(t *testing.T) {
	t.Parallel()

	body := []byte(`{
  "usage": {"used": 100, "limit": 100},
  "boosterWallet": {
    "balance": {
      "type": "BOOSTER",
      "amount": "2500000000",
      "amountLeft": 0
    },
    "monthlyChargeLimitEnabled": false,
    "monthlyChargeLimit": {
      "priceInCents": "5000",
      "currency": "CNY"
    },
    "monthlyUsed": {
      "priceInCents": 2500,
      "currency": "CNY"
    }
  }
}`)

	want := &kimiCodingPlanExtraUsage{
		BalanceCents:              0,
		TotalCents:                2500,
		MonthlyChargeLimitEnabled: false,
		MonthlyChargeLimitCents:   5000,
		MonthlyUsedCents:          2500,
		Currency:                  "CNY",
	}
	if got := parseKimiCodingPlanExtraUsage(body); !reflect.DeepEqual(got, want) {
		t.Fatalf("parseKimiCodingPlanExtraUsage() = %#v, want %#v", got, want)
	}
}

func TestParseKimiCodingPlanExtraUsageRequiresBoosterBalance(t *testing.T) {
	t.Parallel()

	testCases := [][]byte{
		[]byte(`{}`),
		[]byte(`{"boosterWallet":{"balance":{"type":"OTHER","amount":1000000}}}`),
		[]byte(`{"boosterWallet":{"balance":{"type":"BOOSTER","amount":0}}}`),
	}
	for _, body := range testCases {
		if got := parseKimiCodingPlanExtraUsage(body); got != nil {
			t.Fatalf("parseKimiCodingPlanExtraUsage(%s) = %#v, want nil", body, got)
		}
	}
}

func TestKimiCodingPlanFixedPointToCentsRoundsLikeCLI(t *testing.T) {
	t.Parallel()

	testCases := map[int64]int64{
		0:       0,
		1:       1,
		500000:  1,
		1000000: 1,
		1499999: 1,
		1500000: 2,
	}
	for input, want := range testCases {
		if got := kimiCodingPlanFixedPointToCents(input); got != want {
			t.Fatalf("kimiCodingPlanFixedPointToCents(%d) = %d, want %d", input, got, want)
		}
	}
}

func renderKimiUsageForTest(t *testing.T, statusCode int, body []byte) (map[string]any, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/channel/1/kimi/coding_plan/usage", nil)
	writeKimiCodingPlanUsageResponse(c, gin.H{"multi_key": false, "key_index": 0}, statusCode, body, "https://api.kimi.com/coding/v1/usages")
	if w.Code != http.StatusOK {
		t.Fatalf("expected HTTP 200 wrapper, got %d", w.Code)
	}
	var decoded map[string]any
	if err := common.Unmarshal(w.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return decoded, w.Body.String()
}

func TestKimiCodingPlanUsagesWhitelistAndRatios(t *testing.T) {
	body := []byte(`{
  "userId": "user-secret-999",
  "subscriptionId": "sub-secret-888",
  "usage": {"used": 999, "limit": 1000},
  "usages": {
    "limit_5h": {"used_ratio": "0.153", "reset_time": "2026-12-23T16:26:58Z", "wallet_id": "w-secret"},
    "limit_7d": {"used_ratio": "NaN"},
    "limit_month_total": {"used_ratio": 0.0038, "reset_time": "2027-01-22T06:26:58Z"},
    "limit_month_code": {"used_ratio": "0.0038"}
  },
  "booster_wallet": {
    "id": "wallet-secret-777",
    "balance": {"type": "BOOSTER", "id": "bal-secret-666", "amount": "5000000000"},
    "monthlyChargeLimit": {"priceInCents": "2500", "currency": "CNY"},
    "monthlyChargeLimitEnabled": true,
    "monthlyUsed": {"priceInCents": 0},
    "status": "STATUS_ENABLED"
  }
}`)
	decoded, raw := renderKimiUsageForTest(t, http.StatusOK, body)
	if decoded["success"] != true {
		t.Fatalf("success = %v, raw=%s", decoded["success"], raw)
	}
	usages, ok := decoded["usages"].(map[string]any)
	if !ok {
		t.Fatalf("usages missing: %v", decoded["usages"])
	}
	if _, exists := usages["limit_7d"]; exists {
		t.Errorf("limit_7d with NaN ratio must be omitted")
	}
	if _, exists := usages["limit_month_code"]; exists {
		t.Errorf("limit_month_code must not be emitted as its own row")
	}
	monthTotal, ok := usages["limit_month_total"].(map[string]any)
	if !ok {
		t.Fatalf("limit_month_total missing")
	}
	if kr, exists := monthTotal["kimi_ratio"]; !exists || kr.(float64) != 0 {
		t.Errorf("kimi_ratio must be present and equal 0 (pointer serialization), got %v (exists=%v)", kr, exists)
	}
	if cr, _ := monthTotal["code_ratio"].(float64); cr != 0.0038 {
		t.Errorf("code_ratio = %v, want 0.0038", cr)
	}
	extra, ok := decoded["extra_usage"].(map[string]any)
	if !ok {
		t.Fatalf("extra_usage missing")
	}
	if extra["balance_cents"].(float64) != 0 || extra["total_cents"].(float64) != 5000 ||
		extra["currency"] != "CNY" || extra["enabled"] != true || extra["monthly_charge_limit_enabled"] != true {
		t.Errorf("extra_usage mismatch: %v", extra)
	}
	for _, forbidden := range []string{"userId", "user-secret-999", "subscriptionId", "sub-secret-888", "wallet-secret-777", "wallet_id", "bal-secret-666", `"data"`} {
		if strings.Contains(raw, forbidden) {
			t.Errorf("whitelisted response leaked %q: %s", forbidden, raw)
		}
	}

	// code_ratio 优先 clamp，kimi_ratio 做差后再 clamp；month_total.used_ratio 原值透传。
	overBody := []byte(`{
  "usages": {
    "limit_month_total": {"used_ratio": 1.5},
    "limit_month_code": {"used_ratio": "0.2"}
  },
  "boosterWallet": {
    "balance": {"type": "BOOSTER", "amount": 1000000},
    "status": "STATUS_DISABLED"
  },
  "booster_wallet": {
    "balance": {"type": "BOOSTER", "amount": 2000000}
  }
}`)
	decoded2, _ := renderKimiUsageForTest(t, http.StatusOK, overBody)
	mt := decoded2["usages"].(map[string]any)["limit_month_total"].(map[string]any)
	if mt["used_ratio"].(float64) != 1.5 {
		t.Errorf("used_ratio must pass through unclamped, got %v", mt["used_ratio"])
	}
	if mt["kimi_ratio"].(float64) != 1 || mt["code_ratio"].(float64) != 0.2 {
		t.Errorf("kimi_ratio/code_ratio clamp wrong: %v", mt)
	}
	extra2 := decoded2["extra_usage"].(map[string]any)
	// 优先使用有效的 camelCase boosterWallet。
	if extra2["total_cents"].(float64) != 1 || extra2["enabled"] != false {
		t.Errorf("camelCase wallet priority or STATUS_DISABLED mapping wrong: %v", extra2)
	}

	// status 缺失时不输出 enabled 字段。
	noStatus := []byte(`{"booster_wallet":{"balance":{"type":"BOOSTER","amount":1000000}}}`)
	decoded3, _ := renderKimiUsageForTest(t, http.StatusOK, noStatus)
	if _, exists := decoded3["extra_usage"].(map[string]any)["enabled"]; exists {
		t.Errorf("enabled must be omitted when wallet status is missing")
	}

	// 上游非 2xx 提取安全 message，不回原始 body。
	decodedErr, rawErr := renderKimiUsageForTest(t, http.StatusUnauthorized, []byte(`{"error":{"message":"bad token\nleak"},"access_token":"upstream-secret-token"}`))
	if decodedErr["success"] != false || decodedErr["upstream_status"].(float64) != 401 {
		t.Errorf("upstream non-2xx status mismatch: %v", decodedErr)
	}
	if _, hasAuthReq := decodedErr["auth_required"]; hasAuthReq {
		t.Errorf("upstream 401 must not set auth_required=true automatically")
	}
	if strings.Contains(rawErr, "upstream-secret-token") || strings.Contains(rawErr, "\nleak") {
		t.Errorf("error message was not sanitized: %s", rawErr)
	}
}

func TestKimiCodeCooldownUntilFromUsagesSelection(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	t5 := now.Add(2 * time.Hour).Format(time.RFC3339)
	tMonth := now.Add(20 * 24 * time.Hour).Format(time.RFC3339)
	tPast := now.Add(-time.Hour).Format(time.RFC3339)

	both := map[string]kimiCodingPlanUsageItem{
		"limit_5h":          {UsedRatio: 1, ResetTime: t5},
		"limit_month_total": {UsedRatio: 1, ResetTime: tMonth},
	}
	until, ok := kimiCodeCooldownUntilFromUsages(both, now)
	if !ok || until != now.Add(20*24*time.Hour).Unix() {
		t.Fatalf("both exhausted should pick latest month reset: got %d ok=%v", until, ok)
	}

	only5h := map[string]kimiCodingPlanUsageItem{
		"limit_5h":          {UsedRatio: 1 - 1e-10, ResetTime: t5},
		"limit_month_total": {UsedRatio: 0.9, ResetTime: tMonth},
	}
	until, ok = kimiCodeCooldownUntilFromUsages(only5h, now)
	if !ok || until != now.Add(2*time.Hour).Unix() {
		t.Fatalf("only 5h exhausted should pick 5h reset: got %d ok=%v", until, ok)
	}

	noneFull := map[string]kimiCodingPlanUsageItem{
		"limit_5h":          {UsedRatio: 0.99, ResetTime: t5},
		"limit_month_total": {UsedRatio: 0.5, ResetTime: tMonth},
	}
	if _, ok := kimiCodeCooldownUntilFromUsages(noneFull, now); ok {
		t.Fatalf("no exhausted window should return ok=false")
	}

	pastOnly := map[string]kimiCodingPlanUsageItem{
		"limit_5h": {UsedRatio: 1, ResetTime: tPast},
	}
	if _, ok := kimiCodeCooldownUntilFromUsages(pastOnly, now); ok {
		t.Fatalf("past reset_time must not produce cooldown")
	}
}

func TestIsKimiCodeQuotaExhaustedErrorMatch(t *testing.T) {
	nestedMeta := []byte(`{"error":{"error":{"code":"exceeded_current_quota_error"}}}`)
	nestedRel := map[string]any{"error": map[string]any{"type": "exceeded_current_quota_error"}}

	errMeta := types.NewOpenAIError(errors.New("quota"), types.ErrorCode("invalid_request_error"), http.StatusTooManyRequests)
	errMeta.Metadata = nestedMeta
	if !isKimiCodeQuotaExhaustedError(errMeta) {
		t.Errorf("Metadata nested code should match")
	}

	errRel := types.NewOpenAIError(errors.New("quota"), types.ErrorCode("invalid_request_error"), http.StatusTooManyRequests)
	errRel.RelayError = nestedRel
	if !isKimiCodeQuotaExhaustedError(errRel) {
		t.Errorf("RelayError nested type should match")
	}

	errMsg := types.NewOpenAIError(errors.New("upstream exceeded_current_quota_error limit"), types.ErrorCode("rate_limit"), http.StatusTooManyRequests)
	if !isKimiCodeQuotaExhaustedError(errMsg) {
		t.Errorf("message containing code should match")
	}

	errTransient := types.NewOpenAIError(errors.New("too many requests"), types.ErrorCode("rate_limit_exceeded"), http.StatusTooManyRequests)
	if isKimiCodeQuotaExhaustedError(errTransient) {
		t.Errorf("plain transient 429 must not match quota exhausted")
	}

	errWrongStatus := types.NewOpenAIError(errors.New("exceeded_current_quota_error"), types.ErrorCode("invalid_request_error"), http.StatusBadRequest)
	if isKimiCodeQuotaExhaustedError(errWrongStatus) {
		t.Errorf("non-429 status must not match")
	}
}

func TestGetKimiCodingPlanUsageChannelGateAndOAuthFetch(t *testing.T) {
	if err := i18n.Init(); err != nil {
		t.Fatalf("init i18n: %v", err)
	}
	dsn := fmt.Sprintf("file:kimiusage_%d?mode=memory&cache=shared", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("get sql db: %v", err)
	}
	sqlDB.SetMaxOpenConns(1)
	if err := db.AutoMigrate(&model.Channel{}); err != nil {
		t.Fatalf("migrate channels: %v", err)
	}
	prevDB := model.DB
	model.DB = db
	t.Cleanup(func() {
		model.DB = prevDB
		sqlDB.Close()
	})

	upstreamMode := "ok"
	upstreamCalls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamCalls++
		if r.URL.Path != "/coding/v1/usages" || r.Header.Get("Authorization") != "Bearer live-test-at-token-123" {
			t.Errorf("unexpected usage upstream request: path=%s auth=%q", r.URL.Path, r.Header.Get("Authorization"))
		}
		if !strings.Contains(r.Header.Get("User-Agent"), "kimi-code-cli/2.11.0") {
			t.Errorf("usage request missing Kimi UA: %s", r.Header.Get("User-Agent"))
		}
		if upstreamMode == "401" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"message":"expired access token upstream"}}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"userId":"u-123","usages":{"limit_5h":{"used_ratio":0.25,"reset_time":"2026-12-23T16:26:58Z"}},"boosterWallet":{"balance":{"type":"BOOSTER","amount":5000000}}}`))
	}))
	defer srv.Close()

	createCh := func(chType int, baseURL string, key string, multiKey bool) *model.Channel {
		ch := &model.Channel{
			Type:        chType,
			Name:        fmt.Sprintf("test-%d-%d", chType, time.Now().UnixNano()),
			Key:         key,
			BaseURL:     &baseURL,
			Status:      common.ChannelStatusEnabled,
			ChannelInfo: model.ChannelInfo{IsMultiKey: multiKey},
		}
		if err := model.DB.Create(ch).Error; err != nil {
			t.Fatalf("create channel: %v", err)
		}
		return ch
	}
	oauthKey := &service.KimiCodeOAuthKey{
		AccessToken:  "live-test-at-token-123",
		RefreshToken: "live-refresh-rt",
		ExpiresAt:    time.Now().Unix() + 3600,
		ExpiresIn:    3600,
		Region:       "cn",
	}
	validJSON, _ := oauthKey.Marshal()
	authReqJSON, _ := (&service.KimiCodeOAuthKey{AccessToken: "at-req", AuthRequired: true}).Marshal()

	codingBase := "https://api.kimi.com/coding"
	moonshotBase := "https://api.moonshot.cn"
	upstreamBase := srv.URL + "/coding"
	multiKimi := createCh(constant.ChannelTypeKimiCode, codingBase, validJSON, true)
	badKeyKimi := createCh(constant.ChannelTypeKimiCode, codingBase, "sk-plain-key", false)
	authReqKimi := createCh(constant.ChannelTypeKimiCode, codingBase, authReqJSON, false)
	otherType := createCh(constant.ChannelTypeOpenAI, "https://api.openai.com", "sk-openai", false)
	legacyNonCoding := createCh(constant.ChannelTypeMoonshot, moonshotBase, "sk-moonshot", false)
	liveKimi := createCh(constant.ChannelTypeKimiCode, upstreamBase, validJSON, false)

	callUsage := func(ch *model.Channel) (map[string]any, string) {
		gin.SetMode(gin.TestMode)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/channel/%d/kimi/coding_plan/usage", ch.Id), nil)
		c.Params = gin.Params{{Key: "id", Value: fmt.Sprint(ch.Id)}}
		GetKimiCodingPlanUsage(c)
		var m map[string]any
		if err := common.Unmarshal(w.Body.Bytes(), &m); err != nil {
			t.Fatalf("decode usage response: %v", err)
		}
		return m, w.Body.String()
	}

	for name, ch := range map[string]*model.Channel{
		"multi_key":       multiKimi,
		"bad_key":         badKeyKimi,
		"other_type":      otherType,
		"moonshot_normal": legacyNonCoding,
	} {
		resp, raw := callUsage(ch)
		if resp["success"] != false {
			t.Errorf("%s: expected success=false, got %s", name, raw)
		}
		if msg, ok := resp["message"].(string); !ok || msg == "" || strings.HasPrefix(msg, "channel.") {
			t.Errorf("%s: expected localized non-empty message, got %v", name, resp["message"])
		}
	}

	authReqResp, _ := callUsage(authReqKimi)
	if authReqResp["success"] != false || authReqResp["auth_required"] != true {
		t.Errorf("local AuthRequired must return auth_required=true: %v", authReqResp)
	}

	liveResp, liveRaw := callUsage(liveKimi)
	if liveResp["success"] != true || upstreamCalls != 1 {
		t.Fatalf("live usage failed: resp=%s calls=%d", liveRaw, upstreamCalls)
	}
	if strings.Contains(liveRaw, "live-test-at-token-123") || strings.Contains(liveRaw, "u-123") || strings.Contains(liveRaw, `"userId"`) {
		t.Errorf("live usage response leaked token or userId: %s", liveRaw)
	}
	u5 := liveResp["usages"].(map[string]any)["limit_5h"].(map[string]any)
	if u5["used_ratio"].(float64) != 0.25 {
		t.Errorf("limit_5h ratio = %v, want 0.25", u5["used_ratio"])
	}

	upstreamMode = "401"
	errResp, _ := callUsage(liveKimi)
	if errResp["success"] != false || errResp["upstream_status"].(float64) != 401 {
		t.Errorf("upstream 401 response mismatch: %v", errResp)
	}
	if _, exists := errResp["auth_required"]; exists {
		t.Errorf("upstream 401 must not return auth_required field")
	}
}
