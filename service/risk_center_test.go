package service

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/setting/risk_setting"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// setupRiskModels 在共享测试数据库上幂等地迁移风控相关表。
func setupRiskModels(t *testing.T) {
	t.Helper()
	require.NoError(t, model.DB.AutoMigrate(
		&model.IPBan{},
		&model.User{},
		&model.ProbeIPAbuseState{},
		&model.ProbeUserAbuseState{},
		&model.ErrorBanIPState{},
		&model.ErrorBanUserState{},
		&model.RiskBanLog{},
		&model.MultiAccountEvidence{},
		&model.MultiAccountReview{},
		&model.SessionRiskPass{},
		&model.CheckinRiskWatch{},
		&model.CustomOAuthProvider{},
		&model.UserOAuthBinding{},
	))
}

func resetSharedSessionUsersCache() {
	invalidateSharedSessionUsersCache()
	resetSharedSessionItemsCache()
}

func cleanupMultiAccountTestData(t *testing.T, userIds ...int) {
	t.Helper()
	resetSharedSessionUsersCache()
	t.Cleanup(func() {
		model.DB.Where("user_id IN ?", userIds).Delete(&model.UserOAuthBinding{})
		model.DB.Where("primary_user_id IN ? OR related_user_id IN ?", userIds, userIds).Delete(&model.MultiAccountEvidence{})
		model.DB.Where("user_id IN ?", userIds).Delete(&model.RiskBanLog{})
		model.DB.Where("user_id IN ?", userIds).Delete(&model.MultiAccountReview{})
		model.DB.Where("1 = 1").Delete(&model.SessionRiskPass{})
		model.DB.Where("user_id IN ?", userIds).Delete(&model.CheckinRiskWatch{})
		model.LOG_DB.Where("user_id IN ?", userIds).Delete(&model.Log{})
		model.DB.Unscoped().Where("id IN ?", userIds).Delete(&model.User{})
	})
}

func TestMultiAccountEmailConflictEvidenceIsRanked(t *testing.T) {
	setupRiskModels(t)
	userIds := []int{98901, 98902}
	cleanupMultiAccountTestData(t, userIds...)
	now := common.GetTimestamp()
	providerId := 98931
	model.DB.Where("provider_id = ?", providerId).Delete(&model.UserOAuthBinding{})
	model.DB.Unscoped().Where("id = ?", providerId).Delete(&model.CustomOAuthProvider{})
	t.Cleanup(func() {
		model.DB.Where("provider_id = ?", providerId).Delete(&model.UserOAuthBinding{})
		model.DB.Unscoped().Where("id = ?", providerId).Delete(&model.CustomOAuthProvider{})
	})
	users := []model.User{
		{
			Id: userIds[0], Username: "multi_github", GitHubId: "267706534", DiscordId: "discord-98901",
			OidcId: "oidc-98901", WeChatId: "wechat-98901", TelegramId: "telegram-98901",
			QQId: "qq-98901", SteamId: "steam-98901", LinuxDOId: "linux-do-98901",
			AffCode: "MULTIGA", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, CreatedAt: now - 120,
		},
		{Id: userIds[1], Username: "multi_email", Email: "owner@example.com", AffCode: "MULTIEA", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, CreatedAt: now - 60},
	}
	for index := range users {
		require.NoError(t, model.DB.Create(&users[index]).Error)
	}
	require.NoError(t, model.DB.Create(&model.CustomOAuthProvider{
		Id: providerId, Name: "Enterprise SSO", Slug: "multi-account-enterprise-sso",
	}).Error)
	require.NoError(t, model.DB.Create(&model.UserOAuthBinding{
		UserId: userIds[0], ProviderId: providerId, ProviderUserId: "enterprise-subject-98901",
	}).Error)
	require.NoError(t, model.UpsertGitHubEmailConflictEvidence(userIds[0], userIds[1], "Owner@Example.com", now-30))
	require.NoError(t, model.UpsertGitHubEmailConflictEvidence(userIds[0], userIds[1], "owner@example.com", now))

	page, err := ListMultiAccountClusters(1, 10, "owner@example.com")
	require.NoError(t, err)
	require.Equal(t, 1, page.Total)
	require.Equal(t, 1, page.Stats.EmailConflicts)
	require.Equal(t, "high", page.Items[0].RiskLevel)
	require.Equal(t, "owner@example.com", page.Items[0].Evidence[0].Email)
	require.Equal(t, 2, page.Items[0].Evidence[0].HitCount)
	require.Len(t, page.Items[0].Accounts, 2)
	require.Equal(t, "267706534", page.Items[0].Accounts[0].GitHubId)
	require.Equal(t, []MultiAccountOAuthIdentity{
		{ProviderKey: "github", ProviderName: "GitHub", ProviderUserId: "267706534"},
		{ProviderKey: "discord", ProviderName: "Discord", ProviderUserId: "discord-98901"},
		{ProviderKey: "oidc", ProviderName: "OIDC", ProviderUserId: "oidc-98901"},
		{ProviderKey: "wechat", ProviderName: "WeChat", ProviderUserId: "wechat-98901"},
		{ProviderKey: "telegram", ProviderName: "Telegram", ProviderUserId: "telegram-98901"},
		{ProviderKey: "qq", ProviderName: "QQ", ProviderUserId: "qq-98901"},
		{ProviderKey: "steam", ProviderName: "Steam", ProviderUserId: "steam-98901"},
		{ProviderKey: "linux_do", ProviderName: "Linux DO", ProviderUserId: "linux-do-98901"},
		{ProviderKey: "custom:98931", ProviderName: "Enterprise SSO", ProviderUserId: "enterprise-subject-98901"},
	}, page.Items[0].Accounts[0].OAuthIdentities)
	customPage, err := ListMultiAccountClusters(1, 10, "enterprise-subject-98901")
	require.NoError(t, err)
	require.Equal(t, 1, customPage.Total)
}

func TestMultiAccountSharedEnvironmentDoesNotAutoBan(t *testing.T) {
	setupRiskModels(t)
	userIds := []int{98911, 98912}
	cleanupMultiAccountTestData(t, userIds...)
	now := common.GetTimestamp()
	users := []model.User{
		{Id: userIds[0], Username: "shared_env_a", AffCode: "MULTISA", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, CreatedAt: now - 183},
		{Id: userIds[1], Username: "shared_env_b", AffCode: "MULTISB", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, CreatedAt: now - 100},
	}
	for index := range users {
		require.NoError(t, model.DB.Create(&users[index]).Error)
	}
	userAgent := "Mozilla/5.0 MultiAccountTest/1.0"
	require.NoError(t, model.LOG_DB.Create(&model.Log{
		UserId:    userIds[0],
		Username:  users[0].Username,
		CreatedAt: now - 50,
		Type:      model.LogTypeLogin,
		Ip:        "198.51.100.220",
		Other:     common.MapToJsonStr(map[string]interface{}{"user_agent": userAgent}),
	}).Error)
	require.NoError(t, model.LOG_DB.Create(&model.Log{
		UserId:    userIds[1],
		Username:  users[1].Username,
		CreatedAt: now - 40,
		Type:      model.LogTypeLogin,
		Ip:        "198.51.100.220",
		UserAgent: userAgent,
	}).Error)

	page, err := ListMultiAccountClusters(1, 10, "198.51.100.220")
	require.NoError(t, err)
	require.Equal(t, 1, page.Total)
	require.Equal(t, "high", page.Items[0].RiskLevel)
	require.Equal(t, "198.51.100.220", page.Items[0].Evidence[0].IP)
	require.Equal(t, userAgent, page.Items[0].Evidence[0].UserAgent)
	for _, userId := range userIds {
		user, getErr := model.GetUserById(userId, false)
		require.NoError(t, getErr)
		require.Equal(t, common.UserStatusEnabled, user.Status, "风险查询不得自动封禁账号")
	}
}

func TestRecordLoginLogStoresUserAgentColumn(t *testing.T) {
	setupRiskModels(t)
	userId := 98913
	cleanupMultiAccountTestData(t, userId)
	userAgent := "Mozilla/5.0 LoginAuditTest/1.0"
	model.RecordLoginLog(
		userId,
		"login_audit_user",
		"登录成功",
		"198.51.100.221",
		"",
		"login.success",
		nil,
		map[string]interface{}{"user_agent": userAgent},
	)
	var loginLog model.Log
	require.NoError(t, model.LOG_DB.Where("user_id = ? AND type = ?", userId, model.LogTypeLogin).Order("created_at DESC").First(&loginLog).Error)
	require.Equal(t, userAgent, loginLog.UserAgent)
}

func TestBanMultiAccountUserRequiresExplicitAction(t *testing.T) {
	setupRiskModels(t)
	userId := 98921
	cleanupMultiAccountTestData(t, userId)
	user := model.User{
		Id:       userId,
		Username: "manual_multi_ban",
		Email:    "manual-multi@example.com",
		AffCode:  "MULTIMA",
		Role:     common.RoleCommonUser,
		Status:   common.UserStatusEnabled,
	}
	require.NoError(t, model.DB.Create(&user).Error)

	result, err := BanMultiAccountUser(userId, 1, 0, "管理员确认多开账号")
	require.NoError(t, err)
	require.False(t, result.CanBan)
	require.Equal(t, common.UserStatusDisabled, result.Status)

	var banLog model.RiskBanLog
	require.NoError(t, model.DB.Where("user_id = ? AND rule_id = ?", userId, model.MultiAccountRuleID).First(&banLog).Error)
	require.Equal(t, 1, banLog.OperatorId)
	require.True(t, banLog.IsPermanent)
	require.Equal(t, "管理员确认多开账号", banLog.Reason)
}

