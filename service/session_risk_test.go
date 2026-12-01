package service

import (
	"fmt"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/stretchr/testify/require"
)

func sessionRiskLog(user, token int, id, cache string, when int64) model.Log {
	return model.Log{UserId: user, TokenId: token, Username: fmt.Sprintf("user-%d", user), TokenName: fmt.Sprintf("token-%d", token), CreatedAt: when, Type: model.LogTypeConsume, Quota: 10,
		SessionId: id, SessionHash: common.SessionIdentifierHash(id), SessionSource: "header:session-id", CacheKey: cache, CacheHash: common.SessionIdentifierHash(cache), CacheSource: "body:prompt_cache_key", SessionRecorded: true}
}

func resetSharedSessionItemsCache() {
	sharedSessionItemsCache.Lock()
	clear(sharedSessionItemsCache.entries)
	sharedSessionItemsCache.Unlock()
}

func createSessionRiskUsers(t *testing.T, userIds ...int) {
	t.Helper()
	for _, id := range userIds {
		require.NoError(t, model.DB.Create(&model.User{
			Id: id, Username: fmt.Sprintf("sess_risk_%d", id), AffCode: fmt.Sprintf("SESSR%d", id),
			Role: common.RoleCommonUser, Status: common.UserStatusEnabled, CreatedAt: common.GetTimestamp(),
		}).Error)
	}
}

func cleanupSessionRiskTestData(t *testing.T, userIds ...int) {
	t.Helper()
	resetSharedSessionItemsCache()
	invalidateSharedSessionUsersCache()
	t.Cleanup(func() {
		resetSharedSessionItemsCache()
		invalidateSharedSessionUsersCache()
		model.DB.Where("1 = 1").Delete(&model.SessionRiskPass{})
		model.DB.Where("user_id IN ?", userIds).Delete(&model.RiskBanLog{})
		model.LOG_DB.Where("user_id IN ?", userIds).Delete(&model.Log{})
		model.DB.Unscoped().Where("id IN ?", userIds).Delete(&model.User{})
	})
}

func TestSharedSessionsWindowIdentityAndSearch(t *testing.T) {
	setupRiskModels(t)
	userIds := []int{98801, 98802, 98803, 98804, 98805, 98806, 98807}
	cleanupSessionRiskTestData(t, userIds...)
	createSessionRiskUsers(t, userIds...)
	now := common.GetTimestamp()
	logs := []model.Log{
		sessionRiskLog(98801, 11, "shared", "cache", now-60), sessionRiskLog(98802, 22, "shared", "cache", now),
		sessionRiskLog(98801, 12, "shared", "cache", now-10),
		sessionRiskLog(98803, 31, "single-user", "other", now), sessionRiskLog(98803, 32, "single-user", "other", now),
		sessionRiskLog(98801, 11, "SHARED", "", now), sessionRiskLog(98804, 41, "shared", "", now-61),
		sessionRiskLog(98805, 51, "shared", "", now+60),
		// Identical text in different identifier kinds must never form a group in single-kind views.
		sessionRiskLog(98806, 61, "split", "", now), sessionRiskLog(98807, 71, "", "split", now),
	}
	logs[0].Ip = "203.0.113.1"
	logs[1].Ip = "203.0.113.2"
	logs[1].Type, logs[1].Quota = model.LogTypeError, 0
	require.NoError(t, model.LOG_DB.Create(&logs).Error)
	for _, keyword := range []string{"", "user-98802", "token-22", "203.0.113."} {
		page, err := ListSharedSessions(SessionRiskListQuery{
			Kind: SessionRiskKindSession, Page: 1, PageSize: 10, Keyword: keyword, Start: now - 60, End: now,
		})
		require.NoError(t, err)
		require.Equal(t, 1, page.Total)
		require.Len(t, page.Items, 1)
		item := page.Items[0]
		require.Equal(t, "shared", item.Identifier)
		require.Equal(t, SessionRiskKindSession, item.Kind)
		require.EqualValues(t, 2, item.UserCount)
		require.EqualValues(t, 3, item.TokenCount)
		require.EqualValues(t, 3, item.RequestCount)
		require.EqualValues(t, 1, item.ErrorCount)
		require.EqualValues(t, 20, item.Quota)
		require.Len(t, item.Users, 2)
		require.Len(t, item.IPs, 2)
		require.Equal(t, now-60, item.FirstSeenAt)
	}
	page, err := ListSharedSessions(SessionRiskListQuery{
		Kind: SessionRiskKindCache, Page: 1, PageSize: 10, Start: now - 60, End: now,
	})
	require.NoError(t, err)
	require.Equal(t, 1, page.Total)
	require.Equal(t, "cache", page.Items[0].Identifier)
	require.Equal(t, SessionRiskKindCache, page.Items[0].Kind)

	_, err = ListSharedSessions(SessionRiskListQuery{Kind: "session_id; DROP TABLE logs", Page: 1, PageSize: 10})
	require.Error(t, err)
}

