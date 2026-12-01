package controller

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
)

type UserSessionView struct {
	Id            int64  `json:"id"`
	SessionId     string `json:"session_id"`
	UserId        int    `json:"user_id"`
	LoginMethod   string `json:"login_method"`
	CreatedIP     string `json:"created_ip"`
	CreatedUA     string `json:"created_ua"`
	LastIP        string `json:"last_ip"`
	LastUA        string `json:"last_ua"`
	IPChangeCount int    `json:"ip_change_count"`
	UAChangeCount int    `json:"ua_change_count"`
	CreatedAt     int64  `json:"created_at"`
	LastSeenAt    int64  `json:"last_seen_at"`
	ExpiresAt     int64  `json:"expires_at"`
	RevokedAt     int64  `json:"revoked_at"`
	RevokedReason string `json:"revoked_reason"`
	RevokedBy     int    `json:"revoked_by"`
	IsCurrent     bool   `json:"is_current"`
	IsActive      bool   `json:"is_active"`
}

func buildUserSessionViews(items []*model.UserSession, currentSessionId string) []UserSessionView {
	now := common.GetTimestamp()
	views := make([]UserSessionView, 0, len(items))
	for _, item := range items {
		if item == nil {
			continue
		}
		isActive := item.RevokedAt == 0 && (item.ExpiresAt == 0 || item.ExpiresAt > now)
		views = append(views, UserSessionView{
			Id:            item.Id,
			SessionId:     item.SessionId,
			UserId:        item.UserId,
			LoginMethod:   item.LoginMethod,
			CreatedIP:     item.CreatedIP,
			CreatedUA:     item.CreatedUA,
			LastIP:        item.LastIP,
			LastUA:        item.LastUA,
			IPChangeCount: item.IPChangeCount,
			UAChangeCount: item.UAChangeCount,
			CreatedAt:     item.CreatedAt,
			LastSeenAt:    item.LastSeenAt,
			ExpiresAt:     item.ExpiresAt,
			RevokedAt:     item.RevokedAt,
			RevokedReason: item.RevokedReason,
			RevokedBy:     item.RevokedBy,
			IsCurrent:     currentSessionId != "" && item.SessionId == currentSessionId,
			IsActive:      isActive,
		})
	}
	return views
}

func GetSelfSessions(c *gin.Context) {
	userId := c.GetInt("id")
	includeRevoked := c.Query("include_revoked") == "true"
	items, err := model.ListUserSessions(userId, includeRevoked, 50)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	currentSessionId := c.GetString("session_id")
	common.ApiSuccess(c, buildUserSessionViews(items, currentSessionId))
}

func RevokeSelfSession(c *gin.Context) {
	userId := c.GetInt("id")
	sessionId := strings.TrimSpace(c.Param("session_id"))
	if sessionId == "" {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	revoked, err := model.RevokeUserSession(sessionId, userId, userId, "user_revoked")
	if err != nil {
		common.ApiError(c, err)
		return
	}
	currentSessionId := c.GetString("session_id")
	if currentSessionId != "" && currentSessionId == sessionId {
		session := sessions.Default(c)
		session.Clear()
		_ = session.Save()
	}
	recordAuditEvent(c, model.AuditEvent{
		Category:     model.AuditCategorySession,
		Action:       "session.revoke",
		Outcome:      model.AuditOutcomeSuccess,
		TargetUserId: userId,
		ResourceType: "session",
		ResourceId:   sessionId,
		Summary:      fmt.Sprintf("User revoked session %s", sessionId),
		Details: model.EncodeAuditDetails(map[string]interface{}{
			"session_id": sessionId,
			"revoked":    revoked,
			"is_current": currentSessionId == sessionId,
		}),
	})
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": gin.H{
			"revoked": revoked,
		},
	})
}

