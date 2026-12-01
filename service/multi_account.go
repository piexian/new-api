package service

import (
	"crypto/sha256"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
)

const (
	multiAccountLoginWindowSeconds = int64(30 * 24 * 60 * 60)
	multiAccountLoginSignalLimit   = 50000
)

type MultiAccountStats struct {
	TotalClusters      int `json:"total_clusters"`
	HighRiskClusters   int `json:"high_risk_clusters"`
	RelatedAccounts    int `json:"related_accounts"`
	EmailConflicts     int `json:"email_conflicts"`
	SharedEnvironments int `json:"shared_environments"`
}

type MultiAccountUser struct {
	Id              int                         `json:"id"`
	Username        string                      `json:"username"`
	Email           string                      `json:"email"`
	GitHubId        string                      `json:"github_id"`
	OAuthIdentities []MultiAccountOAuthIdentity `json:"oauth_identities"`
	Role            int                         `json:"role"`
	Status          int                         `json:"status"`
	DisableReason   string                      `json:"disable_reason"`
	DisabledUntil   int64                       `json:"disabled_until"`
	Deleted         bool                        `json:"deleted"`
	CreatedAt       int64                       `json:"created_at"`
	LastLoginAt     int64                       `json:"last_login_at"`
	CanBan          bool                        `json:"can_ban"`
	// 联动风控信号：签到观察名单状态（watching/locked/空）、是否曾被会话风控封禁、当前是否命中共用会话标识
	CheckinWatchStatus string `json:"checkin_watch_status"`
	SessionRiskBanned  bool   `json:"session_risk_banned"`
	InSharedSession    bool   `json:"in_shared_session"`
}

type MultiAccountOAuthIdentity struct {
	ProviderKey    string `json:"provider_key"`
	ProviderName   string `json:"provider_name"`
	ProviderUserId string `json:"provider_user_id"`
}

type MultiAccountEvidence struct {
	Type        string `json:"type"`
	Email       string `json:"email"`
	IP          string `json:"ip"`
	UserAgent   string `json:"user_agent"`
	UserIds     []int  `json:"user_ids"`
	HitCount    int    `json:"hit_count"`
	FirstSeenAt int64  `json:"first_seen_at"`
	LastSeenAt  int64  `json:"last_seen_at"`
}

type MultiAccountCluster struct {
	Id         string                 `json:"id"`
	Rank       int                    `json:"rank"`
	RiskScore  int                    `json:"risk_score"`
	RiskLevel  string                 `json:"risk_level"`
	Accounts   []MultiAccountUser     `json:"accounts"`
	Evidence   []MultiAccountEvidence `json:"evidence"`
	LastSeenAt int64                  `json:"last_seen_at"`
}

type MultiAccountPage struct {
	Page     int                   `json:"page"`
	PageSize int                   `json:"page_size"`
	Total    int                   `json:"total"`
	Items    []MultiAccountCluster `json:"items"`
	Stats    MultiAccountStats     `json:"stats"`
}

type loginEnvironmentUser struct {
	Count       int
	FirstSeenAt int64
	LastSeenAt  int64
}

type loginEnvironmentGroup struct {
	IP        string
	UserAgent string
	Users     map[int]*loginEnvironmentUser
}

type accountUnionFind struct {
	parent map[int]int
}

func newAccountUnionFind() *accountUnionFind {
	return &accountUnionFind{parent: make(map[int]int)}
}

func (u *accountUnionFind) add(id int) {
	if id > 0 {
		if _, ok := u.parent[id]; !ok {
			u.parent[id] = id
		}
	}
}

func (u *accountUnionFind) find(id int) int {
	parent, ok := u.parent[id]
	if !ok {
		return 0
	}
	if parent != id {
		u.parent[id] = u.find(parent)
	}
	return u.parent[id]
}

