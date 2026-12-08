package servermgmt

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

func newTestService(t *testing.T) (*Service, *database.DB) {
	t.Helper()

	db, err := database.Open(context.Background(), filepath.Join(t.TempDir(), "servers.db"))
	if err != nil {
		t.Fatalf("database.Open() error = %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("database.Close() error = %v", err)
		}
	})

	service, err := NewService(db.SQL(), 15*time.Minute)
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	return service, db
}

func mustCreateGroup(t *testing.T, service *Service, name string) Group {
	t.Helper()
	group, err := service.CreateGroup(context.Background(), name, "")
	if err != nil {
		t.Fatalf("CreateGroup() error = %v", err)
	}
	return group
}

func mustCreateServer(t *testing.T, service *Service, name string, groupID *string) Server {
	t.Helper()
	server, err := service.CreateServer(context.Background(), name, "", groupID)
	if err != nil {
		t.Fatalf("CreateServer() error = %v", err)
	}
	return server
}

func TestGroupLifecycle(t *testing.T) {
	service, _ := newTestService(t)
	ctx := context.Background()

	group, err := service.CreateGroup(ctx, "  Web Servers  ", "production web tier")
	if err != nil {
		t.Fatalf("CreateGroup() error = %v", err)
	}
	if group.Name != "Web Servers" || group.Description != "production web tier" {
		t.Errorf("group = %+v", group)
	}
	if len(group.ID) != 32 {
		t.Errorf("group ID = %q, want 32 hex characters", group.ID)
	}
	if group.CreatedAt.IsZero() || group.UpdatedAt.IsZero() {
		t.Error("group timestamps are zero")
	}

	if _, err := service.CreateGroup(ctx, "web servers", ""); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate CreateGroup() error = %v, want ErrConflict", err)
	}

	groups, err := service.ListGroups(ctx)
	if err != nil {
		t.Fatalf("ListGroups() error = %v", err)
	}
	if len(groups) != 1 || groups[0].ID != group.ID {
		t.Errorf("ListGroups() = %+v", groups)
	}

	found, err := service.GetGroup(ctx, group.ID)
	if err != nil {
		t.Fatalf("GetGroup() error = %v", err)
	}
	if found.Name != group.Name {
		t.Errorf("GetGroup() = %+v", found)
	}

	updated, err := service.UpdateGroup(ctx, group.ID, "Web Tier", "updated")
	if err != nil {
		t.Fatalf("UpdateGroup() error = %v", err)
	}
	if updated.Name != "Web Tier" || updated.Description != "updated" {
		t.Errorf("UpdateGroup() = %+v", updated)
	}

	other := mustCreateGroup(t, service, "Database")
	if _, err := service.UpdateGroup(ctx, group.ID, other.Name, ""); !errors.Is(err, ErrConflict) {
		t.Fatalf("case-insensitive duplicate UpdateGroup() error = %v, want ErrConflict", err)
	}

	if _, err := service.CreateGroup(ctx, "   ", ""); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("CreateGroup(empty) error = %v, want ErrInvalidInput", err)
	}
	if _, err := service.CreateGroup(ctx, "bad\nname", ""); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("CreateGroup(control) error = %v, want ErrInvalidInput", err)
	}

	if err := service.DeleteGroup(ctx, group.ID); err != nil {
		t.Fatalf("DeleteGroup() error = %v", err)
	}
	if _, err := service.GetGroup(ctx, group.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetGroup() after delete error = %v, want ErrNotFound", err)
	}
	if err := service.DeleteGroup(ctx, group.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second DeleteGroup() error = %v, want ErrNotFound", err)
	}
}

func TestDeleteGroupUngroupsServers(t *testing.T) {
	service, _ := newTestService(t)
	ctx := context.Background()

	group := mustCreateGroup(t, service, "Web")
	server := mustCreateServer(t, service, "web-1", &group.ID)

	if err := service.DeleteGroup(ctx, group.ID); err != nil {
		t.Fatal(err)
	}

	found, err := service.GetServer(ctx, server.ID)
	if err != nil {
		t.Fatal(err)
	}
	if found.GroupID != nil {
		t.Errorf("server group_id = %v, want nil after group deletion", *found.GroupID)
	}
}

