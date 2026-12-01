package model

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupSessionRiskPassDB(t *testing.T) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "session-risk-pass.db")), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(&SessionRiskPass{}))

	previous := DB
	DB = db
	t.Cleanup(func() { DB = previous })
}

func TestSessionRiskPassUpsertListGetAndDelete(t *testing.T) {
	setupSessionRiskPassDB(t)

	created, err := UpsertSessionRiskPass("  team-shared-key  ", "session", false, []int{3, 1, 3, 0, -2}, 99, "合法团队共用键")
	require.NoError(t, err)
	require.Positive(t, created.Id)
	require.Equal(t, "team-shared-key", created.Identifier)
	require.Equal(t, common.SessionIdentifierHash("team-shared-key"), created.IdentifierHash)
	require.Equal(t, "session", created.Kind)
	require.False(t, created.RetriggerOnNewUser)
	require.Equal(t, []int{1, 3}, created.ApprovedUserIdList())
	require.Equal(t, 99, created.OperatorId)
	require.Equal(t, "合法团队共用键", created.Note)

	// 同一标识不同视角再次放行应按 identifier_hash 幂等更新，而不是插入重复记录。
	updated, err := UpsertSessionRiskPass("team-shared-key", "all", true, []int{1, 3, 5}, 100, "更新为新增账号提醒")
	require.NoError(t, err)
	require.Equal(t, created.Id, updated.Id)
	require.Equal(t, "all", updated.Kind)
	require.True(t, updated.RetriggerOnNewUser)
	require.Equal(t, []int{1, 3, 5}, updated.ApprovedUserIdList())
	require.Equal(t, 100, updated.OperatorId)
	require.Equal(t, "更新为新增账号提醒", updated.Note)

	// 区分大小写：哈希不同应作为独立记录保存。
	other, err := UpsertSessionRiskPass("TEAM-SHARED-KEY", "", false, nil, 100, "public cache")
	require.NoError(t, err)
	require.NotEqual(t, updated.Id, other.Id)
	require.Equal(t, "all", other.Kind)
	require.Empty(t, other.ApprovedUserIdList())

	byHash, err := GetSessionRiskPassesByHashes([]string{updated.IdentifierHash, other.IdentifierHash, "missing"})
	require.NoError(t, err)
	require.Len(t, byHash, 2)
	require.Equal(t, updated.Id, byHash[updated.IdentifierHash].Id)
	require.Equal(t, other.Id, byHash[other.IdentifierHash].Id)

	items, total, err := ListSessionRiskPasses(1, 10, "新增账号")
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, items, 1)
	require.Equal(t, updated.Id, items[0].Id)

	items, total, err = ListSessionRiskPasses(1, 10, "team-shared-key")
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Len(t, items, 2)

	deleted, err := DeleteSessionRiskPassById(updated.Id)
	require.NoError(t, err)
	require.Equal(t, updated.Identifier, deleted.Identifier)

	_, err = DeleteSessionRiskPassById(updated.Id)
	require.ErrorIs(t, err, ErrSessionRiskPassNotFound)
}

func TestSessionRiskPassValidation(t *testing.T) {
	setupSessionRiskPassDB(t)

	_, err := UpsertSessionRiskPass("   ", "all", false, nil, 1, "")
	require.ErrorIs(t, err, ErrSessionRiskPassInvalidIdentifier)

	_, err = UpsertSessionRiskPass("bad\nkey", "all", false, nil, 1, "")
	require.ErrorIs(t, err, ErrSessionRiskPassInvalidIdentifier)

	_, err = UpsertSessionRiskPass("valid-key", "invalid", false, nil, 1, "")
	require.ErrorIs(t, err, ErrSessionRiskPassInvalidKind)

	_, err = UpsertSessionRiskPass("valid-key", "all", false, nil, 1, strings.Repeat("备", SessionRiskPassNoteMaxLength+1))
	require.ErrorIs(t, err, ErrSessionRiskPassNoteTooLong)

	_, err = DeleteSessionRiskPassById(0)
	require.ErrorIs(t, err, ErrSessionRiskPassNotFound)
}
