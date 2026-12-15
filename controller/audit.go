package controller

import (
	"net"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
)

// auditContentEN 按 action 模板渲染英文兜底文本；未登记的 action 退回 action 本身。
func auditContentEN(action string, params map[string]interface{}) string {
	return model.RenderOperationLogContent(action, params, model.LogLanguageEN)
}

func auditPeerIP(c *gin.Context) string {
	if c == nil || c.Request == nil {
		return ""
	}
	remote := strings.TrimSpace(c.Request.RemoteAddr)
	if host, _, err := net.SplitHostPort(remote); err == nil {
		return host
	}
	return remote
}

func auditCloudflareRay(c *gin.Context) string {
	if c == nil {
		return ""
	}
	return strings.TrimSpace(c.GetHeader(common.CloudflareRayHeader))
}

func auditRequestMeta(c *gin.Context) map[string]interface{} {
	if c == nil || c.Request == nil {
		return nil
	}
	meta := map[string]interface{}{
		"method": c.Request.Method,
		"route":  c.FullPath(),
		"path":   c.Request.URL.Path,
		"status": c.Writer.Status(),
	}
	if ray := auditCloudflareRay(c); ray != "" {
		meta["cf_ray"] = ray
	}
	if peerIP := auditPeerIP(c); peerIP != "" {
		meta["peer_ip"] = peerIP
	}
	return meta
}

// auditOperatorInfo 从上下文构建操作者身份信息（管理员 id/用户名/角色与网络诊断）。
func auditOperatorInfo(c *gin.Context) map[string]interface{} {
	info := map[string]interface{}{
		"admin_id":       c.GetInt("id"),
		"admin_username": c.GetString("username"),
		"admin_role":     c.GetInt("role"),
		"auth_method":    auditAuthMethod(c),
	}
	if ray := auditCloudflareRay(c); ray != "" {
		info["cf_ray"] = ray
	}
	if peerIP := auditPeerIP(c); peerIP != "" {
		info["peer_ip"] = peerIP
	}
	return info
}

func auditAuthMethod(c *gin.Context) string {
	if c == nil {
		return "system"
	}
	if c.GetBool("use_access_token") {
		return "access_token"
	}
	if c.GetInt("id") > 0 {
		return "session"
	}
	return "public"
}

// markAuditLogged 标记当前请求已在 handler 内手动记录审计日志，
// 使鉴权链路中的审计兜底（finishAdminAudit）跳过兜底记录，避免重复。
func markAuditLogged(c *gin.Context) {
	common.SetContextKey(c, constant.ContextKeyAuditLogged, true)
}

// recordAuditEvent 直接向独立只追加的 audit_events 表写入一条结构化安全审计事件，
// 自动补齐请求级上下文（操作者、IP、peer_ip、cf_ray、UA、RequestId、路由），摘要为空时按 details 与动作模板生成。
func recordAuditEvent(c *gin.Context, event model.AuditEvent) {
	if c != nil {
		if event.ActorUserId == 0 {
			event.ActorUserId = c.GetInt("id")
		}
		if event.ActorUsername == "" {
			event.ActorUsername = c.GetString("username")
		}
		if event.ActorRole == 0 {
			event.ActorRole = c.GetInt("role")
		}
		if event.AuthMethod == "" {
			event.AuthMethod = auditAuthMethod(c)
		}
		if event.IP == "" {
			event.IP = c.ClientIP()
		}
		if event.PeerIP == "" {
			event.PeerIP = auditPeerIP(c)
		}
		if event.CloudflareRay == "" {
			event.CloudflareRay = auditCloudflareRay(c)
		}
		if event.UserAgent == "" {
			event.UserAgent = c.GetHeader("User-Agent")
		}
		if event.RequestId == "" {
			event.RequestId = c.GetString(common.RequestIdKey)
		}
		if c.Request != nil {
			if event.Method == "" {
				event.Method = c.Request.Method
			}
			if event.Route == "" {
				event.Route = c.FullPath()
			}
			if event.Path == "" && c.Request.URL != nil {
				event.Path = c.Request.URL.Path
			}
		}
		if event.HttpStatus == 0 && c.Writer != nil {
			event.HttpStatus = c.Writer.Status()
		}
	}
	if event.Summary == "" {
		event.Summary = model.RenderAuditSummaryFromDetails(event.Action, event.Details, model.LogLanguageEN)
	}
	model.RecordAuditEvent(event)
}

// recordManageAudit 记录一条由操作者本人归属的管理/高危审计日志（资源类操作：
// 渠道 / 系统设置 / 兑换码等）。content 由 action+params 自动渲染。
func recordManageAudit(c *gin.Context, action string, params map[string]interface{}) {
	recordManageAuditFor(c, c.GetInt("id"), action, params)
}

