package model

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"

	"github.com/stretchr/testify/require"
)

func configureRuntimeLogTest(t *testing.T, dsn string) {
	t.Helper()
	wasMaster := common.IsMasterNode
	t.Cleanup(func() { common.IsMasterNode = wasMaster })
	common.IsMasterNode = true
	t.Setenv("RUNTIME_LOG_SQL_DSN", dsn)
	t.Setenv("RUNTIME_LOG_SQL_MAX_OPEN_CONNS", "")
	t.Setenv("RUNTIME_LOG_SQL_MAX_IDLE_CONNS", "")
}

func configureRuntimeLogSQLite(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	mainPath := common.SQLitePath
	t.Cleanup(func() { common.SQLitePath = mainPath })
	common.SQLitePath = filepath.Join(dir, "main.db")
	path := filepath.Join(dir, "runtime logs.db")
	configureRuntimeLogTest(t, "sqlite://"+path)
	return path
}

func openRuntimeLogTestStore(t *testing.T) *RuntimeLogStore {
	t.Helper()
	store, err := OpenRuntimeLogStore(t.Context())
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	require.NoError(t, store.Ping(t.Context()))
	return store
}

func TestRuntimeLogStoreSQLite(t *testing.T) {
	path := configureRuntimeLogSQLite(t)
	t.Setenv("RUNTIME_LOG_SQL_MAX_OPEN_CONNS", "7")
	t.Setenv("RUNTIME_LOG_SQL_DSN", "sqlite://"+path+"?_pragma=foreign_keys(1)")
	store := openRuntimeLogTestStore(t)
	require.Equal(t, 1, store.pool.Stats().MaxOpenConnections)
	require.FileExists(t, path)
	require.NoFileExists(t, common.SQLitePath)
	exerciseRuntimeLogStore(t, store)
	require.NoError(t, store.Close())
	require.Error(t, store.Ping(t.Context()))

	reopened := openRuntimeLogTestStore(t)
	count, err := reopened.Count(t.Context())
	require.NoError(t, err)
	require.Equal(t, int64(3), count)
	require.NoFileExists(t, common.SQLitePath)
}

// Set each TEST_RUNTIME_LOG_*_DSN only to a dedicated test database without a runtime_logs table.
func TestRuntimeLogStorePostgreSQL(t *testing.T) {
	testRuntimeLogServer(t, "TEST_RUNTIME_LOG_POSTGRES_DSN", "postgres")
}

func TestRuntimeLogStoreMySQL(t *testing.T) {
	testRuntimeLogServer(t, "TEST_RUNTIME_LOG_MYSQL_DSN", "mysql")
}

func testRuntimeLogServer(t *testing.T, env, dialect string) {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv(env))
	if dsn == "" {
		t.Skipf("set %s to a dedicated %s test database", env, dialect)
	}
	d, err := runtimeLogDialector(dsn)
	require.NoError(t, err)
	require.Equal(t, dialect, d.Name())
	configureRuntimeLogTest(t, dsn)
	common.IsMasterNode = false
	setup := openRuntimeLogTestStore(t)
	require.Equal(t, 5, setup.pool.Stats().MaxOpenConnections)

	// CREATE without IF NOT EXISTS must succeed before we can migrate, write or drop this table.
	ctx, cancel := context.WithTimeout(t.Context(), runtimeLogTimeout)
	defer cancel()
	err = setup.db.WithContext(ctx).Migrator().CreateTable(&runtimeLog{})
	require.NoError(t, runtimeLogDBError("create isolated test table", err))
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), runtimeLogTimeout)
		defer cancel()
		err := setup.db.WithContext(ctx).Migrator().DropTable(&runtimeLog{})
		require.NoError(t, runtimeLogDBError("drop isolated test table", err))
	})

	common.IsMasterNode = true
	t.Setenv("RUNTIME_LOG_SQL_MAX_OPEN_CONNS", "3")
	t.Setenv("RUNTIME_LOG_SQL_MAX_IDLE_CONNS", "1")
	store := openRuntimeLogTestStore(t)
	require.Equal(t, 3, store.pool.Stats().MaxOpenConnections)
	require.False(t, store.db.PrepareStmt)
	exerciseRuntimeLogStore(t, store)
}

