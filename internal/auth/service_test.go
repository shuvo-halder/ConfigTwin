package auth

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"configtwin/internal/database"
)

// testParams uses the cheapest permitted Argon2id settings so unit tests stay
// fast while still exercising the real hashing and verification code.
var testParams = PasswordParams{Memory: 8 * 1024, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32}

func testPasswordParams() PasswordParams { return testParams }

func newTestService(t *testing.T) (*Service, *database.DB) {
	t.Helper()

	db, err := database.Open(context.Background(), filepath.Join(t.TempDir(), "auth.db"))
	if err != nil {
		t.Fatalf("database.Open() error = %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("database.Close() error = %v", err)
		}
	})

	service, err := NewService(db.SQL(), testParams, 12*time.Hour)
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	return service, db
}

func TestNormalizeEmail(t *testing.T) {
	valid := map[string]string{
		"Admin@Example.com":     "admin@example.com",
		"  admin@example.com  ": "admin@example.com",
		"ops+alert@example.org": "ops+alert@example.org",
		"admin@localhost":       "admin@localhost",
	}
	for input, want := range valid {
		got, err := NormalizeEmail(input)
		if err != nil {
			t.Errorf("NormalizeEmail(%q) error = %v", input, err)
			continue
		}
		if got != want {
			t.Errorf("NormalizeEmail(%q) = %q, want %q", input, got, want)
		}
	}

	invalid := []string{
		"",
		"   ",
		"not-an-email",
		"@example.com",
		"admin@",
		"admin @example.com",
		"Admin <admin@example.com>",
		strings.Repeat("a", maxEmailLength) + "@example.com",
	}
	for _, input := range invalid {
		if _, err := NormalizeEmail(input); !errors.Is(err, ErrInvalidEmail) {
			t.Errorf("NormalizeEmail(%q) error = %v, want ErrInvalidEmail", input, err)
		}
	}
}

func TestCreateInitialAdmin(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()

	user, err := service.CreateInitialAdmin(ctx, "Admin@Example.com", "correct horse battery staple")
	if err != nil {
		t.Fatalf("CreateInitialAdmin() error = %v", err)
	}
	if user.Email != "admin@example.com" {
		t.Errorf("Email = %q, want normalized address", user.Email)
	}
	if user.Role != RoleAdmin {
		t.Errorf("Role = %q, want %q", user.Role, RoleAdmin)
	}
	if len(user.ID) != 32 {
		t.Errorf("ID = %q, want 32 hex characters", user.ID)
	}

	var storedHash, storedEmail string
	if err := db.SQL().QueryRow(`SELECT email, password_hash FROM users WHERE id = ?`, user.ID).
		Scan(&storedEmail, &storedHash); err != nil {
		t.Fatal(err)
	}
	if storedEmail != "admin@example.com" {
		t.Errorf("stored email = %q", storedEmail)
	}
	if storedHash == "correct horse battery staple" || strings.Contains(storedHash, "correct horse battery staple") {
		t.Error("stored password hash contains the plaintext password")
	}

	if _, err := service.CreateInitialAdmin(ctx, "second@example.com", "correct horse battery staple"); !errors.Is(err, ErrAdminExists) {
		t.Fatalf("second CreateInitialAdmin() error = %v, want ErrAdminExists", err)
	}
}

func TestCreateInitialAdminRejectsInvalidInput(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()

	tests := []struct {
		name     string
		email    string
		password string
		want     error
	}{
		{"invalid email", "not-an-email", "correct horse battery staple", ErrInvalidEmail},
		{"short password", "admin@example.com", "short", ErrWeakPassword},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := service.CreateInitialAdmin(ctx, test.email, test.password); !errors.Is(err, test.want) {
				t.Fatalf("CreateInitialAdmin() error = %v, want %v", err, test.want)
			}
		})
	}

	var count int
	if err := db.SQL().QueryRow(`SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Errorf("users rows = %d, want 0 after rejected bootstrap", count)
	}
}

func TestCreateInitialAdminIsAtomic(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()

	const attempts = 4
	var wg sync.WaitGroup
	results := make(chan error, attempts)
	for i := 0; i < attempts; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			_, err := service.CreateInitialAdmin(ctx, "admin@example.com", "correct horse battery staple")
			results <- err
		}(i)
	}
	wg.Wait()
	close(results)

	created := 0
	for err := range results {
		switch {
		case err == nil:
			created++
		case errors.Is(err, ErrAdminExists):
		default:
			t.Errorf("unexpected bootstrap error: %v", err)
		}
	}
	if created != 1 {
		t.Errorf("successful bootstraps = %d, want exactly 1", created)
	}

	var count int
	if err := db.SQL().QueryRow(`SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("users rows = %d, want 1", count)
	}
}