func TestServerLifecycle(t *testing.T) {
	service, _ := newTestService(t)
	ctx := context.Background()

	group := mustCreateGroup(t, service, "Web")
	server, err := service.CreateServer(ctx, "  web-1  ", "primary", &group.ID)
	if err != nil {
		t.Fatalf("CreateServer() error = %v", err)
	}
	if server.Name != "web-1" || server.Description != "primary" || server.GroupID == nil || *server.GroupID != group.ID {
		t.Errorf("server = %+v", server)
	}
	if len(server.ID) != 32 {
		t.Errorf("server ID = %q, want 32 hex characters", server.ID)
	}

	if _, err := service.CreateServer(ctx, "WEB-1", "", nil); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate CreateServer() error = %v, want ErrConflict", err)
	}
	missing := "missing-group"
	if _, err := service.CreateServer(ctx, "web-2", "", &missing); !errors.Is(err, ErrNotFound) {
		t.Fatalf("CreateServer() with unknown group error = %v, want ErrNotFound", err)
	}

	servers, err := service.ListServers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(servers) != 1 || servers[0].ID != server.ID {
		t.Errorf("ListServers() = %+v", servers)
	}

	updated, err := service.UpdateServer(ctx, server.ID, "web-1", "updated", nil)
	if err != nil {
		t.Fatalf("UpdateServer() error = %v", err)
	}
	if updated.GroupID != nil {
		t.Errorf("UpdateServer() group_id = %v, want nil", *updated.GroupID)
	}

	if _, err := service.UpdateServer(ctx, server.ID, "web-1", "", &group.ID); err != nil {
		t.Fatal(err)
	}

	if err := service.DeleteServer(ctx, server.ID); err != nil {
		t.Fatalf("DeleteServer() error = %v", err)
	}
	if _, err := service.GetServer(ctx, server.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetServer() after delete error = %v, want ErrNotFound", err)
	}
	if err := service.DeleteServer(ctx, server.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second DeleteServer() error = %v, want ErrNotFound", err)
	}
}

func TestDeleteServerCascadesCredentialsAndTokens(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()

	server := mustCreateServer(t, service, "web-1", nil)
	if _, _, err := service.CreateEnrollmentToken(ctx, server.ID, ScopeConfigRead); err != nil {
		t.Fatal(err)
	}
	if _, _, err := service.IssueCredential(ctx, server.ID, ScopeConfigWrite); err != nil {
		t.Fatal(err)
	}

	if err := service.DeleteServer(ctx, server.ID); err != nil {
		t.Fatal(err)
	}

	for _, table := range []string{"enrollment_tokens", "server_credentials"} {
		var count int
		if err := db.SQL().QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Errorf("%s rows = %d after server deletion, want 0", table, count)
		}
	}
}