func TestReviewedMultiAccountClusterClearsUntilNewEvidence(t *testing.T) {
	setupRiskModels(t)
	userIds := []int{98941, 98942}
	cleanupMultiAccountTestData(t, userIds...)
	now := common.GetTimestamp()
	users := []model.User{
		{Id: userIds[0], Username: "reviewed_multi_a", AffCode: "MULTIRA", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, CreatedAt: now - 120},
		{Id: userIds[1], Username: "reviewed_multi_b", AffCode: "MULTIRB", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, CreatedAt: now - 60},
	}
	for index := range users {
		require.NoError(t, model.DB.Create(&users[index]).Error)
	}
	require.NoError(t, model.UpsertGitHubEmailConflictEvidence(userIds[0], userIds[1], "reviewed-multi@example.com", now-30))

	pending, err := ListMultiAccountClusters(1, 10, "reviewed-multi@example.com")
	require.NoError(t, err)
	require.Equal(t, 1, pending.Total)
	require.Equal(t, 1, pending.Stats.TotalClusters)
	require.Equal(t, 1, pending.Stats.EmailConflicts)
	require.Equal(t, 2, pending.Stats.RelatedAccounts)

	_, err = BanMultiAccountUser(userIds[0], 1, 0, "管理员已审核多开账号")
	require.NoError(t, err)

	var reviewLog model.RiskBanLog
	require.NoError(t, model.DB.Where("user_id = ? AND rule_id = ?", userIds[0], model.MultiAccountRuleID).Order("created_at DESC").First(&reviewLog).Error)
	reviewed, err := ListMultiAccountClusters(1, 10, "reviewed-multi@example.com")
	require.NoError(t, err)
	require.Empty(t, reviewed.Items)
	require.Zero(t, reviewed.Total)
	require.Zero(t, reviewed.Stats.TotalClusters)
	require.Zero(t, reviewed.Stats.EmailConflicts)
	require.Zero(t, reviewed.Stats.RelatedAccounts)

	require.NoError(t, model.UpsertGitHubEmailConflictEvidence(userIds[0], userIds[1], "reviewed-multi@example.com", reviewLog.CreatedAt+1))
	reopened, err := ListMultiAccountClusters(1, 10, "reviewed-multi@example.com")
	require.NoError(t, err)
	require.Equal(t, 1, reopened.Total)
	require.Equal(t, 1, reopened.Stats.TotalClusters)
	require.Equal(t, 1, reopened.Stats.EmailConflicts)
}

func TestPassMultiAccountReviewClearsUntilNewEvidence(t *testing.T) {
	setupRiskModels(t)
	userIds := []int{98951, 98952}
	cleanupMultiAccountTestData(t, userIds...)
	now := common.GetTimestamp()
	users := []model.User{
		{Id: userIds[0], Username: "pass_multi_a", AffCode: "MULTIPA", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, CreatedAt: now - 120},
		{Id: userIds[1], Username: "pass_multi_b", AffCode: "MULTIPB", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, CreatedAt: now - 60},
	}
	for index := range users {
		require.NoError(t, model.DB.Create(&users[index]).Error)
	}
	require.NoError(t, model.UpsertGitHubEmailConflictEvidence(userIds[0], userIds[1], "pass-multi@example.com", now-30))

	pending, err := ListMultiAccountClusters(1, 10, "pass-multi@example.com")
	require.NoError(t, err)
	require.Equal(t, 1, pending.Total)

	require.NoError(t, PassMultiAccountReview(userIds, 1, "人工确认无异常", 0))

	// 通过审查不封禁任何账号
	for _, userId := range userIds {
		user, getErr := model.GetUserById(userId, false)
		require.NoError(t, getErr)
		require.Equal(t, common.UserStatusEnabled, user.Status, "通过审查不得封禁账号")
	}
	reviewed, err := ListMultiAccountClusters(1, 10, "pass-multi@example.com")
	require.NoError(t, err)
	require.Zero(t, reviewed.Total)
	require.Empty(t, reviewed.Items)

	// 出现更晚的证据后聚类重新出现（不进入白名单）
	require.NoError(t, model.UpsertGitHubEmailConflictEvidence(userIds[0], userIds[1], "pass-multi@example.com", common.GetTimestamp()+60))
	reopened, err := ListMultiAccountClusters(1, 10, "pass-multi@example.com")
	require.NoError(t, err)
	require.Equal(t, 1, reopened.Total)
}

func TestPassMultiAccountReviewValidatesInput(t *testing.T) {
	setupRiskModels(t)
	userId := 98961
	cleanupMultiAccountTestData(t, userId)
	require.NoError(t, model.DB.Create(&model.User{
		Id: userId, Username: "pass_multi_valid", AffCode: "MULTIPV",
		Role: common.RoleCommonUser, Status: common.UserStatusEnabled,
	}).Error)

	require.Error(t, PassMultiAccountReview(nil, 1, "", 0))
	require.Error(t, PassMultiAccountReview([]int{userId, 98999}, 1, "", 0))
	require.Error(t, PassMultiAccountReview([]int{userId}, 1, strings.Repeat("备", model.MultiAccountReviewNoteMaxLength+1), 0))
	require.NoError(t, PassMultiAccountReview([]int{userId, userId}, 1, "重复 ID 去重后写入", 0))
}

func TestMultiAccountClusterRiskLinkageFlagsAndScore(t *testing.T) {
	setupRiskModels(t)
	userIds := []int{98971, 98972}
	cleanupMultiAccountTestData(t, userIds...)
	now := common.GetTimestamp()
	users := []model.User{
		// 注册时间拉开，避免触发注册时间接近的加分，便于精确断言
		{Id: userIds[0], Username: "linkage_multi_a", AffCode: "MULTILA", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, CreatedAt: now - 10*86400},
		{Id: userIds[1], Username: "linkage_multi_b", AffCode: "MULTILB", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, CreatedAt: now - 60},
	}
	for index := range users {
		require.NoError(t, model.DB.Create(&users[index]).Error)
	}
	require.NoError(t, model.UpsertGitHubEmailConflictEvidence(userIds[0], userIds[1], "linkage-multi@example.com", now-30))
	require.NoError(t, model.UpsertCheckinRiskWatch(userIds[0], 7, 1, 10, 5, "联动测试"))
	require.NoError(t, model.CreateRiskBanLog(&model.RiskBanLog{
		Dimension:   model.RiskBanDimensionUser,
		UserId:      userIds[1],
		Username:    users[1].Username,
		Source:      model.RiskBanSourceManual,
		RuleId:      model.SessionRiskRuleID,
		RuleName:    model.SessionRiskRuleName,
		Action:      "disable_user",
		IsPermanent: true,
		CreatedAt:   now - 20,
	}))
	// 两个账号共用同一会话标识 → 双双命中共用会话
	for _, index := range []int{0, 1} {
		require.NoError(t, model.LOG_DB.Create(&model.Log{
			UserId:      userIds[index],
			Username:    users[index].Username,
			CreatedAt:   now - 10,
			Type:        model.LogTypeConsume,
			SessionHash: "linkage-session-hash",
		}).Error)
	}

	page, err := ListMultiAccountClusters(1, 10, "linkage-multi@example.com")
	require.NoError(t, err)
	require.Equal(t, 1, page.Total)
	cluster := page.Items[0]
	// 基础分 75+1=76，签到观察 +10，共用会话两个账号 +20，合计 106 → 封顶 100
	require.Equal(t, 100, cluster.RiskScore)
	require.Equal(t, "high", cluster.RiskLevel)

	byId := make(map[int]MultiAccountUser, len(cluster.Accounts))
	for _, account := range cluster.Accounts {
		byId[account.Id] = account
	}
	require.Equal(t, model.CheckinRiskStatusWatching, byId[userIds[0]].CheckinWatchStatus)
	require.Empty(t, byId[userIds[1]].CheckinWatchStatus)
	require.True(t, byId[userIds[1]].SessionRiskBanned)
	require.False(t, byId[userIds[0]].SessionRiskBanned)
	require.True(t, byId[userIds[0]].InSharedSession)
	require.True(t, byId[userIds[1]].InSharedSession)
}

// setProbeGuardConfig 通过真实配置管线写入探测防护配置。
func setProbeGuardConfig(t *testing.T, values map[string]string) {
	t.Helper()
	cfg := config.GlobalConfig.Get("probe_guard_setting")
	require.NotNil(t, cfg)
	require.NoError(t, config.UpdateConfigFromMap(cfg, values))
	t.Cleanup(func() {
		_ = config.UpdateConfigFromMap(cfg, map[string]string{
			"enabled":              "false",
			"dry_run":              "true",
			"ban_dimension":        "ip",
			"user_ban_enabled":     "false",
			"whitelist_groups":     "[]",
			"tiny_request_enabled": "false",
			"slow_scan_enabled":    "false",
		})
	})
}

// setErrorBanConfig 通过真实配置管线写入错误封禁配置。
func setErrorBanConfig(t *testing.T, values map[string]string) {
	t.Helper()
	cfg := config.GlobalConfig.Get("error_ban_setting")
	require.NotNil(t, cfg)
	require.NoError(t, config.UpdateConfigFromMap(cfg, values))
	t.Cleanup(func() {
		_ = config.UpdateConfigFromMap(cfg, map[string]string{"enabled": "false", "dry_run": "true", "whitelist_groups": "[]", "rules": "[]"})
		_ = risk_setting.RebuildRegexCache()
	})
}