func TestSharedSessionsAllModeDedupAndCrossField(t *testing.T) {
	setupRiskModels(t)
	userIds := []int{98841, 98842, 98843, 98844}
	cleanupSessionRiskTestData(t, userIds...)
	createSessionRiskUsers(t, userIds...)
	now := common.GetTimestamp()

	// 1. 同一行同时具有相同的 session_hash 与 cache_hash（dual-same），计数绝不能翻倍。
	dualRow1 := sessionRiskLog(98841, 101, "dual-same", "dual-same", now-30)
	dualRow1.Quota = 15
	dualRow2 := sessionRiskLog(98842, 102, "dual-same", "dual-same", now-20)
	dualRow2.Type = model.LogTypeError
	dualRow2.Quota = 0
	// 2. 跨字段共享：用户 98843 在 session_hash 侧，用户 98844 在 cache_hash 侧。
	crossRow1 := sessionRiskLog(98843, 103, "cross-key", "", now-15)
	crossRow1.CacheSource = ""
	crossRow2 := sessionRiskLog(98844, 104, "", "cross-key", now-10)
	crossRow2.SessionSource = ""
	// 3. 仅 session 共享与仅 cache 共享，验证各自保留真实归属 Kind。
	sessOnly1 := sessionRiskLog(98841, 101, "sess-only", "", now-25)
	sessOnly1.CacheSource = ""
	sessOnly2 := sessionRiskLog(98842, 102, "sess-only", "", now-24)
	sessOnly2.CacheSource = ""
	cacheOnly1 := sessionRiskLog(98841, 101, "", "cache-only", now-18)
	cacheOnly1.SessionSource = ""
	cacheOnly2 := sessionRiskLog(98842, 102, "", "cache-only", now-17)
	cacheOnly2.SessionSource = ""

	require.NoError(t, model.LOG_DB.Create(&[]model.Log{
		dualRow1, dualRow2, crossRow1, crossRow2, sessOnly1, sessOnly2, cacheOnly1, cacheOnly2,
	}).Error)

	page, err := ListSharedSessions(SessionRiskListQuery{
		Kind: SessionRiskKindAll, Page: 1, PageSize: 20, Start: now - 60, End: now,
	})
	require.NoError(t, err)
	require.Equal(t, 4, page.Total)

	byID := make(map[string]SessionRiskItem, len(page.Items))
	for _, item := range page.Items {
		byID[item.Identifier] = item
	}

	dual := byID["dual-same"]
	require.Equal(t, SessionRiskKindAll, dual.Kind)
	require.EqualValues(t, 2, dual.UserCount)
	require.EqualValues(t, 2, dual.RequestCount, "same-row session_hash==cache_hash must not double-count requests")
	require.EqualValues(t, 1, dual.ErrorCount, "same-row session_hash==cache_hash must not double-count errors")
	require.EqualValues(t, 15, dual.Quota, "same-row session_hash==cache_hash must not double-count quota")
	require.Equal(t, []string{"body:prompt_cache_key", "header:session-id"}, dual.Sources)
	for _, user := range dual.Users {
		require.EqualValues(t, 1, user.RequestCount)
	}

	cross := byID["cross-key"]
	require.Equal(t, SessionRiskKindAll, cross.Kind)
	require.EqualValues(t, 2, cross.UserCount)
	require.EqualValues(t, 2, cross.RequestCount)
	require.EqualValues(t, 20, cross.Quota)
	require.Equal(t, []string{"body:prompt_cache_key", "header:session-id"}, cross.Sources)

	require.Equal(t, SessionRiskKindSession, byID["sess-only"].Kind)
	require.Equal(t, SessionRiskKindCache, byID["cache-only"].Kind)

	// BanSharedSessionUsers 兼容 kind="all"（含跨字段共享键位）。
	res, err := BanSharedSessionUsers(SessionRiskBanRequest{
		Kind: SessionRiskKindAll, Identifier: "cross-key", Start: now - 60, End: now,
		UserIds: []int{98843, 98844}, Reason: "cross-field shared ban",
	}, 1)
	require.NoError(t, err)
	require.Equal(t, 2, res["success"])
	require.Empty(t, res["failures"])
}

