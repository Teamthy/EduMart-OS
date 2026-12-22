// Package store owns the database connection. All SQL lives in queries/*.sql and is compiled
// to Go by sqlc into the db package; nothing else in the service writes SQL.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/teamthy/edumart/api/internal/store/db"
	"github.com/teamthy/edumart/api/migrations"
)

// ErrNotFound is returned when a single-row query matches nothing.
var ErrNotFound = errors.New("not found")

// Store is a connection pool plus the generated queries.
type Store struct {
	*db.Queries
	pool *pgxpool.Pool
}

// Open connects and verifies the connection.
func Open(ctx context.Context, url string, maxConns int32) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	cfg.MaxConns = maxConns
	cfg.MaxConnIdleTime = 5 * time.Minute
	cfg.MaxConnLifetime = 30 * time.Minute
	// Behind a transaction-mode pooler (Supabase port 6543) add
	// `default_query_exec_mode=exec` to the URL; pgx reads it and stops using prepared statements.

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("open database pool: %w", err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return &Store{Queries: db.New(pool), pool: pool}, nil
}

// Pool exposes the pool for components that need their own handle (River).
func (s *Store) Pool() *pgxpool.Pool { return s.pool }

// Close releases every connection.
func (s *Store) Close() { s.pool.Close() }

// Ping checks that the database answers.
func (s *Store) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }

// InTx runs fn in a transaction, committing if it returns nil and rolling back otherwise.
func (s *Store) InTx(ctx context.Context, fn func(q db.Querier) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(s.WithTx(tx)); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}

// NotFound reports whether err is "no rows".
func NotFound(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

func gooseProvider(sqlDB *sql.DB) (*goose.Provider, error) {
	return goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS)
}

// Migrate applies every pending migration. goose takes a session-level advisory lock, so
// several processes starting together apply each migration once.
func (s *Store) Migrate(ctx context.Context) (applied int, err error) {
	sqlDB := stdlib.OpenDBFromPool(s.pool)
	defer func() { _ = sqlDB.Close() }()
	p, err := gooseProvider(sqlDB)
	if err != nil {
		return 0, fmt.Errorf("load migrations: %w", err)
	}
	results, err := p.Up(ctx)
	if err != nil {
		return len(results), fmt.Errorf("apply migrations: %w", err)
	}
	return len(results), nil
}

// MigrateDownTo rolls back to the given version. Used by tests to prove every Down works.
func (s *Store) MigrateDownTo(ctx context.Context, version int64) error {
	sqlDB := stdlib.OpenDBFromPool(s.pool)
	defer func() { _ = sqlDB.Close() }()
	p, err := gooseProvider(sqlDB)
	if err != nil {
		return fmt.Errorf("load migrations: %w", err)
	}
	if _, err := p.DownTo(ctx, version); err != nil {
		return fmt.Errorf("roll back migrations: %w", err)
	}
	return nil
}

// SchemaStatus reports the database's migration version and the newest one this binary knows.
func (s *Store) SchemaStatus(ctx context.Context) (current, latest int64, err error) {
	sqlDB := stdlib.OpenDBFromPool(s.pool)
	defer func() { _ = sqlDB.Close() }()
	p, err := gooseProvider(sqlDB)
	if err != nil {
		return 0, 0, fmt.Errorf("load migrations: %w", err)
	}
	current, err = p.GetDBVersion(ctx)
	if err != nil {
		return 0, 0, fmt.Errorf("read schema version: %w", err)
	}
	sources := p.ListSources()
	if len(sources) > 0 {
		latest = sources[len(sources)-1].Version
	}
	return current, latest, nil
}

// EnableRLSEverywhere turns on row level security for every table in the public schema that
// does not have it yet. Our own migrations enable it table by table; this catches the tables
// other tools create there (goose's version table, River's queue), so nothing in the schema
// Supabase exposes is ever readable by its anon or authenticated roles.
func (s *Store) EnableRLSEverywhere(ctx context.Context) (int, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT format('%I.%I', n.nspname, c.relname)
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p') AND NOT c.relrowsecurity`)
	if err != nil {
		return 0, fmt.Errorf("list tables without row level security: %w", err)
	}
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, fmt.Errorf("list tables without row level security: %w", err)
	}
	for _, t := range tables {
		// The name comes from the catalogue, already quoted by format('%I').
		if _, err := s.pool.Exec(ctx, "ALTER TABLE "+t+" ENABLE ROW LEVEL SECURITY"); err != nil {
			return 0, fmt.Errorf("enable row level security on %s: %w", t, err)
		}
	}
	return len(tables), nil
}

// TablesWithoutRLS lists public tables that lack row level security. It should be empty.
func (s *Store) TablesWithoutRLS(ctx context.Context) ([]string, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT c.relname
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p') AND NOT c.relrowsecurity
		ORDER BY 1`)
	if err != nil {
		return nil, fmt.Errorf("list tables without row level security: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
