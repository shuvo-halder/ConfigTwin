// Package database opens the SQLite database and applies schema migrations.
package database

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// DB wraps the process-wide SQLite handle.
type DB struct {
	sql *sql.DB
}

// Open creates the database directory, opens SQLite, verifies connectivity,
// and applies pending migrations.
func Open(ctx context.Context, path string) (*DB, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("database: path must not be empty")
	}

	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("database: resolve path %q: %w", path, err)
	}
	if err := os.MkdirAll(filepath.Dir(absolute), 0o750); err != nil {
		return nil, fmt.Errorf("database: create directory for %q: %w", absolute, err)
	}

	handle, err := sql.Open("sqlite", dataSourceName(absolute))
	if err != nil {
		return nil, fmt.Errorf("database: open %q: %w", absolute, err)
	}

	// One connection keeps SQLite behavior predictable and avoids write-lock
	// contention for this single-process service.
	handle.SetMaxOpenConns(1)
	handle.SetMaxIdleConns(1)
	handle.SetConnMaxLifetime(0)

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := handle.PingContext(pingCtx); err != nil {
		handle.Close()
		return nil, fmt.Errorf("database: ping %q: %w", absolute, err)
	}

	if _, err := migrate(ctx, handle, migrationFiles, "migrations"); err != nil {
		handle.Close()
		return nil, fmt.Errorf("database: migrate %q: %w", absolute, err)
	}

	return &DB{sql: handle}, nil
}

// SQL exposes the underlying handle for repositories.
func (db *DB) SQL() *sql.DB {
	return db.sql
}

// Ping verifies the database is reachable.
func (db *DB) Ping(ctx context.Context) error {
	return db.sql.PingContext(ctx)
}

// Probe verifies that the database can answer a trivial query. It implements
// the readiness probe contract used by the health handler.
func (db *DB) Probe() error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	var one int
	if err := db.sql.QueryRowContext(ctx, `SELECT 1`).Scan(&one); err != nil {
		return fmt.Errorf("database: readiness query: %w", err)
	}
	if one != 1 {
		return fmt.Errorf("database: readiness query returned %d", one)
	}
	return nil
}

// Close closes the database handle.
func (db *DB) Close() error {
	return db.sql.Close()
}

func dataSourceName(absolutePath string) string {
	slashed := filepath.ToSlash(absolutePath)
	if !strings.HasPrefix(slashed, "/") {
		slashed = "/" + slashed
	}

	uri := &url.URL{Scheme: "file", Path: slashed}
	query := uri.Query()
	query.Add("_pragma", "busy_timeout(5000)")
	query.Add("_pragma", "journal_mode(WAL)")
	query.Add("_pragma", "foreign_keys(1)")
	query.Add("_pragma", "synchronous(NORMAL)")
	uri.RawQuery = query.Encode()
	return uri.String()
}
