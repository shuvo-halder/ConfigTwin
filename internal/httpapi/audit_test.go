package httpapi_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func (f *fixture) auditActions(t *testing.T) []string {
	t.Helper()

	rows, err := f.db.SQL().Query(`SELECT action FROM audit_logs ORDER BY created_at, id`)
	if err != nil {
		t.Fatalf("query audit_logs: %v", err)
	}
	defer rows.Close()

	var actions []string
	for rows.Next() {
		var action string
		if err := rows.Scan(&action); err != nil {
			t.Fatalf("scan audit action: %v", err)
		}
		actions = append(actions, action)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate audit_logs: %v", err)
	}
	return actions
}

func TestAuditLogRecordsAdminActions(t *testing.T) {
	f := newFixture(t, fixtureOptions{})
	f.loginAdmin(t)

	status, _, body := f.requestJSON(t, http.MethodPost, "/api/v1/server-groups", map[string]string{
		"name": "web",
	}, "")
	if status != http.StatusCreated {
		t.Fatalf("create group status = %d, want 201: %s", status, body)
	}

	if status, _, body := f.requestJSON(t, http.MethodPost, "/api/v1/auth/logout", nil, f.server.URL); status != http.StatusNoContent {
		t.Fatalf("logout status = %d, want 204: %s", status, body)
	}

	actions := f.auditActions(t)
	for _, want := range []string{"auth.login", "server_group.create", "auth.logout"} {
		found := false
		for _, action := range actions {
			if action == want {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("audit actions %v missing %q", actions, want)
		}
	}
}

func TestAuditLogNeverStoresSecrets(t *testing.T) {
	f := newFixture(t, fixtureOptions{})
	f.loginAdmin(t)

	status, _, body := f.requestJSON(t, http.MethodPost, "/api/v1/servers", map[string]string{"name": "web-1"}, "")
	if status != http.StatusCreated {
		t.Fatalf("create server status = %d, want 201: %s", status, body)
	}
	var server struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &server); err != nil {
		t.Fatal(err)
	}

	status, _, body = f.requestJSON(t, http.MethodPost, "/api/v1/servers/"+server.ID+"/enrollment-tokens", map[string]string{
		"scope": "config:read",
	}, "")
	if status != http.StatusCreated {
		t.Fatalf("create enrollment token status = %d, want 201: %s", status, body)
	}
	var enrollment struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(body, &enrollment); err != nil {
		t.Fatal(err)
	}

	status, _, body = f.requestJSON(t, http.MethodPost, "/api/v1/enrollments/redeem", map[string]string{
		"token": enrollment.Token,
	}, "")
	if status != http.StatusCreated {
		t.Fatalf("redeem enrollment status = %d, want 201: %s", status, body)
	}
	var redemption struct {
		Secret string `json:"secret"`
	}
	if err := json.Unmarshal(body, &redemption); err != nil {
		t.Fatal(err)
	}

	status, _, body = f.requestJSON(t, http.MethodPost, "/api/v1/servers/"+server.ID+"/credentials", map[string]string{
		"scope": "config:write",
	}, "")
	if status != http.StatusCreated {
		t.Fatalf("issue credential status = %d, want 201: %s", status, body)
	}
	var issued struct {
		Secret string `json:"secret"`
	}
	if err := json.Unmarshal(body, &issued); err != nil {
		t.Fatal(err)
	}

	rows, err := f.db.SQL().Query(`SELECT resource_type, resource_id, metadata_json FROM audit_logs`)
	if err != nil {
		t.Fatalf("query audit_logs: %v", err)
	}
	defer rows.Close()

	var combined strings.Builder
	for rows.Next() {
		var resourceType, resourceID, metadata string
		if err := rows.Scan(&resourceType, &resourceID, &metadata); err != nil {
			t.Fatalf("scan audit row: %v", err)
		}
		combined.WriteString(resourceType)
		combined.WriteString(resourceID)
		combined.WriteString(metadata)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate audit_logs: %v", err)
	}

	stored := combined.String()
	for name, secret := range map[string]string{
		"enrollment token": enrollment.Token,
		"redeemed secret":  redemption.Secret,
		"issued secret":    issued.Secret,
	} {
		if secret == "" {
			t.Fatalf("%s is empty, test setup is wrong", name)
		}
		if strings.Contains(stored, secret) {
			t.Errorf("audit log stores the raw %s", name)
		}
	}
}