func (u *accountUnionFind) union(ids []int) {
	if len(ids) < 2 {
		return
	}
	for _, id := range ids {
		u.add(id)
	}
	root := u.find(ids[0])
	for _, id := range ids[1:] {
		otherRoot := u.find(id)
		if otherRoot != 0 && otherRoot != root {
			u.parent[otherRoot] = root
		}
	}
}

func collectMultiAccountEvidence() ([]MultiAccountEvidence, error) {
	stored, err := model.ListMultiAccountEvidence(20000)
	if err != nil {
		return nil, err
	}
	evidence := make([]MultiAccountEvidence, 0, len(stored))
	for _, item := range stored {
		evidence = append(evidence, MultiAccountEvidence{
			Type:        item.EvidenceType,
			Email:       item.Email,
			UserIds:     []int{item.PrimaryUserId, item.RelatedUserId},
			HitCount:    item.HitCount,
			FirstSeenAt: item.FirstSeenAt,
			LastSeenAt:  item.LastSeenAt,
		})
	}

	signals, err := model.ListRecentLoginEnvironmentSignals(common.GetTimestamp()-multiAccountLoginWindowSeconds, multiAccountLoginSignalLimit)
	if err != nil {
		return nil, err
	}
	groups := make(map[string]*loginEnvironmentGroup)
	for _, signal := range signals {
		key := signal.IP + "\x00" + signal.UserAgent
		group := groups[key]
		if group == nil {
			group = &loginEnvironmentGroup{
				IP:        signal.IP,
				UserAgent: signal.UserAgent,
				Users:     make(map[int]*loginEnvironmentUser),
			}
			groups[key] = group
		}
		user := group.Users[signal.UserId]
		if user == nil {
			user = &loginEnvironmentUser{FirstSeenAt: signal.CreatedAt, LastSeenAt: signal.CreatedAt}
			group.Users[signal.UserId] = user
		}
		user.Count++
		if signal.CreatedAt < user.FirstSeenAt {
			user.FirstSeenAt = signal.CreatedAt
		}
		if signal.CreatedAt > user.LastSeenAt {
			user.LastSeenAt = signal.CreatedAt
		}
	}
	for _, group := range groups {
		if len(group.Users) < 2 {
			continue
		}
		userIds := make([]int, 0, len(group.Users))
		hitCount := 0
		firstSeenAt := int64(0)
		lastSeenAt := int64(0)
		for userId, user := range group.Users {
			userIds = append(userIds, userId)
			hitCount += user.Count
			if firstSeenAt == 0 || user.FirstSeenAt < firstSeenAt {
				firstSeenAt = user.FirstSeenAt
			}
			if user.LastSeenAt > lastSeenAt {
				lastSeenAt = user.LastSeenAt
			}
		}
		sort.Ints(userIds)
		evidence = append(evidence, MultiAccountEvidence{
			Type:        "shared_ip_user_agent",
			IP:          group.IP,
			UserAgent:   group.UserAgent,
			UserIds:     userIds,
			HitCount:    hitCount,
			FirstSeenAt: firstSeenAt,
			LastSeenAt:  lastSeenAt,
		})
	}
	return evidence, nil
}

func multiAccountOAuthIdentities(user model.User, customBindings []model.UserOAuthBindingDetail) []MultiAccountOAuthIdentity {
	identities := make([]MultiAccountOAuthIdentity, 0, 8+len(customBindings))
	appendIdentity := func(providerKey, providerName, providerUserId string) {
		providerUserId = strings.TrimSpace(providerUserId)
		if providerUserId == "" {
			return
		}
		identities = append(identities, MultiAccountOAuthIdentity{
			ProviderKey:    providerKey,
			ProviderName:   providerName,
			ProviderUserId: providerUserId,
		})
	}
	appendIdentity("github", "GitHub", user.GitHubId)
	appendIdentity("discord", "Discord", user.DiscordId)
	appendIdentity("oidc", "OIDC", user.OidcId)
	appendIdentity("wechat", "WeChat", user.WeChatId)
	appendIdentity("telegram", "Telegram", user.TelegramId)
	appendIdentity("qq", "QQ", user.QQId)
	appendIdentity("steam", "Steam", user.SteamId)
	appendIdentity("linux_do", "Linux DO", user.LinuxDOId)
	for _, binding := range customBindings {
		providerName := strings.TrimSpace(binding.ProviderName)
		if providerName == "" {
			providerName = fmt.Sprintf("Custom OAuth #%d", binding.ProviderId)
		}
		appendIdentity(
			fmt.Sprintf("custom:%d", binding.ProviderId),
			providerName,
			binding.ProviderUserId,
		)
	}
	return identities
}

