package model

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"

	"gorm.io/gorm"
)

const auditEventInsertTimeout = 500 * time.Millisecond

const (
	AuditCategoryAuth       = "auth"
	AuditCategoryCredential = "credential"
	AuditCategoryAccount    = "account"
	AuditCategorySession    = "session"
	AuditCategoryAdmin      = "admin"
	AuditCategoryFinance    = "finance"
	AuditCategoryDataAccess = "data_access"
	AuditCategoryRisk       = "risk"
)

const (
	AuditOutcomeSuccess   = "success"
	AuditOutcomeFailure   = "failure"
	AuditOutcomeBlocked   = "blocked"
	AuditOutcomeChallenge = "challenge"
	AuditOutcomeError     = "error"
)

// AuditEvent 是独立于消费 logs 表的只追加安全与操作审计记录。
// 应用层不提供任何修改或删除方法，且不参与消费日志清理或 ClickHouse TTL。
type AuditEvent struct {
	Id             int64  `json:"id" gorm:"primaryKey;autoIncrement"`
	CreatedAt      int64  `json:"created_at" gorm:"bigint;index:idx_audit_created_at;index:idx_audit_actor_created,priority:2;index:idx_audit_target_created,priority:2"`
	Category       string `json:"category" gorm:"type:varchar(32);index;default:''"`
	Action         string `json:"action" gorm:"type:varchar(96);index;default:''"`
	Outcome        string `json:"outcome" gorm:"type:varchar(24);index;default:'success'"`
	ActorUserId    int    `json:"actor_user_id" gorm:"index:idx_audit_actor_created,priority:1;default:0"`
	ActorUsername  string `json:"actor_username" gorm:"type:varchar(128);index;default:''"`
	ActorRole      int    `json:"actor_role" gorm:"default:0"`
	AuthMethod     string `json:"auth_method" gorm:"type:varchar(32);default:''"`
	TargetUserId   int    `json:"target_user_id" gorm:"index:idx_audit_target_created,priority:1;default:0"`
	TargetUsername string `json:"target_username" gorm:"type:varchar(128);index;default:''"`
	ResourceType   string `json:"resource_type" gorm:"type:varchar(64);default:''"`
	ResourceId     string `json:"resource_id" gorm:"type:varchar(128);default:''"`
	IP             string `json:"ip" gorm:"type:varchar(64);index;default:''"`
	PeerIP         string `json:"peer_ip,omitempty" gorm:"type:varchar(64);default:''"`
	CloudflareRay  string `json:"cf_ray,omitempty" gorm:"type:varchar(128);default:''"`
	UserAgent      string `json:"user_agent" gorm:"type:text"`
	RequestId      string `json:"request_id" gorm:"type:varchar(64);index;default:''"`
	Method         string `json:"method" gorm:"type:varchar(16);default:''"`
	Route          string `json:"route" gorm:"type:varchar(256);default:''"`
	Path           string `json:"path" gorm:"type:varchar(256);default:''"`
	HttpStatus     int    `json:"http_status" gorm:"default:0"`
	Summary        string `json:"summary" gorm:"type:text"`
	Details        string `json:"details" gorm:"type:text"`
	// 标签字段只在接口返回时按查看者语言填充，不落库。
	ActionLabel       string `json:"action_label,omitempty" gorm:"-"`
	AuthMethodLabel   string `json:"auth_method_label,omitempty" gorm:"-"`
	ResourceTypeLabel string `json:"resource_type_label,omitempty" gorm:"-"`
}

func (AuditEvent) TableName() string {
	return "audit_events"
}

type AuditEventQuery struct {
	StartTimestamp int64
	EndTimestamp   int64
	Category       string
	Action         string
	Outcome        string
	ActorUserId    int
	ActorUsername  string
	TargetUserId   int
	TargetUsername string
	UserId         int // 同时匹配 actor_user_id 或 target_user_id
	ResourceType   string
	ResourceId     string
	IP             string
	RequestId      string
	Keyword        string
	MaxActorRole   int // 非 Root 管理员查询时限制可见的最高操作者角色
	Categories     []string
}

func auditDB() *gorm.DB {
	if AUDIT_DB != nil {
		return AUDIT_DB
	}
	return DB
}

func sanitizeAuditEvent(event AuditEvent) AuditEvent {
	if event.CreatedAt <= 0 {
		event.CreatedAt = common.GetTimestamp()
	}
	event.Category = truncateLoginAuditText(event.Category, 32)
	if event.Category == "" {
		event.Category = AuditCategoryAdmin
	}
	event.Action = truncateLoginAuditText(event.Action, 96)
	event.Outcome = truncateLoginAuditText(event.Outcome, 24)
	if event.Outcome == "" {
		event.Outcome = AuditOutcomeSuccess
	}
	if event.ActorUserId < 0 {
		event.ActorUserId = 0
	}
	if event.TargetUserId < 0 {
		event.TargetUserId = 0
	}
	event.ActorUsername = truncateLoginAuditText(event.ActorUsername, 128)
	event.AuthMethod = truncateLoginAuditText(event.AuthMethod, 32)
	event.TargetUsername = truncateLoginAuditText(event.TargetUsername, 128)
	event.ResourceType = truncateLoginAuditText(event.ResourceType, 64)
	event.ResourceId = truncateLoginAuditText(event.ResourceId, 128)
	event.IP = truncateLoginAuditText(event.IP, 64)
	event.PeerIP = truncateLoginAuditText(event.PeerIP, 64)
	event.CloudflareRay = truncateLoginAuditText(event.CloudflareRay, 128)
	event.UserAgent = truncateLoginAuditText(event.UserAgent, 512)
	event.RequestId = truncateLoginAuditText(event.RequestId, 64)
	if event.RequestId == "" {
		event.RequestId = common.NewRequestId()
	}
	event.Method = truncateLoginAuditText(strings.ToUpper(event.Method), 16)
	event.Route = truncateLoginAuditText(sanitizeLoginAuditRequestPath(event.Route), 256)
	event.Path = truncateLoginAuditText(sanitizeLoginAuditRequestPath(event.Path), 256)
	event.Summary = truncateLoginAuditText(event.Summary, 1024)
	event.Details = truncateLoginAuditText(event.Details, 16384)
	return event
}