// newRiskTestContext 构造带指定客户端 IP 的 gin 测试上下文。
func newRiskTestContext(t *testing.T, ip string) *gin.Context {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	req.RemoteAddr = ip + ":12345"
	c.Request = req
	return c
}

// TestProbeGuardSlidingWindow 验证滑动窗口的去重计数语义（纯内存路径）。
func TestProbeGuardSlidingWindow(t *testing.T) {
	oldRedis := common.RedisEnabled
	common.RedisEnabled = false
	t.Cleanup(func() { common.RedisEnabled = oldRedis })

	key := riskIPKey("probe_guard:test", "192.0.2.99")
	models := []string{"m1", "m2", "m3", "m4"}
	for i, m := range models {
		got := riskWindowAddDistinct(key, m, 60)
		require.EqualValues(t, i+1, got, "distinct count after adding %s", m)
	}
	// 重复模型不增加去重计数。
	require.EqualValues(t, 4, riskWindowAddDistinct(key, "m1", 60))
	// 第 5 个不同模型使计数达到 5。
	require.EqualValues(t, 5, riskWindowAddDistinct(key, "m5", 60))
}

func TestErrorBanLiveProgressBeforeThreshold(t *testing.T) {
	setupRiskModels(t)
	oldRedis := common.RedisEnabled
	common.RedisEnabled = false
	resetRiskLiveProgressForTest()
	t.Cleanup(func() {
		common.RedisEnabled = oldRedis
		resetRiskLiveProgressForTest()
	})
	setErrorBanConfig(t, map[string]string{
		"enabled":              "true",
		"dry_run":              "true",
		"window_seconds":       "300",
		"default_dimension":    "ip",
		"notify_user_enabled":  "false",
		"notify_admin_enabled": "false",
		"rules":                `[{"id":"live_before_threshold","name":"Live before threshold","pattern":"live_progress_error","enabled":true,"threshold":3,"dimension":"ip","tiers":[{"offense_count":1,"action":"temp_ip_ban","duration_minutes":1}]}]`,
	})
	require.NoError(t, risk_setting.RebuildRegexCache())

	ip := "198.51.100.171"
	processErrorBan(ErrorBanSnapshot{
		ClientIP:  ip,
		ErrorText: "live_progress_error",
		RequestId: "live-progress-before-threshold",
	})

	targets, total := GetRiskLiveTargets(RiskLiveSourceErrorBan, "live_before_threshold", "ip", "", 0, 10)
	require.Equal(t, 1, total)
	require.Len(t, targets, 1)
	require.Equal(t, ip, targets[0].Target)
	require.EqualValues(t, 1, targets[0].CurrentCount)
	require.Equal(t, 3, targets[0].Threshold)
	require.Equal(t, "observing", targets[0].Status)

	states, stateTotal, err := model.ListErrorBanIPStates(ip, 0, 10)
	require.NoError(t, err)
	require.Zero(t, stateTotal, "threshold前不应增加累计违规状态")
	require.Empty(t, states)

	ClearRiskLiveProgress(RiskLiveSourceErrorBan, risk_setting.DimensionIP, ip)
	_, total = GetRiskLiveTargets(RiskLiveSourceErrorBan, "live_before_threshold", "ip", "", 0, 10)
	require.Zero(t, total)
}

func TestProbeGuardLiveProgressUsesIndependentUserWindows(t *testing.T) {
	setupRiskModels(t)
	oldRedis := common.RedisEnabled
	common.RedisEnabled = false
	resetRiskLiveProgressForTest()
	t.Cleanup(func() {
		common.RedisEnabled = oldRedis
		resetRiskLiveProgressForTest()
	})
	setProbeGuardConfig(t, map[string]string{
		"enabled":                "true",
		"dry_run":                "true",
		"window_seconds":         "60",
		"distinct_model_count":   "3",
		"offense_dedupe_seconds": "60",
		"ban_dimension":          "user",
		"notify_user_enabled":    "false",
		"notify_admin_enabled":   "false",
	})

	users := []model.User{
		{Id: 97101, Username: "live_probe_a", AffCode: "LIVEPROBEA", Role: common.RoleCommonUser, Status: common.UserStatusEnabled},
		{Id: 97102, Username: "live_probe_b", AffCode: "LIVEPROBEB", Role: common.RoleCommonUser, Status: common.UserStatusEnabled},
	}
	for i := range users {
		require.NoError(t, model.DB.Create(&users[i]).Error)
		userId := users[i].Id
		t.Cleanup(func() { model.DB.Unscoped().Delete(&model.User{}, userId) })
	}

	ip := "198.51.100.172"
	require.Nil(t, CheckProbeGuard(newRiskTestContext(t, ip), &relaycommon.RelayInfo{UserId: users[0].Id, OriginModelName: "model-a"}))
	require.Nil(t, CheckProbeGuard(newRiskTestContext(t, ip), &relaycommon.RelayInfo{UserId: users[1].Id, OriginModelName: "model-b"}))

	targets, total := GetRiskLiveTargets(RiskLiveSourceProbeGuard, RiskLiveProbeGuardRuleID, risk_setting.DimensionUser, "", 0, 10)
	require.Equal(t, 2, total)
	require.Len(t, targets, 2)
	for _, target := range targets {
		require.EqualValues(t, 1, target.CurrentCount, "每个用户应维护独立的不同模型窗口")
		require.Equal(t, 3, target.Threshold)
		require.Equal(t, "observing", target.Status)
	}

	_, offenseTotal, err := model.ListProbeUserAbuseStates(ip, 0, 10)
	require.NoError(t, err)
	require.Zero(t, offenseTotal, "threshold前不应创建探针累计违规状态")
}

// TestProbeGuardCooldown 验证冷却锁的去重语义。
func TestProbeGuardCooldown(t *testing.T) {
	oldRedis := common.RedisEnabled
	common.RedisEnabled = false
	t.Cleanup(func() { common.RedisEnabled = oldRedis })

	key := "probe_guard:cooldown:test:192.0.2.120"
	require.True(t, riskCooldownAcquire(key, 60), "first acquire should succeed")
	require.False(t, riskCooldownAcquire(key, 60), "second acquire within cooldown should fail")
}

func TestRiskCooldownConcurrentAcquire(t *testing.T) {
	oldRedis := common.RedisEnabled
	common.RedisEnabled = false
	t.Cleanup(func() { common.RedisEnabled = oldRedis })

	key := fmt.Sprintf("risk:cooldown:concurrent:%d", common.GetTimestamp())
	var successes atomic.Int32
	var wg sync.WaitGroup
	for range 32 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if riskCooldownAcquire(key, 60) {
				successes.Add(1)
			}
		}()
	}
	wg.Wait()
	require.EqualValues(t, 1, successes.Load())
}

func TestRiskEventMemberUniqueAcrossCalls(t *testing.T) {
	seen := make(map[string]struct{}, 128)
	for range 128 {
		member := riskEventMember()
		if _, exists := seen[member]; exists {
			t.Fatalf("duplicate risk event member: %s", member)
		}
		seen[member] = struct{}{}
	}
}

func TestErrorBanRuleCombinedMatchers(t *testing.T) {
	rule := risk_setting.ErrorBanRule{
		Pattern:    `(?i)quota`,
		Keywords:   []string{"exceeded", "request"},
		ErrorCodes: []string{"insufficient_quota", "rate_limit_exceeded"},
	}
	compiled := risk_setting.CompiledRule{Rule: rule, Re: regexp.MustCompile(rule.Pattern)}
	require.True(t, compiled.Matches("Quota exceeded for this request", "insufficient_quota"))
	require.False(t, compiled.Matches("Quota exceeded", "insufficient_quota"), "all keywords must match")
	require.False(t, compiled.Matches("Quota exceeded for this request", "invalid_request_error"), "error code must match")
	require.False(t, compiled.Matches("Capacity exceeded for this request", "insufficient_quota"), "regex must match")

	wildcard := risk_setting.CompiledRule{Rule: risk_setting.ErrorBanRule{ErrorCodes: []string{"*"}}}
	require.True(t, wildcard.Matches("any upstream failure", "any_error_code"))
	require.True(t, wildcard.Matches("error without a structured code", ""))

	wildcardWithKeyword := risk_setting.CompiledRule{Rule: risk_setting.ErrorBanRule{
		Keywords:   []string{"timeout"},
		ErrorCodes: []string{"*"},
	}}
	require.True(t, wildcardWithKeyword.Matches("upstream timeout", "gateway_error"))
	require.False(t, wildcardWithKeyword.Matches("upstream rejected", "gateway_error"), "configured keyword must still match")
}

func TestErrorBanRetryFailureRequiresRuleOptIn(t *testing.T) {
	baseRule := risk_setting.CompiledRule{Rule: risk_setting.ErrorBanRule{
		ErrorCodes: []string{"upstream_error"},
	}}
	retrySnapshot := ErrorBanSnapshot{ErrorCode: "upstream_error", RetryFailure: true}
	finalSnapshot := ErrorBanSnapshot{ErrorCode: "upstream_error"}

	require.False(t, shouldProcessErrorBanRule(retrySnapshot, baseRule))
	require.True(t, shouldProcessErrorBanRule(finalSnapshot, baseRule))

	baseRule.Rule.CountRetries = true
	require.True(t, shouldProcessErrorBanRule(retrySnapshot, baseRule))
}

