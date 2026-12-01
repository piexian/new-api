package service

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"golang.org/x/sync/singleflight"
)

// 共用会话标识风控：聚合日志中的会话标识/缓存关联标识，找出被多个用户共用的标识。
const (
	SessionRiskKindAll     = "all"
	SessionRiskKindSession = "session"
	SessionRiskKindCache   = "cache"

	sessionRiskDefaultWindowSeconds = int64(30 * 24 * 60 * 60)
	sessionRiskHashBatchSize        = 500
	SessionRiskMaxBatchBan          = 100
)

var ErrSessionRiskIdentifierPassed = errors.New("this identifier is passed; revoke the pass before banning users")

type SessionRiskUserRef struct {
	UserId       int    `json:"user_id"`
	Username     string `json:"username"`
	RequestCount int64  `json:"request_count"`
	Disabled     bool   `json:"disabled,omitempty"`
}

type SessionRiskTokenRef struct {
	TokenId      int    `json:"token_id"`
	TokenName    string `json:"token_name"`
	UserId       int    `json:"user_id"`
	Username     string `json:"username"`
	RequestCount int64  `json:"request_count"`
}

type SessionRiskPassInfo struct {
	Id                 int    `json:"id"`
	Identifier         string `json:"identifier"`
	IdentifierHash     string `json:"identifier_hash"`
	Kind               string `json:"kind"`
	RetriggerOnNewUser bool   `json:"retrigger_on_new_user"`
	ApprovedUserIds    []int  `json:"approved_user_ids"`
	OperatorId         int    `json:"operator_id"`
	OperatorUsername   string `json:"operator_username,omitempty"`
	Note               string `json:"note"`
	CreatedAt          int64  `json:"created_at"`
	UpdatedAt          int64  `json:"updated_at"`
}

type SessionRiskPassPage struct {
	Page     int                   `json:"page"`
	PageSize int                   `json:"page_size"`
	Total    int64                 `json:"total"`
	Items    []SessionRiskPassInfo `json:"items"`
}

type SessionRiskItem struct {
	Kind           string                `json:"kind"`
	Identifier     string                `json:"identifier"`
	IdentifierHash string                `json:"identifier_hash"`
	Sources        []string              `json:"sources"`
	UserCount      int64                 `json:"user_count"`
	TokenCount     int64                 `json:"token_count"`
	RequestCount   int64                 `json:"request_count"`
	ErrorCount     int64                 `json:"error_count"`
	Quota          int64                 `json:"quota"`
	FirstSeenAt    int64                 `json:"first_seen_at"`
	LastSeenAt     int64                 `json:"last_seen_at"`
	Users          []SessionRiskUserRef  `json:"users"`
	Tokens         []SessionRiskTokenRef `json:"tokens"`
	IPs            []string              `json:"ips"`
	PassInfo       *SessionRiskPassInfo  `json:"pass_info,omitempty"`
	NewUserIds     []int                 `json:"new_user_ids,omitempty"`
}

type SessionRiskPage struct {
	Page     int               `json:"page"`
	PageSize int               `json:"page_size"`
	Total    int               `json:"total"`
	Items    []SessionRiskItem `json:"items"`
	Start    int64             `json:"start"`
	End      int64             `json:"end"`
}

type SessionRiskListQuery struct {
	Kind            string
	Page            int
	PageSize        int
	Keyword         string
	Start           int64
	End             int64
	SortKey         string
	SortOrder       string
	IncludeDisabled bool
	IncludePassed   bool
}

type sessionRiskRow struct {
	RowKind      string `gorm:"-"`
	Identifier   string
	Hash         string
	Source       string
	IP           string `gorm:"column:ip"`
	TokenId      int    `gorm:"column:token_id"`
	TokenName    string `gorm:"column:token_name"`
	UserId       int    `gorm:"column:user_id"`
	Username     string `gorm:"column:username"`
	RequestCount int64  `gorm:"column:request_count"`
	ErrorCount   int64  `gorm:"column:error_count"`
	Quota        int64  `gorm:"column:quota"`
	FirstSeenAt  int64  `gorm:"column:first_seen_at"`
	LastSeenAt   int64  `gorm:"column:last_seen_at"`
}

func sessionRiskColumns(kind string) (idCol string, hashCol string, sourceCol string, err error) {
	switch kind {
	case SessionRiskKindSession:
		return "session_id", "session_hash", "session_source", nil
	case SessionRiskKindCache:
		return "cache_key", "cache_hash", "cache_source", nil
	default:
		return "", "", "", errors.New("invalid session risk kind")
	}
}