type multiAccountRiskFlags struct {
	checkinWatchStatus string
	sessionRiskBanned  bool
	inSharedSession    bool
}

func multiAccountUserFromModel(user model.User, customBindings []model.UserOAuthBindingDetail, flags multiAccountRiskFlags) MultiAccountUser {
	return MultiAccountUser{
		Id:                 user.Id,
		Username:           user.Username,
		Email:              user.Email,
		GitHubId:           user.GitHubId,
		OAuthIdentities:    multiAccountOAuthIdentities(user, customBindings),
		Role:               user.Role,
		Status:             user.Status,
		DisableReason:      user.DisableReason,
		DisabledUntil:      user.DisabledUntil,
		Deleted:            user.DeletedAt.Valid,
		CreatedAt:          user.CreatedAt,
		LastLoginAt:        user.LastLoginAt,
		CanBan:             !user.DeletedAt.Valid && user.Role == common.RoleCommonUser && user.Status == common.UserStatusEnabled,
		CheckinWatchStatus: flags.checkinWatchStatus,
		SessionRiskBanned:  flags.sessionRiskBanned,
		InSharedSession:    flags.inSharedSession,
	}
}

func multiAccountClusterID(userIds []int) string {
	parts := make([]string, 0, len(userIds))
	for _, id := range userIds {
		parts = append(parts, strconv.Itoa(id))
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, ",")))
	return fmt.Sprintf("%x", sum[:8])
}

func scoreMultiAccountCluster(accounts []MultiAccountUser, evidence []MultiAccountEvidence) (int, string) {
	score := 0
	types := make(map[string]struct{})
	for _, item := range evidence {
		types[item.Type] = struct{}{}
		switch item.Type {
		case model.MultiAccountEvidenceGitHubEmailConflict:
			score += 75 + min(item.HitCount, 15)
		case "shared_ip_user_agent":
			score += 30 + min(item.HitCount, 15)
			if len(item.UserIds) == 2 {
				score += 10
			} else if len(item.UserIds) == 3 {
				score += 5
			}
		}
	}
	if len(types) > 1 {
		score += 10
	}
	// 联动信号加成：签到观察名单、命中共用会话标识，各按命中账号数加分并封顶
	checkinBoost := 0
	sessionBoost := 0
	for _, account := range accounts {
		if account.CheckinWatchStatus != "" {
			checkinBoost += 10
		}
		if account.InSharedSession {
			sessionBoost += 10
		}
	}
	score += min(checkinBoost, 20) + min(sessionBoost, 20)
	createdMin := int64(0)
	createdMax := int64(0)
	for _, account := range accounts {
		if account.CreatedAt <= 0 {
			continue
		}
		if createdMin == 0 || account.CreatedAt < createdMin {
			createdMin = account.CreatedAt
		}
		if account.CreatedAt > createdMax {
			createdMax = account.CreatedAt
		}
	}
	if len(accounts) >= 2 && createdMin > 0 {
		switch delta := createdMax - createdMin; {
		case delta <= 10*60:
			score += 20
		case delta <= 24*60*60:
			score += 10
		}
	}
	if score > 100 {
		score = 100
	}
	level := "low"
	if score >= 60 {
		level = "high"
	} else if score >= 35 {
		level = "medium"
	}
	return score, level
}

