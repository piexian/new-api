package model

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"

	"github.com/glebarez/sqlite"
	mysqldriver "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

const runtimeLogTimeout = 5 * time.Second

// RuntimeLogStore owns a connection pool independent of the application databases.
type RuntimeLogStore struct {
	db   *gorm.DB
	pool *sql.DB
}

func OpenRuntimeLogStore(ctx context.Context) (*RuntimeLogStore, error) {
	ctx, cancel := context.WithTimeout(ctx, runtimeLogTimeout)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	dialect, err := runtimeLogDialector(strings.TrimSpace(os.Getenv("RUNTIME_LOG_SQL_DSN")))
	if err != nil {
		return nil, err
	}
	maxOpen, err := runtimeLogPoolLimit("RUNTIME_LOG_SQL_MAX_OPEN_CONNS", 5, 1)
	if err != nil {
		return nil, err
	}
	maxIdle, err := runtimeLogPoolLimit("RUNTIME_LOG_SQL_MAX_IDLE_CONNS", 2, 0)
	if err != nil {
		return nil, err
	}
	if dialect.Name() == "sqlite" {
		maxOpen = 1
	}

	db, err := gorm.Open(dialect, &gorm.Config{
		Logger:               gormlogger.Discard,
		DisableAutomaticPing: true,
	})
	if err != nil {
		return nil, runtimeLogDBError("open", err)
	}
	pool, err := db.DB()
	if err != nil {
		if closable, ok := db.ConnPool.(interface{ Close() error }); ok {
			_ = closable.Close()
		}
		return nil, runtimeLogDBError("get pool", err)
	}
	pool.SetMaxOpenConns(maxOpen)
	pool.SetMaxIdleConns(min(maxIdle, maxOpen))

	store := &RuntimeLogStore{db: db, pool: pool}
	if err := store.Ping(ctx); err != nil {
		return nil, errors.Join(err, store.Close())
	}
	if common.IsMasterNode {
		if err := db.WithContext(ctx).AutoMigrate(&runtimeLog{}); err != nil {
			return nil, errors.Join(runtimeLogDBError("migrate", err), store.Close())
		}
	}
	return store, nil
}

func runtimeLogPoolLimit(name string, fallback, minimum int) (int, error) {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < minimum {
		return 0, fmt.Errorf("%s must be an integer >= %d", name, minimum)
	}
	return n, nil
}

func runtimeLogDialector(dsn string) (gorm.Dialector, error) {
	if dsn == "" {
		return nil, errors.New("RUNTIME_LOG_SQL_DSN is required")
	}
	if isClickHouseDSN(dsn) {
		return nil, errors.New("RUNTIME_LOG_SQL_DSN does not support ClickHouse")
	}
	if strings.HasPrefix(dsn, "sqlite:") {
		return runtimeLogSQLite(dsn)
	}

	mainDSN := os.Getenv("SQL_DSN")
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		target, err := url.Parse(dsn)
		if err != nil || strings.Trim(target.Path, "/") == "" {
			return nil, errors.New("RUNTIME_LOG_SQL_DSN requires a PostgreSQL database name")
		}
		if main, err := url.Parse(mainDSN); err == nil && (main.Scheme == "postgres" || main.Scheme == "postgresql") &&
			strings.EqualFold(main.Host, target.Host) && strings.Trim(main.Path, "/") == strings.Trim(target.Path, "/") {
			return nil, errRuntimeLogMainDB
		}
		return postgresMigrationDialector{postgres.Dialector{Config: &postgres.Config{
			DSN:                  dsn,
			PreferSimpleProtocol: true,
		}}}, nil
	}

	cfg, err := mysqldriver.ParseDSN(dsn)
	if err != nil || cfg.DBName == "" || strings.Contains(dsn, "://") {
		return nil, errors.New("invalid RUNTIME_LOG_SQL_DSN: expected MySQL, PostgreSQL or sqlite:///absolute/path")
	}
	if main, err := mysqldriver.ParseDSN(mainDSN); err == nil && main.Net == cfg.Net && main.Addr == cfg.Addr && main.DBName == cfg.DBName {
		return nil, errRuntimeLogMainDB
	}
	cfg.ParseTime = true
	// The MySQL dialector's version probe uses context.Background, outside the startup deadline.
	return mysqlMigrationDialector{mysql.Dialector{Config: &mysql.Config{
		DSN:                       cfg.FormatDSN(),
		SkipInitializeWithVersion: true,
	}}}, nil
}

var errRuntimeLogMainDB = errors.New("RUNTIME_LOG_SQL_DSN must not point to the main database")

func runtimeLogSQLite(dsn string) (gorm.Dialector, error) {
	u, err := url.Parse(dsn)
	if err != nil || !strings.HasPrefix(dsn, "sqlite:///") || !filepath.IsAbs(u.Path) || u.Fragment != "" {
		return nil, errors.New("RUNTIME_LOG_SQL_DSN requires sqlite:///absolute/path")
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return nil, errors.New("RUNTIME_LOG_SQL_DSN contains an invalid SQLite query")
	}
	if strings.EqualFold(query.Get("mode"), "memory") || filepath.Base(u.Path) == ":memory:" {
		return nil, errors.New("RUNTIME_LOG_SQL_DSN requires a persistent SQLite path")
	}
	mainPath, _, _ := strings.Cut(strings.TrimPrefix(common.SQLitePath, "file:"), "?")
	mainPath, err = filepath.Abs(mainPath)
	if err != nil {
		return nil, errors.New("cannot resolve the main SQLite path")
	}
	if filepath.Clean(u.Path) == mainPath {
		return nil, errRuntimeLogMainDB
	}
	if target, err := os.Stat(u.Path); err == nil {
		if main, err := os.Stat(mainPath); err == nil && os.SameFile(main, target) {
			return nil, errRuntimeLogMainDB
		}
	}
	if link, err := os.Readlink(u.Path); err == nil {
		if !filepath.IsAbs(link) {
			link = filepath.Join(filepath.Dir(u.Path), link)
		}
		if filepath.Clean(link) == mainPath {
			return nil, errRuntimeLogMainDB
		}
	}
	u.Scheme = "file"
	query.Add("_pragma", "busy_timeout(2000)")
	query.Add("_pragma", "journal_mode(WAL)")
	query.Set("_txlock", "immediate")
	u.RawQuery = query.Encode()
	return sqlite.Open(u.String()), nil
}

func (s *RuntimeLogStore) Ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, runtimeLogTimeout)
	defer cancel()
	return runtimeLogDBError("ping", s.pool.PingContext(ctx))
}

func (s *RuntimeLogStore) Close() error {
	return runtimeLogDBError("close", s.pool.Close())
}

// Driver messages can contain connection details or values from a failed insert.
func runtimeLogDBError(op string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) {
		return context.Canceled
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return context.DeadlineExceeded
	}
	if safe := sanitizeDBError(err); safe != err {
		return fmt.Errorf("runtime log %s: %w", op, safe)
	}
	return fmt.Errorf("runtime log %s failed (%T)", op, err)
}