func validateSessionRiskKind(kind string) error {
	switch kind {
	case SessionRiskKindAll, SessionRiskKindSession, SessionRiskKindCache:
		return nil
	default:
		return errors.New("invalid session risk kind")
	}
}

// normalizeSessionRiskWindow 在未指定结束时间时按分钟向上对齐，
// 既避免默认查询缓存键每秒抖动，也不漏掉当前分钟内新写入的日志。
func normalizeSessionRiskWindow(start, end int64) (int64, int64) {
	if end <= 0 {
		now := time.Now().Unix()
		end = now - now%60 + 60
	}
	if start <= 0 || start >= end {
		start = end - sessionRiskDefaultWindowSeconds
	}
	return start, end
}

// findSharedSingleKindHashes 阶段 1 快筛：只读取 (created_at, <hashCol>, user_id)，
// 在 PostgreSQL 上直接命中局部覆盖索引（Index Only Scan），不回表。
func findSharedSingleKindHashes(kind string, start, end int64) ([]string, error) {
	_, hashCol, _, err := sessionRiskColumns(kind)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Hash string `gorm:"column:hash"`
	}
	err = model.LOG_DB.Model(&model.Log{}).
		Select(hashCol+" AS hash").
		Where(hashCol+" > '' AND user_id > 0 AND type IN ? AND created_at >= ? AND created_at <= ?", []int{model.LogTypeConsume, model.LogTypeError}, start, end).
		Group(hashCol).
		Having("MIN(user_id) <> MAX(user_id)").
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	hashes := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.Hash != "" {
			hashes = append(hashes, row.Hash)
		}
	}
	return hashes, nil
}

// findSharedAllHashes 阶段 1 合并快筛：两侧各自走局部覆盖索引预聚合后再 UNION ALL，
// 能同时捕获单维度共享和跨 session/cache 字段共享的哈希，且仅将命中的少量哈希传回应用层。
func findSharedAllHashes(start, end int64) (sessionHashes, cacheHashes, dualHashes []string, err error) {
	var hits []struct {
		Hash       string `gorm:"column:hash"`
		HasSession int    `gorm:"column:has_session"`
		HasCache   int    `gorm:"column:has_cache"`
	}
	logTypes := []int{model.LogTypeConsume, model.LogTypeError}
	query := `
		SELECT hash, MAX(has_session) AS has_session, MAX(has_cache) AS has_cache
		FROM (
			SELECT session_hash AS hash, MIN(user_id) AS min_uid, MAX(user_id) AS max_uid, 1 AS has_session, 0 AS has_cache
			FROM logs
			WHERE session_hash > '' AND user_id > 0 AND type IN ? AND created_at >= ? AND created_at <= ?
			GROUP BY session_hash
			UNION ALL
			SELECT cache_hash AS hash, MIN(user_id) AS min_uid, MAX(user_id) AS max_uid, 0 AS has_session, 1 AS has_cache
			FROM logs
			WHERE cache_hash > '' AND user_id > 0 AND type IN ? AND created_at >= ? AND created_at <= ?
			GROUP BY cache_hash
		) combined
		GROUP BY hash
		HAVING MIN(min_uid) <> MAX(max_uid)`
	if err = model.LOG_DB.Raw(query, logTypes, start, end, logTypes, start, end).Scan(&hits).Error; err != nil {
		return nil, nil, nil, err
	}
	for _, hit := range hits {
		if hit.Hash == "" {
			continue
		}
		if hit.HasSession > 0 {
			sessionHashes = append(sessionHashes, hit.Hash)
		}
		if hit.HasCache > 0 {
			cacheHashes = append(cacheHashes, hit.Hash)
		}
		if hit.HasSession > 0 && hit.HasCache > 0 {
			dualHashes = append(dualHashes, hit.Hash)
		}
	}
	return sessionHashes, cacheHashes, dualHashes, nil
}

