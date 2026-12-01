package model

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type fakeLogRiskIndexStore struct {
	existing map[string]bool
	existErr error
	execErr  error
	checked  []string
	executed []string
}

func (store *fakeLogRiskIndexStore) indexExists(tableName string, indexName string) (bool, error) {
	store.checked = append(store.checked, tableName+"."+indexName)
	if store.existErr != nil {
		return false, store.existErr
	}
	return store.existing[indexName], nil
}

func (store *fakeLogRiskIndexStore) exec(statement string) error {
	if store.execErr != nil {
		return store.execErr
	}
	store.executed = append(store.executed, statement)
	return nil
}

func TestLogRiskCoverIndexStatement(t *testing.T) {
	// 谓词里的 2/5 必须取自日志类型常量，日志类型调整后索引谓词需要同步。
	require.Equal(t, 2, LogTypeConsume)
	require.Equal(t, 5, LogTypeError)

	expected := []struct {
		index     logRiskCoverIndex
		statement string
	}{
		{
			index:     logRiskCoverIndex{name: "idx_logs_session_risk_cover", column: "session_hash"},
			statement: "CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_logs_session_risk_cover ON logs (created_at, session_hash, user_id) WHERE session_hash > '' AND user_id > 0 AND type IN (2, 5)",
		},
		{
			index:     logRiskCoverIndex{name: "idx_logs_cache_risk_cover", column: "cache_hash"},
			statement: "CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_logs_cache_risk_cover ON logs (created_at, cache_hash, user_id) WHERE cache_hash > '' AND user_id > 0 AND type IN (2, 5)",
		},
	}
	for _, item := range expected {
		assert.Equal(t, item.statement, logRiskCoverIndexStatement(item.index, "logs"))
	}

	require.Len(t, logRiskCoverIndexes, len(expected))
	for i, item := range expected {
		assert.Equal(t, item.index, logRiskCoverIndexes[i])
	}
}

func TestEnsureLogRiskCoverIndexesSkipsExistingIndexes(t *testing.T) {
	store := &fakeLogRiskIndexStore{existing: map[string]bool{
		"idx_logs_session_risk_cover": true,
		"idx_logs_cache_risk_cover":   true,
	}}

	require.NoError(t, ensureLogRiskCoverIndexes(store, logRiskCoverIndexes, "logs"))
	assert.Empty(t, store.executed, "已存在的索引不应再发 DDL")
	assert.Equal(t, []string{"logs.idx_logs_session_risk_cover", "logs.idx_logs_cache_risk_cover"}, store.checked)
}

func TestEnsureLogRiskCoverIndexesCreatesMissingIndexes(t *testing.T) {
	store := &fakeLogRiskIndexStore{existing: map[string]bool{"idx_logs_session_risk_cover": true}}

	require.NoError(t, ensureLogRiskCoverIndexes(store, logRiskCoverIndexes, "logs"))
	require.Len(t, store.executed, 1)
	assert.Equal(t, logRiskCoverIndexStatement(logRiskCoverIndexes[1], "logs"), store.executed[0])
	assert.Equal(t, []string{"logs.idx_logs_session_risk_cover", "logs.idx_logs_cache_risk_cover"}, store.checked)
}

func TestEnsureLogRiskCoverIndexesReturnsContextualErrors(t *testing.T) {
	t.Run("存在性查询失败", func(t *testing.T) {
		store := &fakeLogRiskIndexStore{existErr: errors.New("connection refused")}

		err := ensureLogRiskCoverIndexes(store, logRiskCoverIndexes, "logs")

		require.Error(t, err)
		assert.Contains(t, err.Error(), "idx_logs_session_risk_cover")
		assert.Contains(t, err.Error(), "connection refused")
		assert.Empty(t, store.executed)
	})

	t.Run("建索引失败", func(t *testing.T) {
		store := &fakeLogRiskIndexStore{execErr: errors.New("permission denied")}

		err := ensureLogRiskCoverIndexes(store, logRiskCoverIndexes, "logs")

		require.Error(t, err)
		assert.Contains(t, err.Error(), "idx_logs_session_risk_cover")
		assert.Contains(t, err.Error(), "permission denied")
	})
}

// TestLogRiskCoverIndexPredicateMatchesSessionRiskQuery 守住索引谓词与会话风控查询
// WHERE 条件的一致性：局部索引只有在谓词被查询条件蕴含时才会被 PostgreSQL 选中。
func TestLogRiskCoverIndexPredicateMatchesSessionRiskQuery(t *testing.T) {
	source, err := os.ReadFile("../service/session_risk.go")
	require.NoError(t, err)
	query := string(source)

	// 查询条件一旦变化（列、谓词、日志类型），索引谓词必须一起改，否则局部索引失效。
	fragments := []string{
		`hashCol+" > '' AND user_id > 0 AND type IN ? AND created_at >= ? AND created_at <= ?"`,
		"[]int{model.LogTypeConsume, model.LogTypeError}",
	}
	for _, fragment := range fragments {
		if !strings.Contains(query, fragment) {
			t.Fatalf("service/session_risk.go 缺少片段 %q：局部索引谓词需要同步更新", fragment)
		}
	}
	for _, index := range logRiskCoverIndexes {
		assert.Contains(t, logRiskCoverIndexStatement(index, "logs"),
			fmt.Sprintf("WHERE %s > '' AND user_id > 0 AND type IN (%d, %d)", index.column, LogTypeConsume, LogTypeError))
	}
}

// TestMigrateLogRiskCoverIndexesSkipsNonPostgreSQL 验证非 PostgreSQL 日志库不会收到
// CREATE INDEX CONCURRENTLY，迁移保持其它方言的原有行为。
func TestMigrateLogRiskCoverIndexesSkipsNonPostgreSQL(t *testing.T) {
	oldMainType, oldLogType := common.MainDatabaseType(), common.LogDatabaseType()
	t.Cleanup(func() { common.SetDatabaseTypes(oldMainType, oldLogType) })

	db, err := gorm.Open(sqlite.Open("file:log-risk-cover-index?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&Log{}))
	common.SetDatabaseTypes(common.DatabaseTypeSQLite, common.DatabaseTypeSQLite)

	require.NoError(t, migrateLogRiskCoverIndexes(db))

	var indexCount int64
	require.NoError(t, db.Raw("SELECT count(*) FROM sqlite_master WHERE type = 'index' AND name LIKE 'idx_logs_%_risk_cover'").Scan(&indexCount).Error)
	assert.Zero(t, indexCount)
}
