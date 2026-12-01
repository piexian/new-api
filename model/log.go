package model

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/types"

	"github.com/gin-gonic/gin"

	"gorm.io/gorm"
)

func applyExplicitLogTextFilter(tx *gorm.DB, column string, value string) (*gorm.DB, error) {
	if value == "" {
		return tx, nil
	}
	if strings.Contains(value, "%") {
		condition, pattern, err := buildLogLikeCondition(column, value)
		if err != nil {
			return nil, err
		}
		return tx.Where(condition, pattern), nil
	}
	return tx.Where(column+" = ?", value), nil
}

func buildLogLikeCondition(column string, value string) (string, string, error) {
	if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
		pattern, err := sanitizeClickHouseLikePattern(value)
		if err != nil {
			return "", "", err
		}
		return column + " LIKE ?", pattern, nil
	}

	pattern, err := sanitizeLikePattern(value)
	if err != nil {
		return "", "", err
	}
	return column + " LIKE ? ESCAPE '!'", pattern, nil
}

func sanitizeClickHouseLikePattern(input string) (string, error) {
	input = strings.ReplaceAll(input, `\`, `\\`)
	input = strings.ReplaceAll(input, `_`, `\_`)

	if err := validateLikePattern(input); err != nil {
		return "", err
	}
	return input, nil
}

type Log struct {
	Id                int    `json:"id" gorm:"index:idx_created_at_id,priority:1;index:idx_user_id_id,priority:2"`
	UserId            int    `json:"user_id" gorm:"index;index:idx_user_id_id,priority:1"`
	CreatedAt         int64  `json:"created_at" gorm:"bigint;index:idx_created_at_id,priority:2;index:idx_created_at_type;index:idx_logs_session_time,priority:2;index:idx_logs_cache_time,priority:2"`
	Type              int    `json:"type" gorm:"index:idx_created_at_type"`
	Content           string `json:"content"`
	Username          string `json:"username" gorm:"index;index:index_username_model_name,priority:2;default:''"`
	TokenName         string `json:"token_name" gorm:"index;default:''"`
	ModelName         string `json:"model_name" gorm:"index;index:index_username_model_name,priority:1;default:''"`
	Quota             int    `json:"quota" gorm:"default:0"`
	PromptTokens      int    `json:"prompt_tokens" gorm:"default:0"`
	CompletionTokens  int    `json:"completion_tokens" gorm:"default:0"`
	UseTime           int    `json:"use_time" gorm:"default:0"`
	IsStream          bool   `json:"is_stream"`
	ChannelId         int    `json:"channel" gorm:"index"`
	ChannelName       string `json:"channel_name" gorm:"->"`
	TokenId           int    `json:"token_id" gorm:"default:0;index"`
	Group             string `json:"group" gorm:"index"`
	Ip                string `json:"ip" gorm:"index;default:''"`
	UserAgent         string `json:"user_agent" gorm:"type:text;default:''"`
	RequestId         string `json:"request_id,omitempty" gorm:"type:varchar(64);index:idx_logs_request_id;default:''"`
	UpstreamRequestId string `json:"upstream_request_id,omitempty" gorm:"type:varchar(128);index:idx_logs_upstream_request_id;default:''"`
	SessionId         string `json:"session_id,omitempty" gorm:"type:text"`
	SessionSource     string `json:"session_source,omitempty" gorm:"type:varchar(64);default:''"`
	SessionHash       string `json:"-" gorm:"type:varchar(64);default:'';index:idx_logs_session_time,priority:1"`
	CacheKey          string `json:"cache_key,omitempty" gorm:"type:text"`
	CacheSource       string `json:"cache_source,omitempty" gorm:"type:varchar(64);default:''"`
	CacheHash         string `json:"-" gorm:"type:varchar(64);default:'';index:idx_logs_cache_time,priority:1"`
	SessionRecorded   bool   `json:"session_recorded" gorm:"default:false"`
	Other             string `json:"other"`
}

// don't use iota, avoid change log type value
const (
	LogTypeUnknown = 0
	LogTypeTopup   = 1
	LogTypeConsume = 2
	LogTypeManage  = 3
	LogTypeSystem  = 4
	LogTypeError   = 5
	LogTypeRefund  = 6
	LogTypeLogin   = 7
	// LogTypeLoginSecurity 记录密码/两步验证登录失败与前置拦截（user_id 恒为 0，
	// 目标账号写入 other.admin_info），成功登录仍使用 LogTypeLogin。
	LogTypeLoginSecurity = 8
)

func ensureLogRequestId(log *Log) {
	if log != nil && log.RequestId == "" {
		log.RequestId = common.NewRequestId()
	}
}

// attachCloudflareRay stores the edge request identifier with the other
// administrator-only request diagnostics. Keeping it under admin_info lets
// formatUserLogs strip it from self-service log responses.
func attachCloudflareRay(c *gin.Context, other map[string]interface{}) map[string]interface{} {
	if c == nil {
		return other
	}
	ray := strings.TrimSpace(c.GetHeader(common.CloudflareRayHeader))
	if ray == "" {
		return other
	}

	enriched := make(map[string]interface{}, len(other)+1)
	for key, value := range other {
		enriched[key] = value
	}

	adminInfo := make(map[string]interface{})
	if existing, ok := other["admin_info"].(map[string]interface{}); ok {
		for key, value := range existing {
			adminInfo[key] = value
		}
	}
	adminInfo["cf_ray"] = ray
	enriched["admin_info"] = adminInfo
	return enriched
}

func createLog(log *Log) error {
	ensureLogRequestId(log)
	return LOG_DB.Create(log).Error
}

func clickHouseLogOrder(prefix string) string {
	return prefix + "created_at desc, " + prefix + "request_id desc"
}

func assignDisplayLogIds(logs []*Log, startIdx int) {
	for i := range logs {
		logs[i].Id = startIdx + i + 1
	}
}

func formatUserLogs(logs []*Log, startIdx int, logLanguage ...string) {
	for i := range logs {
		logs[i].ChannelName = ""
		var otherMap map[string]interface{}
		otherMap, _ = common.StrToMap(logs[i].Other)
		if otherMap != nil {
			// Remove admin-only debug fields.
			delete(otherMap, "admin_info")
			// Remove operation-audit details (operator/route info), admin-only.
			delete(otherMap, "audit_info")
			// delete(otherMap, "reject_reason")
			delete(otherMap, "stream_status")
		}
		logs[i].Other = common.MapToJsonStr(otherMap)
	}
	assignDisplayLogIds(logs, startIdx)
	if len(logLanguage) > 0 {
		LocalizeLogs(logs, logLanguage[0])
	}
}

func GetLogByTokenId(tokenId int, logLanguage ...string) (logs []*Log, err error) {
	order := "id desc"
	if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
		order = clickHouseLogOrder("")
	}
	err = LOG_DB.Model(&Log{}).Where("token_id = ?", tokenId).Order(order).Limit(common.MaxRecentItems).Find(&logs).Error
	formatUserLogs(logs, 0, logLanguage...)
	return logs, err
}

func RecordLog(userId int, logType int, content string) {
	if logType == LogTypeConsume && !common.LogConsumeEnabled {
		return
	}
	username, _ := GetUsernameById(userId, false)
	log := &Log{
		UserId:    userId,
		Username:  username,
		CreatedAt: common.GetTimestamp(),
		Type:      logType,
		Content:   content,
	}
	err := createLog(log)
	if err != nil {
		common.SysLog("failed to record log: " + err.Error())
	}
}

// RecordLogWithAdminInfo 记录操作日志，并将管理员相关信息存入 Other.admin_info，
func RecordLogWithAdminInfo(userId int, logType int, content string, adminInfo map[string]interface{}) {
	if logType == LogTypeConsume && !common.LogConsumeEnabled {
		return
	}
	username, _ := GetUsernameById(userId, false)
	log := &Log{
		UserId:    userId,
		Username:  username,
		CreatedAt: common.GetTimestamp(),
		Type:      logType,
		Content:   content,
	}
	if len(adminInfo) > 0 {
		other := map[string]interface{}{
			"admin_info": adminInfo,
		}
		log.Other = common.MapToJsonStr(other)
	}
	if err := createLog(log); err != nil {
		common.SysLog("failed to record log: " + err.Error())
	}
}

// buildOpField 构建语言无关的操作描述，供日志 API 按 action 和 params 本地化渲染。
func buildOpField(action string, params map[string]interface{}) map[string]interface{} {
	op := map[string]interface{}{
		"action": action,
	}
	if len(params) > 0 {
		op["params"] = params
	}
	return op
}

// sanitizeLoginLogOther 与登录安全审计共用限长规则，保证成功登录日志里的
// UA、诊断字段与请求路径不会超长或带上查询参数。
func sanitizeLoginLogOther(other map[string]interface{}) map[string]interface{} {
	if value, ok := other["user_agent"].(string); ok {
		other["user_agent"] = truncateLoginAuditText(value, loginAuditMaxUserAgentLength)
	}
	if value, ok := other["request_path"].(string); ok {
		other["request_path"] = truncateLoginAuditText(sanitizeLoginAuditRequestPath(value), loginAuditMaxRequestPathLength)
	}
	if value, ok := other["login_method"].(string); ok {
		other["login_method"] = truncateLoginAuditText(value, 64)
	}
	if adminInfo, ok := other["admin_info"].(map[string]interface{}); ok {
		limits := map[string]int{
			"cf_ray":               loginAuditMaxDiagnosticLength,
			"peer_ip":              loginAuditMaxIPLength,
			"target_username":      loginAuditMaxIdentifierLength,
			"attempted_identifier": loginAuditMaxIdentifierLength,
		}
		for key, limit := range limits {
			if value, ok := adminInfo[key].(string); ok {
				adminInfo[key] = truncateLoginAuditText(value, limit)
			}
		}
	}
	return other
}

// RecordLoginLog 记录用户登录成功的审计日志。
func RecordLoginLog(userId int, username string, content string, ip string, requestId string, action string, params map[string]interface{}, extra map[string]interface{}) {
	other := map[string]interface{}{}
	for key, value := range extra {
		other[key] = value
	}
	userAgent, _ := extra["user_agent"].(string)
	other["op"] = buildOpField(action, params)
	other = sanitizeLoginLogOther(other)
	log := &Log{
		UserId:    userId,
		Username:  truncateLoginAuditText(username, loginAuditMaxIdentifierLength),
		CreatedAt: common.GetTimestamp(),
		Type:      LogTypeLogin,
		Content:   content,
		Ip:        truncateLoginAuditText(ip, loginAuditMaxIPLength),
		UserAgent: truncateLoginAuditText(userAgent, loginAuditMaxUserAgentLength),
		RequestId: truncateLoginAuditText(requestId, loginAuditMaxRequestIdLength),
		Other:     common.MapToJsonStr(other),
	}
	ensureLogRequestId(log)
	// 成功登录日志同样受 500ms 上限约束；失败时留结构化备份，不影响认证结果。
	ctx, cancel := context.WithTimeout(context.Background(), loginAuditInsertTimeout)
	defer cancel()
	if err := LOG_DB.WithContext(ctx).Create(log).Error; err != nil {
		common.SysError("failed to record login log: " + err.Error() + "; " + loginSuccessLogBackupJSON(log))
	}
	loginMethod, _ := other["login_method"].(string)
	requestPath, _ := other["request_path"].(string)
	var cfRay, peerIP string
	if adminInfo, ok := other["admin_info"].(map[string]interface{}); ok {
		cfRay, _ = adminInfo["cf_ray"].(string)
		peerIP, _ = adminInfo["peer_ip"].(string)
	}
	RecordAuditEvent(AuditEvent{
		CreatedAt:      log.CreatedAt,
		Category:       AuditCategoryAuth,
		Action:         "auth.login_success",
		Outcome:        AuditOutcomeSuccess,
		ActorUserId:    log.UserId,
		ActorUsername:  log.Username,
		AuthMethod:     loginMethod,
		TargetUserId:   log.UserId,
		TargetUsername: log.Username,
		ResourceType:   "user",
		ResourceId:     formatOptionalIntID(log.UserId),
		IP:             log.Ip,
		PeerIP:         peerIP,
		CloudflareRay:  cfRay,
		UserAgent:      log.UserAgent,
		RequestId:      log.RequestId,
		Path:           requestPath,
		Summary:        log.Content,
		Details:        EncodeAuditDetails(other),
	})
}

// loginSuccessLogBackupJSON 返回成功登录日志的白名单备份：只包含可追查的字段，
// 不含口令、密文、Cookie 或原始报错。
func loginSuccessLogBackupJSON(log *Log) string {
	payload := struct {
		UserId    int    `json:"user_id"`
		Username  string `json:"username"`
		CreatedAt int64  `json:"created_at"`
		IP        string `json:"ip,omitempty"`
		UserAgent string `json:"user_agent,omitempty"`
		RequestId string `json:"request_id,omitempty"`
		Other     string `json:"other,omitempty"`
	}{
		UserId:    log.UserId,
		Username:  log.Username,
		CreatedAt: log.CreatedAt,
		IP:        log.Ip,
		UserAgent: log.UserAgent,
		RequestId: log.RequestId,
		Other:     log.Other,
	}
	data, err := common.Marshal(payload)
	if err != nil {
		return fmt.Sprintf("user_id=%d", log.UserId)
	}
	return string(data)
}

// RecordOperationAuditLog 记录管理和高危操作审计日志。userAgent 为操作者请求的
// User-Agent；后台流程无请求上下文时传空串。
func RecordOperationAuditLog(logUserId int, content string, ip string, action string, params map[string]interface{}, adminInfo map[string]interface{}, auditInfo map[string]interface{}, userAgent string) {
	RecordOperationAuditLogWithRequestId(logUserId, content, ip, action, params, adminInfo, auditInfo, userAgent, "")
}

// RecordOperationAuditLogWithRequestId 同步写入管理/高危操作审计日志（带 500ms 超时与失败结构化备份），
// 同时双写到只追加的 audit_events 表，保留完整 RequestId、目标用户与网络诊断信息。
func RecordOperationAuditLogWithRequestId(logUserId int, content string, ip string, action string, params map[string]interface{}, adminInfo map[string]interface{}, auditInfo map[string]interface{}, userAgent string, requestId string) {
	username, _ := GetUsernameById(logUserId, false)
	other := map[string]interface{}{
		"op": buildOpField(action, params),
	}
	if len(adminInfo) > 0 {
		other["admin_info"] = adminInfo
	}
	if len(auditInfo) > 0 {
		other["audit_info"] = auditInfo
	}
	now := common.GetTimestamp()
	log := &Log{
		UserId:    logUserId,
		Username:  username,
		CreatedAt: now,
		Type:      LogTypeManage,
		Content:   content,
		Ip:        truncateLoginAuditText(ip, loginAuditMaxIPLength),
		UserAgent: truncateLoginAuditText(userAgent, loginAuditMaxUserAgentLength),
		RequestId: truncateLoginAuditText(requestId, loginAuditMaxRequestIdLength),
		Other:     common.MapToJsonStr(other),
	}
	ensureLogRequestId(log)
	if LOG_DB != nil {
		ctx, cancel := context.WithTimeout(context.Background(), auditEventInsertTimeout)
		err := LOG_DB.WithContext(ctx).Create(log).Error
		cancel()
		if err != nil {
			common.SysError("failed to record operation audit log: " + err.Error() + "; " + loginSuccessLogBackupJSON(log))
		}
	}

	category := AuditCategoryAdmin
	if len(adminInfo) == 0 {
		category = inferAuditCategory(action)
	}
	outcome := AuditOutcomeSuccess
	var method, route, path, cfRay, peerIP, authMethod string
	var httpStatus, actorRole, targetUserId int
	if len(adminInfo) > 0 {
		actorRole = extractIntFromMap(adminInfo, "admin_role")
		authMethod, _ = adminInfo["auth_method"].(string)
		cfRay, _ = adminInfo["cf_ray"].(string)
		peerIP, _ = adminInfo["peer_ip"].(string)
	}
	if len(auditInfo) > 0 {
		method, _ = auditInfo["method"].(string)
		route, _ = auditInfo["route"].(string)
		path, _ = auditInfo["path"].(string)
		httpStatus = extractIntFromMap(auditInfo, "status")
		if success, ok := auditInfo["success"].(bool); ok && !success {
			outcome = AuditOutcomeFailure
		}
		if cfRay == "" {
			cfRay, _ = auditInfo["cf_ray"].(string)
		}
		if peerIP == "" {
			peerIP, _ = auditInfo["peer_ip"].(string)
		}
	}
	if len(params) > 0 {
		targetUserId = extractIntFromMap(params, "target_user_id")
		if targetUserId == 0 {
			targetUserId = extractIntFromMap(params, "user_id")
		}
	}
	if targetUserId == 0 && len(adminInfo) == 0 {
		targetUserId = logUserId
	}
	resourceType, resourceId := inferAuditResource(action, params, auditInfo, targetUserId)

	RecordAuditEvent(AuditEvent{
		CreatedAt:     now,
		Category:      category,
		Action:        action,
		Outcome:       outcome,
		ActorUserId:   logUserId,
		ActorUsername: username,
		ActorRole:     actorRole,
		AuthMethod:    authMethod,
		TargetUserId:  targetUserId,
		ResourceType:  resourceType,
		ResourceId:    resourceId,
		IP:            log.Ip,
		PeerIP:        peerIP,
		CloudflareRay: cfRay,
		UserAgent:     log.UserAgent,
		RequestId:     log.RequestId,
		Method:        method,
		Route:         route,
		Path:          path,
		HttpStatus:    httpStatus,
		Summary:       content,
		Details:       EncodeAuditDetails(other),
	})
}

func extractIntFromMap(m map[string]interface{}, key string) int {
	if m == nil {
		return 0
	}
	switch v := m[key].(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	}
	return 0
}

func inferAuditCategory(action string) string {
	switch {
	case strings.HasPrefix(action, "auth."):
		return AuditCategoryAuth
	case strings.HasPrefix(action, "token."), strings.HasPrefix(action, "access_token."), strings.HasPrefix(action, "channel.key"):
		return AuditCategoryCredential
	case strings.HasPrefix(action, "session."):
		return AuditCategorySession
	case strings.HasPrefix(action, "user.passkey"), strings.HasPrefix(action, "user.2fa"), strings.HasPrefix(action, "user.password"), strings.HasPrefix(action, "user.email"), strings.HasPrefix(action, "user.oauth"), strings.HasPrefix(action, "user.setting"), strings.HasPrefix(action, "user.self_delete"), strings.HasPrefix(action, "user.username"):
		return AuditCategoryAccount
	case strings.HasPrefix(action, "loan."), strings.HasPrefix(action, "topup."), strings.HasPrefix(action, "redemption."), strings.HasPrefix(action, "subscription."), strings.HasPrefix(action, "user.quota"), strings.HasPrefix(action, "user.aff"), strings.HasPrefix(action, "user.checkin"):
		return AuditCategoryFinance
	case strings.HasPrefix(action, "risk."), strings.HasPrefix(action, "ip_ban."):
		return AuditCategoryRisk
	case strings.HasPrefix(action, "data_access."):
		return AuditCategoryDataAccess
	default:
		return AuditCategoryAdmin
	}
}

func inferAuditResource(action string, params map[string]interface{}, auditInfo map[string]interface{}, targetUserId int) (string, string) {
	if params != nil {
		for _, pair := range [][2]string{
			{"channel_id", "channel"},
			{"token_id", "token"},
			{"session_id", "session"},
			{"redemption_id", "redemption"},
			{"subscription_id", "subscription"},
			{"plan_id", "subscription_plan"},
			{"key", "option"},
			{"trade_no", "topup"},
			{"rule_id", "risk_rule"},
		} {
			if val, ok := params[pair[0]]; ok && val != nil {
				str := strings.TrimSpace(fmt.Sprintf("%v", val))
				if str != "" && str != "0" {
					return pair[1], str
				}
			}
		}
	}
	if auditInfo != nil {
		if routeParams, ok := auditInfo["params"].(map[string]string); ok {
			if id := strings.TrimSpace(routeParams["id"]); id != "" {
				prefix := strings.Split(action, ".")[0]
				if prefix == "" || prefix == "generic" {
					prefix = "resource"
				}
				return prefix, id
			}
		}
	}
	if targetUserId > 0 {
		return "user", fmt.Sprintf("%d", targetUserId)
	}
	return "", ""
}

func RecordChannelManageLog(channelId int, content string, adminInfo map[string]interface{}) {
	log := &Log{
		UserId:    0,
		Username:  "system",
		CreatedAt: common.GetTimestamp(),
		Type:      LogTypeManage,
		Content:   content,
		ChannelId: channelId,
	}
	if len(adminInfo) > 0 {
		other := map[string]interface{}{
			"admin_info": adminInfo,
		}
		log.Other = common.MapToJsonStr(other)
	}
	if err := LOG_DB.Create(log).Error; err != nil {
		common.SysLog("failed to record channel manage log: " + err.Error())
	}
}

func ChannelManageLogExistsSince(channelId int, content string, since int64) bool {
	if LOG_DB == nil {
		return false
	}
	query := LOG_DB.Model(&Log{}).
		Where("channel_id = ? AND type = ? AND content = ?", channelId, LogTypeManage, content)
	if since > 0 {
		query = query.Where("created_at >= ?", since)
	}
	var count int64
	if err := query.Count(&count).Error; err != nil {
		common.SysLog("failed to check channel manage log: " + err.Error())
		return false
	}
	return count > 0
}

func RecordTopupLog(userId int, content string, callerIp string, paymentMethod string, callbackPaymentMethod string, userAgent string) {
	username, _ := GetUsernameById(userId, false)
	adminInfo := map[string]interface{}{
		"server_ip":               common.GetIp(),
		"node_name":               common.NodeName,
		"caller_ip":               callerIp,
		"payment_method":          paymentMethod,
		"callback_payment_method": callbackPaymentMethod,
		"version":                 common.Version,
	}
	other := map[string]interface{}{
		"admin_info": adminInfo,
	}
	log := &Log{
		UserId:    userId,
		Username:  username,
		CreatedAt: common.GetTimestamp(),
		Type:      LogTypeTopup,
		Content:   content,
		Ip:        callerIp,
		UserAgent: strings.TrimSpace(userAgent),
		Other:     common.MapToJsonStr(other),
	}
	err := createLog(log)
	if err != nil {
		common.SysLog("failed to record topup log: " + err.Error())
	}
}

func RecordErrorLog(c *gin.Context, userId int, channelId int, modelName string, tokenName string, content string, tokenId int, useTimeSeconds int,
	isStream bool, group string, other map[string]interface{}) {
	logger.LogDebug(c, fmt.Sprintf("record error log: userId=%d, channelId=%d, modelName=%s, tokenName=%s, content=%s", userId, channelId, modelName, tokenName, common.LocalLogPreview(content)))
	username := c.GetString("username")
	requestId := c.GetString(common.RequestIdKey)
	upstreamRequestId := c.GetString(common.UpstreamRequestIdKey)
	otherStr := common.MapToJsonStr(attachCloudflareRay(c, other))
	// 判断是否需要记录 IP
	needRecordIp := ShouldRecordRequestLogIP(userId)
	log := &Log{
		UserId:           userId,
		Username:         username,
		CreatedAt:        common.GetTimestamp(),
		Type:             LogTypeError,
		Content:          content,
		PromptTokens:     0,
		CompletionTokens: 0,
		TokenName:        tokenName,
		ModelName:        modelName,
		Quota:            0,
		ChannelId:        channelId,
		TokenId:          tokenId,
		UseTime:          useTimeSeconds,
		IsStream:         isStream,
		Group:            group,
		Ip: func() string {
			if needRecordIp {
				return c.ClientIP()
			}
			return ""
		}(),
		UserAgent: func() string {
			if needRecordIp {
				return c.Request.Header.Get("User-Agent")
			}
			return ""
		}(),
		RequestId:         requestId,
		UpstreamRequestId: upstreamRequestId,
		Other:             otherStr,
	}
	recordSessionIdentity(c, log)
	err := createLog(log)
	if err != nil {
		logger.LogError(c, "failed to record log: "+err.Error())
	}
}

type RecordConsumeLogParams struct {
	ChannelId        int                    `json:"channel_id"`
	PromptTokens     int                    `json:"prompt_tokens"`
	CompletionTokens int                    `json:"completion_tokens"`
	ModelName        string                 `json:"model_name"`
	TokenName        string                 `json:"token_name"`
	Quota            int                    `json:"quota"`
	Content          string                 `json:"content"`
	TokenId          int                    `json:"token_id"`
	UseTimeSeconds   int                    `json:"use_time_seconds"`
	IsStream         bool                   `json:"is_stream"`
	Group            string                 `json:"group"`
	Other            map[string]interface{} `json:"other"`
}

func RecordConsumeLog(c *gin.Context, userId int, params RecordConsumeLogParams) {
	if !common.LogConsumeEnabled {
		return
	}
	logger.LogDebug(c, fmt.Sprintf("record consume log: userId=%d, params=%s", userId, common.GetJsonString(params)))
	username := c.GetString("username")
	requestId := c.GetString(common.RequestIdKey)
	upstreamRequestId := c.GetString(common.UpstreamRequestIdKey)
	createdAt := common.GetTimestamp()
	otherStr := common.MapToJsonStr(attachCloudflareRay(c, params.Other))
	// 判断是否需要记录 IP
	needRecordIp := ShouldRecordRequestLogIP(userId)
	log := &Log{
		UserId:           userId,
		Username:         username,
		CreatedAt:        createdAt,
		Type:             LogTypeConsume,
		Content:          params.Content,
		PromptTokens:     params.PromptTokens,
		CompletionTokens: params.CompletionTokens,
		TokenName:        params.TokenName,
		ModelName:        params.ModelName,
		Quota:            params.Quota,
		ChannelId:        params.ChannelId,
		TokenId:          params.TokenId,
		UseTime:          params.UseTimeSeconds,
		IsStream:         params.IsStream,
		Group:            params.Group,
		Ip: func() string {
			if needRecordIp {
				return c.ClientIP()
			}
			return ""
		}(),
		UserAgent: func() string {
			if needRecordIp {
				return c.Request.Header.Get("User-Agent")
			}
			return ""
		}(),
		RequestId:         requestId,
		UpstreamRequestId: upstreamRequestId,
		Other:             otherStr,
	}
	recordSessionIdentity(c, log)
	err := createLog(log)
	if err != nil {
		logger.LogError(c, "failed to record log: "+err.Error())
	}
	if common.DataExportEnabled {
		LogQuotaData(QuotaDataLogParams{
			UserID:    userId,
			Username:  username,
			ModelName: params.ModelName,
			Quota:     params.Quota,
			CreatedAt: createdAt,
			TokenUsed: params.PromptTokens + params.CompletionTokens,
			UseGroup:  params.Group,
			TokenID:   params.TokenId,
			ChannelID: params.ChannelId,
			NodeName:  common.NodeName,
		})
	}
}

type RecordTaskBillingLogParams struct {
	UserId    int
	LogType   int
	Content   string
	ChannelId int
	ModelName string
	Quota     int
	TokenId   int
	Group     string
	Other     map[string]interface{}
	NodeName  string // 任务发起节点；为空时回退当前节点
}

func RecordTaskBillingLog(params RecordTaskBillingLogParams) {
	if params.LogType == LogTypeConsume && !common.LogConsumeEnabled {
		return
	}
	username, _ := GetUsernameById(params.UserId, false)
	tokenName := ""
	if params.TokenId > 0 {
		if token, err := GetTokenById(params.TokenId); err == nil {
			tokenName = token.Name
		}
	}
	createdAt := common.GetTimestamp()
	log := &Log{
		UserId:    params.UserId,
		Username:  username,
		CreatedAt: createdAt,
		Type:      params.LogType,
		Content:   params.Content,
		TokenName: tokenName,
		ModelName: params.ModelName,
		Quota:     params.Quota,
		ChannelId: params.ChannelId,
		TokenId:   params.TokenId,
		Group:     params.Group,
		Other:     common.MapToJsonStr(params.Other),
	}
	err := createLog(log)
	if err != nil {
		common.SysLog("failed to record task billing log: " + err.Error())
	}
	if params.LogType == LogTypeConsume && common.DataExportEnabled {
		nodeName := params.NodeName
		if nodeName == "" {
			nodeName = common.NodeName
		}
		LogQuotaData(QuotaDataLogParams{
			UserID:    params.UserId,
			Username:  username,
			ModelName: params.ModelName,
			Quota:     params.Quota,
			CreatedAt: createdAt,
			UseGroup:  params.Group,
			TokenID:   params.TokenId,
			ChannelID: params.ChannelId,
			NodeName:  nodeName,
		})
	}
}

// 日志查询作用域：scope=login 在登录审计视图里检索成功登录（type=7）与
// 登录安全事件（type=8），并与其他筛选条件取交集。
const LogScopeLogin = "login"

var supportedLogScopes = map[string]struct{}{
	"":            {},
	LogScopeLogin: {},
}

// ValidateLogScope 校验 scope 参数；空串表示保持原有查询语义。
func ValidateLogScope(scope string) error {
	if _, ok := supportedLogScopes[scope]; ok {
		return nil
	}
	return fmt.Errorf("unsupported log scope %q", scope)
}

// applyAdminLoginScope 限制管理员登录审计视图只能看到 type=7/8。
func applyAdminLoginScope(tx *gorm.DB, scope string) *gorm.DB {
	if scope != LogScopeLogin {
		return tx
	}
	return tx.Where("logs.type IN ?", []int{LogTypeLogin, LogTypeLoginSecurity})
}

// loginAuditAdminFieldExpr 返回某日志库方言下从 logs.other 提取
// other.admin_info.<field> 字段值的 SQL 表达式。
//
// 只提取字段值本身，任何历史行里的键名、login_method、user_agent 都不会命中
// 账号筛选。历史 type=7 记录的 other 可能为空或不是 JSON，因此用 CASE 限定
// 只有 type=8（由 RecordLoginSecurityEvents 保证写入合法 JSON）才求值；MySQL
// 额外用 JSON_VALID 兜底，防止手工写入的脏行让整条查询报错。
func loginAuditAdminFieldExpr(field string) string {
	switch common.LogDatabaseType() {
	case common.DatabaseTypeClickHouse:
		return fmt.Sprintf("JSONExtractString(logs.other, 'admin_info', '%s')", field)
	case common.DatabaseTypeMySQL:
		return fmt.Sprintf(
			"CASE WHEN logs.type = %d AND JSON_VALID(logs.other) THEN JSON_UNQUOTE(JSON_EXTRACT(logs.other, '$.admin_info.%s')) END",
			LogTypeLoginSecurity, field,
		)
	case common.DatabaseTypePostgreSQL:
		return fmt.Sprintf(
			"CASE WHEN logs.type = %d THEN logs.other::jsonb #>> '{admin_info,%s}' END",
			LogTypeLoginSecurity, field,
		)
	default: // sqlite
		return fmt.Sprintf(
			"CASE WHEN logs.type = %d THEN json_extract(logs.other, '$.admin_info.%s') END",
			LogTypeLoginSecurity, field,
		)
	}
}

// applyAdminLoginScopeUsernameFilter 在登录审计视图里同时匹配 actor 用户名与
// 失败事件记录的目标账号/输入账号（失败事件 user_id=0，username 列为空）。
func applyAdminLoginScopeUsernameFilter(tx *gorm.DB, scope string, username string) *gorm.DB {
	if username == "" {
		return tx
	}
	if scope != LogScopeLogin {
		return tx.Where("logs.username LIKE ?", username)
	}
	// 与 actor 账号筛选完全相同的 LIKE 语义：同一个模式值分别作用于
	// username 列和两个 admin_info 字段值，不做跨字段拼接。
	// 整个 OR 组必须自带括号，否则 AND 优先级会让其他筛选条件被绕过。
	condition := fmt.Sprintf(
		"(logs.username LIKE ? OR %s LIKE ? OR %s LIKE ?)",
		loginAuditAdminFieldExpr("target_username"),
		loginAuditAdminFieldExpr("attempted_identifier"),
	)
	return tx.Where(condition, username, username, username)
}

func GetAllLogs(logType int, scope string, startTimestamp int64, endTimestamp int64, modelName string, username string, tokenName string, startIdx int, num int, channel int, group string, requestId string, upstreamRequestId string, userAgent string, ip string, sessionFilter LogSessionFilter, logLanguage ...string) (logs []*Log, total int64, err error) {
	var tx *gorm.DB
	if logType == LogTypeUnknown {
		tx = LOG_DB
	} else {
		tx = LOG_DB.Where("logs.type = ?", logType)
	}
	tx = applyAdminLoginScope(tx, scope)

	if tx, err = applyExplicitLogTextFilter(tx, "logs.model_name", modelName); err != nil {
		return nil, 0, err
	}
	tx = applyAdminLoginScopeUsernameFilter(tx, scope, username)
	if tokenName != "" {
		tx = tx.Where("logs.token_name LIKE ?", tokenName)
	}
	if userAgent != "" {
		tx = tx.Where("logs.user_agent LIKE ?", userAgent)
	}
	if ip != "" {
		tx = tx.Where("logs.ip = ?", ip)
	}
	if requestId != "" {
		tx = tx.Where("logs.request_id = ?", requestId)
	}
	if upstreamRequestId != "" {
		tx = tx.Where("logs.upstream_request_id = ?", upstreamRequestId)
	}
	tx = applyLogSessionFilters(tx, []LogSessionFilter{sessionFilter})
	if startTimestamp != 0 {
		tx = tx.Where("logs.created_at >= ?", startTimestamp)
	}
	if endTimestamp != 0 {
		tx = tx.Where("logs.created_at <= ?", endTimestamp)
	}
	if channel != 0 {
		tx = tx.Where("logs.channel_id = ?", channel)
	}
	if group != "" {
		tx = tx.Where("logs."+logGroupCol+" = ?", group)
	}
	err = tx.Model(&Log{}).Count(&total).Error
	if err != nil {
		return nil, 0, err
	}
	order := "logs.created_at desc, logs.id desc"
	if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
		order = clickHouseLogOrder("logs.")
	}
	err = tx.Order(order).Limit(num).Offset(startIdx).Find(&logs).Error
	if err != nil {
		return nil, 0, err
	}
	if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
		assignDisplayLogIds(logs, startIdx)
	}

	channelIds := types.NewSet[int]()
	for _, log := range logs {
		if log.ChannelId != 0 {
			channelIds.Add(log.ChannelId)
		}
	}

	if channelIds.Len() > 0 {
		var channels []struct {
			Id   int    `gorm:"column:id"`
			Name string `gorm:"column:name"`
		}
		if common.MemoryCacheEnabled {
			// Cache get channel
			for _, channelId := range channelIds.Items() {
				if cacheChannel, err := CacheGetChannel(channelId); err == nil {
					channels = append(channels, struct {
						Id   int    `gorm:"column:id"`
						Name string `gorm:"column:name"`
					}{
						Id:   channelId,
						Name: cacheChannel.Name,
					})
				}
			}
		} else {
			// Bulk query channels from DB
			if err = DB.Table("channels").Select("id, name").Where("id IN ?", channelIds.Items()).Find(&channels).Error; err != nil {
				return logs, total, err
			}
		}
		channelMap := make(map[int]string, len(channels))
		for _, channel := range channels {
			channelMap[channel.Id] = channel.Name
		}
		for i := range logs {
			logs[i].ChannelName = channelMap[logs[i].ChannelId]
		}
	}

	if len(logLanguage) > 0 {
		LocalizeLogs(logs, logLanguage[0])
	}
	return logs, total, err
}

const logSearchCountLimit = 10000

func GetUserLogs(userId int, logType int, scope string, startTimestamp int64, endTimestamp int64, modelName string, tokenName string, startIdx int, num int, group string, requestId string, upstreamRequestId string, userAgent string, ip string, sessionFilter LogSessionFilter, logLanguage ...string) (logs []*Log, total int64, err error) {
	var tx *gorm.DB
	if logType == LogTypeUnknown {
		tx = LOG_DB.Where("logs.user_id = ?", userId)
	} else {
		tx = LOG_DB.Where("logs.user_id = ? and logs.type = ?", userId, logType)
	}
	if scope == LogScopeLogin {
		// 普通用户的登录审计视图只有自己的成功登录，失败事件（user_id=0）永不返回。
		tx = tx.Where("logs.user_id = ? AND logs.type = ?", userId, LogTypeLogin)
	}

	if tx, err = applyExplicitLogTextFilter(tx, "logs.model_name", modelName); err != nil {
		return nil, 0, err
	}
	if tokenName != "" {
		tx = tx.Where("logs.token_name LIKE ?", tokenName)
	}
	if userAgent != "" {
		tx = tx.Where("logs.user_agent LIKE ?", userAgent)
	}
	if ip != "" {
		tx = tx.Where("logs.ip = ?", ip)
	}
	if requestId != "" {
		tx = tx.Where("logs.request_id = ?", requestId)
	}
	if upstreamRequestId != "" {
		tx = tx.Where("logs.upstream_request_id = ?", upstreamRequestId)
	}
	tx = applyLogSessionFilters(tx, []LogSessionFilter{sessionFilter})
	if startTimestamp != 0 {
		tx = tx.Where("logs.created_at >= ?", startTimestamp)
	}
	if endTimestamp != 0 {
		tx = tx.Where("logs.created_at <= ?", endTimestamp)
	}
	if group != "" {
		tx = tx.Where("logs."+logGroupCol+" = ?", group)
	}
	err = tx.Model(&Log{}).Limit(logSearchCountLimit).Count(&total).Error
	if err != nil {
		common.SysError("failed to count user logs: " + err.Error())
		return nil, 0, errors.New("查询日志失败")
	}
	order := "logs.id desc"
	if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
		order = clickHouseLogOrder("logs.")
	}
	err = tx.Order(order).Limit(num).Offset(startIdx).Find(&logs).Error
	if err != nil {
		common.SysError("failed to search user logs: " + err.Error())
		return nil, 0, errors.New("查询日志失败")
	}

	formatUserLogs(logs, startIdx, logLanguage...)
	return logs, total, err
}

type Stat struct {
	Quota int `json:"quota"`
	Rpm   int `json:"rpm"`
	Tpm   int `json:"tpm"`
}

func SumUsedQuota(logType int, startTimestamp int64, endTimestamp int64, modelName string, username string, tokenName string, channel int, group string) (stat Stat, err error) {
	tx := LOG_DB.Table("logs").Select("COALESCE(sum(quota), 0) quota")

	// 为rpm和tpm创建单独的查询
	rpmTpmQuery := LOG_DB.Table("logs").Select("count(*) rpm, COALESCE(sum(prompt_tokens), 0) + COALESCE(sum(completion_tokens), 0) tpm")

	if tx, err = applyExplicitLogTextFilter(tx, "username", username); err != nil {
		return stat, err
	}
	if rpmTpmQuery, err = applyExplicitLogTextFilter(rpmTpmQuery, "username", username); err != nil {
		return stat, err
	}
	if tokenName != "" {
		tx = tx.Where("token_name = ?", tokenName)
		rpmTpmQuery = rpmTpmQuery.Where("token_name = ?", tokenName)
	}
	if startTimestamp != 0 {
		tx = tx.Where("created_at >= ?", startTimestamp)
	}
	if endTimestamp != 0 {
		tx = tx.Where("created_at <= ?", endTimestamp)
	}
	if tx, err = applyExplicitLogTextFilter(tx, "model_name", modelName); err != nil {
		return stat, err
	}
	if rpmTpmQuery, err = applyExplicitLogTextFilter(rpmTpmQuery, "model_name", modelName); err != nil {
		return stat, err
	}
	if channel != 0 {
		tx = tx.Where("channel_id = ?", channel)
		rpmTpmQuery = rpmTpmQuery.Where("channel_id = ?", channel)
	}
	if group != "" {
		tx = tx.Where(logGroupCol+" = ?", group)
		rpmTpmQuery = rpmTpmQuery.Where(logGroupCol+" = ?", group)
	}

	tx = tx.Where("type = ?", LogTypeConsume)
	rpmTpmQuery = rpmTpmQuery.Where("type = ?", LogTypeConsume)

	// 只统计最近60秒的rpm和tpm
	rpmTpmQuery = rpmTpmQuery.Where("created_at >= ?", time.Now().Add(-60*time.Second).Unix())

	// 执行查询
	if err := tx.Scan(&stat).Error; err != nil {
		common.SysError("failed to query log stat: " + err.Error())
		return stat, errors.New("查询统计数据失败")
	}
	var rateStat struct {
		Rpm int
		Tpm int
	}
	if err := rpmTpmQuery.Scan(&rateStat).Error; err != nil {
		common.SysError("failed to query rpm/tpm stat: " + err.Error())
		return stat, errors.New("查询统计数据失败")
	}
	stat.Rpm = rateStat.Rpm
	stat.Tpm = rateStat.Tpm

	return stat, nil
}

func SumUsedToken(logType int, startTimestamp int64, endTimestamp int64, modelName string, username string, tokenName string) (token int) {
	tx := LOG_DB.Table("logs").Select("COALESCE(sum(prompt_tokens), 0) + COALESCE(sum(completion_tokens), 0)")
	if username != "" {
		tx = tx.Where("username = ?", username)
	}
	if tokenName != "" {
		tx = tx.Where("token_name = ?", tokenName)
	}
	if startTimestamp != 0 {
		tx = tx.Where("created_at >= ?", startTimestamp)
	}
	if endTimestamp != 0 {
		tx = tx.Where("created_at <= ?", endTimestamp)
	}
	if modelName != "" {
		tx = tx.Where("model_name = ?", modelName)
	}
	tx.Where("type = ?", LogTypeConsume).Scan(&token)
	return token
}

// deletableHistoryLogTypes 限定常规历史日志清理仅可删除消费与错误日志，
// 防止充值、管理审计、系统安全、退款与登录审计日志被连带擦除。
var deletableHistoryLogTypes = []int{LogTypeConsume, LogTypeError}

func CountOldLog(ctx context.Context, targetTimestamp int64) (int64, error) {
	var total int64
	if err := LOG_DB.WithContext(ctx).Model(&Log{}).
		Where("created_at < ? AND type IN ?", targetTimestamp, deletableHistoryLogTypes).
		Count(&total).Error; err != nil {
		return 0, err
	}
	return total, nil
}

func DeleteOldLogBatch(ctx context.Context, targetTimestamp int64, limit int) (int64, error) {
	if limit <= 0 {
		limit = 100
	}
	if nil != ctx.Err() {
		return 0, ctx.Err()
	}

	if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
		total, err := CountOldLog(ctx, targetTimestamp)
		if err != nil {
			return 0, err
		}
		if total == 0 {
			return 0, nil
		}
		if err := LOG_DB.WithContext(ctx).Exec(
			"ALTER TABLE logs DELETE WHERE created_at < ? AND type IN (?, ?) SETTINGS mutations_sync = 1",
			targetTimestamp, LogTypeConsume, LogTypeError,
		).Error; err != nil {
			return 0, err
		}
		return total, nil
	}

	result := LOG_DB.WithContext(ctx).
		Where("created_at < ? AND type IN ?", targetTimestamp, deletableHistoryLogTypes).
		Limit(limit).
		Delete(&Log{})
	if nil != result.Error {
		return 0, result.Error
	}
	return result.RowsAffected, nil
}

func DeleteOldLog(ctx context.Context, targetTimestamp int64, limit int) (int64, error) {
	if limit <= 0 {
		limit = 100
	}

	var total int64 = 0

	for {
		if nil != ctx.Err() {
			return total, ctx.Err()
		}

		rowsAffected, err := DeleteOldLogBatch(ctx, targetTimestamp, limit)
		if nil != err {
			return total, err
		}

		total += rowsAffected

		if rowsAffected < int64(limit) {
			break
		}
	}

	return total, nil
}