// querySessionRiskDetailsByHashes 阶段 2 精准回表：按批次对命中的共享哈希聚合明细。
// 在 kind="all" 合并模式下，查询 cache 侧时通过 COALESCE(session_hash, ”) <> cache_hash
// 排除同行 session_hash == cache_hash 的记录（该行已由 session 侧计入一次），避免指标翻倍。
func querySessionRiskDetailsByHashes(kind string, hashes []string, start, end int64, excludeMatchingSessionHash bool) ([]sessionRiskRow, error) {
	if len(hashes) == 0 {
		return nil, nil
	}
	idCol, hashCol, sourceCol, err := sessionRiskColumns(kind)
	if err != nil {
		return nil, err
	}
	logTypes := []int{model.LogTypeConsume, model.LogTypeError}
	allRows := make([]sessionRiskRow, 0)
	for from := 0; from < len(hashes); from += sessionRiskHashBatchSize {
		to := from + sessionRiskHashBatchSize
		if to > len(hashes) {
			to = len(hashes)
		}
		batch := hashes[from:to]
		tx := model.LOG_DB.Model(&model.Log{}).
			Select(fmt.Sprintf(`MIN(%s) AS identifier, %s AS hash, %s AS source,
				ip, token_id, token_name, user_id, username, COUNT(*) AS request_count,
				SUM(CASE WHEN type = ? THEN 1 ELSE 0 END) AS error_count,
				SUM(quota) AS quota, MIN(created_at) AS first_seen_at, MAX(created_at) AS last_seen_at`, idCol, hashCol, sourceCol), model.LogTypeError).
			Where(hashCol+" IN ? AND user_id > 0 AND type IN ? AND created_at >= ? AND created_at <= ?", batch, logTypes, start, end)
		if excludeMatchingSessionHash && kind == SessionRiskKindCache {
			tx = tx.Where("COALESCE(session_hash, '') <> cache_hash")
		}
		tx = tx.Group(hashCol + ", " + sourceCol + ", ip, token_id, token_name, user_id, username")
		var rows []sessionRiskRow
		if err := tx.Find(&rows).Error; err != nil {
			return nil, err
		}
		for i := range rows {
			rows[i].RowKind = kind
		}
		allRows = append(allRows, rows...)
	}
	return allRows, nil
}

// queryDualMatchedCacheMetadata 为同行 session_hash == cache_hash 的共享键位补齐 cache 归属与来源标签，
// 不增加请求量、错误数和额度计数。
func queryDualMatchedCacheMetadata(hashes []string, start, end int64) (map[string]bool, map[string][]string, error) {
	matched := make(map[string]bool)
	sources := make(map[string][]string)
	if len(hashes) == 0 {
		return matched, sources, nil
	}
	logTypes := []int{model.LogTypeConsume, model.LogTypeError}
	for from := 0; from < len(hashes); from += sessionRiskHashBatchSize {
		to := from + sessionRiskHashBatchSize
		if to > len(hashes) {
			to = len(hashes)
		}
		batch := hashes[from:to]
		var rows []struct {
			Hash   string `gorm:"column:hash"`
			Source string `gorm:"column:source"`
		}
		err := model.LOG_DB.Model(&model.Log{}).
			Select("DISTINCT cache_hash AS hash, cache_source AS source").
			Where("cache_hash IN ? AND session_hash = cache_hash AND user_id > 0 AND type IN ? AND created_at >= ? AND created_at <= ?", batch, logTypes, start, end).
			Find(&rows).Error
		if err != nil {
			return nil, nil, err
		}
		for _, row := range rows {
			if row.Hash == "" {
				continue
			}
			matched[row.Hash] = true
			if row.Source != "" {
				sources[row.Hash] = append(sources[row.Hash], row.Source)
			}
		}
	}
	return matched, sources, nil
}

// listSessionRiskItems 聚合完整时间窗内的共用标识簇；identifier 非空时直接走单值点查跳过阶段 1。
func listSessionRiskItems(kind string, start, end int64, identifier string) ([]SessionRiskItem, error) {
	if err := validateSessionRiskKind(kind); err != nil {
		return nil, err
	}
	if kind == SessionRiskKindAll {
		var sessionHashes, cacheHashes, dualHashes []string
		var err error
		if identifier != "" {
			hash := common.SessionIdentifierHash(identifier)
			sessionHashes = []string{hash}
			cacheHashes = []string{hash}
			dualHashes = []string{hash}
		} else {
			sessionHashes, cacheHashes, dualHashes, err = findSharedAllHashes(start, end)
			if err != nil {
				return nil, err
			}
			if len(sessionHashes) == 0 && len(cacheHashes) == 0 {
				return []SessionRiskItem{}, nil
			}
		}
		sessionRows, err := querySessionRiskDetailsByHashes(SessionRiskKindSession, sessionHashes, start, end, false)
		if err != nil {
			return nil, err
		}
		cacheRows, err := querySessionRiskDetailsByHashes(SessionRiskKindCache, cacheHashes, start, end, true)
		if err != nil {
			return nil, err
		}
		dualMatched, dualSources, err := queryDualMatchedCacheMetadata(dualHashes, start, end)
		if err != nil {
			return nil, err
		}
		rows := make([]sessionRiskRow, 0, len(sessionRows)+len(cacheRows))
		rows = append(rows, sessionRows...)
		rows = append(rows, cacheRows...)
		return sharedSessionItems(rows, SessionRiskKindAll, dualMatched, dualSources), nil
	}

	var hashes []string
	var err error
	if identifier != "" {
		hashes = []string{common.SessionIdentifierHash(identifier)}
	} else {
		hashes, err = findSharedSingleKindHashes(kind, start, end)
		if err != nil {
			return nil, err
		}
		if len(hashes) == 0 {
			return []SessionRiskItem{}, nil
		}
	}
	rows, err := querySessionRiskDetailsByHashes(kind, hashes, start, end, false)
	if err != nil {
		return nil, err
	}
	return sharedSessionItems(rows, kind, nil, nil), nil
}

