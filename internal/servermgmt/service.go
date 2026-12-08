// Package servermgmt implements server registration, groups, one-time
// enrollment, and scoped credential lifecycle management.
package servermgmt

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Credential scopes supported in Phase 02. Product endpoints that consume these
// scopes do not exist yet.
const (
	ScopeConfigRead  = "config:read"
	ScopeConfigWrite = "config:write"
)

const (
	maxNameLength        = 128
	maxDescriptionLength = 512
	tokenSize            = 32
)

// Sentinel errors returned by the service. Callers must map these to generic
// client responses without exposing internal details.
var (
	ErrNotFound          = errors.New("servermgmt: not found")
	ErrConflict          = errors.New("servermgmt: name already exists")
	ErrInvalidInput      = errors.New("servermgmt: invalid input")
	ErrInvalidScope      = errors.New("servermgmt: invalid scope")
	ErrInvalidCredential = errors.New("servermgmt: invalid or revoked credential")
	ErrEnrollmentInvalid = errors.New("servermgmt: enrollment token is invalid or expired")
	ErrCredentialRevoked = errors.New("servermgmt: credential is already revoked")
)

// Group is a logical group of registered servers.
type Group struct {
	ID          string
	Name        string
	Description string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// Server is a registered server. GroupID is nil when the server is ungrouped.
type Server struct {
	ID           string
	Name         string
	GroupID      *string
	Description  string
	AgentVersion string
	Hostname     string
	OS           string
	Arch         string
	LastSeenAt   *time.Time
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// EnrollmentToken is a single-use, expiring token that can be redeemed for a
// scoped server credential. The raw token is never stored.
type EnrollmentToken struct {
	ID        string
	ServerID  string
	Scope     string
	CreatedAt time.Time
	ExpiresAt time.Time
	UsedAt    *time.Time
}

// Credential is a scoped server credential. The raw secret is never stored.
type Credential struct {
	ID         string
	ServerID   string
	Scope      string
	CreatedAt  time.Time
	RevokedAt  *time.Time
	ReplacedBy *string
}

// Redemption is the result of a successful one-time enrollment.
type Redemption struct {
	Server           Server
	Credential       Credential
	CredentialSecret string
}

// Service provides server-management operations backed by SQLite.
type Service struct {
	db            *sql.DB
	enrollmentTTL time.Duration
	now           func() time.Time
}

// NewService validates its inputs and returns a server-management service.
func NewService(db *sql.DB, enrollmentTTL time.Duration) (*Service, error) {
	if db == nil {
		return nil, fmt.Errorf("servermgmt: database handle is required")
	}
	if enrollmentTTL <= 0 {
		return nil, fmt.Errorf("servermgmt: enrollment TTL must be positive")
	}
	return &Service{
		db:            db,
		enrollmentTTL: enrollmentTTL,
		now:           time.Now,
	}, nil
}

// EnrollmentTTL returns the configured one-time enrollment lifetime.
func (s *Service) EnrollmentTTL() time.Duration {
	return s.enrollmentTTL
}

// ValidateScope reports whether a scope is supported.
func ValidateScope(scope string) error {
	switch strings.TrimSpace(scope) {
	case ScopeConfigRead, ScopeConfigWrite:
		return nil
	default:
		return ErrInvalidScope
	}
}

// CreateGroup creates a server group.
func (s *Service) CreateGroup(ctx context.Context, name, description string) (Group, error) {
	normalized, err := normalizeName(name)
	if err != nil {
		return Group{}, err
	}
	description, err = normalizeDescription(description)
	if err != nil {
		return Group{}, err
	}

	id, err := randomHex(16)
	if err != nil {
		return Group{}, fmt.Errorf("servermgmt: generate group id: %w", err)
	}
	now := s.now().UTC()
	group := Group{
		ID:          id,
		Name:        normalized,
		Description: description,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO server_groups (id, name, description, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?)
	`, group.ID, group.Name, group.Description, now.Unix(), now.Unix()); err != nil {
		if isUniqueViolation(err) {
			return Group{}, ErrConflict
		}
		return Group{}, fmt.Errorf("servermgmt: create group: %w", err)
	}
	return group, nil
}

// ListGroups returns all server groups ordered by name.
func (s *Service) ListGroups(ctx context.Context) ([]Group, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, description, created_at, updated_at
		FROM server_groups
		ORDER BY name COLLATE NOCASE
	`)
	if err != nil {
		return nil, fmt.Errorf("servermgmt: list groups: %w", err)
	}
	defer rows.Close()

	var groups []Group
	for rows.Next() {
		group, err := scanGroup(rows)
		if err != nil {
			return nil, fmt.Errorf("servermgmt: scan group: %w", err)
		}
		groups = append(groups, group)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("servermgmt: iterate groups: %w", err)
	}
	return groups, nil
}

// GetGroup returns a group by identifier.
func (s *Service) GetGroup(ctx context.Context, id string) (Group, error) {
	group, err := scanGroup(s.db.QueryRowContext(ctx, `
		SELECT id, name, description, created_at, updated_at
		FROM server_groups
		WHERE id = ?
	`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Group{}, ErrNotFound
	}
	if err != nil {
		return Group{}, fmt.Errorf("servermgmt: get group: %w", err)
	}
	return group, nil
}

// UpdateGroup replaces a group's name and description.
func (s *Service) UpdateGroup(ctx context.Context, id, name, description string) (Group, error) {
	if _, err := s.GetGroup(ctx, id); err != nil {
		return Group{}, err
	}
	normalized, err := normalizeName(name)
	if err != nil {
		return Group{}, err
	}
	description, err = normalizeDescription(description)
	if err != nil {
		return Group{}, err
	}

	now := s.now().UTC()
	if _, err := s.db.ExecContext(ctx, `
		UPDATE server_groups
		SET name = ?, description = ?, updated_at = ?
		WHERE id = ?
	`, normalized, description, now.Unix(), id); err != nil {
		if isUniqueViolation(err) {
			return Group{}, ErrConflict
		}
		return Group{}, fmt.Errorf("servermgmt: update group: %w", err)
	}
	return s.GetGroup(ctx, id)
}

// DeleteGroup removes a group. Servers in the group become ungrouped.
func (s *Service) DeleteGroup(ctx context.Context, id string) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM server_groups WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("servermgmt: delete group: %w", err)
	}
	deleted, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("servermgmt: confirm group deletion: %w", err)
	}
	if deleted == 0 {
		return ErrNotFound
	}
	return nil
}