func exerciseRuntimeLogStore(t *testing.T, store *RuntimeLogStore) {
	t.Helper()
	ctx := t.Context()
	const stamp int64 = 1735000000123
	event := logger.Event{
		EventID: "c", CreatedAt: stamp, Level: "ERROR", Category: "relay",
		InstanceID: "instance-1", RequestID: "req-1", UserID: 42, TokenID: 17,
		ModelName: "model_1%", GroupName: "group-1", ChannelID: 8,
		Method: "POST", Path: "/v1/messages", StatusCode: 429, DurationMS: 1234,
		ErrorCode: "throttled", Message: `限流 100%_!\' literal`, RepeatCount: 3,
		FirstSeenAt: stamp - 100, LastSeenAt: stamp + 100, Extra: `{"retry":true}`,
	}
	zero := logger.Event{EventID: "a", CreatedAt: 0, Message: "zero"}
	tie := logger.Event{EventID: "b", CreatedAt: stamp, Message: `限流 100xy!\' literal`, RepeatCount: 2}
	later := logger.Event{EventID: "d", CreatedAt: stamp + 1, Level: "INFO", Message: "latest"}
	retry := event
	retry.Message = "retry must not overwrite"
	require.NoError(t, store.Write(ctx, nil))
	require.NoError(t, store.Write(ctx, []logger.Event{tie, zero, event, retry, later}))
	require.NoError(t, store.Write(ctx, []logger.Event{retry}))
	require.Error(t, store.Write(ctx, []logger.Event{{EventID: "partial"}, {}}))

	rows, total, err := store.Query(ctx, RuntimeLogFilter{}, 0, 10)
	require.NoError(t, err)
	require.Equal(t, int64(4), total)
	require.Equal(t, []logger.Event{later, event, tie, zero}, rows)
	rows, total, err = store.Query(ctx, RuntimeLogFilter{StartMS: stamp, EndMS: stamp}, 1, 1)
	require.NoError(t, err)
	require.Equal(t, int64(2), total)
	require.Equal(t, []logger.Event{tie}, rows)

	for _, filter := range []RuntimeLogFilter{
		{Level: event.Level}, {Category: event.Category}, {RequestID: event.RequestID},
		{InstanceID: event.InstanceID}, {ModelName: event.ModelName}, {UserID: event.UserID},
		{ChannelID: event.ChannelID}, {StatusCode: event.StatusCode}, {MinRepeat: 3},
		{Keyword: `%`}, {Keyword: `_`}, {Keyword: `100%_!\'`},
		{StartMS: stamp, EndMS: stamp, Keyword: "限流", MinRepeat: 3},
	} {
		rows, total, err := store.Query(ctx, filter, 0, 10)
		require.NoError(t, err, "%+v", filter)
		require.Equal(t, int64(1), total, "%+v", filter)
		require.Equal(t, []logger.Event{event}, rows, "%+v", filter)
	}
	rows, total, err = store.Query(ctx, RuntimeLogFilter{Keyword: `%' OR 1=1 --`}, 0, 10)
	require.NoError(t, err)
	require.Zero(t, total)
	require.Empty(t, rows)

	expired := make([]logger.Event, runtimeLogCleanupBatch+1)
	for i := range expired {
		expired[i] = logger.Event{EventID: fmt.Sprintf("expired-%d", i), CreatedAt: stamp - 1}
	}
	require.NoError(t, store.Write(ctx, expired))
	count, err := store.Count(ctx)
	require.NoError(t, err)
	require.Equal(t, int64(len(expired)+4), count)
	require.NoError(t, store.Cleanup(ctx, stamp))
	rows, total, err = store.Query(ctx, RuntimeLogFilter{}, 0, 10)
	require.NoError(t, err)
	require.Equal(t, int64(3), total)
	require.Equal(t, []logger.Event{later, event, tie}, rows)
}