func EncodeAuditDetails(details map[string]interface{}) string {
	if len(details) == 0 {
		return ""
	}
	raw, err := common.Marshal(details)
	if err != nil {
		return ""
	}
	return string(raw)
}

// RecordAuditEvent 同步写入独立 audit_events 表（带 500ms 超时）；落库失败时输出
// 结构化 JSON 备份日志，确保事件不静默丢失且不阻塞主流程。
func RecordAuditEvent(event AuditEvent) {
	ctx, cancel := context.WithTimeout(context.Background(), auditEventInsertTimeout)
	defer cancel()
	_ = RecordAuditEventContext(ctx, event)
}

func RecordAuditEventContext(ctx context.Context, event AuditEvent) error {
	if event.ActorUserId > 0 && strings.TrimSpace(event.ActorUsername) == "" && DB != nil {
		if name, err := GetUsernameById(event.ActorUserId, false); err == nil {
			event.ActorUsername = name
		}
	}
	if event.TargetUserId > 0 && strings.TrimSpace(event.TargetUsername) == "" && DB != nil {
		if name, err := GetUsernameById(event.TargetUserId, false); err == nil {
			event.TargetUsername = name
		}
	}
	sanitized := sanitizeAuditEvent(event)
	db := auditDB()
	if db == nil {
		logAuditEventBackup(sanitized, errors.New("audit database is not initialized"))
		return errors.New("audit database is not initialized")
	}
	if err := db.WithContext(ctx).Create(&sanitized).Error; err != nil {
		logAuditEventBackup(sanitized, err)
		return err
	}
	return nil
}

func logAuditEventBackup(event AuditEvent, cause error) {
	raw, err := common.Marshal(event)
	if err != nil {
		common.SysError(fmt.Sprintf("failed to record audit event (%s/%s): %v", event.Category, event.Action, cause))
		return
	}
	common.SysError("audit event backup (" + cause.Error() + "): " + string(raw))
}

func QueryAuditEvents(filter AuditEventQuery, startIdx int, limit int) ([]*AuditEvent, int64, error) {
	db := auditDB()
	if db == nil {
		return nil, 0, errors.New("audit database is not initialized")
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	if startIdx < 0 {
		startIdx = 0
	}

	tx := db.Model(&AuditEvent{})
	if filter.StartTimestamp > 0 {
		tx = tx.Where("created_at >= ?", filter.StartTimestamp)
	}
	if filter.EndTimestamp > 0 {
		tx = tx.Where("created_at <= ?", filter.EndTimestamp)
	}
	if category := strings.TrimSpace(filter.Category); category != "" {
		tx = tx.Where("category = ?", category)
	}
	if len(filter.Categories) > 0 {
		tx = tx.Where("category IN ?", filter.Categories)
	}
	if action := strings.TrimSpace(filter.Action); action != "" {
		if strings.Contains(action, "*") {
			pattern := strings.ReplaceAll(action, "*", "%")
			tx = tx.Where("action LIKE ?", pattern)
		} else {
			tx = tx.Where("action = ?", action)
		}
	}
	if outcome := strings.TrimSpace(filter.Outcome); outcome != "" {
		tx = tx.Where("outcome = ?", outcome)
	}
	if filter.UserId > 0 {
		tx = tx.Where("(actor_user_id = ? OR target_user_id = ?)", filter.UserId, filter.UserId)
	}
	if filter.ActorUserId > 0 {
		tx = tx.Where("actor_user_id = ?", filter.ActorUserId)
	}
	if actorUsername := strings.TrimSpace(filter.ActorUsername); actorUsername != "" {
		tx = tx.Where("actor_username = ?", actorUsername)
	}
	if filter.TargetUserId > 0 {
		tx = tx.Where("target_user_id = ?", filter.TargetUserId)
	}
	if targetUsername := strings.TrimSpace(filter.TargetUsername); targetUsername != "" {
		tx = tx.Where("target_username = ?", targetUsername)
	}
	if resourceType := strings.TrimSpace(filter.ResourceType); resourceType != "" {
		tx = tx.Where("resource_type = ?", resourceType)
	}
	if resourceId := strings.TrimSpace(filter.ResourceId); resourceId != "" {
		tx = tx.Where("resource_id = ?", resourceId)
	}
	if ip := strings.TrimSpace(filter.IP); ip != "" {
		tx = tx.Where("ip = ?", ip)
	}
	if requestId := strings.TrimSpace(filter.RequestId); requestId != "" {
		tx = tx.Where("request_id = ?", requestId)
	}
	if keyword := strings.TrimSpace(filter.Keyword); keyword != "" {
		like := "%" + keyword + "%"
		tx = tx.Where("(action LIKE ? OR summary LIKE ? OR actor_username LIKE ? OR target_username LIKE ? OR resource_id LIKE ? OR ip LIKE ? OR request_id LIKE ?)",
			like, like, like, like, like, like, like)
	}
	if filter.MaxActorRole > 0 {
		tx = tx.Where("actor_role < ?", filter.MaxActorRole)
	}

	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var items []*AuditEvent
	if err := tx.Order("id desc").Offset(startIdx).Limit(limit).Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}