// sharedSessionUsersCacheTTL 共用会话集合需对日志库整窗聚合，翻页/搜索时复用短期结果。
const sharedSessionUsersCacheTTL = time.Minute

var sharedSessionUsersCache struct {
	sync.Mutex
	users     map[int]struct{}
	expiresAt time.Time
}

// sharedSessionUserIdSet 返回默认时间窗内命中共用会话标识的用户集合（短期缓存，只读）；
// 日志库未配置或查询失败时降级为空集合，不影响主流程。
func sharedSessionUserIdSet() map[int]struct{} {
	sharedSessionUsersCache.Lock()
	defer sharedSessionUsersCache.Unlock()
	if sharedSessionUsersCache.users != nil && time.Now().Before(sharedSessionUsersCache.expiresAt) {
		return sharedSessionUsersCache.users
	}
	users, complete := collectSharedSessionUserIds()
	// 查询失败的降级结果不缓存，日志库恢复后下次请求即可拿到完整集合
	if complete {
		sharedSessionUsersCache.users = users
		sharedSessionUsersCache.expiresAt = time.Now().Add(sharedSessionUsersCacheTTL)
	}
	return users
}

func invalidateSharedSessionUsersCache() {
	sharedSessionUsersCache.Lock()
	sharedSessionUsersCache.users = nil
	sharedSessionUsersCache.expiresAt = time.Time{}
	sharedSessionUsersCache.Unlock()
}

func collectSharedSessionUserIds() (map[int]struct{}, bool) {
	users := make(map[int]struct{})
	if model.LOG_DB == nil {
		return users, true
	}
	start, end := normalizeSessionRiskWindow(0, 0)
	items, err := cachedSharedSessionItems(SessionRiskKindAll, start, end)
	if err != nil {
		common.SysLog(fmt.Sprintf("failed to collect shared session users for multi-account review: %s", err.Error()))
		return users, false
	}
	if len(items) == 0 {
		return users, true
	}
	enabled, err := model.ListEnabledUserIds(collectSessionRiskItemUserIds(items))
	if err != nil {
		common.SysLog(fmt.Sprintf("failed to load enabled users for multi-account shared session filter: %s", err.Error()))
		return users, false
	}
	activeItems, err := applySessionRiskPasses(items, enabled, false)
	if err != nil {
		common.SysLog(fmt.Sprintf("failed to filter passed session risk keys for multi-account review: %s", err.Error()))
		return users, false
	}
	for _, item := range activeItems {
		for _, user := range item.Users {
			users[user.UserId] = struct{}{}
		}
	}
	return users, true
}

