package audit

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"configtwin/internal/database"
)

func newTestService(t *testing.T) (*Service, *database.DB) {
	t.Helper()

	db, err := database.Open(context.Background(), filepath.Join(t.TempDir(), "audit.db"))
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

func TestRecordAndList(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }

	userID := "user-1"
	if _, err := db.SQL().ExecContext(ctx, `
		INSERT INTO users (id, email, password_hash, role, created_at, updated_at)
		VALUES (?, ?, ?, 'admin', ?, ?)
	`, userID, "admin@example.com", "not-a-real-hash", now.Unix(), now.Unix()); err != nil {
		t.Fatalf("insert user: %v", err)
	}

	event := Event{
		ActorUserID:  &userID,
		Action:       ActionServerCreate,
		ResourceType: "server",
		ResourceID:   "server-1",
		Metadata:     map[string]any{"group_id": "group-1"},
	}
	if err := service.Record(ctx, event); err != nil {
		t.Fatalf("Record() error = %v", err)
	}

	entries, err := service.List(ctx, 10)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("List() returned %d entries, want 1", len(entries))
	}
	entry := entries[0]
	if entry.ActorUserID == nil || *entry.ActorUserID != userID {
		t.Errorf("ActorUserID = %v, want %q", entry.ActorUserID, userID)
	}
	if entry.Action != ActionServerCreate || entry.ResourceType != "server" || entry.ResourceID != "server-1" {
		t.Errorf("entry = %+v", entry)
	}
	if !strings.Contains(string(entry.Metadata), "group-1") {
		t.Errorf("metadata = %s, want group id", entry.Metadata)
	}
	if !entry.CreatedAt.Equal(now) {
		t.Errorf("CreatedAt = %v, want %v", entry.CreatedAt, now)
	}

	var count int
	if err := db.SQL().QueryRow(`SELECT COUNT(*) FROM audit_logs`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("audit_logs rows = %d, want 1", count)
	}
}

func TestRecordAllowsNilActorAndMetadata(t *testing.T) {
	service, _ := newTestService(t)

	if err := service.Record(context.Background(), Event{
		Action:       ActionEnrollmentRedeem,
		ResourceType: "server",
		ResourceID:   "server-1",
	}); err != nil {
		t.Fatalf("Record() error = %v", err)
	}

	entries, err := service.List(context.Background(), 10)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(entries))
	}
	if entries[0].ActorUserID != nil {
		t.Errorf("ActorUserID = %v, want nil", entries[0].ActorUserID)
	}
	if string(entries[0].Metadata) != "{}" {
		t.Errorf("Metadata = %s, want {}", entries[0].Metadata)
	}
}

func TestRecordRejectsInvalidEvents(t *testing.T) {
	service, _ := newTestService(t)
	ctx := context.Background()

	tests := map[string]Event{
		"missing action":       {ResourceType: "server"},
		"missing resource":     {Action: ActionLogin},
		"long resource id":     {Action: ActionLogin, ResourceType: "session", ResourceID: strings.Repeat("a", maxResourceIDLength+1)},
		"long action":          {Action: strings.Repeat("a", maxActionLength+1), ResourceType: "server"},
		"unencodable metadata": {Action: ActionLogin, ResourceType: "session", Metadata: map[string]any{"bad": make(chan int)}},
		"oversized metadata":   {Action: ActionLogin, ResourceType: "session", Metadata: map[string]any{"data": strings.Repeat("a", maxMetadataBytes+1)}},
	}
	for name, event := range tests {
		t.Run(name, func(t *testing.T) {
			if err := service.Record(ctx, event); err == nil {
				t.Fatal("Record() returned no error for an invalid event")
			}
		})
	}
}

func TestNewServiceRequiresDatabase(t *testing.T) {
	if _, err := NewService(nil); err == nil {
		t.Fatal("NewService(nil) returned no error")
	}
}