func TestEnrollmentTokenSingleUseAndStorage(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }

	server := mustCreateServer(t, service, "web-1", nil)
	raw, token, err := service.CreateEnrollmentToken(ctx, server.ID, ScopeConfigRead)
	if err != nil {
		t.Fatalf("CreateEnrollmentToken() error = %v", err)
	}
	if len(raw) < 40 {
		t.Errorf("raw enrollment token length = %d, want opaque token", len(raw))
	}
	if token.Scope != ScopeConfigRead || !token.ExpiresAt.Equal(now.Add(service.EnrollmentTTL())) {
		t.Errorf("token = %+v", token)
	}

	var storedHash string
	if err := db.SQL().QueryRow(`SELECT token_hash FROM enrollment_tokens WHERE id = ?`, token.ID).
		Scan(&storedHash); err != nil {
		t.Fatal(err)
	}
	if storedHash == raw || strings.Contains(storedHash, raw) {
		t.Error("raw enrollment token is stored in the database")
	}

	redemption, err := service.RedeemEnrollment(ctx, raw)
	if err != nil {
		t.Fatalf("RedeemEnrollment() error = %v", err)
	}
	if redemption.Server.ID != server.ID {
		t.Errorf("redeemed server = %+v", redemption.Server)
	}
	if redemption.Credential.Scope != ScopeConfigRead {
		t.Errorf("credential scope = %q", redemption.Credential.Scope)
	}
	if redemption.CredentialSecret == "" || redemption.CredentialSecret == raw {
		t.Error("credential secret was not issued correctly")
	}

	var storedCredential string
	if err := db.SQL().QueryRow(`SELECT credential_hash FROM server_credentials WHERE id = ?`, redemption.Credential.ID).
		Scan(&storedCredential); err != nil {
		t.Fatal(err)
	}
	if storedCredential == redemption.CredentialSecret {
		t.Error("raw credential secret is stored in the database")
	}

	if _, err := service.RedeemEnrollment(ctx, raw); !errors.Is(err, ErrEnrollmentInvalid) {
		t.Fatalf("second RedeemEnrollment() error = %v, want ErrEnrollmentInvalid", err)
	}
}

func TestEnrollmentExpiryAndPurge(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }

	server := mustCreateServer(t, service, "web-1", nil)
	raw, _, err := service.CreateEnrollmentToken(ctx, server.ID, ScopeConfigRead)
	if err != nil {
		t.Fatal(err)
	}

	now = now.Add(service.EnrollmentTTL() + time.Second)
	if _, err := service.RedeemEnrollment(ctx, raw); !errors.Is(err, ErrEnrollmentInvalid) {
		t.Fatalf("RedeemEnrollment() after expiry error = %v, want ErrEnrollmentInvalid", err)
	}

	removed, err := service.PurgeExpiredEnrollmentTokens(ctx)
	if err != nil {
		t.Fatalf("PurgeExpiredEnrollmentTokens() error = %v", err)
	}
	if removed != 1 {
		t.Errorf("PurgeExpiredEnrollmentTokens() removed = %d, want 1", removed)
	}

	var count int
	if err := db.SQL().QueryRow(`SELECT COUNT(*) FROM enrollment_tokens`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Errorf("enrollment_tokens rows = %d, want 0", count)
	}
}

func TestEnrollmentRejectsInvalidInput(t *testing.T) {
	service, _ := newTestService(t)
	ctx := context.Background()
	server := mustCreateServer(t, service, "web-1", nil)

	if _, _, err := service.CreateEnrollmentToken(ctx, server.ID, "admin"); !errors.Is(err, ErrInvalidScope) {
		t.Errorf("CreateEnrollmentToken(invalid scope) error = %v, want ErrInvalidScope", err)
	}
	if _, _, err := service.CreateEnrollmentToken(ctx, "missing", ScopeConfigRead); !errors.Is(err, ErrNotFound) {
		t.Errorf("CreateEnrollmentToken(missing server) error = %v, want ErrNotFound", err)
	}
	for _, token := range []string{"", "   ", "not-a-token"} {
		if _, err := service.RedeemEnrollment(ctx, token); !errors.Is(err, ErrEnrollmentInvalid) {
			t.Errorf("RedeemEnrollment(%q) error = %v, want ErrEnrollmentInvalid", token, err)
		}
	}
}

func TestEnrollmentRedeemIsSingleUseUnderConcurrency(t *testing.T) {
	service, _ := newTestService(t)
	ctx := context.Background()
	server := mustCreateServer(t, service, "web-1", nil)
	raw, _, err := service.CreateEnrollmentToken(ctx, server.ID, ScopeConfigRead)
	if err != nil {
		t.Fatal(err)
	}

	const attempts = 4
	var wg sync.WaitGroup
	results := make(chan error, attempts)
	for i := 0; i < attempts; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := service.RedeemEnrollment(ctx, raw)
			results <- err
		}()
	}
	wg.Wait()
	close(results)

	successes := 0
	for err := range results {
		switch {
		case err == nil:
			successes++
		case errors.Is(err, ErrEnrollmentInvalid):
		default:
			t.Errorf("unexpected redemption error: %v", err)
		}
	}
	if successes != 1 {
		t.Errorf("successful redemptions = %d, want exactly 1", successes)
	}
}