// recordManageAuditFor 记录一条管理审计日志，日志归属于操作者；targetUserId
// 只表示被操作用户，用于在结构化参数中保留目标上下文。
func recordManageAuditFor(c *gin.Context, targetUserId int, action string, params map[string]interface{}) {
	if params == nil {
		params = map[string]interface{}{}
	}
	operatorUserId := c.GetInt("id")
	if _, ok := params["target_user_id"]; !ok && targetUserId > 0 && targetUserId != operatorUserId {
		params["target_user_id"] = targetUserId
	}
	model.RecordOperationAuditLogWithRequestId(
		operatorUserId,
		auditContentEN(action, params),
		c.ClientIP(),
		action,
		params,
		auditOperatorInfo(c),
		auditRequestMeta(c),
		c.GetHeader("User-Agent"),
		c.GetString(common.RequestIdKey),
	)
	markAuditLogged(c)
}

// recordUserSecurityAudit 记录普通用户自己的安全敏感操作（如 passkey、2FA、改密、令牌操作）。
// 这类日志不依赖 AdminAuth/RootAuth 兜底，同时同步落库到只追加 audit_events 表。
func recordUserSecurityAudit(c *gin.Context, userId int, action string, params map[string]interface{}) {
	model.RecordOperationAuditLogWithRequestId(
		userId,
		auditContentEN(action, params),
		c.ClientIP(),
		action,
		params,
		nil,
		auditRequestMeta(c),
		c.GetHeader("User-Agent"),
		c.GetString(common.RequestIdKey),
	)
}

// GetAuditEvents 管理员/Root 按索引字段检索独立 audit_events 审计表。
func GetAuditEvents(c *gin.Context) {
	pageInfo := common.GetPageQuery(c)
	startTs, _ := strconv.ParseInt(c.Query("start_timestamp"), 10, 64)
	endTs, _ := strconv.ParseInt(c.Query("end_timestamp"), 10, 64)
	actorUserId, _ := strconv.Atoi(c.Query("actor_user_id"))
	targetUserId, _ := strconv.Atoi(c.Query("target_user_id"))
	userId, _ := strconv.Atoi(c.Query("user_id"))

	maxActorRole := 0
	if myRole := c.GetInt("role"); myRole > 0 && myRole < common.RoleRootUser {
		maxActorRole = myRole
	}

	items, total, err := model.QueryAuditEvents(model.AuditEventQuery{
		StartTimestamp: startTs,
		EndTimestamp:   endTs,
		Category:       c.Query("category"),
		Action:         c.Query("action"),
		Outcome:        c.Query("outcome"),
		ActorUserId:    actorUserId,
		ActorUsername:  c.Query("actor_username"),
		TargetUserId:   targetUserId,
		TargetUsername: c.Query("target_username"),
		UserId:         userId,
		ResourceType:   c.Query("resource_type"),
		ResourceId:     c.Query("resource_id"),
		IP:             c.Query("ip"),
		RequestId:      c.Query("request_id"),
		Keyword:        c.Query("keyword"),
		MaxActorRole:   maxActorRole,
	}, pageInfo.GetStartIdx(), pageInfo.GetPageSize())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	model.LocalizeAuditEvents(items, resolveRequestLogLanguage(c))
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(items)
	common.ApiSuccess(c, pageInfo)
}

// GetSelfAuditEvents 允许用户查看自身账号相关的安全事件（剥离管理员诊断字段）。
func GetSelfAuditEvents(c *gin.Context) {
	userId := c.GetInt("id")
	pageInfo := common.GetPageQuery(c)
	startTs, _ := strconv.ParseInt(c.Query("start_timestamp"), 10, 64)
	endTs, _ := strconv.ParseInt(c.Query("end_timestamp"), 10, 64)

	items, total, err := model.QueryAuditEvents(model.AuditEventQuery{
		StartTimestamp: startTs,
		EndTimestamp:   endTs,
		Category:       c.Query("category"),
		Action:         c.Query("action"),
		Outcome:        c.Query("outcome"),
		UserId:         userId,
		Categories: []string{
			model.AuditCategoryAuth,
			model.AuditCategoryCredential,
			model.AuditCategoryAccount,
			model.AuditCategorySession,
			model.AuditCategoryFinance,
		},
	}, pageInfo.GetStartIdx(), pageInfo.GetPageSize())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	for _, item := range items {
		item.PeerIP = ""
		item.CloudflareRay = ""
	}
	model.LocalizeAuditEvents(items, resolveRequestLogLanguage(c))
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(items)
	common.ApiSuccess(c, pageInfo)
}
