package database

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

const migrationsDir = "migrations"

var migrationName = regexp.MustCompile(`^(\d{4})_([a-z0-9_]+)\.sql$`)

type migration struct {
	version  int
	name     string
	checksum string
	sql      string
}

// Migrate applies pending migrations and returns the versions applied by this
// call. Applied migration checksums are verified so an edited historical
// migration fails loudly instead of silently diverging.
func Migrate(ctx context.Context, db *sql.DB) ([]int, error) {
	return migrate(ctx, db, migrationFiles, migrationsDir)
}

func migrate(ctx context.Context, db *sql.DB, files fs.FS, dir string) ([]int, error) {
	migrations, err := loadMigrations(files, dir)
	if err != nil {
		return nil, err
	}

	if _, err := db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version    INTEGER PRIMARY KEY,
			name       TEXT NOT NULL,
			checksum   TEXT NOT NULL,
			applied_at INTEGER NOT NULL
		)
	`); err != nil {
		return nil, fmt.Errorf("create schema_migrations: %w", err)
	}

	applied, err := loadApplied(ctx, db)
	if err != nil {
		return nil, err
	}

	highestApplied := 0
	for version := range applied {
		if version > highestApplied {
			highestApplied = version
		}
	}
	if len(migrations) > 0 && highestApplied > migrations[len(migrations)-1].version {
		return nil, fmt.Errorf(
			"database schema version %d is newer than the latest known migration %d",
			highestApplied, migrations[len(migrations)-1].version,
		)
	}

	var appliedNow []int
	for _, item := range migrations {
		if checksum, ok := applied[item.version]; ok {
			if checksum != item.checksum {
				return nil, fmt.Errorf(
					"migration %04d_%s checksum changed after it was applied", item.version, item.name,
				)
			}
			continue
		}
		if item.version <= highestApplied {
			return nil, fmt.Errorf(
				"migration %04d_%s is missing from an existing schema at version %d",
				item.version, item.name, highestApplied,
			)
		}

		if err := applyMigration(ctx, db, item); err != nil {
			return nil, err
		}
		appliedNow = append(appliedNow, item.version)
	}

	return appliedNow, nil
}

func loadMigrations(files fs.FS, dir string) ([]migration, error) {
	entries, err := fs.ReadDir(files, dir)
	if err != nil {
		return nil, fmt.Errorf("read migrations directory: %w", err)
	}

	seen := make(map[int]string)
	var migrations []migration
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		match := migrationName.FindStringSubmatch(name)
		if match == nil {
			return nil, fmt.Errorf("migration filename %q does not match NNNN_name.sql", name)
		}

		number, err := strconv.Atoi(match[1])
		if err != nil || number <= 0 {
			return nil, fmt.Errorf("migration filename %q has an invalid version", name)
		}
		if previous, ok := seen[number]; ok {
			return nil, fmt.Errorf("migrations %q and %q share version %d", previous, name, number)
		}
		seen[number] = name

		content, err := fs.ReadFile(files, dir+"/"+name)
		if err != nil {
			return nil, fmt.Errorf("read migration %q: %w", name, err)
		}
		sum := sha256.Sum256(content)
		migrations = append(migrations, migration{
			version:  number,
			name:     strings.TrimSuffix(match[2], ".sql"),
			checksum: hex.EncodeToString(sum[:]),
			sql:      string(content),
		})
	}

	sort.Slice(migrations, func(i, j int) bool {
		return migrations[i].version < migrations[j].version
	})
	return migrations, nil
}

func loadApplied(ctx context.Context, db *sql.DB) (map[int]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT version, checksum FROM schema_migrations`)
	if err != nil {
		return nil, fmt.Errorf("read applied migrations: %w", err)
	}
	defer rows.Close()

	applied := make(map[int]string)
	for rows.Next() {
		var version int
		var checksum string
		if err := rows.Scan(&version, &checksum); err != nil {
			return nil, fmt.Errorf("scan applied migration: %w", err)
		}
		applied[version] = checksum
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate applied migrations: %w", err)
	}
	return applied, nil
}

func applyMigration(ctx context.Context, db *sql.DB, item migration) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin migration %04d_%s: %w", item.version, item.name, err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, item.sql); err != nil {
		return fmt.Errorf("apply migration %04d_%s: %w", item.version, item.name, err)
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO schema_migrations (version, name, checksum, applied_at) VALUES (?, ?, ?, ?)`,
		item.version, item.name, item.checksum, time.Now().UTC().Unix(),
	); err != nil {
		return fmt.Errorf("record migration %04d_%s: %w", item.version, item.name, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit migration %04d_%s: %w", item.version, item.name, err)
	}
	return nil
}