func TestSharedSessionBanValidatesUsers(t *testing.T) {
	setupRiskModels(t)
	userIds := []int{98811, 98812, 98813}
	cleanupSessionRiskTestData(t, userIds...)
	now := common.GetTimestamp()
	createSessionRiskUsers(t, userIds...)
	require.NoError(t, model.LOG_DB.Create(&[]model.Log{
		sessionRiskLog(userIds[0], 1, "shared", "", now),
		sessionRiskLog(userIds[1], 2, "shared", "", now),
	}).Error)

	// 选定窗口外未关联的用户必须整体拒绝，且不做任何封禁。
	req := SessionRiskBanRequest{Kind: SessionRiskKindSession, Identifier: "shared", Start: now - 60, End: now,
		UserIds: []int{userIds[0], userIds[2]}, Reason: "session review", DurationMinutes: 5}
	_, err := BanSharedSessionUsers(req, 1)
	require.ErrorContains(t, err, "not associated")
	var unchanged model.User
	require.NoError(t, model.DB.First(&unchanged, userIds[0]).Error)
	require.Equal(t, common.UserStatusEnabled, unchanged.Status)

	// 全部关联用户正常封禁，并按会话风控规则写入封禁日志。
	req.UserIds = []int{userIds[0], userIds[1]}
	result, err := BanSharedSessionUsers(req, 1)
	require.NoError(t, err)
	require.Equal(t, 2, result["success"])
	require.Empty(t, result["failures"])
	var banned model.User
	require.NoError(t, model.DB.First(&banned, userIds[1]).Error)
	require.Equal(t, common.UserStatusDisabled, banned.Status)
	require.GreaterOrEqual(t, banned.DisabledUntil, now+300)
	var banLog model.RiskBanLog
	require.NoError(t, model.DB.Where("rule_id = ? AND user_id = ?", model.SessionRiskRuleID, userIds[1]).First(&banLog).Error)
	require.Equal(t, "session review", banLog.Reason)
}

func TestSharedSessionsExcludeAndIncludeDisabledUsers(t *testing.T) {
	setupRiskModels(t)
	userIds := []int{98821, 98822, 98823}
	cleanupSessionRiskTestData(t, userIds...)
	createSessionRiskUsers(t, userIds...)
	now := common.GetTimestamp()
	require.NoError(t, model.LOG_DB.Create(&[]model.Log{
		sessionRiskLog(userIds[0], 1, "three-users", "", now),
		sessionRiskLog(userIds[1], 2, "three-users", "", now),
		sessionRiskLog(userIds[2], 3, "three-users", "", now),
		sessionRiskLog(userIds[0], 1, "two-users", "", now),
		sessionRiskLog(userIds[2], 3, "two-users", "", now),
	}).Error)
	list := func(includeDisabled bool) map[string]SessionRiskItem {
		page, err := ListSharedSessions(SessionRiskListQuery{
			Kind: SessionRiskKindSession, Page: 1, PageSize: 10, Start: now - 60, End: now, IncludeDisabled: includeDisabled,
		})
		require.NoError(t, err)
		byIdentifier := make(map[string]SessionRiskItem, len(page.Items))
		for _, item := range page.Items {
			byIdentifier[item.Identifier] = item
		}
		return byIdentifier
	}
	require.Len(t, list(false), 2)

	// 封禁后立即生效：聚合结果仍在缓存中，但封禁用户及其令牌被剔除，启用账号不足两个的标识不再展示。
	_, err := BanSharedSessionUsers(SessionRiskBanRequest{Kind: SessionRiskKindSession, Identifier: "two-users",
		Start: now - 60, End: now, UserIds: []int{userIds[2]}, Reason: "session review"}, 1)
	require.NoError(t, err)
	items := list(false)
	require.Len(t, items, 1)
	item := items["three-users"]
	require.EqualValues(t, 2, item.UserCount)
	require.EqualValues(t, 2, item.TokenCount)
	for _, user := range item.Users {
		require.NotEqual(t, userIds[2], user.UserId)
		require.False(t, user.Disabled)
	}
	for _, token := range item.Tokens {
		require.NotEqual(t, userIds[2], token.UserId)
	}

	// include_disabled=true 时保留历史共用簇并标注已禁用账号，方便反查同伙。
	withDisabled := list(true)
	require.Len(t, withDisabled, 2)
	twoUsers := withDisabled["two-users"]
	require.EqualValues(t, 2, twoUsers.UserCount)
	disabledByID := make(map[int]bool, len(twoUsers.Users))
	for _, user := range twoUsers.Users {
		disabledByID[user.UserId] = user.Disabled
	}
	require.False(t, disabledByID[userIds[0]])
	require.True(t, disabledByID[userIds[2]])
}

