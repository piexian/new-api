package model

import (
	"context"
	"errors"
	"strings"

	"github.com/QuantumNous/new-api/logger"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	// Keep 21 parameters per event below SQLite's legacy 999-parameter limit.
	runtimeLogWriteBatch   = 40
	runtimeLogCleanupBatch = 500
)

// runtimeLog stores logger.Event snapshots without coupling the logger package to GORM.
type runtimeLog struct {
	EventID     string `gorm:"size:64;primaryKey;not null;index:idx_runtime_logs_time_event,priority:2"`
	CreatedAt   int64  `gorm:"autoCreateTime:false;not null;index:idx_runtime_logs_time_event,priority:1"`
	Level       string `gorm:"size:16;index"`
	Category    string `gorm:"size:32;index"`
	InstanceID  string `gorm:"size:64;index"`
	RequestID   string `gorm:"size:64;index"`
	UserID      int    `gorm:"index"`
	TokenID     int
	ModelName   string `gorm:"size:128;index"`
	GroupName   string `gorm:"size:64"`
	ChannelID   int    `gorm:"index"`
	Method      string `gorm:"size:16"`
	Path        string `gorm:"size:512"`
	StatusCode  int    `gorm:"index"`
	DurationMS  int64  `gorm:"column:duration_ms"`
	ErrorCode   string `gorm:"size:64"`
	Message     string `gorm:"type:text"`
	RepeatCount int
	FirstSeenAt int64
	LastSeenAt  int64
	Extra       string `gorm:"type:text"`
}

func (runtimeLog) TableName() string { return "runtime_logs" }

type RuntimeLogFilter struct {
	StartMS    int64
	EndMS      int64
	Level      string
	Category   string
	RequestID  string
	ModelName  string
	Keyword    string
	InstanceID string
	UserID     int
	ChannelID  int
	StatusCode int
	MinRepeat  int
}

func runtimeLogFromEvent(event logger.Event) runtimeLog {
	return runtimeLog{
		EventID: event.EventID, CreatedAt: event.CreatedAt, Level: event.Level,
		Category: event.Category, InstanceID: event.InstanceID, RequestID: event.RequestID,
		UserID: event.UserID, TokenID: event.TokenID, ModelName: event.ModelName,
		GroupName: event.GroupName, ChannelID: event.ChannelID, Method: event.Method,
		Path: event.Path, StatusCode: event.StatusCode, DurationMS: event.DurationMS,
		ErrorCode: event.ErrorCode, Message: event.Message, RepeatCount: event.RepeatCount,
		FirstSeenAt: event.FirstSeenAt, LastSeenAt: event.LastSeenAt, Extra: event.Extra,
	}
}

func runtimeLogToEvent(row runtimeLog) logger.Event {
	return logger.Event{
		EventID: row.EventID, CreatedAt: row.CreatedAt, Level: row.Level,
		Category: row.Category, InstanceID: row.InstanceID, RequestID: row.RequestID,
		UserID: row.UserID, TokenID: row.TokenID, ModelName: row.ModelName,
		GroupName: row.GroupName, ChannelID: row.ChannelID, Method: row.Method,
		Path: row.Path, StatusCode: row.StatusCode, DurationMS: row.DurationMS,
		ErrorCode: row.ErrorCode, Message: row.Message, RepeatCount: row.RepeatCount,
		FirstSeenAt: row.FirstSeenAt, LastSeenAt: row.LastSeenAt, Extra: row.Extra,
	}
}

func (s *RuntimeLogStore) Write(ctx context.Context, events []logger.Event) error {
	if len(events) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, runtimeLogTimeout)
	defer cancel()
	rows := make([]runtimeLog, len(events))
	for i, event := range events {
		if event.EventID == "" {
			return errors.New("runtime log event_id is required")
		}
		rows[i] = runtimeLogFromEvent(event)
	}
	err := s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "event_id"}},
		DoNothing: true,
	}).CreateInBatches(&rows, runtimeLogWriteBatch).Error
	return runtimeLogDBError("write", err)
}

func (s *RuntimeLogStore) Count(ctx context.Context) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, runtimeLogTimeout)
	defer cancel()
	var total int64
	err := s.db.WithContext(ctx).Model(&runtimeLog{}).Count(&total).Error
	return total, runtimeLogDBError("count", err)
}

var runtimeLogKeywordEscaper = strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")

func (f RuntimeLogFilter) apply(db *gorm.DB) *gorm.DB {
	tx := db.Model(&runtimeLog{}).Where(&runtimeLog{
		Level:      f.Level,
		Category:   f.Category,
		RequestID:  f.RequestID,
		ModelName:  f.ModelName,
		InstanceID: f.InstanceID,
		UserID:     f.UserID,
		ChannelID:  f.ChannelID,
		StatusCode: f.StatusCode,
	})
	if f.StartMS != 0 {
		tx = tx.Where("created_at >= ?", f.StartMS)
	}
	if f.EndMS != 0 {
		tx = tx.Where("created_at <= ?", f.EndMS)
	}
	if f.MinRepeat > 0 {
		tx = tx.Where("repeat_count >= ?", f.MinRepeat)
	}
	if f.Keyword != "" {
		pattern := "%" + runtimeLogKeywordEscaper.Replace(f.Keyword) + "%"
		tx = tx.Where("(message LIKE ? ESCAPE '!' OR request_id LIKE ? ESCAPE '!' OR model_name LIKE ? ESCAPE '!' OR path LIKE ? ESCAPE '!' OR error_code LIKE ? ESCAPE '!' OR category LIKE ? ESCAPE '!')", pattern, pattern, pattern, pattern, pattern, pattern)
	}
	return tx
}

func (s *RuntimeLogStore) Query(ctx context.Context, filter RuntimeLogFilter, offset, limit int) ([]logger.Event, int64, error) {
	if offset < 0 || limit < 0 {
		return nil, 0, errors.New("runtime log offset and limit must be non-negative")
	}
	ctx, cancel := context.WithTimeout(ctx, runtimeLogTimeout)
	defer cancel()
	tx := filter.apply(s.db.WithContext(ctx))
	var total int64
	if err := tx.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, runtimeLogDBError("count matches", err)
	}
	var rows []runtimeLog
	err := tx.Order("created_at DESC, event_id DESC").Offset(offset).Limit(limit).Find(&rows).Error
	if err != nil {
		return nil, 0, runtimeLogDBError("query", err)
	}
	events := make([]logger.Event, len(rows))
	for i, row := range rows {
		events[i] = runtimeLogToEvent(row)
	}
	return events, total, nil
}

// Cleanup selects bounded ID sets because DELETE LIMIT isn't portable across all three drivers.
func (s *RuntimeLogStore) Cleanup(ctx context.Context, beforeMS int64) error {
	ctx, cancel := context.WithTimeout(ctx, runtimeLogTimeout)
	defer cancel()
	db := s.db.WithContext(ctx)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		var ids []string
		err := db.Model(&runtimeLog{}).Where("created_at < ?", beforeMS).
			Order("created_at, event_id").Limit(runtimeLogCleanupBatch).Pluck("event_id", &ids).Error
		if err != nil {
			return runtimeLogDBError("select expired events", err)
		}
		if len(ids) == 0 {
			return nil
		}
		err = db.Where("created_at < ? AND event_id IN ?", beforeMS, ids).Delete(&runtimeLog{}).Error
		if err != nil {
			return runtimeLogDBError("delete expired events", err)
		}
		if len(ids) < runtimeLogCleanupBatch {
			return nil
		}
	}
}