func TestErrorBanWildcardCountsAllErrors(t *testing.T) {
	setupRiskModels(t)
	setErrorBanConfig(t, map[string]string{
		"enabled":              "true",
		"dry_run":              "false",
		"window_seconds":       "300",
		"default_dimension":    "ip",
		"notify_user_enabled":  "false",
		"notify_admin_enabled": "false",
		"rules": `[{
			"id":"all_errors",
			"name":"All errors",
			"pattern":"",
			"keywords":[],
			"error_codes":["*"],
			"enabled":true,
			"threshold":2,
			"dimension":"ip",
			"tiers":[{"offense_count":1,"action":"temp_ip_ban","duration_minutes":1}]
		}]`,
	})
	require.NoError(t, risk_setting.RebuildRegexCache())

	ip := "198.51.100.133"
	processErrorBan(ErrorBanSnapshot{
		ClientIP: ip, ErrorText: "first arbitrary failure", StatusCode: http.StatusBadGateway, RequestId: "wildcard-error-1",
	})
	_, err := model.GetIPBanByTarget(ip)
	require.Error(t, err, "the first error must remain below the threshold")

	processErrorBan(ErrorBanSnapshot{
		ClientIP: ip, ErrorText: "second unrelated failure", ErrorCode: "upstream_error", StatusCode: http.StatusServiceUnavailable, RequestId: "wildcard-error-2",
	})
	ban, err := model.GetIPBanByTarget(ip)
	require.NoError(t, err)
	require.NotZero(t, ban.ExpiresAt)
}

func TestErrorBanRuleUsesIndependentTiers(t *testing.T) {
	rule := risk_setting.ErrorBanRule{Tiers: []risk_setting.ErrorBanTier{
		{OffenseCount: 1, Action: risk_setting.TierActionTempIPBan, DurationMinutes: 5},
		{OffenseCount: 3, Action: risk_setting.TierActionDisableUser, DurationMinutes: 10},
	}}
	tier, ok := rule.MatchTier(3)
	require.True(t, ok)
	require.Equal(t, risk_setting.TierActionDisableUser, tier.Action)
	require.Equal(t, 10, tier.DurationMinutes)
}

func TestErrorBanLegacyTiersMigratePerRule(t *testing.T) {
	setting := risk_setting.ErrorBanSetting{
		WindowSeconds:    300,
		DefaultDimension: risk_setting.DimensionIP,
		Rules: []risk_setting.ErrorBanRule{{
			Id: "legacy", Pattern: "legacy", Enabled: true, Threshold: 1,
		}},
		Tiers: []risk_setting.ErrorBanTier{{
			OffenseCount: 1, Action: risk_setting.TierActionTempIPBan, DurationMinutes: 15,
		}},
	}
	setting.Normalize()
	require.Len(t, setting.Rules[0].Tiers, 1)
	require.Equal(t, 15, setting.Rules[0].Tiers[0].DurationMinutes)
	setting.Rules[0].Tiers[0].DurationMinutes = 99
	require.Equal(t, 15, setting.Tiers[0].DurationMinutes, "migrated tiers must not share backing storage")
}

// TestProbeGuardNormalizeIP 验证客户端 IP 规范化拒绝非公网地址。
func TestProbeGuardNormalizeIP(t *testing.T) {
	cases := []struct {
		ip   string
		want bool
	}{
		{"203.0.113.5", true},
		{"8.8.8.8", true},
		{"10.0.0.1", false},          // 私网
		{"192.168.1.1", false},       // 私网
		{"127.0.0.1", false},         // 环回
		{"100.64.0.1", false},        // CGNAT
		{"169.254.1.1", false},       // 链路本地
		{"::ffff:203.0.113.5", true}, // IPv4 映射 IPv6
		{"not-an-ip", false},
	}
	for _, tc := range cases {
		_, ok := normalizeProbeClientIP(tc.ip)
		require.Equal(t, tc.want, ok, "ip=%s", tc.ip)
	}
}

// TestProbeGuardBanTier 验证违规次数到封禁时长的映射。
func TestProbeGuardBanTier(t *testing.T) {
	setting := risk_setting.ProbeGuardSetting{
		FirstIPBanMinutes:     10,
		SecondIPBanMinutes:    60,
		PermanentOffenseCount: 3,
	}
	duration, permanent := probeBanTier(1, setting)
	require.Equal(t, 10, duration)
	require.False(t, permanent)

	duration, permanent = probeBanTier(2, setting)
	require.Equal(t, 60, duration)
	require.False(t, permanent)

	_, permanent = probeBanTier(3, setting)
	require.True(t, permanent)
}

func TestRiskRequestGroup(t *testing.T) {
	relayInfo := &relaycommon.RelayInfo{
		UsingGroup: " active ",
		TokenGroup: "token",
		UserGroup:  "user",
	}
	require.Equal(t, "active", riskRequestGroup(relayInfo))

	relayInfo.UsingGroup = ""
	require.Equal(t, "token", riskRequestGroup(relayInfo))

	relayInfo.TokenGroup = ""
	require.Equal(t, "user", riskRequestGroup(relayInfo))
	require.Empty(t, riskRequestGroup(nil))
}

func TestRiskGroupWhitelist(t *testing.T) {
	setupRiskModels(t)
	setProbeGuardConfig(t, map[string]string{
		"enabled":                "true",
		"dry_run":                "false",
		"distinct_model_count":   "2",
		"offense_dedupe_seconds": "60",
		"whitelist_groups":       `["trusted"]`,
		"notify_user_enabled":    "false",
		"notify_admin_enabled":   "false",
	})

	userID := 94004
	require.NoError(t, model.DB.Create(&model.User{
		Id: userID, Username: "risk_group_whitelist", AffCode: "RISKGROUP", Role: common.RoleCommonUser, Status: common.UserStatusEnabled,
	}).Error)

	ip := "198.51.100.90"
	for i := range 2 {
		require.Nil(t, CheckProbeGuard(
			newRiskTestContext(t, ip),
			&relaycommon.RelayInfo{UserId: userID, UsingGroup: "trusted", OriginModelName: fmt.Sprintf("trusted-model-%d", i)},
		))
	}
	states, total, err := model.ListProbeIPAbuseStates(ip, 0, 10)
	require.NoError(t, err)
	require.Zero(t, total)
	require.Empty(t, states)

	setErrorBanConfig(t, map[string]string{
		"enabled":              "true",
		"dry_run":              "false",
		"whitelist_groups":     `["trusted"]`,
		"notify_user_enabled":  "false",
		"notify_admin_enabled": "false",
		"rules":                `[{"id":"blocked_error","name":"Blocked error","pattern":"blocked_error","enabled":true,"threshold":1,"dimension":"ip"}]`,
		"tiers":                `[{"offense_count":1,"action":"temp_ip_ban","duration_minutes":30}]`,
	})
	require.NoError(t, risk_setting.RebuildRegexCache())
	processErrorBan(ErrorBanSnapshot{
		ClientIP:   ip,
		UserId:     userID,
		ErrorText:  "blocked_error",
		StatusCode: http.StatusBadRequest,
		RequestId:  "trusted-error-request",
		Group:      "trusted",
	})
	_, err = model.GetIPBanByTarget(ip)
	require.Error(t, err, "whitelisted group must not be banned")
}

func TestProbeGuardUserBanUsesSharedSecondTier(t *testing.T) {
	setupRiskModels(t)
	userID := 94021
	require.NoError(t, model.DB.Create(&model.User{
		Id: userID, Username: "probe_temp_user_ban", AffCode: "PROBETMP", Role: common.RoleCommonUser, Status: common.UserStatusEnabled,
	}).Error)
	t.Cleanup(func() { model.DB.Unscoped().Delete(&model.User{}, userID) })

	now := common.GetTimestamp()
	setting := risk_setting.ProbeGuardSetting{
		FirstIPBanMinutes:     1,
		SecondIPBanMinutes:    5,
		PermanentOffenseCount: 3,
		UserBanReason:         "probe temporary ban",
		NotifyUserEnabled:     false,
	}
	userBase := (&model.User{Id: userID, Username: "probe_temp_user_ban"}).ToBaseUser()
	applyProbeGuardUserBan(setting, "198.51.100.121", userBase, "model-a,model-b", 2, now)

	var banned model.User
	require.NoError(t, model.DB.First(&banned, userID).Error)
	require.Equal(t, common.UserStatusDisabled, banned.Status)
	require.Equal(t, now+300, banned.DisabledUntil)
	var log model.RiskBanLog
	require.NoError(t, model.DB.Where("user_id = ? AND source = ? AND dimension = ?", userID, model.RiskBanSourceProbeGuard, model.RiskBanDimensionUser).Last(&log).Error)
	require.False(t, log.IsPermanent)
	require.Equal(t, 5, log.DurationMinutes)
	require.Equal(t, now+300, log.UnbanAt)
}