func buildMultiAccountClusters(evidence []MultiAccountEvidence) ([]MultiAccountCluster, MultiAccountStats, error) {
	unionFind := newAccountUnionFind()
	for _, item := range evidence {
		unionFind.union(item.UserIds)
	}
	allIds := make([]int, 0, len(unionFind.parent))
	for id := range unionFind.parent {
		allIds = append(allIds, id)
	}
	users, err := model.GetUsersByIDsUnscoped(allIds)
	if err != nil {
		return nil, MultiAccountStats{}, err
	}
	usersById := make(map[int]model.User, len(users))
	for _, user := range users {
		usersById[user.Id] = user
	}
	customBindings, err := model.GetUserOAuthBindingDetailsByUserIds(allIds)
	if err != nil {
		return nil, MultiAccountStats{}, err
	}
	customBindingsByUserId := make(map[int][]model.UserOAuthBindingDetail)
	for _, binding := range customBindings {
		customBindingsByUserId[binding.UserId] = append(customBindingsByUserId[binding.UserId], binding)
	}
	reviewTimes, err := model.ListMultiAccountReviewTimes()
	if err != nil {
		return nil, MultiAccountStats{}, err
	}
	checkinStatuses, err := model.ListActiveCheckinRiskWatchStatus(allIds)
	if err != nil {
		return nil, MultiAccountStats{}, err
	}
	sessionBanned, err := model.ListUserIdsWithRuleBanLogs(model.SessionRiskRuleID, allIds)
	if err != nil {
		return nil, MultiAccountStats{}, err
	}
	sharedUsers := sharedSessionUserIdSet()

	evidenceByRoot := make(map[int][]MultiAccountEvidence)
	for _, item := range evidence {
		if len(item.UserIds) == 0 {
			continue
		}
		root := unionFind.find(item.UserIds[0])
		if root > 0 {
			evidenceByRoot[root] = append(evidenceByRoot[root], item)
		}
	}
	idsByRoot := make(map[int][]int)
	for id := range unionFind.parent {
		root := unionFind.find(id)
		if _, ok := usersById[id]; ok {
			idsByRoot[root] = append(idsByRoot[root], id)
		}
	}

	clusters := make([]MultiAccountCluster, 0, len(idsByRoot))
	stats := MultiAccountStats{}
	relatedAccounts := make(map[int]struct{})
	for root, userIds := range idsByRoot {
		if len(userIds) < 2 {
			continue
		}
		sort.Ints(userIds)
		clusterEvidence := evidenceByRoot[root]
		sort.Slice(clusterEvidence, func(i, j int) bool {
			return clusterEvidence[i].LastSeenAt > clusterEvidence[j].LastSeenAt
		})
		lastSeenAt := int64(0)
		for _, item := range clusterEvidence {
			if item.LastSeenAt > lastSeenAt {
				lastSeenAt = item.LastSeenAt
			}
		}
		reviewedAt := int64(0)
		for _, id := range userIds {
			if reviewTimes[id] > reviewedAt {
				reviewedAt = reviewTimes[id]
			}
		}
		if reviewedAt > 0 && reviewedAt >= lastSeenAt {
			continue
		}

		accounts := make([]MultiAccountUser, 0, len(userIds))
		for _, id := range userIds {
			flags := multiAccountRiskFlags{checkinWatchStatus: checkinStatuses[id]}
			_, flags.sessionRiskBanned = sessionBanned[id]
			_, flags.inSharedSession = sharedUsers[id]
			accounts = append(accounts, multiAccountUserFromModel(usersById[id], customBindingsByUserId[id], flags))
			relatedAccounts[id] = struct{}{}
		}
		for _, item := range clusterEvidence {
			switch item.Type {
			case model.MultiAccountEvidenceGitHubEmailConflict:
				stats.EmailConflicts++
			case "shared_ip_user_agent":
				stats.SharedEnvironments++
			}
		}
		score, level := scoreMultiAccountCluster(accounts, clusterEvidence)
		clusters = append(clusters, MultiAccountCluster{
			Id:         multiAccountClusterID(userIds),
			RiskScore:  score,
			RiskLevel:  level,
			Accounts:   accounts,
			Evidence:   clusterEvidence,
			LastSeenAt: lastSeenAt,
		})
	}
	sort.Slice(clusters, func(i, j int) bool {
		if clusters[i].RiskScore != clusters[j].RiskScore {
			return clusters[i].RiskScore > clusters[j].RiskScore
		}
		if clusters[i].LastSeenAt != clusters[j].LastSeenAt {
			return clusters[i].LastSeenAt > clusters[j].LastSeenAt
		}
		return clusters[i].Id < clusters[j].Id
	})
	for index := range clusters {
		clusters[index].Rank = index + 1
		if clusters[index].RiskLevel == "high" {
			stats.HighRiskClusters++
		}
	}
	stats.TotalClusters = len(clusters)
	stats.RelatedAccounts = len(relatedAccounts)
	return clusters, stats, nil
}

