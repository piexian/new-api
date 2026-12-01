package model

import (
	"fmt"

	"github.com/QuantumNous/new-api/common"

	"gorm.io/gorm"
)

// logRiskCoverIndex 描述会话/缓存风控统计查询使用的局部覆盖索引。
type logRiskCoverIndex struct {
	name   string
	column string
}

// logRiskCoverIndexes 按会话标识与缓存标识各建一条索引。
// 谓词必须与会话风控统计的 WHERE 条件（service.listSessionRiskStats）逐字一致，
// 否则 PostgreSQL 无法用局部索引裁剪对数千万行日志的扫描：
//
//	<column> > '' AND user_id > 0 AND type IN (2, 5)
//
// 其中 2/5 即 LogTypeConsume/LogTypeError。
var logRiskCoverIndexes = []logRiskCoverIndex{
	{name: "idx_logs_session_risk_cover", column: "session_hash"},
	{name: "idx_logs_cache_risk_cover", column: "cache_hash"},
}

// logRiskCoverIndexStatement 生成建索引语句。
// created_at 作为前导列承接时间窗范围扫描，标识列与 user_id 直接由索引返回，避免回表。
func logRiskCoverIndexStatement(index logRiskCoverIndex, tableName string) string {
	return fmt.Sprintf(
		"CREATE INDEX CONCURRENTLY IF NOT EXISTS %s ON %s (created_at, %s, user_id) WHERE %s > '' AND user_id > 0 AND type IN (%d, %d)",
		index.name, tableName, index.column, index.column, LogTypeConsume, LogTypeError,
	)
}

// logRiskCoverIndexExistsSQL 按表名与索引名判断索引是否已存在，避免每次启动重复发 DDL。
const logRiskCoverIndexExistsSQL = `
SELECT count(*) FROM pg_indexes
WHERE schemaname = current_schema() AND tablename = ? AND indexname = ?`

// logRiskIndexStore 是建索引所需的最小数据库操作集合，便于单测注入假实现。
type logRiskIndexStore interface {
	indexExists(tableName string, indexName string) (bool, error)
	exec(statement string) error
}

type gormLogRiskIndexStore struct {
	db *gorm.DB
}

func (store gormLogRiskIndexStore) indexExists(tableName string, indexName string) (bool, error) {
	var count int64
	if err := store.db.Raw(logRiskCoverIndexExistsSQL, tableName, indexName).Scan(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

func (store gormLogRiskIndexStore) exec(statement string) error {
	return store.db.Exec(statement).Error
}

func ensureLogRiskCoverIndexes(store logRiskIndexStore, indexes []logRiskCoverIndex, tableName string) error {
	for _, index := range indexes {
		exists, err := store.indexExists(tableName, index.name)
		if err != nil {
			return fmt.Errorf("check log risk cover index %s: %w", index.name, err)
		}
		if exists {
			continue
		}
		common.SysLog(fmt.Sprintf("building log risk cover index %s", index.name))
		if err := store.exec(logRiskCoverIndexStatement(index, tableName)); err != nil {
			return fmt.Errorf("create log risk cover index %s: %w", index.name, err)
		}
	}
	return nil
}

// migrateLogRiskCoverIndexes 幂等补齐日志库的局部覆盖索引，只在 PostgreSQL 日志库上执行。
// CREATE INDEX CONCURRENTLY 不能在事务块内运行，因此直接经 LOG_DB.Exec 逐条执行，不包事务。
func migrateLogRiskCoverIndexes(db *gorm.DB) error {
	if !common.UsingLogDatabase(common.DatabaseTypePostgreSQL) {
		return nil
	}
	statement := &gorm.Statement{DB: db}
	if err := statement.Parse(&Log{}); err != nil {
		return fmt.Errorf("parse log schema for risk cover indexes: %w", err)
	}
	return ensureLogRiskCoverIndexes(gormLogRiskIndexStore{db: db}, logRiskCoverIndexes, statement.Schema.Table)
}