func TestAuthenticate(t *testing.T) {
	service, _ := newTestService(t)
	ctx := context.Background()
	const password = "correct horse battery staple"

	if _, err := service.CreateInitialAdmin(ctx, "admin@example.com", password); err != nil {
		t.Fatal(err)
	}

	user, err := service.Authenticate(ctx, "ADMIN@example.com", password)
	if err != nil {
		t.Fatalf("Authenticate() error = %v", err)
	}
	if user.Email != "admin@example.com" {
		t.Errorf("Email = %q", user.Email)
	}

	for _, test := range []struct {
		name     string
		email    string
		password string
	}{
		{"wrong password", "admin@example.com", "wrong password value"},
		{"unknown user", "nobody@example.com", password},
		{"invalid email", "not-an-email", password},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := service.Authenticate(ctx, test.email, test.password); !errors.Is(err, ErrInvalidCredentials) {
				t.Fatalf("Authenticate() error = %v, want ErrInvalidCredentials", err)
			}
		})
	}
}

func TestUserByID(t *testing.T) {
	service, _ := newTestService(t)
	ctx := context.Background()

	created, err := service.CreateInitialAdmin(ctx, "admin@example.com", "correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}

	found, err := service.UserByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("UserByID() error = %v", err)
	}
	if found.Email != created.Email || found.Role != created.Role {
		t.Errorf("UserByID() = %+v, want %+v", found, created)
	}

	if _, err := service.UserByID(ctx, "missing"); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("UserByID(missing) error = %v, want ErrUnauthenticated", err)
	}
}

func TestSessionLifecycle(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }

	user, err := service.CreateInitialAdmin(ctx, "admin@example.com", "correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}

	token, session, err := service.CreateSession(ctx, user.ID)
	if err != nil {
		t.Fatalf("CreateSession() error = %v", err)
	}
	if len(token) < 40 {
		t.Errorf("session token length = %d, want an opaque token", len(token))
	}
	if session.TokenHash == token {
		t.Error("session token was stored without hashing")
	}
	if !session.ExpiresAt.Equal(now.Add(service.SessionTTL())) {
		t.Errorf("ExpiresAt = %v", session.ExpiresAt)
	}

	var storedToken string
	if err := db.SQL().QueryRow(`SELECT token_hash FROM sessions WHERE user_id = ?`, user.ID).Scan(&storedToken); err != nil {
		t.Fatal(err)
	}
	if storedToken == token {
		t.Error("raw session token is present in the database")
	}

	foundUser, foundSession, err := service.LookupSession(ctx, token)
	if err != nil {
		t.Fatalf("LookupSession() error = %v", err)
	}
	if foundUser.ID != user.ID || foundSession.TokenHash != session.TokenHash {
		t.Errorf("LookupSession() returned unexpected values")
	}

	for _, invalid := range []string{"", "not-a-session"} {
		if _, _, err := service.LookupSession(ctx, invalid); !errors.Is(err, ErrUnauthenticated) {
			t.Errorf("LookupSession(%q) error = %v, want ErrUnauthenticated", invalid, err)
		}
	}

	if err := service.RevokeSession(ctx, token); err != nil {
		t.Fatalf("RevokeSession() error = %v", err)
	}
	if _, _, err := service.LookupSession(ctx, token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("LookupSession() after revoke error = %v, want ErrUnauthenticated", err)
	}
	if err := service.RevokeSession(ctx, token); err != nil {
		t.Fatalf("second RevokeSession() error = %v", err)
	}
}

func TestSessionExpiryAndPurge(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }

	user, err := service.CreateInitialAdmin(ctx, "admin@example.com", "correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	token, _, err := service.CreateSession(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}

	now = now.Add(service.SessionTTL() + time.Second)
	if _, _, err := service.LookupSession(ctx, token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("LookupSession() after expiry error = %v, want ErrUnauthenticated", err)
	}

	var count int
	if err := db.SQL().QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Errorf("sessions rows = %d, want expired session removed", count)
	}

	if _, _, err := service.CreateSession(ctx, user.ID); err != nil {
		t.Fatal(err)
	}
	now = now.Add(service.SessionTTL() + time.Second)
	removed, err := service.PurgeExpiredSessions(ctx)
	if err != nil {
		t.Fatalf("PurgeExpiredSessions() error = %v", err)
	}
	if removed != 1 {
		t.Errorf("PurgeExpiredSessions() removed = %d, want 1", removed)
	}
}

func TestSessionUnknownUserRejectedByForeignKey(t *testing.T) {
	service, _ := newTestService(t)
	if _, _, err := service.CreateSession(context.Background(), "missing-user"); err == nil {
		t.Fatal("CreateSession() with unknown user returned no error")
	}
}

func TestNewServiceValidation(t *testing.T) {
	service, db := newTestService(t)
	_ = service

	if _, err := NewService(nil, testParams, time.Hour); err == nil {
		t.Error("NewService(nil) returned no error")
	}
	if _, err := NewService(db.SQL(), testParams, 0); err == nil {
		t.Error("NewService() with zero TTL returned no error")
	}
	if _, err := NewService(db.SQL(), PasswordParams{Iterations: 0, SaltLength: 16, KeyLength: 32}, time.Hour); err == nil {
		t.Error("NewService() with invalid params returned no error")
	}
}