func TestErrorBanTemporaryUserBan(t *testing.T) {
	setupRiskModels(t)
	userID := 94022
	require.NoError(t, model.DB.Create(&model.User{
		Id: userID, Username: "error_temp_user_ban", AffCode: "ERRORTMP", Role: common.RoleCommonUser, Status: common.UserStatusEnabled,
	}).Error)
	t.Cleanup(func() { model.DB.Unscoped().Delete(&model.User{}, userID) })

	now := common.GetTimestamp()
	applyErrorBanUserBan(
		risk_setting.ErrorBanSetting{NotifyUserEnabled: false},
		ErrorBanSnapshot{UserId: userID, Username: "error_temp_user_ban", ClientIP: "198.51.100.122", ErrorText: "test error"},
		RiskBanInfo{
			Source: model.RiskBanSourceErrorBan, UserId: userID, Username: "error_temp_user_ban", Reason: "error temporary ban", DurationMinutes: 2,
			BannedAt: now, RuleId: "temporary-user", RuleName: "Temporary user", OffenseCount: 1,
		},
	)

	var banned model.User
	require.NoError(t, model.DB.First(&banned, userID).Error)
	require.Equal(t, common.UserStatusDisabled, banned.Status)
	require.Equal(t, now+120, banned.DisabledUntil)
	var log model.RiskBanLog
	require.NoError(t, model.DB.Where("user_id = ? AND source = ? AND dimension = ?", userID, model.RiskBanSourceErrorBan, model.RiskBanDimensionUser).Last(&log).Error)
	require.False(t, log.IsPermanent)
	require.Equal(t, 2, log.DurationMinutes)
	require.Equal(t, now+120, log.UnbanAt)
}

// TestProbeGuardTrigger 端到端验证：5 个不同模型触发封禁，4 个不触发，冷却防止重复触发，管理员豁免。
func TestProbeGuardTrigger(t *testing.T) {
	setupRiskModels(t)
	setProbeGuardConfig(t, map[string]string{
		"enabled":                 "true",
		"dry_run":                 "false",
		"window_seconds":          "60",
		"distinct_model_count":    "5",
		"first_ip_ban_minutes":    "10",
		"second_ip_ban_minutes":   "60",
		"permanent_offense_count": "3",
		"offense_dedupe_seconds":  "60",
		"ban_dimension":           "ip",
		"notify_user_enabled":     "false",
		"notify_admin_enabled":    "false",
	})

	// 普通用户。
	require.NoError(t, model.DB.Create(&model.User{
		Id: 91001, Username: "probe_common", AffCode: "PROBECOMMON", Role: common.RoleCommonUser, Status: common.UserStatusEnabled,
	}).Error)
	// 管理员用户。
	require.NoError(t, model.DB.Create(&model.User{
		Id: 92002, Username: "probe_admin", AffCode: "PROBEADMIN", Role: common.RoleAdminUser, Status: common.UserStatusEnabled,
	}).Error)

	ip := "198.51.100.10"
	// 前 4 个不同模型：不触发。
	for i := range 4 {
		c := newRiskTestContext(t, ip)
		info := &relaycommon.RelayInfo{UserId: 91001, OriginModelName: fmt.Sprintf("model-%d", i)}
		require.Nil(t, CheckProbeGuard(c, info), "request %d should not trigger", i)
	}
	// 尚无封禁。
	_, err := model.GetIPBanByTarget(ip)
	require.Error(t, err)

	// 第 5 个不同模型：触发。
	c := newRiskTestContext(t, ip)
	apiErr := CheckProbeGuard(c, &relaycommon.RelayInfo{UserId: 91001, OriginModelName: "model-4"})
	require.NotNil(t, apiErr)
	require.Equal(t, types.ErrorCodeBulkProbeDetected, apiErr.GetErrorCode())
	require.Equal(t, http.StatusTooManyRequests, apiErr.StatusCode)

	// IP 封禁已创建，且为首次临时封禁。
	ban, err := model.GetIPBanByTarget(ip)
	require.NoError(t, err)
	require.NotZero(t, ban.ExpiresAt)

	// 冷却窗口内的第 6 个不同模型：不再重复触发（返回 nil）。
	c2 := newRiskTestContext(t, ip)
	require.Nil(t, CheckProbeGuard(c2, &relaycommon.RelayInfo{UserId: 91001, OriginModelName: "model-5"}))

	// 管理员豁免：发送 6 个不同模型也不触发。
	adminIP := "198.51.100.30"
	for i := range 6 {
		c := newRiskTestContext(t, adminIP)
		info := &relaycommon.RelayInfo{UserId: 92002, OriginModelName: fmt.Sprintf("admin-model-%d", i)}
		require.Nil(t, CheckProbeGuard(c, info))
	}
	_, err = model.GetIPBanByTarget(adminIP)
	require.Error(t, err, "admin IP must not be banned")
}

func TestProbeGuardDryRunRecordsStateWithoutBan(t *testing.T) {
	setupRiskModels(t)
	setProbeGuardConfig(t, map[string]string{
		"enabled":                "true",
		"dry_run":                "true",
		"window_seconds":         "60",
		"distinct_model_count":   "2",
		"offense_dedupe_seconds": "60",
		"ban_dimension":          "ip",
		"notify_user_enabled":    "false",
		"notify_admin_enabled":   "false",
	})

	userID := 93003
	require.NoError(t, model.DB.Create(&model.User{
		Id: userID, Username: "probe_dry_run", AffCode: "PROBEDRYRUN", Role: common.RoleCommonUser, Status: common.UserStatusEnabled,
	}).Error)

	ip := "198.51.100.80"
	require.Nil(t, CheckProbeGuard(
		newRiskTestContext(t, ip),
		&relaycommon.RelayInfo{UserId: userID, OriginModelName: "dry-model-1"},
	))
	require.Nil(t, CheckProbeGuard(
		newRiskTestContext(t, ip),
		&relaycommon.RelayInfo{UserId: userID, OriginModelName: "dry-model-2"},
	))

	states, total, err := model.ListProbeIPAbuseStates(ip, 0, 10)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, states, 1)
	require.Equal(t, 1, states[0].OffenseCount)
	_, err = model.GetIPBanByTarget(ip)
	require.Error(t, err, "dry-run mode must not create an active IP ban")
}

func TestProbeGuardUserOnlyDimensionDoesNotBanIP(t *testing.T) {
	setupRiskModels(t)
	setProbeGuardConfig(t, map[string]string{
		"enabled":                 "true",
		"dry_run":                 "false",
		"ban_dimension":           "user",
		"window_seconds":          "60",
		"distinct_model_count":    "2",
		"offense_dedupe_seconds":  "60",
		"first_ip_ban_minutes":    "1",
		"second_ip_ban_minutes":   "5",
		"permanent_offense_count": "3",
		"user_ban_reason":         "probe user-only ban",
		"notify_user_enabled":     "false",
		"notify_admin_enabled":    "false",
	})

	userID := 94031
	require.NoError(t, model.DB.Create(&model.User{
		Id: userID, Username: "probe_user_only", AffCode: "PROBEUSERONLY", Role: common.RoleCommonUser, Status: common.UserStatusEnabled,
	}).Error)
	t.Cleanup(func() { model.DB.Unscoped().Delete(&model.User{}, userID) })

	ip := "198.51.100.131"
	require.Nil(t, CheckProbeGuard(
		newRiskTestContext(t, ip),
		&relaycommon.RelayInfo{UserId: userID, OriginModelName: "user-only-model-1"},
	))
	apiErr := CheckProbeGuard(
		newRiskTestContext(t, ip),
		&relaycommon.RelayInfo{UserId: userID, OriginModelName: "user-only-model-2"},
	)
	require.NotNil(t, apiErr)
	require.Equal(t, http.StatusTooManyRequests, apiErr.StatusCode)

	_, err := model.GetIPBanByTarget(ip)
	require.Error(t, err, "user-only dimension must not create an IP ban")
	ipStates, ipTotal, err := model.ListProbeIPAbuseStates(ip, 0, 10)
	require.NoError(t, err)
	require.Zero(t, ipTotal, "user-only dimension must not create IP offense state")
	require.Empty(t, ipStates)
	userStates, userTotal, err := model.ListProbeUserAbuseStates(ip, 0, 10)
	require.NoError(t, err)
	require.EqualValues(t, 1, userTotal)
	require.Len(t, userStates, 1)
	require.Equal(t, 1, userStates[0].OffenseCount)
	var user model.User
	require.NoError(t, model.DB.First(&user, userID).Error)
	require.Equal(t, common.UserStatusDisabled, user.Status)
	require.NotZero(t, user.DisabledUntil)

	var ipLogs int64
	require.NoError(t, model.DB.Model(&model.RiskBanLog{}).
		Where("user_id = ? AND source = ? AND dimension = ?", userID, model.RiskBanSourceProbeGuard, model.RiskBanDimensionIP).
		Count(&ipLogs).Error)
	require.Zero(t, ipLogs)
	var userLogs int64
	require.NoError(t, model.DB.Model(&model.RiskBanLog{}).
		Where("user_id = ? AND source = ? AND dimension = ?", userID, model.RiskBanSourceProbeGuard, model.RiskBanDimensionUser).
		Count(&userLogs).Error)
	require.EqualValues(t, 1, userLogs)
	var userLog model.RiskBanLog
	require.NoError(t, model.DB.Where("user_id = ? AND source = ? AND dimension = ?", userID, model.RiskBanSourceProbeGuard, model.RiskBanDimensionUser).Last(&userLog).Error)
	require.Equal(t, 1, userLog.DurationMinutes)
	require.False(t, userLog.IsPermanent)
}

