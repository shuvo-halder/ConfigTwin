package snapshots

import (
	"context"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"configtwin/internal/database"
)

func newTestService(t *testing.T) (*Service, *database.DB) {
	t.Helper()

	db, err := database.Open(context.Background(), filepath.Join(t.TempDir(), "snapshots.db"))
	if err != nil {
		t.Fatalf("database.Open() error = %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("database.Close() error = %v", err)
		}
	})

	service, err := NewService(db.SQL())
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	return service, db
}

func mustCreateServer(t *testing.T, db *database.DB, name string) string {
	t.Helper()

	id := name + "-id"
	now := time.Now().UTC().Unix()
	if _, err := db.SQL().Exec(`
		INSERT INTO servers (id, name, group_id, description, created_at, updated_at)
		VALUES (?, ?, NULL, '', ?, ?)
	`, id, name, now, now); err != nil {
		t.Fatalf("insert server: %v", err)
	}
	return id
}

func TestUploadStoresMetadataAndDeduplicatesBlobs(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	serverID := mustCreateServer(t, db, "web-1")

	collectedAt := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	upload := Upload{
		CollectedAt:  collectedAt,
		AgentVersion: "0.1.0",
		Files: []FileInput{
			{Path: "/etc/app.conf", Content: []byte("enabled=true\n"), Mode: "0644"},
			{Path: `C:\etc\other.conf`, Content: []byte("name=other\n"), Mode: "0600"},
		},
	}

	snapshot, err := service.Upload(ctx, serverID, upload)
	if err != nil {
		t.Fatalf("Upload() error = %v", err)
	}
	if len(snapshot.ID) != 32 {
		t.Errorf("snapshot ID = %q, want 32 hex characters", snapshot.ID)
	}
	if snapshot.ServerID != serverID || snapshot.FileCount != 2 || snapshot.TotalBytes != int64(len("enabled=true\n")+len("name=other\n")) {
		t.Errorf("snapshot = %+v", snapshot)
	}
	if !snapshot.CollectedAt.Equal(collectedAt) {
		t.Errorf("CollectedAt = %v, want %v", snapshot.CollectedAt, collectedAt)
	}
	if snapshot.AgentVersion != "0.1.0" || snapshot.ContentHash == "" {
		t.Errorf("snapshot = %+v", snapshot)
	}

	got, err := service.Get(ctx, snapshot.ID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if got != snapshot {
		t.Errorf("Get() = %+v, want %+v", got, snapshot)
	}

	files, err := service.ListFiles(ctx, snapshot.ID)
	if err != nil {
		t.Fatalf("ListFiles() error = %v", err)
	}
	if len(files) != 2 {
		t.Fatalf("ListFiles() returned %d files", len(files))
	}
	if files[0].Path != "/etc/app.conf" || files[1].Path != "C:/etc/other.conf" {
		t.Errorf("file paths = %q, %q", files[0].Path, files[1].Path)
	}

	file, err := service.GetFile(ctx, snapshot.ID, "/etc/app.conf")
	if err != nil {
		t.Fatalf("GetFile() error = %v", err)
	}
	if string(file.Content) != "enabled=true\n" || file.Mode != "0644" {
		t.Errorf("file = %+v", file)
	}

	second, err := service.Upload(ctx, serverID, upload)
	if err != nil {
		t.Fatalf("second Upload() error = %v", err)
	}
	if second.ContentHash != snapshot.ContentHash {
		t.Errorf("identical uploads produced different content hashes: %q vs %q", second.ContentHash, snapshot.ContentHash)
	}

	var blobs int
	if err := db.SQL().QueryRow(`SELECT COUNT(*) FROM config_blobs`).Scan(&blobs); err != nil {
		t.Fatal(err)
	}
	if blobs != 2 {
		t.Errorf("blob count = %d, want 2 after deduplication", blobs)
	}
	var snapshots int
	if err := db.SQL().QueryRow(`SELECT COUNT(*) FROM config_snapshots`).Scan(&snapshots); err != nil {
		t.Fatal(err)
	}
	if snapshots != 2 {
		t.Errorf("snapshot count = %d, want 2", snapshots)
	}
}

func TestUploadValidation(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	serverID := mustCreateServer(t, db, "web-1")

	tooMany := make([]FileInput, MaxFiles+1)
	for i := range tooMany {
		tooMany[i] = FileInput{Path: "/f" + strconv.Itoa(i), Content: []byte("x")}
	}

	largeContent := make([]byte, MaxFileBytes+1)
	totalContent := make([]FileInput, 0, 5)
	for i := 0; i < 5; i++ {
		totalContent = append(totalContent, FileInput{
			Path:    "/total-" + strconv.Itoa(i),
			Content: make([]byte, 1<<20),
		})
	}

	tests := []struct {
		name   string
		upload Upload
		want   error
	}{
		{
			name:   "duplicate normalized path",
			upload: Upload{Files: []FileInput{{Path: "/a", Content: []byte("x")}, {Path: `\a`, Content: []byte("x")}}},
			want:   ErrInvalidInput,
		},
		{
			name:   "empty path",
			upload: Upload{Files: []FileInput{{Path: "  ", Content: []byte("x")}}},
			want:   ErrInvalidInput,
		},
		{
			name:   "parent segment",
			upload: Upload{Files: []FileInput{{Path: "/etc/../shadow", Content: []byte("x")}}},
			want:   ErrInvalidInput,
		},
		{
			name:   "control character",
			upload: Upload{Files: []FileInput{{Path: "/bad\npath", Content: []byte("x")}}},
			want:   ErrInvalidInput,
		},
		{
			name:   "too many files",
			upload: Upload{Files: tooMany},
			want:   ErrTooLarge,
		},
		{
			name:   "oversized file",
			upload: Upload{Files: []FileInput{{Path: "/big", Content: largeContent}}},
			want:   ErrTooLarge,
		},
		{
			name:   "oversized snapshot",
			upload: Upload{Files: totalContent},
			want:   ErrTooLarge,
		},
		{
			name: "collected too old",
			upload: Upload{
				CollectedAt: time.Date(1999, 12, 31, 0, 0, 0, 0, time.UTC),
				Files:       []FileInput{{Path: "/a", Content: []byte("x")}},
			},
			want: ErrInvalidInput,
		},
		{
			name: "collected too new",
			upload: Upload{
				CollectedAt: time.Now().UTC().Add(48 * time.Hour),
				Files:       []FileInput{{Path: "/a", Content: []byte("x")}},
			},
			want: ErrInvalidInput,
		},
		{
			name: "agent version control",
			upload: Upload{
				AgentVersion: "0.1\n0",
				Files:        []FileInput{{Path: "/a", Content: []byte("x")}},
			},
			want: ErrInvalidInput,
		},
		{
			name: "mode too long",
			upload: Upload{
				Files: []FileInput{{Path: "/a", Content: []byte("x"), Mode: strings.Repeat("0", MaxModeLength+1)}},
			},
			want: ErrInvalidInput,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := service.Upload(ctx, serverID, test.upload); !errors.Is(err, test.want) {
				t.Fatalf("Upload() error = %v, want %v", err, test.want)
			}
		})
	}

	var snapshots int
	if err := db.SQL().QueryRow(`SELECT COUNT(*) FROM config_snapshots`).Scan(&snapshots); err != nil {
		t.Fatal(err)
	}
	if snapshots != 0 {
		t.Errorf("invalid uploads stored %d snapshots", snapshots)
	}
	var blobs int
	if err := db.SQL().QueryRow(`SELECT COUNT(*) FROM config_blobs`).Scan(&blobs); err != nil {
		t.Fatal(err)
	}
	if blobs != 0 {
		t.Errorf("invalid uploads stored %d blobs", blobs)
	}

	if _, err := service.Upload(ctx, "missing", Upload{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Upload(missing server) error = %v, want ErrNotFound", err)
	}
}

func TestListAndPagination(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	serverID := mustCreateServer(t, db, "web-1")

	for i := 0; i < 3; i++ {
		if _, err := service.Upload(ctx, serverID, Upload{
			Files: []FileInput{{Path: "/f", Content: []byte(strconv.Itoa(i))}},
		}); err != nil {
			t.Fatalf("Upload() error = %v", err)
		}
	}

	first, err := service.ListByServer(ctx, serverID, 2, 0)
	if err != nil {
		t.Fatalf("ListByServer() error = %v", err)
	}
	if len(first) != 2 {
		t.Fatalf("first page length = %d, want 2", len(first))
	}
	second, err := service.ListByServer(ctx, serverID, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(second) != 1 {
		t.Fatalf("second page length = %d, want 1", len(second))
	}
	if first[0].ReceivedAt.Before(first[1].ReceivedAt) {
		t.Error("snapshots are not ordered newest first")
	}
	if _, err := service.ListByServer(ctx, "missing", 10, 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ListByServer(missing) error = %v, want ErrNotFound", err)
	}
}

func TestGetMissingAndFileLookup(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	serverID := mustCreateServer(t, db, "web-1")

	if _, err := service.Get(ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get(missing) error = %v, want ErrNotFound", err)
	}
	if _, err := service.ListFiles(ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ListFiles(missing) error = %v, want ErrNotFound", err)
	}

	snapshot, err := service.Upload(ctx, serverID, Upload{Files: []FileInput{{Path: "/a", Content: []byte("x")}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/missing", "/../a", "bad\npath"} {
		if _, err := service.GetFile(ctx, snapshot.ID, path); !errors.Is(err, ErrNotFound) {
			t.Errorf("GetFile(%q) error = %v, want ErrNotFound", path, err)
		}
	}
}

func TestServerDeleteCascadesAndPurgeOrphans(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	serverID := mustCreateServer(t, db, "web-1")

	snapshot, err := service.Upload(ctx, serverID, Upload{
		Files: []FileInput{{Path: "/a", Content: []byte("x")}},
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := db.SQL().Exec(`DELETE FROM servers WHERE id = ?`, serverID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Get(ctx, snapshot.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get() after server deletion error = %v, want ErrNotFound", err)
	}

	var files int
	if err := db.SQL().QueryRow(`SELECT COUNT(*) FROM snapshot_files`).Scan(&files); err != nil {
		t.Fatal(err)
	}
	if files != 0 {
		t.Errorf("snapshot files = %d, want 0", files)
	}

	removed, err := service.PurgeOrphanBlobs(ctx)
	if err != nil {
		t.Fatalf("PurgeOrphanBlobs() error = %v", err)
	}
	if removed != 1 {
		t.Errorf("removed blobs = %d, want 1", removed)
	}
}