func RevokeOtherSelfSessions(c *gin.Context) {
	userId := c.GetInt("id")
	currentSessionId := c.GetString("session_id")
	count, err := model.RevokeAllUserSessions(userId, currentSessionId, userId, "user_revoke_others")
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordAuditEvent(c, model.AuditEvent{
		Category:     model.AuditCategorySession,
		Action:       "session.revoke_others",
		Outcome:      model.AuditOutcomeSuccess,
		TargetUserId: userId,
		ResourceType: "user",
		ResourceId:   strconv.Itoa(userId),
		Summary:      fmt.Sprintf("User revoked %d other active session(s)", count),
		Details: model.EncodeAuditDetails(map[string]interface{}{
			"revoked_count":      count,
			"current_session_id": currentSessionId,
		}),
	})
	common.ApiSuccess(c, gin.H{"revoked_count": count})
}

func AdminGetUserSessions(c *gin.Context) {
	targetUserId, err := strconv.Atoi(c.Param("id"))
	if err != nil || targetUserId <= 0 {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	targetUser, err := model.GetUserById(targetUserId, false)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if !canManageTargetRole(c.GetInt("role"), targetUser.Role) {
		common.ApiErrorI18n(c, i18n.MsgUserNoPermissionSameLevel)
		return
	}
	includeRevoked := c.DefaultQuery("include_revoked", "true") == "true"
	items, err := model.ListUserSessions(targetUserId, includeRevoked, 100)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordAuditEvent(c, model.AuditEvent{
		Category:       model.AuditCategoryDataAccess,
		Action:         "data_access.user_sessions_view",
		Outcome:        model.AuditOutcomeSuccess,
		TargetUserId:   targetUser.Id,
		TargetUsername: targetUser.Username,
		ResourceType:   "user",
		ResourceId:     strconv.Itoa(targetUser.Id),
		Summary:        fmt.Sprintf("Viewed sessions for user %s (#%d)", targetUser.Username, targetUser.Id),
		Details: model.EncodeAuditDetails(map[string]interface{}{
			"session_count":   len(items),
			"include_revoked": includeRevoked,
		}),
	})
	common.ApiSuccess(c, buildUserSessionViews(items, ""))
}

func AdminRevokeUserSession(c *gin.Context) {
	targetUserId, err := strconv.Atoi(c.Param("id"))
	sessionId := strings.TrimSpace(c.Param("session_id"))
	if err != nil || targetUserId <= 0 || sessionId == "" {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	targetUser, err := model.GetUserById(targetUserId, false)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if !canManageTargetRole(c.GetInt("role"), targetUser.Role) {
		common.ApiErrorI18n(c, i18n.MsgUserNoPermissionSameLevel)
		return
	}
	revoked, err := model.RevokeUserSession(sessionId, targetUserId, c.GetInt("id"), "admin_revoked")
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAuditFor(c, targetUserId, "session.admin_revoke", map[string]interface{}{
		"target_user_id":  targetUserId,
		"target_username": targetUser.Username,
		"session_id":      sessionId,
		"revoked":         revoked,
	})
	common.ApiSuccess(c, gin.H{"revoked": revoked})
}

func AdminRevokeAllUserSessions(c *gin.Context) {
	targetUserId, err := strconv.Atoi(c.Param("id"))
	if err != nil || targetUserId <= 0 {
		common.ApiErrorI18n(c, i18n.MsgInvalidParams)
		return
	}
	targetUser, err := model.GetUserById(targetUserId, false)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if !canManageTargetRole(c.GetInt("role"), targetUser.Role) {
		common.ApiErrorI18n(c, i18n.MsgUserNoPermissionSameLevel)
		return
	}
	count, err := model.RevokeAllUserSessions(targetUserId, "", c.GetInt("id"), "admin_revoke_all")
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAuditFor(c, targetUserId, "session.admin_revoke_all", map[string]interface{}{
		"target_user_id":  targetUserId,
		"target_username": targetUser.Username,
		"revoked_count":   count,
	})
	common.ApiSuccess(c, gin.H{"revoked_count": count})
}