// sharedSessionItemsCacheTTL 整窗聚合代价高，翻页/排序/搜索在短期内复用同一时间窗的结果。
const sharedSessionItemsCacheTTL = time.Minute

type sharedSessionItemsEntry struct {
	items     []SessionRiskItem
	expiresAt time.Time
}

var (
	sharedSessionItemsCache = struct {
		sync.Mutex
		entries map[string]sharedSessionItemsEntry
	}{entries: map[string]sharedSessionItemsEntry{}}
	sharedSessionItemsGroup singleflight.Group
)

// cachedSharedSessionItems 返回时间窗内的共用标识簇；同一时间窗的并发请求只查询一次日志库。
// 返回的切片由多个请求共享，调用方不得原地修改。
func cachedSharedSessionItems(kind string, start, end int64) ([]SessionRiskItem, error) {
	if err := validateSessionRiskKind(kind); err != nil {
		return nil, err
	}
	key := fmt.Sprintf("%s:%d:%d", kind, start, end)
	sharedSessionItemsCache.Lock()
	entry, ok := sharedSessionItemsCache.entries[key]
	sharedSessionItemsCache.Unlock()
	if ok && time.Now().Before(entry.expiresAt) {
		return entry.items, nil
	}
	value, err, _ := sharedSessionItemsGroup.Do(key, func() (interface{}, error) {
		items, err := listSessionRiskItems(kind, start, end, "")
		if err != nil {
			return nil, err
		}
		now := time.Now()
		sharedSessionItemsCache.Lock()
		for k, e := range sharedSessionItemsCache.entries {
			if !now.Before(e.expiresAt) {
				delete(sharedSessionItemsCache.entries, k)
			}
		}
		sharedSessionItemsCache.entries[key] = sharedSessionItemsEntry{items: items, expiresAt: now.Add(sharedSessionItemsCacheTTL)}
		sharedSessionItemsCache.Unlock()
		return items, nil
	})
	if err != nil {
		return nil, err
	}
	return value.([]SessionRiskItem), nil
}

// sharedSessionItems 把明细行按标识哈希聚合成簇，只保留被至少两个用户共用的标识。
func sharedSessionItems(rows []sessionRiskRow, fallbackKind string, dualMatched map[string]bool, dualCacheSources map[string][]string) []SessionRiskItem {
	type bucket struct {
		item                 SessionRiskItem
		users                map[int]*SessionRiskUserRef
		tokens               map[int]*SessionRiskTokenRef
		ips, sources         map[string]struct{}
		hasSession, hasCache bool
	}
	buckets := make(map[string]*bucket)
	for _, row := range rows {
		b := buckets[row.Hash]
		if b == nil {
			b = &bucket{
				item:    SessionRiskItem{Kind: fallbackKind, Identifier: row.Identifier, IdentifierHash: row.Hash},
				users:   map[int]*SessionRiskUserRef{},
				tokens:  map[int]*SessionRiskTokenRef{},
				ips:     map[string]struct{}{},
				sources: map[string]struct{}{},
			}
			buckets[row.Hash] = b
		}
		if b.item.Identifier == "" && row.Identifier != "" {
			b.item.Identifier = row.Identifier
		}
		switch row.RowKind {
		case SessionRiskKindSession:
			b.hasSession = true
		case SessionRiskKindCache:
			b.hasCache = true
		}
		b.item.RequestCount += row.RequestCount
		b.item.ErrorCount += row.ErrorCount
		b.item.Quota += row.Quota
		if b.item.FirstSeenAt == 0 || row.FirstSeenAt < b.item.FirstSeenAt {
			b.item.FirstSeenAt = row.FirstSeenAt
		}
		if row.LastSeenAt > b.item.LastSeenAt {
			b.item.LastSeenAt = row.LastSeenAt
		}
		if b.users[row.UserId] == nil {
			b.users[row.UserId] = &SessionRiskUserRef{UserId: row.UserId, Username: row.Username}
		}
		b.users[row.UserId].RequestCount += row.RequestCount
		if row.TokenId > 0 {
			if b.tokens[row.TokenId] == nil {
				b.tokens[row.TokenId] = &SessionRiskTokenRef{TokenId: row.TokenId, TokenName: row.TokenName, UserId: row.UserId, Username: row.Username}
			}
			b.tokens[row.TokenId].RequestCount += row.RequestCount
		}
		if row.IP != "" {
			b.ips[row.IP] = struct{}{}
		}
		if row.Source != "" {
			b.sources[row.Source] = struct{}{}
		}
	}
	items := make([]SessionRiskItem, 0, len(buckets))
	for hash, b := range buckets {
		if len(b.users) < 2 {
			continue
		}
		if dualMatched[hash] {
			b.hasCache = true
		}
		for _, source := range dualCacheSources[hash] {
			if source != "" {
				b.sources[source] = struct{}{}
			}
		}
		switch {
		case b.hasSession && b.hasCache:
			b.item.Kind = SessionRiskKindAll
		case b.hasSession:
			b.item.Kind = SessionRiskKindSession
		case b.hasCache:
			b.item.Kind = SessionRiskKindCache
		default:
			b.item.Kind = fallbackKind
		}
		b.item.UserCount, b.item.TokenCount = int64(len(b.users)), int64(len(b.tokens))
		b.item.Users = sortedSessionRiskUsers(b.users)
		b.item.Tokens = sortedSessionRiskTokens(b.tokens)
		b.item.IPs = sortedSessionRiskStrings(b.ips)
		b.item.Sources = sortedSessionRiskStrings(b.sources)
		items = append(items, b.item)
	}
	return items
}