func TestProbeGuardBothDimensionRecordsBothTierStates(t *testing.T) {
	setupRiskModels(t)
	setProbeGuardConfig(t, map[string]string{
		"enabled":                 "true",
		"dry_run":                 "true",
		"ban_dimension":           "both",
		"window_seconds":          "60",
		"distinct_model_count":    "2",
		"offense_dedupe_seconds":  "60",
		"first_ip_ban_minutes":    "1",
		"second_ip_ban_minutes":   "5",
		"permanent_offense_count": "3",
		"notify_user_enabled":     "false",
		"notify_admin_enabled":    "false",
	})

	userID := 94032
	require.NoError(t, model.DB.Create(&model.User{
		Id: userID, Username: "probe_both_dimensions", AffCode: "PROBEBOTH", Role: common.RoleCommonUser, Status: common.UserStatusEnabled,
	}).Error)
	t.Cleanup(func() { model.DB.Unscoped().Delete(&model.User{}, userID) })

	ip := "198.51.100.132"
	for _, modelName := range []string{"both-model-1", "both-model-2"} {
		require.Nil(t, CheckProbeGuard(
			newRiskTestContext(t, ip),
			&relaycommon.RelayInfo{UserId: userID, OriginModelName: modelName},
		))
	}

	ipStates, ipTotal, err := model.ListProbeIPAbuseStates(ip, 0, 10)
	require.NoError(t, err)
	require.EqualValues(t, 1, ipTotal)
	require.Equal(t, 1, ipStates[0].OffenseCount)
	userStates, userTotal, err := model.ListProbeUserAbuseStates(ip, 0, 10)
	require.NoError(t, err)
	require.EqualValues(t, 1, userTotal)
	require.Equal(t, 1, userStates[0].OffenseCount)

	var logs []model.RiskBanLog
	require.NoError(t, model.DB.Where("user_id = ? AND source = ?", userID, model.RiskBanSourceProbeGuard).Order("dimension").Find(&logs).Error)
	require.Len(t, logs, 2)
	for _, log := range logs {
		require.True(t, log.DryRun)
		require.Equal(t, 1, log.DurationMinutes)
		require.False(t, log.IsPermanent)
	}
}

// TestErrorBan 端到端验证错误封禁：正则匹配累计窗口、阈值触发阶梯、RequestId 去重、配置热更新重建缓存。
func TestErrorBan(t *testing.T) {
	setupRiskModels(t)
	setErrorBanConfig(t, map[string]string{
		"enabled":              "true",
		"dry_run":              "false",
		"window_seconds":       "300",
		"default_dimension":    "ip",
		"notify_user_enabled":  "false",
		"notify_admin_enabled": "false",
		"rules":                `[{"id":"invalid_key","name":"Invalid key","pattern":"invalid_api_key","enabled":true,"threshold":3,"dimension":"ip"}]`,
		"tiers":                `[{"offense_count":1,"action":"temp_ip_ban","duration_minutes":30}]`,
	})
	require.NoError(t, risk_setting.RebuildRegexCache())

	// 正则缓存已构建。
	rules := risk_setting.GetCompiledRules()
	require.Len(t, rules, 1)
	require.True(t, rules[0].Re.MatchString("status_code=401, invalid_api_key: incorrect key"))
	require.False(t, rules[0].Re.MatchString("status_code=500, upstream timeout"))

	ip := "198.51.100.50"
	baseSnap := ErrorBanSnapshot{
		ClientIP:   ip,
		UserId:     0,
		ErrorText:  "status_code=401, invalid_api_key: incorrect api key provided",
		StatusCode: 401,
	}
	// 前两次命中：未达阈值，不封禁。
	for i := range 2 {
		snap := baseSnap
		snap.RequestId = fmt.Sprintf("errban-req-%d", i)
		processErrorBan(snap)
	}
	_, err := model.GetIPBanByTarget(ip)
	require.Error(t, err, "no ban before threshold")

	// 第 3 次命中：达到阈值，触发阶梯 temp_ip_ban。
	snap := baseSnap
	snap.RequestId = "errban-req-2"
	processErrorBan(snap)
	ban, err := model.GetIPBanByTarget(ip)
	require.NoError(t, err, "ban expected after threshold")
	require.NotZero(t, ban.ExpiresAt)

	// 不匹配规则的错误文本：不计数、不封禁。
	otherIP := "198.51.100.51"
	for i := range 5 {
		snap := ErrorBanSnapshot{
			ClientIP:   otherIP,
			ErrorText:  "status_code=500, upstream timeout",
			StatusCode: 500,
			RequestId:  fmt.Sprintf("nomatch-req-%d", i),
		}
		processErrorBan(snap)
	}
	_, err = model.GetIPBanByTarget(otherIP)
	require.Error(t, err, "non-matching errors must not ban")

	// 配置热更新：更换规则后重建缓存，旧规则不再生效。
	setErrorBanConfig(t, map[string]string{
		"rules": `[{"id":"upstream_timeout","name":"Timeout","pattern":"upstream timeout","enabled":true,"threshold":2,"dimension":"ip"}]`,
	})
	require.NoError(t, risk_setting.RebuildRegexCache())
	rules = risk_setting.GetCompiledRules()
	require.Len(t, rules, 1)
	require.Equal(t, "upstream_timeout", rules[0].Rule.Id)
	require.True(t, rules[0].Re.MatchString("status_code=500, upstream timeout"))
	require.False(t, rules[0].Re.MatchString("invalid_api_key"))
}

// TestProbeGuardTinyRequestTrigger 验证规则A：同一形状（模型|UA|输入token数）的小请求达到阈值后触发封禁。
func TestProbeGuardTinyRequestTrigger(t *testing.T) {
	setupRiskModels(t)
	setProbeGuardConfig(t, map[string]string{
		"enabled":                 "true",
		"dry_run":                 "false",
		"window_seconds":          "60",
		"distinct_model_count":    "10", // scan 规则阈值拉高，隔离 tiny 规则
		"first_ip_ban_minutes":    "10",
		"second_ip_ban_minutes":   "60",
		"permanent_offense_count": "3",
		"offense_dedupe_seconds":  "60",
		"ban_dimension":           "ip",
		"notify_user_enabled":     "false",
		"notify_admin_enabled":    "false",
		"tiny_request_enabled":    "true",
		"tiny_max_prompt_tokens":  "200",
		"tiny_repeat_count":       "3",
		"tiny_max_shape_count":    "3",
	})

	userID := 95011
	require.NoError(t, model.DB.Create(&model.User{
		Id: userID, Username: "probe_tiny", AffCode: "PROBETINY", Role: common.RoleCommonUser, Status: common.UserStatusEnabled,
	}).Error)
	t.Cleanup(func() { model.DB.Unscoped().Delete(&model.User{}, userID) })

	ip := "198.51.100.140"
	newTinyInfo := func() *relaycommon.RelayInfo {
		info := &relaycommon.RelayInfo{UserId: userID, OriginModelName: "tiny-model", RelayFormat: types.RelayFormatOpenAI}
		info.SetEstimatePromptTokens(87)
		return info
	}
	// 前两次相同形状的小请求：不触发。
	for i := range 2 {
		require.Nil(t, CheckProbeGuard(newRiskTestContext(t, ip), newTinyInfo()), "request %d should not trigger", i)
	}
	_, err := model.GetIPBanByTarget(ip)
	require.Error(t, err)

	// 第三次：达到阈值，触发。
	apiErr := CheckProbeGuard(newRiskTestContext(t, ip), newTinyInfo())
	require.NotNil(t, apiErr)
	require.Equal(t, types.ErrorCodeBulkProbeDetected, apiErr.GetErrorCode())
	require.Equal(t, http.StatusTooManyRequests, apiErr.StatusCode)

	_, err = model.GetIPBanByTarget(ip)
	require.NoError(t, err)
	var log model.RiskBanLog
	require.NoError(t, model.DB.Where("target_ip = ? AND source = ?", ip, model.RiskBanSourceProbeGuard).Last(&log).Error)
	require.Contains(t, log.Reason, "高频重复小请求探测")
	require.Contains(t, log.Models, "tiny-model|", "封禁日志应记录触发形状")
}

// TestProbeGuardTinyRequestShapeDiversitySkips 验证形状种类超过上限时不判定为测活（排除正常批量调用）。
func TestProbeGuardTinyRequestShapeDiversitySkips(t *testing.T) {
	setupRiskModels(t)
	setProbeGuardConfig(t, map[string]string{
		"enabled":                "true",
		"dry_run":                "false",
		"window_seconds":         "60",
		"distinct_model_count":   "10",
		"offense_dedupe_seconds": "60",
		"ban_dimension":          "ip",
		"notify_user_enabled":    "false",
		"notify_admin_enabled":   "false",
		"tiny_request_enabled":   "true",
		"tiny_max_prompt_tokens": "200",
		"tiny_repeat_count":      "3",
		"tiny_max_shape_count":   "2",
	})

	userID := 95012
	require.NoError(t, model.DB.Create(&model.User{
		Id: userID, Username: "probe_tiny_diverse", AffCode: "PROBETINYD", Role: common.RoleCommonUser, Status: common.UserStatusEnabled,
	}).Error)
	t.Cleanup(func() { model.DB.Unscoped().Delete(&model.User{}, userID) })

	ip := "198.51.100.141"
	// 3 个不同形状（不同模型）的小请求：总数达阈值但形状数超限，不触发。
	for i := range 3 {
		info := &relaycommon.RelayInfo{UserId: userID, OriginModelName: fmt.Sprintf("diverse-model-%d", i), RelayFormat: types.RelayFormatOpenAI}
		info.SetEstimatePromptTokens(50)
		require.Nil(t, CheckProbeGuard(newRiskTestContext(t, ip), info), "diverse shape %d should not trigger", i)
	}
	_, err := model.GetIPBanByTarget(ip)
	require.Error(t, err, "形状多样的请求不应触发封禁")
}