func TestRuntimeLogSQLiteConcurrentRetries(t *testing.T) {
	configureRuntimeLogSQLite(t)
	store := openRuntimeLogTestStore(t)
	ctx := t.Context()
	const writers = 4
	results := make(chan error, writers)
	for i := range writers {
		go func() {
			results <- store.Write(ctx, []logger.Event{{EventID: "shared"}, {EventID: fmt.Sprintf("event-%d", i)}})
		}()
	}
	for range writers {
		require.NoError(t, <-results)
	}
	count, err := store.Count(ctx)
	require.NoError(t, err)
	require.Equal(t, int64(writers+1), count)
}

func TestRuntimeLogSQLiteLifecycle(t *testing.T) {
	configureRuntimeLogSQLite(t)
	common.IsMasterNode = false
	store := openRuntimeLogTestStore(t)
	require.False(t, store.db.Migrator().HasTable(&runtimeLog{}))
	_, err := store.Count(t.Context())
	require.Error(t, err)
	require.NoError(t, store.Close())

	common.IsMasterNode = true
	store = openRuntimeLogTestStore(t)
	conn, err := store.pool.Conn(t.Context())
	require.NoError(t, err)
	defer conn.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, store.Ping(ctx), context.DeadlineExceeded)

	ctx, cancel = context.WithCancel(t.Context())
	cancel()
	_, err = OpenRuntimeLogStore(ctx)
	require.ErrorIs(t, err, context.Canceled)
	require.ErrorIs(t, store.Write(ctx, []logger.Event{{EventID: "canceled"}}), context.Canceled)
	_, _, err = store.Query(ctx, RuntimeLogFilter{}, 0, 1)
	require.ErrorIs(t, err, context.Canceled)
	_, err = store.Count(ctx)
	require.ErrorIs(t, err, context.Canceled)
	require.ErrorIs(t, store.Cleanup(ctx, 1), context.Canceled)
}

func TestRuntimeLogRejectsUnsafeConfig(t *testing.T) {
	path := configureRuntimeLogSQLite(t)
	t.Setenv("SQL_DSN", "")
	for _, dsn := range []string{
		"", "local", "sqlite://relative.db", "sqlite:///:memory:?mode=memory",
		"clickhouse://example.invalid/logs", "tcp://example.invalid/logs", "https://example.invalid/logs",
		"postgres://invalid%not-for-output/db", "tcp(localhost)/db?timeout=not-for-output",
	} {
		_, err := runtimeLogDialector(dsn)
		require.Error(t, err)
		require.NotContains(t, err.Error(), "not-for-output")
	}
	for _, setting := range []string{"RUNTIME_LOG_SQL_MAX_OPEN_CONNS", "RUNTIME_LOG_SQL_MAX_IDLE_CONNS"} {
		t.Setenv(setting, "not-for-output")
		store, err := OpenRuntimeLogStore(t.Context())
		require.Nil(t, store)
		require.Error(t, err)
		require.NotContains(t, err.Error(), "not-for-output")
		t.Setenv(setting, "")
	}
	require.NoFileExists(t, path)
	require.NoFileExists(t, common.SQLitePath)
}

func TestRuntimeLogRejectsMainDatabase(t *testing.T) {
	path := configureRuntimeLogSQLite(t)
	mainPath := common.SQLitePath
	common.SQLitePath += "?_pragma=journal_mode(WAL)"
	_, err := runtimeLogDialector("sqlite://" + mainPath)
	require.ErrorIs(t, err, errRuntimeLogMainDB)
	require.NoError(t, os.Symlink(mainPath, path))
	_, err = runtimeLogDialector("sqlite://" + path)
	require.ErrorIs(t, err, errRuntimeLogMainDB)
	require.NoError(t, os.WriteFile(mainPath, nil, 0600))
	_, err = runtimeLogDialector("sqlite://" + path)
	require.ErrorIs(t, err, errRuntimeLogMainDB)

	t.Setenv("SQL_DSN", "postgres://example.invalid/app?sslmode=require")
	_, err = runtimeLogDialector("postgresql://example.invalid/app")
	require.ErrorIs(t, err, errRuntimeLogMainDB)
	t.Setenv("SQL_DSN", "tcp(example.invalid:3306)/app?parseTime=true")
	_, err = runtimeLogDialector("tcp(example.invalid:3306)/app")
	require.ErrorIs(t, err, errRuntimeLogMainDB)
}