// CreateServer registers a server, optionally inside a group.
func (s *Service) CreateServer(ctx context.Context, name, description string, groupID *string) (Server, error) {
	normalized, err := normalizeName(name)
	if err != nil {
		return Server{}, err
	}
	description, err = normalizeDescription(description)
	if err != nil {
		return Server{}, err
	}
	group, err := s.validGroupID(ctx, groupID)
	if err != nil {
		return Server{}, err
	}

	id, err := randomHex(16)
	if err != nil {
		return Server{}, fmt.Errorf("servermgmt: generate server id: %w", err)
	}
	now := s.now().UTC()
	server := Server{
		ID:          id,
		Name:        normalized,
		GroupID:     group,
		Description: description,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO servers (id, name, group_id, description, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`, server.ID, server.Name, nullableString(server.GroupID), server.Description, now.Unix(), now.Unix()); err != nil {
		if isUniqueViolation(err) {
			return Server{}, ErrConflict
		}
		return Server{}, fmt.Errorf("servermgmt: create server: %w", err)
	}
	return server, nil
}

// ListServers returns all registered servers ordered by name.
func (s *Service) ListServers(ctx context.Context) ([]Server, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, group_id, description, agent_version, hostname, os, arch,
		       last_seen_at, created_at, updated_at
		FROM servers
		ORDER BY name COLLATE NOCASE
	`)
	if err != nil {
		return nil, fmt.Errorf("servermgmt: list servers: %w", err)
	}
	defer rows.Close()

	var servers []Server
	for rows.Next() {
		server, err := scanServer(rows)
		if err != nil {
			return nil, fmt.Errorf("servermgmt: scan server: %w", err)
		}
		servers = append(servers, server)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("servermgmt: iterate servers: %w", err)
	}
	return servers, nil
}

// GetServer returns a server by identifier.
func (s *Service) GetServer(ctx context.Context, id string) (Server, error) {
	server, err := scanServer(s.db.QueryRowContext(ctx, `
		SELECT id, name, group_id, description, agent_version, hostname, os, arch,
		       last_seen_at, created_at, updated_at
		FROM servers
		WHERE id = ?
	`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Server{}, ErrNotFound
	}
	if err != nil {
		return Server{}, fmt.Errorf("servermgmt: get server: %w", err)
	}
	return server, nil
}

// UpdateServer replaces a server's name, description, and group assignment.
func (s *Service) UpdateServer(ctx context.Context, id, name, description string, groupID *string) (Server, error) {
	if _, err := s.GetServer(ctx, id); err != nil {
		return Server{}, err
	}
	normalized, err := normalizeName(name)
	if err != nil {
		return Server{}, err
	}
	description, err = normalizeDescription(description)
	if err != nil {
		return Server{}, err
	}
	group, err := s.validGroupID(ctx, groupID)
	if err != nil {
		return Server{}, err
	}

	now := s.now().UTC()
	if _, err := s.db.ExecContext(ctx, `
		UPDATE servers
		SET name = ?, group_id = ?, description = ?, updated_at = ?
		WHERE id = ?
	`, normalized, nullableString(group), description, now.Unix(), id); err != nil {
		if isUniqueViolation(err) {
			return Server{}, ErrConflict
		}
		return Server{}, fmt.Errorf("servermgmt: update server: %w", err)
	}
	return s.GetServer(ctx, id)
}

// DeleteServer removes a server and cascades its enrollment tokens and
// credentials.
func (s *Service) DeleteServer(ctx context.Context, id string) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM servers WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("servermgmt: delete server: %w", err)
	}
	deleted, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("servermgmt: confirm server deletion: %w", err)
	}
	if deleted == 0 {
		return ErrNotFound
	}
	return nil
}

