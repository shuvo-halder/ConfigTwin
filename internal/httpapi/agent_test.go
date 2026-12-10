package httpapi_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"configtwin/internal/servermgmt"
)

func agentRequest(t *testing.T, f *fixture, method, path, secret string) (int, []byte) {
	t.Helper()

	request, err := http.NewRequest(method, f.server.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if secret != "" {
		request.Header.Set("Authorization", "Bearer "+secret)
	}

	response, err := f.client.Do(request)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer response.Body.Close()

	body, err := io.ReadAll(io.LimitReader(response.Body, 64*1024))
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, body
}

func TestAgentWhoamiRequiresScopedCredential(t *testing.T) {
	f := newFixture(t, fixtureOptions{})
	server, err := f.servers.CreateServer(context.Background(), "web-1", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	readSecret, _, err := f.servers.IssueCredential(context.Background(), server.ID, servermgmt.ScopeConfigRead)
	if err != nil {
		t.Fatal(err)
	}
	writeSecret, _, err := f.servers.IssueCredential(context.Background(), server.ID, servermgmt.ScopeConfigWrite)
	if err != nil {
		t.Fatal(err)
	}

	for name, secret := range map[string]string{
		"missing": "",
		"unknown": "unknown-secret",
	} {
		t.Run(name, func(t *testing.T) {
			status, body := agentRequest(t, f, http.MethodGet, "/api/v1/agent/whoami", secret)
			if status != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401: %s", status, body)
			}
			if secret != "" && strings.Contains(string(body), secret) {
				t.Error("response echoed the presented credential")
			}
		})
	}

	request, err := http.NewRequest(http.MethodGet, f.server.URL+"/api/v1/agent/whoami", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Basic abc")
	response, err := f.client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("non-bearer status = %d, want 401", response.StatusCode)
	}

	status, body := agentRequest(t, f, http.MethodGet, "/api/v1/agent/whoami", writeSecret)
	if status != http.StatusUnauthorized {
		t.Fatalf("wrong-scope status = %d, want 401: %s", status, body)
	}

	status, body = agentRequest(t, f, http.MethodGet, "/api/v1/agent/whoami", readSecret)
	if status != http.StatusOK {
		t.Fatalf("read credential status = %d, want 200: %s", status, body)
	}
	if strings.Contains(string(body), readSecret) {
		t.Error("whoami response echoed the credential secret")
	}

	var payload struct {
		Server struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"server"`
		Scope string `json:"scope"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Server.ID != server.ID || payload.Server.Name != server.Name {
		t.Errorf("whoami server = %+v", payload.Server)
	}
	if payload.Scope != servermgmt.ScopeConfigRead {
		t.Errorf("whoami scope = %q", payload.Scope)
	}
}
