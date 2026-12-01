package model

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
)

const (
	UserSessionMaxAgeSeconds        = 2592000 // 30 days
	userSessionCacheTTLSeconds      = 60
	userSessionTouchIntervalSeconds = 300 // 5 minutes
)

// UserSession 记录服务端可审计、可吊销的浏览器会话状态。
// Cookie 仅保存随机 session_id，服务端据此验证会话有效性、追踪 IP/UA 漂移并支持单会话踢下线。
type UserSession struct {
	Id            int64  `json:"id" gorm:"primaryKey;autoIncrement"`
	SessionId     string `json:"session_id" gorm:"type:varchar(64);uniqueIndex"`
	UserId        int    `json:"user_id" gorm:"index:idx_user_sessions_user_revoked,priority:1"`
	LoginMethod   string `json:"login_method" gorm:"type:varchar(64);default:''"`
	CreatedIP     string `json:"created_ip" gorm:"type:varchar(64);default:''"`
	CreatedUA     string `json:"created_ua" gorm:"type:text"`
	LastIP        string `json:"last_ip" gorm:"type:varchar(64);default:''"`
	LastUA        string `json:"last_ua" gorm:"type:text"`
	IPChangeCount int    `json:"ip_change_count" gorm:"default:0"`
	UAChangeCount int    `json:"ua_change_count" gorm:"default:0"`
	CreatedAt     int64  `json:"created_at" gorm:"bigint;index"`
	LastSeenAt    int64  `json:"last_seen_at" gorm:"bigint;index"`
	ExpiresAt     int64  `json:"expires_at" gorm:"bigint;index"`
	RevokedAt     int64  `json:"revoked_at" gorm:"bigint;default:0;index:idx_user_sessions_user_revoked,priority:2"`
	RevokedReason string `json:"revoked_reason" gorm:"type:varchar(64);default:''"`
	RevokedBy     int    `json:"revoked_by" gorm:"default:0"`
}

func (UserSession) TableName() string {
	return "user_sessions"
}

func userSessionCacheKey(sessionId string) string {
	return "user_session:" + sessionId
}

func generateSessionToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func cacheUserSession(session *UserSession) {
	if !common.RedisEnabled || session == nil || session.SessionId == "" {
		return
	}
	raw, err := common.Marshal(session)
	if err != nil {
		return
	}
	_ = common.RedisSet(userSessionCacheKey(session.SessionId), string(raw), time.Duration(userSessionCacheTTLSeconds)*time.Second)
}

func invalidateUserSessionCache(sessionIds ...string) {
	if !common.RedisEnabled || len(sessionIds) == 0 {
		return
	}
	for _, sid := range sessionIds {
		sid = strings.TrimSpace(sid)
		if sid == "" {
			continue
		}
		_ = common.RedisDelKey(userSessionCacheKey(sid))
	}
}

func loadUserSession(sessionId string) (*UserSession, error) {
	sessionId = strings.TrimSpace(sessionId)
	if sessionId == "" || DB == nil {
		return nil, errors.New("session not found")
	}
	if common.RedisEnabled {
		if cached, err := common.RedisGet(userSessionCacheKey(sessionId)); err == nil && cached != "" {
			var session UserSession
			if unmarshalErr := common.Unmarshal([]byte(cached), &session); unmarshalErr == nil && session.SessionId == sessionId {
				return &session, nil
			}
		}
	}
	var session UserSession
	if err := DB.Where("session_id = ?", sessionId).First(&session).Error; err != nil {
		return nil, err
	}
	cacheUserSession(&session)
	return &session, nil
}

func CreateUserSession(userId int, loginMethod, ip, userAgent string) (*UserSession, error) {
	if userId <= 0 {
		return nil, errors.New("invalid user id")
	}
	if DB == nil {
		return nil, errors.New("database is not initialized")
	}
	token, err := generateSessionToken()
	if err != nil {
		return nil, err
	}
	now := common.GetTimestamp()
	cleanIP := truncateLoginAuditText(ip, 64)
	cleanUA := truncateLoginAuditText(userAgent, 512)
	session := &UserSession{
		SessionId:   token,
		UserId:      userId,
		LoginMethod: truncateLoginAuditText(loginMethod, 64),
		CreatedIP:   cleanIP,
		CreatedUA:   cleanUA,
		LastIP:      cleanIP,
		LastUA:      cleanUA,
		CreatedAt:   now,
		LastSeenAt:  now,
		ExpiresAt:   now + UserSessionMaxAgeSeconds,
	}
	if err := DB.Create(session).Error; err != nil {
		return nil, err
	}
	cacheUserSession(session)
	return session, nil
}

