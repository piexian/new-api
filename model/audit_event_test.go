package model

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/QuantumNous/new-api/common"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupAuditEventTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "audit.db")), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&AuditEvent{}, &Log{}))

	prevDB, prevLogDB, prevAuditDB := DB, LOG_DB, AUDIT_DB
	DB, LOG_DB, AUDIT_DB = db, db, db
	t.Cleanup(func() {
		DB, LOG_DB, AUDIT_DB = prevDB, prevLogDB, prevAuditDB
		if sqlDB, closeErr := db.DB(); closeErr == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func TestAuditEventQueryFiltersAndRoleIsolation(t *testing.T) {
	setupAuditEventTestDB(t)
	now := common.GetTimestamp()

	RecordAuditEvent(AuditEvent{
		CreatedAt:      now - 30,
		Category:       AuditCategoryAuth,
		Action:         "auth.login_failure",
		Outcome:        AuditOutcomeFailure,
		ActorUserId:    0,
		ActorRole:      0,
		TargetUserId:   42,
		TargetUsername: "alice",
		IP:             "198.51.100.10",
		RequestId:      "req-login-1",
		Summary:        "invalid credentials for alice",
	})
	RecordAuditEvent(AuditEvent{
		CreatedAt:      now - 20,
		Category:       AuditCategoryCredential,
		Action:         "token.key_view",
		Outcome:        AuditOutcomeSuccess,
		ActorUserId:    42,
		ActorUsername:  "alice",
		ActorRole:      common.RoleCommonUser,
		TargetUserId:   42,
		TargetUsername: "alice",
		IP:             "198.51.100.10",
		RequestId:      "req-token-1",
		Summary:        "viewed plaintext key",
	})
	RecordAuditEvent(AuditEvent{
		CreatedAt:     now - 10,
		Category:      AuditCategoryAdmin,
		Action:        "option.update",
		Outcome:       AuditOutcomeSuccess,
		ActorUserId:   1,
		ActorUsername: "root",
		ActorRole:     common.RoleRootUser,
		IP:            "198.51.100.99",
		RequestId:     "req-root-1",
		Summary:       "updated system option",
	})

	// Query by TargetUserId finds login failure even though actor_user_id is 0
	items, total, err := QueryAuditEvents(AuditEventQuery{
		Category:     AuditCategoryAuth,
		Outcome:      AuditOutcomeFailure,
		TargetUserId: 42,
	}, 0, 20)
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, items, 1)
	require.Equal(t, "req-login-1", items[0].RequestId)

	// Query by UserId matches either actor_user_id or target_user_id
	items, total, err = QueryAuditEvents(AuditEventQuery{UserId: 42}, 0, 20)
	require.NoError(t, err)
	require.Equal(t, int64(2), total)
	require.Len(t, items, 2)

	// Non-Root admin (MaxActorRole = RoleAdminUser) must not see Root actor events
	items, total, err = QueryAuditEvents(AuditEventQuery{
		MaxActorRole: common.RoleAdminUser,
	}, 0, 20)
	require.NoError(t, err)
	require.Equal(t, int64(2), total)
	for _, item := range items {
		require.LessOrEqual(t, item.ActorRole, common.RoleAdminUser)
	}

	// Query by RequestId and IP
	items, total, err = QueryAuditEvents(AuditEventQuery{
		IP:        "198.51.100.99",
		RequestId: "req-root-1",
	}, 0, 20)
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Equal(t, "option.update", items[0].Action)
}

func TestDeleteOldLogBatchPreservesAuditAndFinanceLogs(t *testing.T) {
	db := setupAuditEventTestDB(t)
	cutoff := common.GetTimestamp() - 3600
	oldTime := cutoff - 100

	seedLogs := []Log{
		{UserId: 1, CreatedAt: oldTime, Type: LogTypeConsume, Content: "consume"},
		{UserId: 1, CreatedAt: oldTime, Type: LogTypeError, Content: "error"},
		{UserId: 1, CreatedAt: oldTime, Type: LogTypeTopup, Content: "topup"},
		{UserId: 1, CreatedAt: oldTime, Type: LogTypeManage, Content: "manage"},
		{UserId: 1, CreatedAt: oldTime, Type: LogTypeSystem, Content: "system"},
		{UserId: 1, CreatedAt: oldTime, Type: LogTypeLogin, Content: "login"},
		{UserId: 0, CreatedAt: oldTime, Type: LogTypeLoginSecurity, Content: "login-fail"},
		{UserId: 1, CreatedAt: cutoff + 60, Type: LogTypeConsume, Content: "recent-consume"},
	}
	for i := range seedLogs {
		require.NoError(t, db.Create(&seedLogs[i]).Error)
	}

	count, err := CountOldLog(context.Background(), cutoff)
	require.NoError(t, err)
	require.Equal(t, int64(2), count)

	deleted, err := DeleteOldLogBatch(context.Background(), cutoff, 50)
	require.NoError(t, err)
	require.Equal(t, int64(2), deleted)

	var remaining []Log
	require.NoError(t, db.Find(&remaining).Error)
	require.Len(t, remaining, 6)
	for _, row := range remaining {
		if row.CreatedAt < cutoff {
			require.NotEqual(t, LogTypeConsume, row.Type)
			require.NotEqual(t, LogTypeError, row.Type)
		}
	}
}