func sortedSessionRiskUsers(m map[int]*SessionRiskUserRef) []SessionRiskUserRef {
	out := make([]SessionRiskUserRef, 0, len(m))
	for _, v := range m {
		out = append(out, *v)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].RequestCount != out[j].RequestCount {
			return out[i].RequestCount > out[j].RequestCount
		}
		return out[i].UserId < out[j].UserId
	})
	return out
}

func sortedSessionRiskTokens(m map[int]*SessionRiskTokenRef) []SessionRiskTokenRef {
	out := make([]SessionRiskTokenRef, 0, len(m))
	for _, v := range m {
		out = append(out, *v)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].RequestCount != out[j].RequestCount {
			return out[i].RequestCount > out[j].RequestCount
		}
		return out[i].TokenId < out[j].TokenId
	})
	return out
}

func sortedSessionRiskStrings(m map[string]struct{}) []string {
	out := make([]string, 0, len(m))
	for v := range m {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

func collectSessionRiskItemUserIds(items []SessionRiskItem) []int {
	ids := make([]int, 0)
	seen := make(map[int]struct{})
	for _, item := range items {
		for _, user := range item.Users {
			if _, ok := seen[user.UserId]; !ok {
				seen[user.UserId] = struct{}{}
				ids = append(ids, user.UserId)
			}
		}
	}
	return ids
}

// applySessionRiskUserStatus 按当前账号状态实时过滤或标注禁用用户，不修改共享缓存条目。
func applySessionRiskUserStatus(items []SessionRiskItem, includeDisabled bool) ([]SessionRiskItem, map[int]struct{}, error) {
	enabled, err := model.ListEnabledUserIds(collectSessionRiskItemUserIds(items))
	if err != nil {
		return nil, nil, err
	}
	out := make([]SessionRiskItem, 0, len(items))
	for _, item := range items {
		users := make([]SessionRiskUserRef, 0, len(item.Users))
		for _, user := range item.Users {
			_, isEnabled := enabled[user.UserId]
			if !includeDisabled && !isEnabled {
				continue
			}
			user.Disabled = !isEnabled
			users = append(users, user)
		}
		if !includeDisabled && len(users) < 2 {
			continue
		}
		tokens := make([]SessionRiskTokenRef, 0, len(item.Tokens))
		for _, token := range item.Tokens {
			if !includeDisabled {
				if _, isEnabled := enabled[token.UserId]; !isEnabled {
					continue
				}
			}
			tokens = append(tokens, token)
		}
		// item 是缓存条目的值拷贝，替换切片不会影响缓存。
		item.Users, item.Tokens = users, tokens
		item.UserCount, item.TokenCount = int64(len(users)), int64(len(tokens))
		out = append(out, item)
	}
	return out, enabled, nil
}

func resolveSessionRiskOperatorNames(operatorIds []int) map[int]string {
	out := make(map[int]string)
	if model.DB == nil || len(operatorIds) == 0 {
		return out
	}
	unique := make([]int, 0, len(operatorIds))
	seen := make(map[int]struct{}, len(operatorIds))
	for _, id := range operatorIds {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	if len(unique) == 0 {
		return out
	}
	users, err := model.GetUsersByIDsUnscoped(unique)
	if err != nil {
		return out
	}
	for _, user := range users {
		out[user.Id] = user.Username
	}
	return out
}

func sessionRiskPassInfoFromModel(pass model.SessionRiskPass, operatorNames map[int]string) SessionRiskPassInfo {
	return SessionRiskPassInfo{
		Id:                 pass.Id,
		Identifier:         pass.Identifier,
		IdentifierHash:     pass.IdentifierHash,
		Kind:               pass.Kind,
		RetriggerOnNewUser: pass.RetriggerOnNewUser,
		ApprovedUserIds:    pass.ApprovedUserIdList(),
		OperatorId:         pass.OperatorId,
		OperatorUsername:   operatorNames[pass.OperatorId],
		Note:               pass.Note,
		CreatedAt:          pass.CreatedAt,
		UpdatedAt:          pass.UpdatedAt,
	}
}

// evaluateSessionRiskPass 判断某条共用记录在放行规则下是否被静默隐藏，
// 并返回 RetriggerOnNewUser=true 时新出现的启用用户 ID 列表。
func evaluateSessionRiskPass(pass model.SessionRiskPass, item SessionRiskItem, enabled map[int]struct{}) (suppressed bool, newUserIds []int) {
	if !pass.RetriggerOnNewUser {
		return true, nil
	}
	approved := make(map[int]struct{})
	for _, id := range pass.ApprovedUserIdList() {
		approved[id] = struct{}{}
	}
	for _, user := range item.Users {
		if _, isEnabled := enabled[user.UserId]; !isEnabled {
			continue
		}
		if _, ok := approved[user.UserId]; !ok {
			newUserIds = append(newUserIds, user.UserId)
		}
	}
	sort.Ints(newUserIds)
	if len(newUserIds) == 0 {
		return true, nil
	}
	return false, newUserIds
}

// applySessionRiskPasses 实时叠加放行规则（在聚合缓存之后执行，不污染缓存）。
func applySessionRiskPasses(items []SessionRiskItem, enabled map[int]struct{}, includePassed bool) ([]SessionRiskItem, error) {
	if len(items) == 0 {
		return items, nil
	}
	hashes := make([]string, 0, len(items))
	for _, item := range items {
		hashes = append(hashes, item.IdentifierHash)
	}
	passesByHash, err := model.GetSessionRiskPassesByHashes(hashes)
	if err != nil {
		return nil, err
	}
	if len(passesByHash) == 0 {
		return items, nil
	}
	operatorIds := make([]int, 0, len(passesByHash))
	for _, pass := range passesByHash {
		operatorIds = append(operatorIds, pass.OperatorId)
	}
	operatorNames := resolveSessionRiskOperatorNames(operatorIds)

	out := make([]SessionRiskItem, 0, len(items))
	for _, item := range items {
		pass, exists := passesByHash[item.IdentifierHash]
		if !exists {
			out = append(out, item)
			continue
		}
		suppressed, newUserIds := evaluateSessionRiskPass(pass, item, enabled)
		if suppressed && !includePassed {
			continue
		}
		info := sessionRiskPassInfoFromModel(pass, operatorNames)
		item.PassInfo = &info
		if len(newUserIds) > 0 {
			item.NewUserIds = newUserIds
		}
		out = append(out, item)
	}
	return out, nil
}

func sessionRiskItemMatchesKeyword(item SessionRiskItem, keyword string) bool {
	if keyword == "" {
		return true
	}
	if strings.Contains(strings.ToLower(item.Identifier), keyword) {
		return true
	}
	for _, user := range item.Users {
		if strings.Contains(strings.ToLower(user.Username), keyword) {
			return true
		}
	}
	for _, token := range item.Tokens {
		if strings.Contains(strings.ToLower(token.TokenName), keyword) {
			return true
		}
	}
	for _, ip := range item.IPs {
		if strings.Contains(strings.ToLower(ip), keyword) {
			return true
		}
	}
	for _, source := range item.Sources {
		if strings.Contains(strings.ToLower(source), keyword) {
			return true
		}
	}
	if item.PassInfo != nil && strings.Contains(strings.ToLower(item.PassInfo.Note), keyword) {
		return true
	}
	return false
}

// ListSharedSessions 列出时间窗内被多个用户共用的会话标识/缓存关联标识。
func ListSharedSessions(query SessionRiskListQuery) (SessionRiskPage, error) {
	kind := query.Kind
	if kind == "" {
		kind = SessionRiskKindAll
	}
	start, end := normalizeSessionRiskWindow(query.Start, query.End)
	shared, err := cachedSharedSessionItems(kind, start, end)
	if err != nil {
		return SessionRiskPage{}, err
	}
	shared, enabled, err := applySessionRiskUserStatus(shared, query.IncludeDisabled)
	if err != nil {
		return SessionRiskPage{}, err
	}
	shared, err = applySessionRiskPasses(shared, enabled, query.IncludePassed)
	if err != nil {
		return SessionRiskPage{}, err
	}
	keyword := strings.ToLower(strings.TrimSpace(query.Keyword))
	items := make([]SessionRiskItem, 0, len(shared))
	// 先构建完整关联再按关键字过滤，避免搜索隐藏同一标识下的其他用户。
	for _, item := range shared {
		if sessionRiskItemMatchesKeyword(item, keyword) {
			items = append(items, item)
		}
	}
	numeric := func(item SessionRiskItem, key string) int64 {
		switch key {
		case "token_count":
			return item.TokenCount
		case "request_count":
			return item.RequestCount
		case "error_count":
			return item.ErrorCount
		case "quota":
			return item.Quota
		case "first_seen_at":
			return item.FirstSeenAt
		case "user_count":
			return item.UserCount
		default:
			return item.LastSeenAt
		}
	}
	asc := query.SortOrder == "asc"
	sort.Slice(items, func(i, j int) bool {
		if query.SortKey == "identifier" {
			if items[i].Identifier != items[j].Identifier {
				if asc {
					return items[i].Identifier < items[j].Identifier
				}
				return items[i].Identifier > items[j].Identifier
			}
		} else if query.SortKey != "" {
			vi, vj := numeric(items[i], query.SortKey), numeric(items[j], query.SortKey)
			if vi != vj {
				if asc {
					return vi < vj
				}
				return vi > vj
			}
		}
		if items[i].LastSeenAt != items[j].LastSeenAt {
			return items[i].LastSeenAt > items[j].LastSeenAt
		}
		return items[i].Identifier < items[j].Identifier
	})
	total := len(items)
	page := query.Page
	if page < 1 {
		page = 1
	}
	pageSize := query.PageSize
	if pageSize <= 0 {
		pageSize = 10
	}
	from := (page - 1) * pageSize
	if from > total {
		from = total
	}
	to := from + pageSize
	if to > total {
		to = total
	}
	return SessionRiskPage{Page: page, PageSize: pageSize, Total: total, Items: items[from:to], Start: start, End: end}, nil
}

type SessionRiskBanRequest struct {
	UserIds         []int  `json:"user_ids"`
	Reason          string `json:"reason"`
	DurationMinutes int    `json:"duration_minutes"`
	Kind            string `json:"kind"`
	Identifier      string `json:"identifier"`
	Start           int64  `json:"start"`
	End             int64  `json:"end"`
}

func checkSessionRiskPassBlocksBan(identifierHash string, selectedUserIds []int) error {
	passes, err := model.GetSessionRiskPassesByHashes([]string{identifierHash})
	if err != nil {
		return err
	}
	pass, exists := passes[identifierHash]
	if !exists {
		return nil
	}
	if !pass.RetriggerOnNewUser {
		return ErrSessionRiskIdentifierPassed
	}
	approved := make(map[int]struct{})
	for _, id := range pass.ApprovedUserIdList() {
		approved[id] = struct{}{}
	}
	for _, id := range selectedUserIds {
		if _, ok := approved[id]; !ok {
			return nil
		}
	}
	return ErrSessionRiskIdentifierPassed
}

// BanSharedSessionUsers 批量封禁共用标识的关联用户；封禁前校验放行保护并在同一时间窗内复核，
// 选定用户必须确实关联该标识，防止凭过期数据或已放行键位误封。
func BanSharedSessionUsers(req SessionRiskBanRequest, operatorID int) (map[string]interface{}, error) {
	identifier := common.NormalizeSessionIdentifier(req.Identifier)
	if identifier == "" {
		return nil, errors.New("invalid session identifier")
	}
	if err := validateSessionRiskKind(req.Kind); err != nil {
		return nil, err
	}
	if req.Start <= 0 || req.End < req.Start {
		return nil, errors.New("a valid session risk time window is required")
	}
	seen := map[int]bool{}
	selected := make([]int, 0, len(req.UserIds))
	for _, id := range req.UserIds {
		if id > 0 && !seen[id] {
			seen[id] = true
			selected = append(selected, id)
		}
	}
	if len(selected) == 0 || len(selected) > SessionRiskMaxBatchBan {
		return nil, fmt.Errorf("select 1-%d associated users", SessionRiskMaxBatchBan)
	}
	identifierHash := common.SessionIdentifierHash(identifier)
	if err := checkSessionRiskPassBlocksBan(identifierHash, selected); err != nil {
		return nil, err
	}
	items, err := listSessionRiskItems(req.Kind, req.Start, req.End, identifier)
	if err != nil {
		return nil, err
	}
	if len(items) != 1 || items[0].IdentifierHash != identifierHash || items[0].Identifier != identifier {
		return nil, errors.New("no shared session found in the selected window")
	}
	associated := map[int]bool{}
	for _, user := range items[0].Users {
		associated[user.UserId] = true
	}
	for _, id := range selected {
		if !associated[id] {
			return nil, errors.New("selected user is not associated with this identifier in the selected window")
		}
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		reason = "shared " + req.Kind + " risk ban"
	}
	success := 0
	failures := make([]map[string]interface{}, 0)
	sort.Ints(selected)
	for _, id := range selected {
		user, err := model.DisableUserBySessionRiskReview(id, reason, req.DurationMinutes, operatorID, time.Now().Unix())
		if err != nil {
			failures = append(failures, map[string]interface{}{"id": id, "message": err.Error()})
			continue
		}
		if err := model.InvalidateUserCache(user.Id); err != nil {
			common.SysLog(fmt.Sprintf("failed to invalidate session-risk user cache for user %d: %s", user.Id, err.Error()))
		}
		if err := model.InvalidateUserTokensCache(user.Id); err != nil {
			common.SysLog(fmt.Sprintf("failed to invalidate session-risk token cache for user %d: %s", user.Id, err.Error()))
		}
		NotifyAccountDisabled(*user)
		success++
	}
	return map[string]interface{}{"total_users": len(selected), "success": success, "failures": failures}, nil
}

type SessionRiskPassRequest struct {
	Identifier         string `json:"identifier"`
	Kind               string `json:"kind"`
	Note               string `json:"note"`
	RetriggerOnNewUser bool   `json:"retrigger_on_new_user"`
	UserIds            []int  `json:"user_ids"`
}

func ListSessionRiskPasses(page, pageSize int, keyword string) (SessionRiskPassPage, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 10
	}
	rows, total, err := model.ListSessionRiskPasses(page, pageSize, keyword)
	if err != nil {
		return SessionRiskPassPage{}, err
	}
	operatorIds := make([]int, 0, len(rows))
	for _, row := range rows {
		operatorIds = append(operatorIds, row.OperatorId)
	}
	operatorNames := resolveSessionRiskOperatorNames(operatorIds)
	items := make([]SessionRiskPassInfo, 0, len(rows))
	for _, row := range rows {
		items = append(items, sessionRiskPassInfoFromModel(row, operatorNames))
	}
	return SessionRiskPassPage{Page: page, PageSize: pageSize, Total: total, Items: items}, nil
}

func PassSharedSession(req SessionRiskPassRequest, operatorID int, ip, userAgent string) (*SessionRiskPassInfo, error) {
	saved, err := model.UpsertSessionRiskPass(req.Identifier, req.Kind, req.RetriggerOnNewUser, req.UserIds, operatorID, req.Note)
	if err != nil {
		return nil, err
	}
	invalidateSharedSessionUsersCache()
	if model.LOG_DB != nil {
		content := fmt.Sprintf("放行共用风控键位 %s（类型：%s，新账号重提醒：%t）", saved.Identifier, saved.Kind, saved.RetriggerOnNewUser)
		if saved.Note != "" {
			content += "，备注：" + saved.Note
		}
		params := map[string]interface{}{
			"identifier":            saved.Identifier,
			"identifier_hash":       saved.IdentifierHash,
			"kind":                  saved.Kind,
			"retrigger_on_new_user": saved.RetriggerOnNewUser,
			"approved_user_ids":     saved.ApprovedUserIdList(),
			"note":                  saved.Note,
		}
		model.RecordOperationAuditLog(operatorID, content, ip, "session_risk_pass_upsert", params, params, nil, userAgent)
	}
	operatorNames := resolveSessionRiskOperatorNames([]int{saved.OperatorId})
	info := sessionRiskPassInfoFromModel(*saved, operatorNames)
	return &info, nil
}

func DeleteSessionRiskPass(id, operatorID int, ip, userAgent string) error {
	deleted, err := model.DeleteSessionRiskPassById(id)
	if err != nil {
		return err
	}
	invalidateSharedSessionUsersCache()
	if model.LOG_DB != nil {
		content := fmt.Sprintf("撤销共用风控键位放行 %s（记录 ID：%d）", deleted.Identifier, deleted.Id)
		params := map[string]interface{}{
			"pass_id":         deleted.Id,
			"identifier":      deleted.Identifier,
			"identifier_hash": deleted.IdentifierHash,
			"kind":            deleted.Kind,
		}
		model.RecordOperationAuditLog(operatorID, content, ip, "session_risk_pass_delete", params, params, nil, userAgent)
	}
	return nil
}