// ValidateAndTouchUserSession 校验服务端会话是否仍有效，并在 IP/UA 变化或超过心跳窗口时更新活动状态。
// 当同一会话出现 IP 或 User-Agent 变化时，自动向 audit_events 写入一条 session.context_changed 取证事件。
func ValidateAndTouchUserSession(sessionId string, userId int, currentIP, currentUA, peerIP, cfRay, requestId string) (*UserSession, bool, error) {
	sessionId = strings.TrimSpace(sessionId)
	if sessionId == "" || userId <= 0 {
		return nil, false, nil
	}
	session, err := loadUserSession(sessionId)
	if err != nil {
		return nil, false, nil
	}
	now := common.GetTimestamp()
	if session.UserId != userId || session.RevokedAt > 0 || (session.ExpiresAt > 0 && session.ExpiresAt <= now) {
		return nil, false, nil
	}

	cleanIP := truncateLoginAuditText(currentIP, 64)
	cleanUA := truncateLoginAuditText(currentUA, 512)
	ipChanged := cleanIP != "" && session.LastIP != "" && cleanIP != session.LastIP
	uaChanged := cleanUA != "" && session.LastUA != "" && cleanUA != session.LastUA
	needTouch := now-session.LastSeenAt >= userSessionTouchIntervalSeconds

	if ipChanged || uaChanged || needTouch {
		prevIP := session.LastIP
		prevUA := session.LastUA
		updates := map[string]interface{}{
			"last_seen_at": now,
		}
		session.LastSeenAt = now
		if cleanIP != "" && cleanIP != session.LastIP {
			updates["last_ip"] = cleanIP
			session.LastIP = cleanIP
		}
		if cleanUA != "" && cleanUA != session.LastUA {
			updates["last_ua"] = cleanUA
			session.LastUA = cleanUA
		}
		if ipChanged {
			session.IPChangeCount++
			updates["ip_change_count"] = session.IPChangeCount
		}
		if uaChanged {
			session.UAChangeCount++
			updates["ua_change_count"] = session.UAChangeCount
		}
		if err := DB.Model(&UserSession{}).Where("id = ? AND revoked_at = 0", session.Id).Updates(updates).Error; err == nil {
			cacheUserSession(session)
		}
		if ipChanged || uaChanged {
			RecordAuditEvent(AuditEvent{
				CreatedAt:     now,
				Category:      AuditCategorySession,
				Action:        "session.context_changed",
				Outcome:       AuditOutcomeSuccess,
				ActorUserId:   userId,
				AuthMethod:    "session",
				TargetUserId:  userId,
				ResourceType:  "session",
				ResourceId:    session.SessionId,
				IP:            cleanIP,
				PeerIP:        peerIP,
				CloudflareRay: cfRay,
				UserAgent:     cleanUA,
				RequestId:     requestId,
				Summary:       fmt.Sprintf("Active session context changed (ip_changed=%t, ua_changed=%t)", ipChanged, uaChanged),
				Details: EncodeAuditDetails(map[string]interface{}{
					"session_id":      session.SessionId,
					"ip_changed":      ipChanged,
					"ua_changed":      uaChanged,
					"prev_ip":         prevIP,
					"new_ip":          cleanIP,
					"prev_ua":         prevUA,
					"new_ua":          cleanUA,
					"ip_change_count": session.IPChangeCount,
					"ua_change_count": session.UAChangeCount,
				}),
			})
		}
	}
	return session, true, nil
}

func RevokeUserSession(sessionId string, userId int, revokedBy int, reason string) (bool, error) {
	sessionId = strings.TrimSpace(sessionId)
	if sessionId == "" || userId <= 0 || DB == nil {
		return false, nil
	}
	now := common.GetTimestamp()
	res := DB.Model(&UserSession{}).
		Where("session_id = ? AND user_id = ? AND revoked_at = 0", sessionId, userId).
		Updates(map[string]interface{}{
			"revoked_at":     now,
			"revoked_by":     revokedBy,
			"revoked_reason": truncateLoginAuditText(reason, 64),
		})
	invalidateUserSessionCache(sessionId)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

func RevokeAllUserSessions(userId int, exceptSessionId string, revokedBy int, reason string) (int64, error) {
	if userId <= 0 || DB == nil {
		return 0, nil
	}
	exceptSessionId = strings.TrimSpace(exceptSessionId)
	query := DB.Model(&UserSession{}).Where("user_id = ? AND revoked_at = 0", userId)
	if exceptSessionId != "" {
		query = query.Where("session_id <> ?", exceptSessionId)
	}
	var sessionIds []string
	if err := query.Pluck("session_id", &sessionIds).Error; err != nil {
		return 0, err
	}
	if len(sessionIds) == 0 {
		return 0, nil
	}
	now := common.GetTimestamp()
	res := DB.Model(&UserSession{}).
		Where("session_id IN ? AND revoked_at = 0", sessionIds).
		Updates(map[string]interface{}{
			"revoked_at":     now,
			"revoked_by":     revokedBy,
			"revoked_reason": truncateLoginAuditText(reason, 64),
		})
	invalidateUserSessionCache(sessionIds...)
	if res.Error != nil {
		return 0, res.Error
	}
	return res.RowsAffected, nil
}

func ListUserSessions(userId int, includeRevoked bool, limit int) ([]*UserSession, error) {
	if userId <= 0 || DB == nil {
		return nil, errors.New("invalid user id")
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	now := common.GetTimestamp()
	tx := DB.Model(&UserSession{}).Where("user_id = ?", userId)
	if !includeRevoked {
		tx = tx.Where("revoked_at = 0 AND expires_at > ?", now)
	}
	var sessions []*UserSession
	if err := tx.Order("revoked_at asc, last_seen_at desc, id desc").Limit(limit).Find(&sessions).Error; err != nil {
		return nil, err
	}
	return sessions, nil
}
