package database

import (
	"context"
	"os"
	"strings"
	"testing"
	"testing/fstest"
)

func writeFile(path, content string) error {
	return os.WriteFile(path, []byte(content), 0o600)
}

func TestMigrateFreshAndIdempotent(t *testing.T) {
	db := openRaw(t)
	ctx := context.Background()

	applied, err := Migrate(ctx, db)
	if err != nil {
		t.Fatalf("Migrate() error = %v", err)
	}
	if len(applied) != 4 || applied[0] != 1 || applied[1] != 2 || applied[2] != 3 || applied[3] != 4 {
		t.Fatalf("applied = %v, want [1 2 3 4]", applied)
	}

	again, err := Migrate(ctx, db)
	if err != nil {
		t.Fatalf("second Migrate() error = %v", err)
	}
	if len(again) != 0 {
		t.Fatalf("second Migrate() applied %v, want none", again)
	}
}

func TestMigrateAppliesFilesInOrder(t *testing.T) {
	db := openRaw(t)
	files := fstest.MapFS{
		"migrations/0002_second.sql": {Data: []byte(`CREATE TABLE second (id INTEGER PRIMARY KEY);`)},
		"migrations/0001_first.sql":  {Data: []byte(`CREATE TABLE first (id INTEGER PRIMARY KEY);`)},
	}

	applied, err := migrate(context.Background(), db, files, "migrations")
	if err != nil {
		t.Fatalf("migrate() error = %v", err)
	}
	if len(applied) != 2 || applied[0] != 1 || applied[1] != 2 {
		t.Fatalf("applied = %v, want [1 2]", applied)
	}
}

func TestMigrateRejectsChangedChecksum(t *testing.T) {
	db := openRaw(t)
	ctx := context.Background()

	first := fstest.MapFS{
		"migrations/0001_one.sql": {Data: []byte(`CREATE TABLE one (id INTEGER PRIMARY KEY);`)},
	}
	if _, err := migrate(ctx, db, first, "migrations"); err != nil {
		t.Fatal(err)
	}

	changed := fstest.MapFS{
		"migrations/0001_one.sql": {Data: []byte(`CREATE TABLE one (id INTEGER PRIMARY KEY, extra TEXT);`)},
	}
	_, err := migrate(ctx, db, changed, "migrations")
	if err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("migrate() error = %v, want checksum error", err)
	}
}

func TestMigrateRollsBackFailedMigration(t *testing.T) {
	db := openRaw(t)
	files := fstest.MapFS{
		"migrations/0001_one.sql": {Data: []byte(`CREATE TABLE one (id INTEGER PRIMARY KEY);`)},
		"migrations/0002_bad.sql": {Data: []byte(`
			CREATE TABLE should_rollback (id INTEGER PRIMARY KEY);
			THIS IS NOT VALID SQL;
		`)},
	}

	if _, err := migrate(context.Background(), db, files, "migrations"); err == nil {
		t.Fatal("migrate() with invalid SQL returned no error")
	}

	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("schema_migrations rows = %d, want 1", count)
	}
	if err := db.QueryRow(
		`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'should_rollback'`,
	).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Error("failed migration left a table behind")
	}
}

func TestMigrateRejectsMissingIntermediateMigration(t *testing.T) {
	db := openRaw(t)
	ctx := context.Background()

	initial := fstest.MapFS{
		"migrations/0001_one.sql":   {Data: []byte(`CREATE TABLE one (id INTEGER PRIMARY KEY);`)},
		"migrations/0003_three.sql": {Data: []byte(`CREATE TABLE three (id INTEGER PRIMARY KEY);`)},
	}
	if _, err := migrate(ctx, db, initial, "migrations"); err != nil {
		t.Fatal(err)
	}

	complete := fstest.MapFS{
		"migrations/0001_one.sql":   {Data: []byte(`CREATE TABLE one (id INTEGER PRIMARY KEY);`)},
		"migrations/0002_two.sql":   {Data: []byte(`CREATE TABLE two (id INTEGER PRIMARY KEY);`)},
		"migrations/0003_three.sql": {Data: []byte(`CREATE TABLE three (id INTEGER PRIMARY KEY);`)},
	}
	_, err := migrate(ctx, db, complete, "migrations")
	if err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("migrate() error = %v, want missing migration error", err)
	}
}

func TestMigrateRejectsNewerSchema(t *testing.T) {
	db := openRaw(t)
	ctx := context.Background()

	newer := fstest.MapFS{
		"migrations/0001_one.sql": {Data: []byte(`CREATE TABLE one (id INTEGER PRIMARY KEY);`)},
		"migrations/0002_two.sql": {Data: []byte(`CREATE TABLE two (id INTEGER PRIMARY KEY);`)},
	}
	if _, err := migrate(ctx, db, newer, "migrations"); err != nil {
		t.Fatal(err)
	}

	older := fstest.MapFS{
		"migrations/0001_one.sql": {Data: []byte(`CREATE TABLE one (id INTEGER PRIMARY KEY);`)},
	}
	_, err := migrate(ctx, db, older, "migrations")
	if err == nil || !strings.Contains(err.Error(), "newer") {
		t.Fatalf("migrate() error = %v, want newer schema error", err)
	}
}

func TestMigrateRejectsInvalidFilename(t *testing.T) {
	db := openRaw(t)
	files := fstest.MapFS{
		"migrations/not-a-migration.sql": {Data: []byte(`SELECT 1;`)},
	}
	if _, err := migrate(context.Background(), db, files, "migrations"); err == nil {
		t.Fatal("migrate() with invalid filename returned no error")
	}
}

func TestMigrateRejectsDuplicateVersion(t *testing.T) {
	db := openRaw(t)
	files := fstest.MapFS{
		"migrations/0001_one.sql":       {Data: []byte(`SELECT 1;`)},
		"migrations/0001_duplicate.sql": {Data: []byte(`SELECT 1;`)},
	}
	if _, err := migrate(context.Background(), db, files, "migrations"); err == nil {
		t.Fatal("migrate() with duplicate version returned no error")
	}
}
