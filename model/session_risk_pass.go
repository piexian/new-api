package model

import (
	"errors"
	"sort"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	SessionRiskPassNoteMaxLength = 1000
	sessionRiskPassBatchSize     = 500
)

var (
	ErrSessionRiskPassInvalidIdentifier = errors.New("invalid session risk identifier")
	ErrSessionRiskPassInvalidKind       = errors.New("invalid session risk kind")
	ErrSessionRiskPassNoteTooLong       = errors.New("session risk pass note is too long")
	ErrSessionRiskPassNotFound          = errors.New("session risk pass not found")
)

// SessionRiskPass 记录管理员核查放行的共用会话/缓存风控键位。
// 按原始标识的 SHA-256 哈希全局唯一，避免在 session/cache/all 视图间漏放行。
type SessionRiskPass struct {
	Id                 int    `json:"id"`
	IdentifierHash     string `json:"identifier_hash" gorm:"type:varchar(64);uniqueIndex"`
	Identifier         string `json:"identifier" gorm:"type:text"`
	Kind               string `json:"kind" gorm:"type:varchar(16);default:'all'"`
	RetriggerOnNewUser bool   `json:"retrigger_on_new_user" gorm:"default:false"`
	ApprovedUserIds    string `json:"approved_user_ids" gorm:"type:text"`
	OperatorId         int    `json:"operator_id"`
	Note               string `json:"note" gorm:"type:text"`
	CreatedAt          int64  `json:"created_at"`
	UpdatedAt          int64  `json:"updated_at"`
}

func NormalizeSessionRiskPassKind(kind string) (string, error) {
	switch strings.TrimSpace(kind) {
	case "", "all":
		return "all", nil
	case "session":
		return "session", nil
	case "cache":
		return "cache", nil
	default:
		return "", ErrSessionRiskPassInvalidKind
	}
}

func NormalizeSessionRiskApprovedUserIds(ids []int) []int {
	if len(ids) == 0 {
		return []int{}
	}
	seen := make(map[int]struct{}, len(ids))
	out := make([]int, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	sort.Ints(out)
	return out
}

func (p SessionRiskPass) ApprovedUserIdList() []int {
	raw := strings.TrimSpace(p.ApprovedUserIds)
	if raw == "" {
		return []int{}
	}
	var ids []int
	if err := common.UnmarshalJsonStr(raw, &ids); err != nil {
		return []int{}
	}
	return NormalizeSessionRiskApprovedUserIds(ids)
}

// UpsertSessionRiskPass 创建或更新风控键位放行记录，按 identifier_hash 幂等覆盖。
func UpsertSessionRiskPass(identifier, kind string, retriggerOnNewUser bool, approvedUserIds []int, operatorId int, note string) (*SessionRiskPass, error) {
	normalizedID := common.NormalizeSessionIdentifier(identifier)
	if normalizedID == "" {
		return nil, ErrSessionRiskPassInvalidIdentifier
	}
	normalizedKind, err := NormalizeSessionRiskPassKind(kind)
	if err != nil {
		return nil, err
	}
	note = strings.TrimSpace(note)
	if len([]rune(note)) > SessionRiskPassNoteMaxLength {
		return nil, ErrSessionRiskPassNoteTooLong
	}
	normalizedUsers := NormalizeSessionRiskApprovedUserIds(approvedUserIds)
	usersJSON, err := common.Marshal(normalizedUsers)
	if err != nil {
		return nil, err
	}
	hash := common.SessionIdentifierHash(normalizedID)
	now := common.GetTimestamp()
	record := SessionRiskPass{
		IdentifierHash:     hash,
		Identifier:         normalizedID,
		Kind:               normalizedKind,
		RetriggerOnNewUser: retriggerOnNewUser,
		ApprovedUserIds:    string(usersJSON),
		OperatorId:         operatorId,
		Note:               note,
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	err = DB.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "identifier_hash"}},
		DoUpdates: clause.Assignments(map[string]interface{}{
			"identifier":            normalizedID,
			"kind":                  normalizedKind,
			"retrigger_on_new_user": retriggerOnNewUser,
			"approved_user_ids":     string(usersJSON),
			"operator_id":           operatorId,
			"note":                  note,
			"updated_at":            now,
		}),
	}).Create(&record).Error
	if err != nil {
		return nil, err
	}
	var saved SessionRiskPass
	if err := DB.Where("identifier_hash = ?", hash).First(&saved).Error; err != nil {
		return nil, err
	}
	return &saved, nil
}

// GetSessionRiskPassesByHashes 按哈希集合批量查询放行记录。
func GetSessionRiskPassesByHashes(hashes []string) (map[string]SessionRiskPass, error) {
	out := make(map[string]SessionRiskPass)
	if DB == nil || len(hashes) == 0 {
		return out, nil
	}
	unique := make([]string, 0, len(hashes))
	seen := make(map[string]struct{}, len(hashes))
	for _, h := range hashes {
		if h == "" {
			continue
		}
		if _, ok := seen[h]; ok {
			continue
		}
		seen[h] = struct{}{}
		unique = append(unique, h)
	}
	for start := 0; start < len(unique); start += sessionRiskPassBatchSize {
		end := start + sessionRiskPassBatchSize
		if end > len(unique) {
			end = len(unique)
		}
		var rows []SessionRiskPass
		if err := DB.Where("identifier_hash IN ?", unique[start:end]).Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			out[row.IdentifierHash] = row
		}
	}
	return out, nil
}

// ListSessionRiskPasses 分页查询已放行风控键位，支持按标识原文或备注搜索。
func ListSessionRiskPasses(page, pageSize int, keyword string) ([]SessionRiskPass, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 10
	}
	if DB == nil {
		return []SessionRiskPass{}, 0, nil
	}
	tx := DB.Model(&SessionRiskPass{})
	keyword = strings.ToLower(strings.TrimSpace(keyword))
	if keyword != "" {
		like := "%" + keyword + "%"
		tx = tx.Where("LOWER(identifier) LIKE ? OR LOWER(note) LIKE ?", like, like)
	}
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []SessionRiskPass
	if err := tx.Order("updated_at DESC, id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// DeleteSessionRiskPassById 撤销放行并返回被删除的记录供审计日志使用。
func DeleteSessionRiskPassById(id int) (*SessionRiskPass, error) {
	if id <= 0 {
		return nil, ErrSessionRiskPassNotFound
	}
	var existing SessionRiskPass
	if err := DB.First(&existing, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrSessionRiskPassNotFound
		}
		return nil, err
	}
	result := DB.Delete(&SessionRiskPass{}, id)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, ErrSessionRiskPassNotFound
	}
	return &existing, nil
}
