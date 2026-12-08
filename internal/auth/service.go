// Package auth implements administrator accounts, password hashing, and
// database-backed sessions.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
)

// Sentinel errors returned by the auth service. Callers should map these to
// generic client responses without exposing internal details.
var (
	ErrInvalidEmail       = errors.New("auth: invalid email address")
	ErrWeakPassword       = errors.New("auth: password does not meet policy")
	ErrAdminExists        = errors.New("auth: an administrator already exists")
	ErrInvalidCredentials = errors.New("auth: invalid credentials")
	ErrUnauthenticated    = errors.New("auth: session is missing or expired")
)

const (
	// RoleAdmin is the only role supported in Phase 01.
	RoleAdmin = "admin"

	maxEmailLength   = 254
	sessionTokenSize = 32
)

// User is an administrator account. Password hashes are never included in
// values returned to callers.
type User struct {
	ID        string
	Email     string
	Role      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Session is a server-side session record. The raw token is never persisted.
type Session struct {
	TokenHash string
	UserID    string
	CreatedAt time.Time
	ExpiresAt time.Time
}

// Service provides account and session operations backed by SQLite.
type Service struct {
	db         *sql.DB
	params     PasswordParams
	sessionTTL time.Duration
	now        func() time.Time
	dummyHash  string
}

// NewService validates its inputs and prepares an authentication service.
// A dummy password hash is generated once so that logins for unknown accounts
// perform comparable work to logins for known accounts.
func NewService(db *sql.DB, params PasswordParams, sessionTTL time.Duration) (*Service, error) {
	if db == nil {
		return nil, fmt.Errorf("auth: database handle is required")
	}
	if sessionTTL <= 0 {
		return nil, fmt.Errorf("auth: session TTL must be positive")
	}
	if err := validatePasswordParams(params); err != nil {
		return nil, err
	}

	dummyHash, err := HashPassword("configtwin-timing-equalizer", params)
	if err != nil {
		return nil, fmt.Errorf("auth: prepare dummy password hash: %w", err)
	}

	return &Service{
		db:         db,
		params:     params,
		sessionTTL: sessionTTL,
		now:        time.Now,
		dummyHash:  dummyHash,
	}, nil
}

// SessionTTL returns the configured absolute session lifetime.
func (s *Service) SessionTTL() time.Duration {
	return s.sessionTTL
}

// NormalizeEmail trims and lowercases an address and validates its shape.
func NormalizeEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	if email == "" || len(email) > maxEmailLength {
		return "", ErrInvalidEmail
	}
	if strings.ContainsAny(email, " \t\r\n") {
		return "", ErrInvalidEmail
	}

	address, err := mail.ParseAddress(email)
	if err != nil || address.Name != "" || address.Address != email {
		return "", ErrInvalidEmail
	}

	local, domain, found := strings.Cut(email, "@")
	if !found || local == "" || domain == "" {
		return "", ErrInvalidEmail
	}
	return email, nil
}

// CreateInitialAdmin creates the first administrator. It fails with
// ErrAdminExists once any user exists, so it cannot be used to add accounts
// after bootstrap.
func (s *Service) CreateInitialAdmin(ctx context.Context, email, password string) (User, error) {
	normalized, err := NormalizeEmail(email)
	if err != nil {
		return User{}, err
	}
	if err := ValidatePassword(password); err != nil {
		return User{}, err
	}

	hash, err := HashPassword(password, s.params)
	if err != nil {
		return User{}, err
	}

	id, err := randomHex(16)
	if err != nil {
		return User{}, fmt.Errorf("auth: generate user id: %w", err)
	}

	now := s.now().UTC()
	user := User{
		ID:        id,
		Email:     normalized,
		Role:      RoleAdmin,
		CreatedAt: now,
		UpdatedAt: now,
	}

	// The guarded INSERT is atomic: two concurrent bootstraps cannot both
	// create an administrator.
	result, err := s.db.ExecContext(ctx, `
		INSERT INTO users (id, email, password_hash, role, created_at, updated_at)
		SELECT ?, ?, ?, ?, ?, ?
		WHERE NOT EXISTS (SELECT 1 FROM users)
	`, user.ID, user.Email, hash, user.Role, now.Unix(), now.Unix())
	if err != nil {
		return User{}, fmt.Errorf("auth: create administrator: %w", err)
	}

	created, err := result.RowsAffected()
	if err != nil {
		return User{}, fmt.Errorf("auth: confirm administrator creation: %w", err)
	}
	if created == 0 {
		return User{}, ErrAdminExists
	}
	return user, nil
}

