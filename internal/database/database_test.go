package database

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"
)

func openRaw(t *testing.T) *sql.DB {
	t.Helper()

	path := filepath.Join(t.TempDir(), "raw.db")
	db, err := sql.Open("sqlite", dataSourceName(path))
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	t.Cleanup(func() { _ = db.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestOpenRunsMigrationsAndPersists(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "nested", "configtwin.db")

	first, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}

	var version int
	if err := first.SQL().QueryRowContext(ctx, `SELECT MAX(version) FROM schema_migrations`).Scan(&version); err != nil {
		t.Fatalf("read schema version: %v", err)
	}
	if version != 3 {
		t.Fatalf("schema version = %d, want 3", version)
	}

	for _, table := range []string{
		"users", "sessions",
		"server_groups", "servers", "enrollment_tokens", "server_credentials",
		"config_blobs", "config_snapshots", "snapshot_files",
	} {
		var count int
		if err := first.SQL().QueryRowContext(ctx,
			`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, table,
		).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 1 {
			t.Errorf("table %q was not created", table)
		}
	}

	var foreignKeys int
	if err := first.SQL().QueryRowContext(ctx, `PRAGMA foreign_keys`).Scan(&foreignKeys); err != nil {
		t.Fatal(err)
	}
	if foreignKeys != 1 {
		t.Errorf("foreign_keys = %d, want 1", foreignKeys)
	}

	if err := first.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	second, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("second Open() error = %v", err)
	}
	defer second.Close()

	applied, err := Migrate(ctx, second.SQL())
	if err != nil {
		t.Fatalf("second Migrate() error = %v", err)
	}
	if len(applied) != 0 {
		t.Fatalf("second Migrate() applied %v, want none", applied)
	}
}

func TestProbe(t *testing.T) {
	db, err := Open(context.Background(), filepath.Join(t.TempDir(), "probe.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Probe(); err != nil {
		t.Fatalf("Probe() error = %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if err := db.Probe(); err == nil {
		t.Fatal("Probe() on a closed database returned no error")
	}
}

func TestOpenRejectsEmptyPath(t *testing.T) {
	if _, err := Open(context.Background(), "  "); err == nil {
		t.Fatal("Open() with empty path returned no error")
	}
}

func TestOpenFailsWhenParentIsAFile(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "file")
	if err := writeFile(parent, "not a directory"); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(context.Background(), filepath.Join(parent, "db")); err == nil {
		t.Fatal("Open() with file parent returned no error")
	}
}