// TestProbeGuardTinyRequestLargePromptNotCounted 验证输入 token 数超过上限的请求不计入 tiny 规则。
func TestProbeGuardTinyRequestLargePromptNotCounted(t *testing.T) {
	setupRiskModels(t)
	setProbeGuardConfig(t, map[string]string{
		"enabled":                "true",
		"dry_run":                "false",
		"window_seconds":         "60",
		"distinct_model_count":   "10",
		"offense_dedupe_seconds": "60",
		"ban_dimension":          "ip",
		"notify_user_enabled":    "false",
		"notify_admin_enabled":   "false",
		"tiny_request_enabled":   "true",
		"tiny_max_prompt_tokens": "200",
		"tiny_repeat_count":      "3",
		"tiny_max_shape_count":   "3",
	})

	userID := 95013
	require.NoError(t, model.DB.Create(&model.User{
		Id: userID, Username: "probe_tiny_large", AffCode: "PROBETINYL", Role: common.RoleCommonUser, Status: common.UserStatusEnabled,
	}).Error)
	t.Cleanup(func() { model.DB.Unscoped().Delete(&model.User{}, userID) })

	ip := "198.51.100.142"
	for i := range 5 {
		info := &relaycommon.RelayInfo{UserId: userID, OriginModelName: "large-model", RelayFormat: types.RelayFormatOpenAI}
		info.SetEstimatePromptTokens(500) // 超过 tiny_max_prompt_tokens
		require.Nil(t, CheckProbeGuard(newRiskTestContext(t, ip), info), "large prompt %d should not trigger", i)
	}
	_, err := model.GetIPBanByTarget(ip)
	require.Error(t, err)

	_, total := GetRiskLiveTargets(RiskLiveSourceProbeGuard, RiskLiveProbeGuardTinyRuleID, risk_setting.DimensionIP, ip, 0, 10)
	require.Zero(t, total, "超限请求不应创建 tiny 规则的实时窗口")
}

// TestProbeGuardTinyRequestEmbeddingNotCounted 验证 tiny 规则只覆盖对话类接口：embedding 请求不计数。
func TestProbeGuardTinyRequestEmbeddingNotCounted(t *testing.T) {
	setupRiskModels(t)
	setProbeGuardConfig(t, map[string]string{
		"enabled":                "true",
		"dry_run":                "false",
		"window_seconds":         "60",
		"distinct_model_count":   "10",
		"offense_dedupe_seconds": "60",
		"ban_dimension":          "ip",
		"notify_user_enabled":    "false",
		"notify_admin_enabled":   "false",
		"tiny_request_enabled":   "true",
		"tiny_max_prompt_tokens": "200",
		"tiny_repeat_count":      "3",
		"tiny_max_shape_count":   "3",
	})

	userID := 95015
	require.NoError(t, model.DB.Create(&model.User{
		Id: userID, Username: "probe_tiny_embed", AffCode: "PROBETINYE", Role: common.RoleCommonUser, Status: common.UserStatusEnabled,
	}).Error)
	t.Cleanup(func() { model.DB.Unscoped().Delete(&model.User{}, userID) })

	ip := "198.51.100.144"
	for i := range 5 {
		info := &relaycommon.RelayInfo{UserId: userID, OriginModelName: "text-embedding-3-small", RelayFormat: types.RelayFormatEmbedding}
		info.SetEstimatePromptTokens(20)
		require.Nil(t, CheckProbeGuard(newRiskTestContext(t, ip), info), "embedding request %d should not trigger", i)
	}
	_, err := model.GetIPBanByTarget(ip)
	require.Error(t, err)

	_, total := GetRiskLiveTargets(RiskLiveSourceProbeGuard, RiskLiveProbeGuardTinyRuleID, risk_setting.DimensionIP, ip, 0, 10)
	require.Zero(t, total, "embedding 请求不应创建 tiny 规则的实时窗口")
}

// TestProbeGuardSlowScanTrigger 验证规则B：长窗口内不同模型数达到阈值后触发低速扫描封禁。
func TestProbeGuardSlowScanTrigger(t *testing.T) {
	setupRiskModels(t)
	setProbeGuardConfig(t, map[string]string{
		"enabled":                        "true",
		"dry_run":                        "false",
		"window_seconds":                 "60",
		"distinct_model_count":           "10", // scan 规则阈值拉高，隔离 slow 规则
		"first_ip_ban_minutes":           "10",
		"second_ip_ban_minutes":          "60",
		"permanent_offense_count":        "3",
		"offense_dedupe_seconds":         "60",
		"ban_dimension":                  "ip",
		"notify_user_enabled":            "false",
		"notify_admin_enabled":           "false",
		"slow_scan_enabled":              "true",
		"slow_scan_window_seconds":       "3600",
		"slow_scan_distinct_model_count": "3",
	})

	userID := 95014
	require.NoError(t, model.DB.Create(&model.User{
		Id: userID, Username: "probe_slow", AffCode: "PROBESLOW", Role: common.RoleCommonUser, Status: common.UserStatusEnabled,
	}).Error)
	t.Cleanup(func() { model.DB.Unscoped().Delete(&model.User{}, userID) })

	ip := "198.51.100.143"
	// 前 2 个不同模型：不触发。
	for i := range 2 {
		info := &relaycommon.RelayInfo{UserId: userID, OriginModelName: fmt.Sprintf("slow-model-%d", i)}
		require.Nil(t, CheckProbeGuard(newRiskTestContext(t, ip), info), "request %d should not trigger", i)
	}
	_, err := model.GetIPBanByTarget(ip)
	require.Error(t, err)

	// 第 3 个不同模型：slow 规则触发（scan 规则阈值为 10，不会触发）。
	apiErr := CheckProbeGuard(newRiskTestContext(t, ip), &relaycommon.RelayInfo{UserId: userID, OriginModelName: "slow-model-2"})
	require.NotNil(t, apiErr)
	require.Equal(t, http.StatusTooManyRequests, apiErr.StatusCode)

	_, err = model.GetIPBanByTarget(ip)
	require.NoError(t, err)
	var log model.RiskBanLog
	require.NoError(t, model.DB.Where("target_ip = ? AND source = ?", ip, model.RiskBanSourceProbeGuard).Last(&log).Error)
	require.Contains(t, log.Reason, "低速批量模型探测")

	// 实时规则摘要应包含三条 probe guard 规则。
	summaries := GetRiskLiveRuleSummaries()
	byRuleID := make(map[string]RiskLiveRuleSummary, len(summaries))
	for _, summary := range summaries {
		if summary.Source == RiskLiveSourceProbeGuard {
			byRuleID[summary.RuleId] = summary
		}
	}
	require.Len(t, byRuleID, 3)
	slow := byRuleID[RiskLiveProbeGuardSlowRuleID]
	require.True(t, slow.Enabled)
	require.True(t, slow.ParentEnabled)
	require.Equal(t, 3, slow.Threshold)
	require.Equal(t, 3600, slow.WindowSeconds)
	tiny := byRuleID[RiskLiveProbeGuardTinyRuleID]
	require.False(t, tiny.Enabled, "tiny 规则未开启时 Enabled 应为 false")
	require.True(t, tiny.ParentEnabled)
}

// TestProbeGuardNormalizeNewRules 验证新增规则配置的归一化边界。
func TestProbeGuardNormalizeNewRules(t *testing.T) {
	setting := risk_setting.ProbeGuardSetting{
		TinyMaxPromptTokens:        0,
		TinyRepeatCount:            1000,
		TinyMaxShapeCount:          -1,
		SlowScanWindowSeconds:      10,
		SlowScanDistinctModelCount: 100000,
	}
	setting.Normalize()
	require.Equal(t, 200, setting.TinyMaxPromptTokens)
	require.Equal(t, 200, setting.TinyRepeatCount)
	require.Equal(t, 3, setting.TinyMaxShapeCount) // v<=0 回退默认值
	require.Equal(t, 60, setting.SlowScanWindowSeconds)
	require.Equal(t, 500, setting.SlowScanDistinctModelCount)
}