// Authenticate verifies an email and password pair. Unknown accounts and wrong
// passwords return the same ErrInvalidCredentials sentinel.
func (s *Service) Authenticate(ctx context.Context, email, password string) (User, error) {
	normalized, err := NormalizeEmail(email)
	if err != nil {
		_, _ = VerifyPassword(password, s.dummyHash)
		return User{}, ErrInvalidCredentials
	}

	var (
		user User
		hash string
		createdAt,
		updatedAt int64
	)
	err = s.db.QueryRowContext(ctx, `
		SELECT id, email, password_hash, role, created_at, updated_at
		FROM users
		WHERE email = ?
	`, normalized).Scan(
		&user.ID, &user.Email, &hash, &user.Role, &createdAt, &updatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		_, _ = VerifyPassword(password, s.dummyHash)
		return User{}, ErrInvalidCredentials
	}
	if err != nil {
		return User{}, fmt.Errorf("auth: look up user: %w", err)
	}

	ok, err := VerifyPassword(password, hash)
	if err != nil {
		return User{}, fmt.Errorf("auth: verify password: %w", err)
	}
	if !ok {
		return User{}, ErrInvalidCredentials
	}

	// Upgrade legacy PBKDF2 hashes (and old Argon2id parameters) only after a
	// successful verification, so a failed upgrade can never weaken the stored
	// credential. The password is already known-correct at this point.
	if needsRehash(hash, s.params) {
		upgraded, err := HashPassword(password, s.params)
		if err != nil {
			return User{}, fmt.Errorf("auth: upgrade password hash: %w", err)
		}
		now := s.now().UTC()
		if _, err := s.db.ExecContext(ctx, `
			UPDATE users SET password_hash = ?, updated_at = ? WHERE id = ?
		`, upgraded, now.Unix(), user.ID); err != nil {
			return User{}, fmt.Errorf("auth: store upgraded password hash: %w", err)
		}
		updatedAt = now.Unix()
	}

	user.CreatedAt = time.Unix(createdAt, 0).UTC()
	user.UpdatedAt = time.Unix(updatedAt, 0).UTC()
	return user, nil
}

// UserByID returns an account by identifier.
func (s *Service) UserByID(ctx context.Context, id string) (User, error) {
	var (
		user User
		createdAt,
		updatedAt int64
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT id, email, role, created_at, updated_at
		FROM users
		WHERE id = ?
	`, id).Scan(&user.ID, &user.Email, &user.Role, &createdAt, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrUnauthenticated
	}
	if err != nil {
		return User{}, fmt.Errorf("auth: look up user by id: %w", err)
	}
	user.CreatedAt = time.Unix(createdAt, 0).UTC()
	user.UpdatedAt = time.Unix(updatedAt, 0).UTC()
	return user, nil
}

// CreateSession issues a new opaque session token and records only its hash.
func (s *Service) CreateSession(ctx context.Context, userID string) (string, Session, error) {
	if strings.TrimSpace(userID) == "" {
		return "", Session{}, fmt.Errorf("auth: user id is required")
	}

	raw := make([]byte, sessionTokenSize)
	if _, err := rand.Read(raw); err != nil {
		return "", Session{}, fmt.Errorf("auth: generate session token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(raw)

	now := s.now().UTC()
	session := Session{
		TokenHash: hashToken(token),
		UserID:    userID,
		CreatedAt: now,
		ExpiresAt: now.Add(s.sessionTTL),
	}

	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO sessions (token_hash, user_id, created_at, expires_at)
		VALUES (?, ?, ?, ?)
	`, session.TokenHash, session.UserID, session.CreatedAt.Unix(), session.ExpiresAt.Unix()); err != nil {
		return "", Session{}, fmt.Errorf("auth: create session: %w", err)
	}
	return token, session, nil
}

// LookupSession resolves a raw session token to its account. Expired sessions
// are removed and treated as unauthenticated.
func (s *Service) LookupSession(ctx context.Context, token string) (User, Session, error) {
	if token == "" {
		return User{}, Session{}, ErrUnauthenticated
	}

	var (
		user           User
		session        Session
		userCreatedAt  int64
		userUpdatedAt  int64
		sessionCreated int64
		sessionExpires int64
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT s.token_hash, s.user_id, s.created_at, s.expires_at,
		       u.id, u.email, u.role, u.created_at, u.updated_at
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ?
	`, hashToken(token)).Scan(
		&session.TokenHash, &session.UserID, &sessionCreated, &sessionExpires,
		&user.ID, &user.Email, &user.Role, &userCreatedAt, &userUpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, Session{}, ErrUnauthenticated
	}
	if err != nil {
		return User{}, Session{}, fmt.Errorf("auth: look up session: %w", err)
	}

	session.CreatedAt = time.Unix(sessionCreated, 0).UTC()
	session.ExpiresAt = time.Unix(sessionExpires, 0).UTC()
	user.CreatedAt = time.Unix(userCreatedAt, 0).UTC()
	user.UpdatedAt = time.Unix(userUpdatedAt, 0).UTC()

	if !session.ExpiresAt.After(s.now().UTC()) {
		_, _ = s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, session.TokenHash)
		return User{}, Session{}, ErrUnauthenticated
	}
	return user, session, nil
}

// RevokeSession deletes a session by raw token. Missing sessions are ignored so
// logout is idempotent.
func (s *Service) RevokeSession(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, hashToken(token)); err != nil {
		return fmt.Errorf("auth: revoke session: %w", err)
	}
	return nil
}

// PurgeExpiredSessions removes sessions whose absolute lifetime has elapsed.
func (s *Service) PurgeExpiredSessions(ctx context.Context) (int64, error) {
	result, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, s.now().UTC().Unix())
	if err != nil {
		return 0, fmt.Errorf("auth: purge expired sessions: %w", err)
	}
	removed, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("auth: count purged sessions: %w", err)
	}
	return removed, nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func randomHex(bytes int) (string, error) {
	raw := make([]byte, bytes)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw), nil
}