// CreateEnrollmentToken issues a one-time enrollment token for a server. The
// raw token is returned exactly once; only its hash is persisted.
func (s *Service) CreateEnrollmentToken(ctx context.Context, serverID, scope string) (string, EnrollmentToken, error) {
	if err := ValidateScope(scope); err != nil {
		return "", EnrollmentToken{}, err
	}
	if _, err := s.GetServer(ctx, serverID); err != nil {
		return "", EnrollmentToken{}, err
	}

	id, err := randomHex(16)
	if err != nil {
		return "", EnrollmentToken{}, fmt.Errorf("servermgmt: generate enrollment id: %w", err)
	}
	raw, err := randomToken()
	if err != nil {
		return "", EnrollmentToken{}, fmt.Errorf("servermgmt: generate enrollment token: %w", err)
	}

	now := s.now().UTC()
	token := EnrollmentToken{
		ID:        id,
		ServerID:  serverID,
		Scope:     strings.TrimSpace(scope),
		CreatedAt: now,
		ExpiresAt: now.Add(s.enrollmentTTL),
	}

	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO enrollment_tokens (id, server_id, token_hash, scope, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`, token.ID, token.ServerID, hashToken(raw), token.Scope, now.Unix(), token.ExpiresAt.Unix()); err != nil {
		return "", EnrollmentToken{}, fmt.Errorf("servermgmt: create enrollment token: %w", err)
	}
	return raw, token, nil
}

// RedeemEnrollment consumes a one-time token and issues a scoped credential.
// Expired, already-used, and unknown tokens return the same generic error.
func (s *Service) RedeemEnrollment(ctx context.Context, rawToken string) (Redemption, error) {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return Redemption{}, ErrEnrollmentInvalid
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Redemption{}, fmt.Errorf("servermgmt: begin enrollment: %w", err)
	}
	defer tx.Rollback()

	var (
		token     EnrollmentToken
		createdAt int64
		expiresAt int64
		usedAt    sql.NullInt64
	)
	err = tx.QueryRowContext(ctx, `
		SELECT id, server_id, scope, created_at, expires_at, used_at
		FROM enrollment_tokens
		WHERE token_hash = ?
	`, hashToken(rawToken)).Scan(
		&token.ID, &token.ServerID, &token.Scope, &createdAt, &expiresAt, &usedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Redemption{}, ErrEnrollmentInvalid
	}
	if err != nil {
		return Redemption{}, fmt.Errorf("servermgmt: look up enrollment token: %w", err)
	}

	now := s.now().UTC()
	token.CreatedAt = time.Unix(createdAt, 0).UTC()
	token.ExpiresAt = time.Unix(expiresAt, 0).UTC()
	if usedAt.Valid || !token.ExpiresAt.After(now) {
		return Redemption{}, ErrEnrollmentInvalid
	}

	result, err := tx.ExecContext(ctx, `
		UPDATE enrollment_tokens
		SET used_at = ?
		WHERE id = ? AND used_at IS NULL
	`, now.Unix(), token.ID)
	if err != nil {
		return Redemption{}, fmt.Errorf("servermgmt: consume enrollment token: %w", err)
	}
	consumed, err := result.RowsAffected()
	if err != nil {
		return Redemption{}, fmt.Errorf("servermgmt: confirm enrollment consumption: %w", err)
	}
	if consumed == 0 {
		return Redemption{}, ErrEnrollmentInvalid
	}

	server, err := scanServer(tx.QueryRowContext(ctx, `
		SELECT id, name, group_id, description, agent_version, hostname, os, arch,
		       last_seen_at, created_at, updated_at
		FROM servers
		WHERE id = ?
	`, token.ServerID))
	if errors.Is(err, sql.ErrNoRows) {
		return Redemption{}, ErrEnrollmentInvalid
	}
	if err != nil {
		return Redemption{}, fmt.Errorf("servermgmt: load enrolled server: %w", err)
	}

	credential, secret, err := insertCredential(ctx, tx, token.ServerID, token.Scope, now)
	if err != nil {
		return Redemption{}, err
	}

	if err := tx.Commit(); err != nil {
		return Redemption{}, fmt.Errorf("servermgmt: commit enrollment: %w", err)
	}
	return Redemption{Server: server, Credential: credential, CredentialSecret: secret}, nil
}

// IssueCredential issues a new scoped credential for a server. The raw secret
// is returned exactly once; only its hash is persisted.
func (s *Service) IssueCredential(ctx context.Context, serverID, scope string) (string, Credential, error) {
	if err := ValidateScope(scope); err != nil {
		return "", Credential{}, err
	}
	if _, err := s.GetServer(ctx, serverID); err != nil {
		return "", Credential{}, err
	}

	credential, secret, err := insertCredential(ctx, s.db, serverID, strings.TrimSpace(scope), s.now().UTC())
	if err != nil {
		return "", Credential{}, err
	}
	return secret, credential, nil
}

// ListCredentials returns credential metadata for a server. Raw secrets are
// never returned.
func (s *Service) ListCredentials(ctx context.Context, serverID string) ([]Credential, error) {
	if _, err := s.GetServer(ctx, serverID); err != nil {
		return nil, err
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT id, server_id, scope, created_at, revoked_at, replaced_by
		FROM server_credentials
		WHERE server_id = ?
		ORDER BY created_at, id
	`, serverID)
	if err != nil {
		return nil, fmt.Errorf("servermgmt: list credentials: %w", err)
	}
	defer rows.Close()

	var credentials []Credential
	for rows.Next() {
		credential, err := scanCredential(rows)
		if err != nil {
			return nil, fmt.Errorf("servermgmt: scan credential: %w", err)
		}
		credentials = append(credentials, credential)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("servermgmt: iterate credentials: %w", err)
	}
	return credentials, nil
}