// TestProbeGuardScanTokenGroupExclusion 验证 scan 规则排除指定令牌分组：被排除分组的请求不建窗口、不计数。
func TestProbeGuardScanTokenGroupExclusion(t *testing.T) {
	setupRiskModels(t)
	setProbeGuardConfig(t, map[string]string{
		"enabled":                         "true",
		"dry_run":                         "false",
		"window_seconds":                  "60",
		"distinct_model_count":            "3",
		"first_ip_ban_minutes":            "10",
		"second_ip_ban_minutes":           "60",
		"permanent_offense_count":         "3",
		"offense_dedupe_seconds":          "60",
		"ban_dimension":                   "ip",
		"notify_user_enabled":             "false",
		"notify_admin_enabled":            "false",
		"scan_excluded_token_groups":      `["vip-scan"]`,
		"tiny_excluded_token_groups":      `["vip-tiny"]`,
		"slow_scan_excluded_token_groups": `["vip-slow"]`,
	})

	userID := 95016
	require.NoError(t, model.DB.Create(&model.User{
		Id: userID, Username: "probe_excl_scan", AffCode: "PROBEEXCLS", Role: common.RoleCommonUser, Status: common.UserStatusEnabled,
	}).Error)
	t.Cleanup(func() { model.DB.Unscoped().Delete(&model.User{}, userID) })

	ip := "198.51.100.150"
	// 被排除的令牌分组发送 2 个不同模型：不建窗口、不触发。
	for i := range 2 {
		info := &relaycommon.RelayInfo{UserId: userID, OriginModelName: fmt.Sprintf("excl-model-%d", i), TokenGroup: "vip-scan"}
		require.Nil(t, CheckProbeGuard(newRiskTestContext(t, ip), info), "excluded request %d should not trigger", i)
	}
	_, err := model.GetIPBanByTarget(ip)
	require.Error(t, err)
	_, total := GetRiskLiveTargets(RiskLiveSourceProbeGuard, RiskLiveProbeGuardRuleID, risk_setting.DimensionIP, ip, 0, 10)
	require.Zero(t, total, "被排除令牌分组的请求不应创建 scan 规则的实时窗口")

	// 未排除的请求（无令牌分组）从同一 IP 正常计数：前 2 个不触发，第 3 个触发。
	// 若排除失效，前两个 excl-model 已使计数达到 2，第一个普通请求即触发。
	for i := range 2 {
		info := &relaycommon.RelayInfo{UserId: userID, OriginModelName: fmt.Sprintf("plain-model-%d", i)}
		require.Nil(t, CheckProbeGuard(newRiskTestContext(t, ip), info), "plain request %d should not trigger", i)
	}
	apiErr := CheckProbeGuard(newRiskTestContext(t, ip), &relaycommon.RelayInfo{UserId: userID, OriginModelName: "plain-model-2"})
	require.NotNil(t, apiErr)
	require.Equal(t, types.ErrorCodeBulkProbeDetected, apiErr.GetErrorCode())
	_, err = model.GetIPBanByTarget(ip)
	require.NoError(t, err)
}

// TestProbeGuardTinyTokenGroupExclusion 验证 tiny 规则排除指定令牌分组。
func TestProbeGuardTinyTokenGroupExclusion(t *testing.T) {
	setupRiskModels(t)
	setProbeGuardConfig(t, map[string]string{
		"enabled":                    "true",
		"dry_run":                    "false",
		"window_seconds":             "60",
		"distinct_model_count":       "10", // scan 规则阈值拉高，隔离 tiny 规则
		"offense_dedupe_seconds":     "60",
		"ban_dimension":              "ip",
		"notify_user_enabled":        "false",
		"notify_admin_enabled":       "false",
		"tiny_request_enabled":       "true",
		"tiny_max_prompt_tokens":     "200",
		"tiny_repeat_count":          "3",
		"tiny_max_shape_count":       "3",
		"tiny_excluded_token_groups": `["vip-tiny"]`,
	})

	userID := 95017
	require.NoError(t, model.DB.Create(&model.User{
		Id: userID, Username: "probe_excl_tiny", AffCode: "PROBEEXCLT", Role: common.RoleCommonUser, Status: common.UserStatusEnabled,
	}).Error)
	t.Cleanup(func() { model.DB.Unscoped().Delete(&model.User{}, userID) })

	newTinyInfo := func(tokenGroup string) *relaycommon.RelayInfo {
		info := &relaycommon.RelayInfo{UserId: userID, OriginModelName: "tiny-excl-model", TokenGroup: tokenGroup, RelayFormat: types.RelayFormatOpenAI}
		info.SetEstimatePromptTokens(60)
		return info
	}

	ip := "198.51.100.151"
	// 被排除分组发送 4 次相同形状小请求：不触发、不建窗口。
	for i := range 4 {
		require.Nil(t, CheckProbeGuard(newRiskTestContext(t, ip), newTinyInfo("vip-tiny")), "excluded tiny %d should not trigger", i)
	}
	_, err := model.GetIPBanByTarget(ip)
	require.Error(t, err)
	_, total := GetRiskLiveTargets(RiskLiveSourceProbeGuard, RiskLiveProbeGuardTinyRuleID, risk_setting.DimensionIP, ip, 0, 10)
	require.Zero(t, total, "被排除令牌分组的请求不应创建 tiny 规则的实时窗口")

	// 未排除分组正常计数：第 3 次触发。
	for i := range 2 {
		require.Nil(t, CheckProbeGuard(newRiskTestContext(t, ip), newTinyInfo("internal")), "counted tiny %d should not trigger", i)
	}
	apiErr := CheckProbeGuard(newRiskTestContext(t, ip), newTinyInfo("internal"))
	require.NotNil(t, apiErr)
	require.Equal(t, types.ErrorCodeBulkProbeDetected, apiErr.GetErrorCode())
	_, err = model.GetIPBanByTarget(ip)
	require.NoError(t, err)
}

// TestErrorBanRuleTokenGroupExclusion 验证 error_ban 单条规则排除指定令牌分组。
func TestErrorBanRuleTokenGroupExclusion(t *testing.T) {
	setupRiskModels(t)
	setErrorBanConfig(t, map[string]string{
		"enabled":              "true",
		"dry_run":              "false",
		"window_seconds":       "300",
		"default_dimension":    "ip",
		"notify_user_enabled":  "false",
		"notify_admin_enabled": "false",
		"rules":                `[{"id":"invalid_key","name":"Invalid key","pattern":"invalid_api_key","enabled":true,"threshold":2,"dimension":"ip","excluded_token_groups":["vip"]}]`,
		"tiers":                `[{"offense_count":1,"action":"temp_ip_ban","duration_minutes":30}]`,
	})
	require.NoError(t, risk_setting.RebuildRegexCache())

	ip := "198.51.100.152"
	newSnap := func(requestId, tokenGroup string) ErrorBanSnapshot {
		return ErrorBanSnapshot{
			ClientIP:   ip,
			ErrorText:  "status_code=401, invalid_api_key: incorrect api key provided",
			StatusCode: 401,
			RequestId:  requestId,
			TokenGroup: tokenGroup,
		}
	}

	// 被排除的令牌分组连续命中 3 次：不计数、不封禁。
	for i := range 3 {
		processErrorBan(newSnap(fmt.Sprintf("excl-req-%d", i), "vip"))
	}
	_, err := model.GetIPBanByTarget(ip)
	require.Error(t, err, "被排除令牌分组的命中不应封禁")

	// 未排除分组正常计数：第 2 次命中达到阈值封禁。
	processErrorBan(newSnap("counted-req-0", ""))
	_, err = model.GetIPBanByTarget(ip)
	require.Error(t, err, "首次命中不应封禁")
	processErrorBan(newSnap("counted-req-1", ""))
	ban, err := model.GetIPBanByTarget(ip)
	require.NoError(t, err, "第二次命中应触发封禁")
	require.NotZero(t, ban.ExpiresAt)
}

func TestPassMultiAccountReviewAcceptsLargeClusters(t *testing.T) {
	setupRiskModels(t)
	userIds := make([]int, 0, 120)
	for index := 0; index < 120; index++ {
		userIds = append(userIds, 96000+index)
	}
	cleanupMultiAccountTestData(t, userIds...)
	for _, id := range userIds {
		require.NoError(t, model.DB.Create(&model.User{
			Id:       id,
			Username: fmt.Sprintf("large_cluster_%d", id),
			AffCode:  fmt.Sprintf("LC%d", id),
			Role:     common.RoleCommonUser,
			Status:   common.UserStatusEnabled,
		}).Error)
	}
	require.NoError(t, PassMultiAccountReview(userIds, 1, "大聚类整体审查通过", 0))
	var count int64
	require.NoError(t, model.DB.Model(&model.MultiAccountReview{}).Where("user_id IN ?", userIds).Count(&count).Error)
	require.Equal(t, int64(len(userIds)), count)
}

func TestPassMultiAccountReviewKeepsEvidenceNewerThanReviewed(t *testing.T) {
	setupRiskModels(t)
	userIds := []int{98961, 98962}
	cleanupMultiAccountTestData(t, userIds...)
	now := common.GetTimestamp()
	users := []model.User{
		{Id: userIds[0], Username: "through_multi_a", AffCode: "MULTITA", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, CreatedAt: now - 120},
		{Id: userIds[1], Username: "through_multi_b", AffCode: "MULTITB", Role: common.RoleCommonUser, Status: common.UserStatusEnabled, CreatedAt: now - 60},
	}
	for index := range users {
		require.NoError(t, model.DB.Create(&users[index]).Error)
	}
	require.NoError(t, model.UpsertGitHubEmailConflictEvidence(userIds[0], userIds[1], "through-multi@example.com", now-30))
	pending, err := ListMultiAccountClusters(1, 10, "through-multi@example.com")
	require.NoError(t, err)
	require.Equal(t, 1, pending.Total)
	seenAt := pending.Items[0].LastSeenAt

	// 管理员打开页面后、点击通过前到达的证据（早于点击时间）不能被一并隐藏
	require.NoError(t, model.UpsertGitHubEmailConflictEvidence(userIds[0], userIds[1], "through-multi@example.com", now-10))
	require.NoError(t, PassMultiAccountReview(userIds, 1, "", seenAt))
	reopened, err := ListMultiAccountClusters(1, 10, "through-multi@example.com")
	require.NoError(t, err)
	require.Equal(t, 1, reopened.Total)
}
