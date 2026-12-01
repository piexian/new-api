package model

import (
	"path/filepath"
	"testing"

	"github.com/QuantumNous/new-api/common"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupUserSessionTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "sessions.db")), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&UserSession{}, &AuditEvent{}))

	prevDB, prevAuditDB, prevRedis := DB, AUDIT_DB, common.RedisEnabled
	DB, AUDIT_DB, common.RedisEnabled = db, db, false
	t.Cleanup(func() {
		DB, AUDIT_DB, common.RedisEnabled = prevDB, prevAuditDB, prevRedis
		if sqlDB, closeErr := db.DB(); closeErr == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func TestUserSessionLifecycleDriftAndRevocation(t *testing.T) {
	setupUserSessionTestDB(t)

	sess1, err := CreateUserSession(10, "password", "203.0.113.1", "Mozilla/5.0 Chrome/130")
	require.NoError(t, err)
	require.NotEmpty(t, sess1.SessionId)

	sess2, err := CreateUserSession(10, "passkey", "203.0.113.2", "Mozilla/5.0 Safari/18")
	require.NoError(t, err)

	// Same IP and UA validates without drift
	loaded, valid, err := ValidateAndTouchUserSession(sess1.SessionId, 10, "203.0.113.1", "Mozilla/5.0 Chrome/130", "10.0.0.1", "ray-1", "req-1")
	require.NoError(t, err)
	require.True(t, valid)
	require.Equal(t, 0, loaded.IPChangeCount)
	require.Equal(t, 0, loaded.UAChangeCount)

	// Changing IP and UA increments drift counters and emits session.context_changed audit event
	loaded, valid, err = ValidateAndTouchUserSession(sess1.SessionId, 10, "198.51.100.77", "curl/8.5.0", "10.0.0.2", "ray-2", "req-drift")
	require.NoError(t, err)
	require.True(t, valid)
	require.Equal(t, 1, loaded.IPChangeCount)
	require.Equal(t, 1, loaded.UAChangeCount)
	require.Equal(t, "198.51.100.77", loaded.LastIP)

	events, total, err := QueryAuditEvents(AuditEventQuery{
		Category: AuditCategorySession,
		Action:   "session.context_changed",
		UserId:   10,
	}, 0, 10)
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Equal(t, "req-drift", events[0].RequestId)

	// RevokeAllUserSessions keeping sess1 revokes sess2 only
	revokedCount, err := RevokeAllUserSessions(10, sess1.SessionId, 10, "user_revoke_others")
	require.NoError(t, err)
	require.Equal(t, int64(1), revokedCount)

	_, valid, err = ValidateAndTouchUserSession(sess2.SessionId, 10, "203.0.113.2", "Mozilla/5.0 Safari/18", "", "", "")
	require.NoError(t, err)
	require.False(t, valid)

	_, valid, err = ValidateAndTouchUserSession(sess1.SessionId, 10, "198.51.100.77", "curl/8.5.0", "", "", "")
	require.NoError(t, err)
	require.True(t, valid)

	// Single revocation immediately invalidates sess1
	revoked, err := RevokeUserSession(sess1.SessionId, 10, 1, "admin_revoked")
	require.NoError(t, err)
	require.True(t, revoked)

	_, valid, err = ValidateAndTouchUserSession(sess1.SessionId, 10, "198.51.100.77", "curl/8.5.0", "", "", "")
	require.NoError(t, err)
	require.False(t, valid)

	// Active-only listing returns 0, full listing returns 2
	activeList, err := ListUserSessions(10, false, 20)
	require.NoError(t, err)
	require.Empty(t, activeList)

	allList, err := ListUserSessions(10, true, 20)
	require.NoError(t, err)
	require.Len(t, allList, 2)
}