// AuthenticateCredential validates a bearer credential secret and returns the
// server it is bound to. Unknown, revoked, or missing credentials all return
// ErrInvalidCredential so callers cannot distinguish them.
func (s *Service) AuthenticateCredential(ctx context.Context, secret string) (Server, error) {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return Server{}, ErrInvalidCredential
	}

	var serverID string
	err := s.db.QueryRowContext(ctx, `
		SELECT server_id
		FROM server_credentials
		WHERE credential_hash = ? AND revoked_at IS NULL
	`, hashToken(secret)).Scan(&serverID)
	if errors.Is(err, sql.ErrNoRows) {
		return Server{}, ErrInvalidCredential
	}
	if err != nil {
		return Server{}, fmt.Errorf("servermgmt: look up credential: %w", err)
	}

	server, err := s.GetServer(ctx, serverID)
	if err != nil {
		return Server{}, ErrInvalidCredential
	}
	return server, nil
}

// RecordHeartbeat records one heartbeat for a server and refreshes its agent
// metadata and last-seen time. A duplicate report_id is ignored idempotently,
// while the server's last_seen_at is still refreshed.
func (s *Service) RecordHeartbeat(ctx context.Context, serverID, reportID, agentVersion, hostname, os, arch string) error {
	if strings.TrimSpace(serverID) == "" || strings.TrimSpace(reportID) == "" {
		return ErrInvalidInput
	}
	if _, err := s.GetServer(ctx, serverID); err != nil {
		return err
	}

	id, err := randomHex(16)
	if err != nil {
		return fmt.Errorf("servermgmt: generate heartbeat id: %w", err)
	}
	now := s.now().UTC()

	// INSERT OR IGNORE makes duplicate report_ids idempotent: the heartbeat
	// row is recorded once, but the server is still refreshed below.
	if _, err := s.db.ExecContext(ctx, `
		INSERT OR IGNORE INTO server_heartbeats (id, server_id, report_id, agent_version, hostname, os, arch, received_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, id, serverID, reportID, agentVersion, hostname, os, arch, now.Unix()); err != nil {
		return fmt.Errorf("servermgmt: record heartbeat: %w", err)
	}

	if _, err := s.db.ExecContext(ctx, `
		UPDATE servers
		SET agent_version = ?, hostname = ?, os = ?, arch = ?, last_seen_at = ?, updated_at = ?
		WHERE id = ?
	`, agentVersion, hostname, os, arch, now.Unix(), now.Unix(), serverID); err != nil {
		return fmt.Errorf("servermgmt: refresh server metadata: %w", err)
	}
	return nil
}

// RotateCredential revokes an active credential and issues a replacement with
// the same scope. The old credential is revoked atomically.
func (s *Service) RotateCredential(ctx context.Context, credentialID string) (string, Credential, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", Credential{}, fmt.Errorf("servermgmt: begin rotation: %w", err)
	}
	defer tx.Rollback()

	var (
		old        Credential
		createdAt  int64
		revokedAt  sql.NullInt64
		replacedBy sql.NullString
	)
	err = tx.QueryRowContext(ctx, `
		SELECT id, server_id, scope, created_at, revoked_at, replaced_by
		FROM server_credentials
		WHERE id = ?
	`, credentialID).Scan(
		&old.ID, &old.ServerID, &old.Scope, &createdAt, &revokedAt, &replacedBy,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return "", Credential{}, ErrNotFound
	}
	if err != nil {
		return "", Credential{}, fmt.Errorf("servermgmt: look up credential: %w", err)
	}
	if revokedAt.Valid {
		return "", Credential{}, ErrCredentialRevoked
	}

	now := s.now().UTC()
	replacement, secret, err := insertCredential(ctx, tx, old.ServerID, old.Scope, now)
	if err != nil {
		return "", Credential{}, err
	}

	result, err := tx.ExecContext(ctx, `
		UPDATE server_credentials
		SET revoked_at = ?, replaced_by = ?
		WHERE id = ? AND revoked_at IS NULL
	`, now.Unix(), replacement.ID, old.ID)
	if err != nil {
		return "", Credential{}, fmt.Errorf("servermgmt: revoke rotated credential: %w", err)
	}
	updated, err := result.RowsAffected()
	if err != nil {
		return "", Credential{}, fmt.Errorf("servermgmt: confirm rotation: %w", err)
	}
	if updated == 0 {
		return "", Credential{}, ErrCredentialRevoked
	}

	if err := tx.Commit(); err != nil {
		return "", Credential{}, fmt.Errorf("servermgmt: commit rotation: %w", err)
	}
	return secret, replacement, nil
}

// RevokeCredential revokes a credential. Revoking an already-revoked
// credential is idempotent.
func (s *Service) RevokeCredential(ctx context.Context, credentialID string) error {
	now := s.now().UTC()
	result, err := s.db.ExecContext(ctx, `
		UPDATE server_credentials
		SET revoked_at = ?
		WHERE id = ? AND revoked_at IS NULL
	`, now.Unix(), credentialID)
	if err != nil {
		return fmt.Errorf("servermgmt: revoke credential: %w", err)
	}
	updated, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("servermgmt: confirm credential revocation: %w", err)
	}
	if updated > 0 {
		return nil
	}

	var exists int
	err = s.db.QueryRowContext(ctx, `SELECT 1 FROM server_credentials WHERE id = ?`, credentialID).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("servermgmt: check credential existence: %w", err)
	}
	return nil
}

// PurgeExpiredEnrollmentTokens removes enrollment tokens whose lifetime has
// elapsed. Unused tokens are removed; used tokens are removed with them.
func (s *Service) PurgeExpiredEnrollmentTokens(ctx context.Context) (int64, error) {
	result, err := s.db.ExecContext(ctx, `DELETE FROM enrollment_tokens WHERE expires_at <= ?`, s.now().UTC().Unix())
	if err != nil {
		return 0, fmt.Errorf("servermgmt: purge enrollment tokens: %w", err)
	}
	removed, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("servermgmt: count purged enrollment tokens: %w", err)
	}
	return removed, nil
}

func insertCredential(ctx context.Context, execer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, serverID, scope string, now time.Time) (Credential, string, error) {
	id, err := randomHex(16)
	if err != nil {
		return Credential{}, "", fmt.Errorf("servermgmt: generate credential id: %w", err)
	}
	raw, err := randomToken()
	if err != nil {
		return Credential{}, "", fmt.Errorf("servermgmt: generate credential secret: %w", err)
	}

	credential := Credential{
		ID:        id,
		ServerID:  serverID,
		Scope:     scope,
		CreatedAt: now,
	}
	if _, err := execer.ExecContext(ctx, `
		INSERT INTO server_credentials (id, server_id, credential_hash, scope, created_at)
		VALUES (?, ?, ?, ?, ?)
	`, credential.ID, credential.ServerID, hashToken(raw), credential.Scope, now.Unix()); err != nil {
		return Credential{}, "", fmt.Errorf("servermgmt: create credential: %w", err)
	}
	return credential, raw, nil
}

func (s *Service) validGroupID(ctx context.Context, groupID *string) (*string, error) {
	if groupID == nil {
		return nil, nil
	}
	id := strings.TrimSpace(*groupID)
	if id == "" {
		return nil, fmt.Errorf("%w: group id must not be empty", ErrInvalidInput)
	}
	if _, err := s.GetGroup(ctx, id); err != nil {
		return nil, err
	}
	return &id, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanGroup(scanner rowScanner) (Group, error) {
	var (
		group                Group
		createdAt, updatedAt int64
	)
	if err := scanner.Scan(&group.ID, &group.Name, &group.Description, &createdAt, &updatedAt); err != nil {
		return Group{}, err
	}
	group.CreatedAt = time.Unix(createdAt, 0).UTC()
	group.UpdatedAt = time.Unix(updatedAt, 0).UTC()
	return group, nil
}

func scanServer(scanner rowScanner) (Server, error) {
	var (
		server               Server
		groupID              sql.NullString
		agentVersion         sql.NullString
		hostname             sql.NullString
		os                   sql.NullString
		arch                 sql.NullString
		lastSeenAt           sql.NullInt64
		createdAt, updatedAt int64
	)
	if err := scanner.Scan(&server.ID, &server.Name, &groupID, &server.Description,
		&agentVersion, &hostname, &os, &arch, &lastSeenAt, &createdAt, &updatedAt,
	); err != nil {
		return Server{}, err
	}
	if groupID.Valid {
		server.GroupID = &groupID.String
	}
	server.AgentVersion = agentVersion.String
	server.Hostname = hostname.String
	server.OS = os.String
	server.Arch = arch.String
	if lastSeenAt.Valid {
		seen := time.Unix(lastSeenAt.Int64, 0).UTC()
		server.LastSeenAt = &seen
	}
	server.CreatedAt = time.Unix(createdAt, 0).UTC()
	server.UpdatedAt = time.Unix(updatedAt, 0).UTC()
	return server, nil
}

func scanCredential(scanner rowScanner) (Credential, error) {
	var (
		credential Credential
		createdAt  int64
		revokedAt  sql.NullInt64
		replacedBy sql.NullString
	)
	if err := scanner.Scan(&credential.ID, &credential.ServerID, &credential.Scope, &createdAt, &revokedAt, &replacedBy); err != nil {
		return Credential{}, err
	}
	credential.CreatedAt = time.Unix(createdAt, 0).UTC()
	if revokedAt.Valid {
		revoked := time.Unix(revokedAt.Int64, 0).UTC()
		credential.RevokedAt = &revoked
	}
	if replacedBy.Valid {
		credential.ReplacedBy = &replacedBy.String
	}
	return credential, nil
}

func normalizeName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", fmt.Errorf("%w: name must not be empty", ErrInvalidInput)
	}
	if utf8.RuneCountInString(name) > maxNameLength {
		return "", fmt.Errorf("%w: name must be at most %d characters", ErrInvalidInput, maxNameLength)
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return "", fmt.Errorf("%w: name must not contain control characters", ErrInvalidInput)
		}
	}
	return name, nil
}

func normalizeDescription(raw string) (string, error) {
	description := strings.TrimSpace(raw)
	if utf8.RuneCountInString(description) > maxDescriptionLength {
		return "", fmt.Errorf("%w: description must be at most %d characters", ErrInvalidInput, maxDescriptionLength)
	}
	for _, r := range description {
		if unicode.IsControl(r) {
			return "", fmt.Errorf("%w: description must not contain control characters", ErrInvalidInput)
		}
	}
	return description, nil
}

func nullableString(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func randomHex(bytes int) (string, error) {
	raw := make([]byte, bytes)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw), nil
}

func randomToken() (string, error) {
	raw := make([]byte, tokenSize)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func isUniqueViolation(err error) bool {
	return strings.Contains(strings.ToLower(err.Error()), "unique constraint failed")
}