func TestCredentialLifecycle(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()

	server := mustCreateServer(t, service, "web-1", nil)
	readSecret, readCredential, err := service.IssueCredential(ctx, server.ID, ScopeConfigRead)
	if err != nil {
		t.Fatalf("IssueCredential() error = %v", err)
	}
	if readSecret == "" || readCredential.Scope != ScopeConfigRead {
		t.Errorf("issued credential = %+v", readCredential)
	}
	if _, _, err := service.IssueCredential(ctx, server.ID, ScopeConfigWrite); err != nil {
		t.Fatal(err)
	}

	credentials, err := service.ListCredentials(ctx, server.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(credentials) != 2 {
		t.Fatalf("ListCredentials() returned %d credentials, want 2", len(credentials))
	}

	rotatedSecret, rotated, err := service.RotateCredential(ctx, readCredential.ID)
	if err != nil {
		t.Fatalf("RotateCredential() error = %v", err)
	}
	if rotatedSecret == "" || rotatedSecret == readSecret {
		t.Error("rotation did not issue a new secret")
	}
	if rotated.Scope != readCredential.Scope || rotated.ID == readCredential.ID {
		t.Errorf("rotated credential = %+v", rotated)
	}

	credentials, err = service.ListCredentials(ctx, server.ID)
	if err != nil {
		t.Fatal(err)
	}
	var old Credential
	for _, credential := range credentials {
		if credential.ID == readCredential.ID {
			old = credential
		}
	}
	if old.RevokedAt == nil || old.ReplacedBy == nil || *old.ReplacedBy != rotated.ID {
		t.Errorf("old credential = %+v, want revoked and replaced", old)
	}

	if _, _, err := service.RotateCredential(ctx, readCredential.ID); !errors.Is(err, ErrCredentialRevoked) {
		t.Fatalf("RotateCredential(revoked) error = %v, want ErrCredentialRevoked", err)
	}

	if err := service.RevokeCredential(ctx, rotated.ID); err != nil {
		t.Fatalf("RevokeCredential() error = %v", err)
	}
	if err := service.RevokeCredential(ctx, rotated.ID); err != nil {
		t.Fatalf("second RevokeCredential() error = %v", err)
	}
	if _, _, err := service.RotateCredential(ctx, rotated.ID); !errors.Is(err, ErrCredentialRevoked) {
		t.Fatalf("RotateCredential(revoked) error = %v, want ErrCredentialRevoked", err)
	}
	if err := service.RevokeCredential(ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("RevokeCredential(missing) error = %v, want ErrNotFound", err)
	}

	for _, secret := range []string{readSecret, rotatedSecret} {
		var count int
		if err := db.SQL().QueryRow(
			`SELECT COUNT(*) FROM server_credentials WHERE credential_hash = ?`, secret,
		).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Error("raw credential secret is stored in the database")
		}
	}

	if _, _, err := service.IssueCredential(ctx, server.ID, "admin"); !errors.Is(err, ErrInvalidScope) {
		t.Errorf("IssueCredential(invalid scope) error = %v, want ErrInvalidScope", err)
	}
	if _, _, err := service.IssueCredential(ctx, "missing", ScopeConfigRead); !errors.Is(err, ErrNotFound) {
		t.Errorf("IssueCredential(missing server) error = %v, want ErrNotFound", err)
	}
	if _, err := service.ListCredentials(ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("ListCredentials(missing server) error = %v, want ErrNotFound", err)
	}
}