func TestNormalizeSessionRiskWindowAlignsToMinute(t *testing.T) {
	before := time.Now().Unix()
	start, end := normalizeSessionRiskWindow(0, 0)
	after := time.Now().Unix()
	require.Zero(t, end%60)
	require.GreaterOrEqual(t, end, before)
	require.LessOrEqual(t, end, after+60)
	require.Equal(t, end-sessionRiskDefaultWindowSeconds, start)
}

func TestSharedSessionPassLifecycleRetriggerBanGuardAndMultiAccount(t *testing.T) {
	setupRiskModels(t)
	userIds := []int{98851, 98852, 98853}
	operatorId := 98850
	allUserIds := append([]int{operatorId}, userIds...)
	cleanupSessionRiskTestData(t, allUserIds...)
	createSessionRiskUsers(t, allUserIds...)
	now := common.GetTimestamp()

	require.NoError(t, model.LOG_DB.Create(&[]model.Log{
		sessionRiskLog(userIds[0], 201, "team-key", "", now-30),
		sessionRiskLog(userIds[1], 202, "team-key", "", now-20),
	}).Error)

	// 初始状态：在待审列表与多账号共用集合中均可见。
	page, err := ListSharedSessions(SessionRiskListQuery{
		Kind: SessionRiskKindAll, Page: 1, PageSize: 10, Start: now - 60, End: now,
	})
	require.NoError(t, err)
	require.Equal(t, 1, page.Total)
	sharedSet, complete := collectSharedSessionUserIds()
	require.True(t, complete)
	require.Contains(t, sharedSet, userIds[0])
	require.Contains(t, sharedSet, userIds[1])

	// 1. 整键放行（RetriggerOnNewUser=false）：隐藏待审、拦住封禁、从多账号标红剔除、写审计日志。
	passInfo, err := PassSharedSession(SessionRiskPassRequest{
		Identifier: "team-key", Kind: SessionRiskKindSession, Note: "团队合法共享", RetriggerOnNewUser: false, UserIds: []int{userIds[0], userIds[1]},
	}, operatorId, "127.0.0.1", "test-agent")
	require.NoError(t, err)
	require.Equal(t, fmt.Sprintf("sess_risk_%d", operatorId), passInfo.OperatorUsername)

	var auditCount int64
	require.NoError(t, model.LOG_DB.Model(&model.Log{}).Where("user_id = ? AND type = ?", operatorId, model.LogTypeManage).Count(&auditCount).Error)
	require.EqualValues(t, 1, auditCount)

	page, err = ListSharedSessions(SessionRiskListQuery{
		Kind: SessionRiskKindAll, Page: 1, PageSize: 10, Start: now - 60, End: now,
	})
	require.NoError(t, err)
	require.Equal(t, 0, page.Total)

	// include_passed=true 可查看活跃明细并附带 pass_info。
	page, err = ListSharedSessions(SessionRiskListQuery{
		Kind: SessionRiskKindAll, Page: 1, PageSize: 10, Start: now - 60, End: now, IncludePassed: true,
	})
	require.NoError(t, err)
	require.Equal(t, 1, page.Total)
	require.NotNil(t, page.Items[0].PassInfo)
	require.Equal(t, "团队合法共享", page.Items[0].PassInfo.Note)
	require.Empty(t, page.Items[0].NewUserIds)

	// 封禁防误伤拦截。
	_, err = BanSharedSessionUsers(SessionRiskBanRequest{
		Kind: SessionRiskKindAll, Identifier: "team-key", Start: now - 60, End: now,
		UserIds: []int{userIds[0]}, Reason: "accidental ban",
	}, operatorId)
	require.ErrorIs(t, err, ErrSessionRiskIdentifierPassed)

	// 多账号联动剔除已放行键位。
	sharedSet, complete = collectSharedSessionUserIds()
	require.True(t, complete)
	require.NotContains(t, sharedSet, userIds[0])
	require.NotContains(t, sharedSet, userIds[1])

	// 2. 改为 RetriggerOnNewUser=true：原已核查集合静默，出现新启用账号时重新浮出待审并标记 new_user_ids。
	passInfo, err = PassSharedSession(SessionRiskPassRequest{
		Identifier: "team-key", Kind: SessionRiskKindAll, Note: "仅放行原两人", RetriggerOnNewUser: true, UserIds: []int{userIds[0], userIds[1]},
	}, operatorId, "127.0.0.1", "test-agent")
	require.NoError(t, err)
	require.True(t, passInfo.RetriggerOnNewUser)

	page, err = ListSharedSessions(SessionRiskListQuery{
		Kind: SessionRiskKindAll, Page: 1, PageSize: 10, Start: now - 60, End: now,
	})
	require.NoError(t, err)
	require.Equal(t, 0, page.Total)

	// 新启用账号 userIds[2] 共用同一键位。
	require.NoError(t, model.LOG_DB.Create(&[]model.Log{
		sessionRiskLog(userIds[2], 203, "team-key", "", now-5),
	}).Error)
	resetSharedSessionItemsCache()
	invalidateSharedSessionUsersCache()

	page, err = ListSharedSessions(SessionRiskListQuery{
		Kind: SessionRiskKindAll, Page: 1, PageSize: 10, Start: now - 60, End: now,
	})
	require.NoError(t, err)
	require.Equal(t, 1, page.Total)
	require.NotNil(t, page.Items[0].PassInfo)
	require.Equal(t, []int{userIds[2]}, page.Items[0].NewUserIds)

	sharedSet, complete = collectSharedSessionUserIds()
	require.True(t, complete)
	require.Contains(t, sharedSet, userIds[2])

	// 仅封禁原已核查账号仍被放行保护拦截。
	_, err = BanSharedSessionUsers(SessionRiskBanRequest{
		Kind: SessionRiskKindAll, Identifier: "team-key", Start: now - 60, End: now,
		UserIds: []int{userIds[0], userIds[1]}, Reason: "should block approved users",
	}, operatorId)
	require.ErrorIs(t, err, ErrSessionRiskIdentifierPassed)

	// 封禁新加入的未核查账号应允许执行。
	res, err := BanSharedSessionUsers(SessionRiskBanRequest{
		Kind: SessionRiskKindAll, Identifier: "team-key", Start: now - 60, End: now,
		UserIds: []int{userIds[2]}, Reason: "ban new intruder",
	}, operatorId)
	require.NoError(t, err)
	require.Equal(t, 1, res["success"])

	// 新加入账号被封禁后，剩余启用账号均在 ApprovedUserIds 内，恢复静默。
	page, err = ListSharedSessions(SessionRiskListQuery{
		Kind: SessionRiskKindAll, Page: 1, PageSize: 10, Start: now - 60, End: now,
	})
	require.NoError(t, err)
	require.Equal(t, 0, page.Total)

	// 3. 撤销放行：写入管理审计日志，键位恢复展示且允许封禁。
	require.NoError(t, DeleteSessionRiskPass(passInfo.Id, operatorId, "127.0.0.1", "test-agent"))
	require.NoError(t, model.LOG_DB.Model(&model.Log{}).Where("user_id = ? AND type = ?", operatorId, model.LogTypeManage).Count(&auditCount).Error)
	require.EqualValues(t, 3, auditCount)

	page, err = ListSharedSessions(SessionRiskListQuery{
		Kind: SessionRiskKindAll, Page: 1, PageSize: 10, Start: now - 60, End: now,
	})
	require.NoError(t, err)
	require.Equal(t, 1, page.Total)
	require.Nil(t, page.Items[0].PassInfo)

	res, err = BanSharedSessionUsers(SessionRiskBanRequest{
		Kind: SessionRiskKindAll, Identifier: "team-key", Start: now - 60, End: now,
		UserIds: []int{userIds[0]}, Reason: "revoked pass ban",
	}, operatorId)
	require.NoError(t, err)
	require.Equal(t, 1, res["success"])
}
