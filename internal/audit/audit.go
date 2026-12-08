// Package audit records append-only administrative and enrollment actions.
//
// Audit rows are deliberately metadata-only. Callers must not put passwords,
// raw tokens, credential secrets, token hashes, or other sensitive values in
// Event.Metadata. Record rejects metadata that is too large or not valid JSON.
package audit

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const (
	// ActionLogin is recorded after a successful credential exchange.
	ActionLogin = "auth.login"
	// ActionLogout is recorded when an authenticated session is revoked.
	ActionLogout = "auth.logout"

	ActionGroupCreate = "server_group.create"
	ActionGroupUpdate = "server_group.update"
	ActionGroupDelete = "server_group.delete"

	ActionServerCreate = "server.create"
	ActionServerUpdate = "server.update"
	ActionServerDelete = "server.delete"

	ActionEnrollmentTokenCreate = "enrollment_token.create"
	ActionEnrollmentRedeem      = "enrollment.redeem"

	ActionCredentialIssue  = "credential.issue"
	ActionCredentialRotate = "credential.rotate"
	ActionCredentialRevoke = "credential.revoke"

	// ActionAgentHeartbeat is recorded when an agent submits a heartbeat. The
	// actor is the server bound to the credential, not an administrator session.
	ActionAgentHeartbeat = "agent.heartbeat"

	maxActionLength       = 64
	maxResourceTypeLength = 64
	maxResourceIDLength   = 128
	maxMetadataBytes      = 8 * 1024
)

// Event describes one auditable action. ActorUserID is nil for actions that are
// not performed by an administrator session, such as enrollment redemption.
type Event struct {
	ActorUserID  *string
	Action       string
	ResourceType string
	ResourceID   string
	Metadata     map[string]any
}

// Entry is a stored audit record returned by List.
type Entry struct {
	ID           string
	ActorUserID  *string
	Action       string
	ResourceType string
	ResourceID   string
	Metadata     json.RawMessage
	CreatedAt    time.Time
}

// Service records and reads audit entries from SQLite.
type Service struct {
	db  *sql.DB
	now func() time.Time
}

// NewService validates its inputs and returns an audit service.
func NewService(db *sql.DB) (*Service, error) {
	if db == nil {
		return nil, fmt.Errorf("audit: database handle is required")
	}
	return &Service{db: db, now: time.Now}, nil
}

// Record appends one audit entry. It returns an error for invalid events or
// storage failures; callers should log the error and continue the primary
// operation rather than failing a completed action solely because auditing
// failed.
func (s *Service) Record(ctx context.Context, event Event) error {
	if err := validateEvent(event); err != nil {
		return err
	}

	metadata := event.Metadata
	if metadata == nil {
		metadata = map[string]any{}
	}
	encoded, err := json.Marshal(metadata)
	if err != nil {
		return fmt.Errorf("audit: encode metadata: %w", err)
	}
	if len(encoded) > maxMetadataBytes {
		return fmt.Errorf("audit: metadata exceeds %d bytes", maxMetadataBytes)
	}

	id, err := randomID()
	if err != nil {
		return fmt.Errorf("audit: generate id: %w", err)
	}

	actor := event.ActorUserID
	if actor != nil {
		trimmed := strings.TrimSpace(*actor)
		if trimmed == "" {
			actor = nil
		} else {
			actor = &trimmed
		}
	}

	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO audit_logs (id, actor_user_id, action, resource_type, resource_id, metadata_json, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, id, actor, event.Action, event.ResourceType, event.ResourceID, string(encoded), s.now().UTC().Unix()); err != nil {
		return fmt.Errorf("audit: record event: %w", err)
	}
	return nil
}

// List returns the most recent audit entries, newest first. limit is bounded to
// [1, 500].
func (s *Service) List(ctx context.Context, limit int) ([]Entry, error) {
	if limit < 1 {
		limit = 1
	}
	if limit > 500 {
		limit = 500
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT id, actor_user_id, action, resource_type, resource_id, metadata_json, created_at
		FROM audit_logs
		ORDER BY created_at DESC, id DESC
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("audit: list entries: %w", err)
	}
	defer rows.Close()

	var entries []Entry
	for rows.Next() {
		var (
			entry     Entry
			metadata  string
			createdAt int64
		)
		if err := rows.Scan(
			&entry.ID, &entry.ActorUserID, &entry.Action, &entry.ResourceType,
			&entry.ResourceID, &metadata, &createdAt,
		); err != nil {
			return nil, fmt.Errorf("audit: scan entry: %w", err)
		}
		entry.Metadata = json.RawMessage(metadata)
		entry.CreatedAt = time.Unix(createdAt, 0).UTC()
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("audit: iterate entries: %w", err)
	}
	return entries, nil
}

func validateEvent(event Event) error {
	if strings.TrimSpace(event.Action) == "" || len(event.Action) > maxActionLength {
		return fmt.Errorf("audit: action is required and must be at most %d characters", maxActionLength)
	}
	if strings.TrimSpace(event.ResourceType) == "" || len(event.ResourceType) > maxResourceTypeLength {
		return fmt.Errorf("audit: resource type is required and must be at most %d characters", maxResourceTypeLength)
	}
	if len(event.ResourceID) > maxResourceIDLength {
		return fmt.Errorf("audit: resource id must be at most %d characters", maxResourceIDLength)
	}
	return nil
}

func randomID() (string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw), nil
}