func TestNewServiceValidation(t *testing.T) {
	service, db := newTestService(t)
	_ = service

	if _, err := NewService(nil, time.Minute); err == nil {
		t.Error("NewService(nil) returned no error")
	}
	if _, err := NewService(db.SQL(), 0); err == nil {
		t.Error("NewService() with zero TTL returned no error")
	}
}

func TestAuthenticateCredential(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()

	server := mustCreateServer(t, service, "web-1", nil)
	secret, credential, err := service.IssueCredential(ctx, server.ID, ScopeConfigRead)
	if err != nil {
		t.Fatalf("IssueCredential() error = %v", err)
	}

	got, err := service.AuthenticateCredential(ctx, secret)
	if err != nil {
		t.Fatalf("AuthenticateCredential() error = %v", err)
	}
	if got.ID != server.ID {
		t.Errorf("authenticated server ID = %q, want %q", got.ID, server.ID)
	}

	for _, bad := range []string{"wrong-secret", "", "   "} {
		if _, err := service.AuthenticateCredential(ctx, bad); !errors.Is(err, ErrInvalidCredential) {
			t.Errorf("AuthenticateCredential(%q) error = %v, want ErrInvalidCredential", bad, err)
		}
	}

	// A revoked credential must not authenticate.
	if err := service.RevokeCredential(ctx, credential.ID); err != nil {
		t.Fatalf("RevokeCredential() error = %v", err)
	}
	if _, err := service.AuthenticateCredential(ctx, secret); !errors.Is(err, ErrInvalidCredential) {
		t.Errorf("AuthenticateCredential(revoked) error = %v, want ErrInvalidCredential", err)
	}

	// Raw secret must not be stored.
	var count int
	if err := db.SQL().QueryRowContext(ctx, `SELECT COUNT(*) FROM server_credentials WHERE credential_hash = ?`, secret).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Error("raw credential secret is stored in the database")
	}
}

func TestRecordHeartbeat(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()

	server := mustCreateServer(t, service, "web-1", nil)

	if err := service.RecordHeartbeat(ctx, server.ID, "report-1", "1.0.0", "host", "linux", "amd64"); err != nil {
		t.Fatalf("RecordHeartbeat() error = %v", err)
	}

	// Duplicate report_id is idempotent.
	if err := service.RecordHeartbeat(ctx, server.ID, "report-1", "1.0.0", "host", "linux", "amd64"); err != nil {
		t.Fatalf("second RecordHeartbeat() error = %v", err)
	}

	got, err := service.GetServer(ctx, server.ID)
	if err != nil {
		t.Fatalf("GetServer() error = %v", err)
	}
	if got.LastSeenAt == nil {
		t.Error("LastSeenAt was not set after heartbeat")
	}
	if got.AgentVersion != "1.0.0" || got.Hostname != "host" || got.OS != "linux" || got.Arch != "amd64" {
		t.Errorf("agent metadata = %+v", got)
	}

	var heartbeatCount int
	if err := db.SQL().QueryRowContext(ctx, `SELECT COUNT(*) FROM server_heartbeats WHERE report_id = ?`, "report-1").Scan(&heartbeatCount); err != nil {
		t.Fatal(err)
	}
	if heartbeatCount != 1 {
		t.Errorf("heartbeat rows = %d, want 1", heartbeatCount)
	}

	if err := service.RecordHeartbeat(ctx, "missing", "report-2", "1.0.0", "host", "linux", "amd64"); !errors.Is(err, ErrNotFound) {
		t.Errorf("RecordHeartbeat(missing server) error = %v, want ErrNotFound", err)
	}
	if err := service.RecordHeartbeat(ctx, "", "report-2", "1.0.0", "host", "linux", "amd64"); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("RecordHeartbeat(empty server) error = %v, want ErrInvalidInput", err)
	}
	if err := service.RecordHeartbeat(ctx, server.ID, "", "1.0.0", "host", "linux", "amd64"); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("RecordHeartbeat(empty report) error = %v, want ErrInvalidInput", err)
	}
}