func multiAccountClusterMatches(cluster MultiAccountCluster, keyword string) bool {
	keyword = strings.ToLower(strings.TrimSpace(keyword))
	if keyword == "" {
		return true
	}
	if strings.Contains(strings.ToLower(cluster.Id), keyword) {
		return true
	}
	for _, account := range cluster.Accounts {
		values := []string{strconv.Itoa(account.Id), account.Username, account.Email, account.GitHubId, account.DisableReason}
		for _, identity := range account.OAuthIdentities {
			values = append(values, identity.ProviderKey, identity.ProviderName, identity.ProviderUserId)
		}
		for _, value := range values {
			if strings.Contains(strings.ToLower(value), keyword) {
				return true
			}
		}
	}
	for _, item := range cluster.Evidence {
		for _, value := range []string{item.Email, item.IP, item.UserAgent} {
			if strings.Contains(strings.ToLower(value), keyword) {
				return true
			}
		}
	}
	return false
}

func ListMultiAccountClusters(page, pageSize int, keyword string) (*MultiAccountPage, error) {
	evidence, err := collectMultiAccountEvidence()
	if err != nil {
		return nil, err
	}
	clusters, stats, err := buildMultiAccountClusters(evidence)
	if err != nil {
		return nil, err
	}
	filtered := make([]MultiAccountCluster, 0, len(clusters))
	for _, cluster := range clusters {
		if multiAccountClusterMatches(cluster, keyword) {
			filtered = append(filtered, cluster)
		}
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = common.ItemsPerPage
	}
	if pageSize > 100 {
		pageSize = 100
	}
	start := (page - 1) * pageSize
	if start > len(filtered) {
		start = len(filtered)
	}
	end := min(start+pageSize, len(filtered))
	return &MultiAccountPage{
		Page:     page,
		PageSize: pageSize,
		Total:    len(filtered),
		Items:    filtered[start:end],
		Stats:    stats,
	}, nil
}

// PassMultiAccountReview 记录「本次审查通过」：仅表示截至当前的证据已人工确认，
// 不封禁任何账号、也不进白名单；之后出现更新的证据时聚类会重新出现。
// PassMultiAccountReview 以管理员实际看到的聚类最新证据时间（reviewedThrough）作为审查时间点，
// 打开页面后才到达的证据仍会让聚类重新出现；未提供或晚于当前时间时退回当前时间。
func PassMultiAccountReview(userIds []int, operatorId int, note string, reviewedThrough int64) error {
	reviewedAt := common.GetTimestamp()
	if reviewedThrough > 0 && reviewedThrough < reviewedAt {
		reviewedAt = reviewedThrough
	}
	return model.UpsertMultiAccountReviews(userIds, operatorId, strings.TrimSpace(note), reviewedAt)
}

func BanMultiAccountUser(userId, operatorId, durationMinutes int, reason string) (*MultiAccountUser, error) {
	customBindings, err := model.GetUserOAuthBindingDetailsByUserIds([]int{userId})
	if err != nil {
		common.SysLog(fmt.Sprintf("failed to load custom OAuth bindings for user %d: %s", userId, err.Error()))
		customBindings = nil
	}
	user, err := model.DisableUserByMultiAccountReview(userId, reason, durationMinutes, operatorId, common.GetTimestamp())
	if err != nil {
		return nil, err
	}
	if err := model.InvalidateUserCache(user.Id); err != nil {
		common.SysLog(fmt.Sprintf("failed to invalidate multi-account user cache for user %d: %s", user.Id, err.Error()))
	}
	if err := model.InvalidateUserTokensCache(user.Id); err != nil {
		common.SysLog(fmt.Sprintf("failed to invalidate multi-account token cache for user %d: %s", user.Id, err.Error()))
	}
	NotifyAccountDisabled(*user)
	result := multiAccountUserFromModel(*user, customBindings, multiAccountRiskFlags{})
	return &result, nil
}
