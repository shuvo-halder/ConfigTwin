package httpapi_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"configtwin/internal/servermgmt"
)

type snapshotUploadPayload struct {
	CollectedAt  string `json:"collected_at,omitempty"`
	AgentVersion string `json:"agent_version"`
	Files        []struct {
		Path    string `json:"path"`
		Content []byte `json:"content"`
		Mode    string `json:"mode"`
	} `json:"files"`
}

func newSnapshotPayload(path, content string) snapshotUploadPayload {
	payload := snapshotUploadPayload{
		CollectedAt:  "2026-12-10T12:00:00Z",
		AgentVersion: "0.1.0",
	}
	payload.Files = append(payload.Files, struct {
		Path    string `json:"path"`
		Content []byte `json:"content"`
		Mode    string `json:"mode"`
	}{Path: path, Content: []byte(content), Mode: "0644"})
	return payload
}

func postAgent(t *testing.T, f *fixture, secret string, payload any, encoding string) (int, []byte) {
	t.Helper()

	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	headers := map[string]string{"Content-Type": "application/json"}
	if encoding != "" {
		headers["Content-Encoding"] = encoding
	}
	if encoding == "gzip" {
		var compressed bytes.Buffer
		writer := gzip.NewWriter(&compressed)
		if _, err := writer.Write(body); err != nil {
			t.Fatal(err)
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		body = compressed.Bytes()
	}

	request, err := http.NewRequest(http.MethodPost, f.server.URL+"/api/v1/agent/snapshots", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	if secret != "" {
		request.Header.Set("Authorization", "Bearer "+secret)
	}

	response, err := f.client.Do(request)
	if err != nil {
		t.Fatalf("POST snapshot: %v", err)
	}
	defer response.Body.Close()

	responseBody, err := io.ReadAll(io.LimitReader(response.Body, 256*1024))
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, responseBody
}

func TestSnapshotUploadAndAdminRead(t *testing.T) {
	f := newFixture(t, fixtureOptions{})
	server, err := f.servers.CreateServer(context.Background(), "web-1", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	writeSecret, _, err := f.servers.IssueCredential(context.Background(), server.ID, servermgmt.ScopeConfigWrite)
	if err != nil {
		t.Fatal(err)
	}
	readSecret, _, err := f.servers.IssueCredential(context.Background(), server.ID, servermgmt.ScopeConfigRead)
	if err != nil {
		t.Fatal(err)
	}

	content := "enabled=true\n"
	status, body := postAgent(t, f, writeSecret, newSnapshotPayload("/etc/app.conf", content), "")
	if status != http.StatusCreated {
		t.Fatalf("upload status = %d, want 201: %s", status, body)
	}
	if strings.Contains(string(body), content) {
		t.Error("upload response contains the file content")
	}
	if strings.Contains(string(body), writeSecret) {
		t.Error("upload response contains the credential")
	}

	var created struct {
		ID        string `json:"id"`
		ServerID  string `json:"server_id"`
		FileCount int    `json:"file_count"`
	}
	if err := json.Unmarshal(body, &created); err != nil {
		t.Fatal(err)
	}
	if created.ID == "" || created.ServerID != server.ID || created.FileCount != 1 {
		t.Errorf("created snapshot = %+v", created)
	}

	if status, _ := postAgent(t, f, readSecret, newSnapshotPayload("/etc/other.conf", "x"), ""); status != http.StatusUnauthorized {
		t.Fatalf("read-scope upload status = %d, want 401", status)
	}

	f.createAdmin(t)
	if status, _, loginBody := f.postJSON(t, "/api/v1/auth/login", loginPayload(testEmail, testPassword), ""); status != http.StatusOK {
		t.Fatalf("login status = %d: %s", status, loginBody)
	}

	status, _, body = f.get(t, "/api/v1/servers/"+server.ID+"/snapshots")
	if status != http.StatusOK {
		t.Fatalf("list snapshots status = %d: %s", status, body)
	}
	if !strings.Contains(string(body), created.ID) {
		t.Errorf("list response does not contain the snapshot: %s", body)
	}

	status, _, body = f.get(t, "/api/v1/snapshots/"+created.ID)
	if status != http.StatusOK {
		t.Fatalf("get snapshot status = %d: %s", status, body)
	}
	if strings.Contains(string(body), content) {
		t.Error("snapshot metadata response contains file content")
	}
	if !strings.Contains(string(body), "/etc/app.conf") {
		t.Errorf("snapshot response does not contain the file path: %s", body)
	}

	status, headers, body := f.get(t, "/api/v1/snapshots/"+created.ID+"/files/"+url.PathEscape("/etc/app.conf"))
	if status != http.StatusOK {
		t.Fatalf("get file status = %d: %s", status, body)
	}
	if string(body) != content {
		t.Errorf("file content = %q, want %q", body, content)
	}
	if !strings.HasPrefix(headers.Get("Content-Type"), "text/plain") {
		t.Errorf("file Content-Type = %q", headers.Get("Content-Type"))
	}
}

func TestSnapshotUploadSupportsGzip(t *testing.T) {
	f := newFixture(t, fixtureOptions{})
	server, err := f.servers.CreateServer(context.Background(), "web-1", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	secret, _, err := f.servers.IssueCredential(context.Background(), server.ID, servermgmt.ScopeConfigWrite)
	if err != nil {
		t.Fatal(err)
	}

	status, body := postAgent(t, f, secret, newSnapshotPayload("/etc/app.conf", "x=1\n"), "gzip")
	if status != http.StatusCreated {
		t.Fatalf("gzip upload status = %d, want 201: %s", status, body)
	}
}

func TestSnapshotUploadValidation(t *testing.T) {
	f := newFixture(t, fixtureOptions{})
	server, err := f.servers.CreateServer(context.Background(), "web-1", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	secret, _, err := f.servers.IssueCredential(context.Background(), server.ID, servermgmt.ScopeConfigWrite)
	if err != nil {
		t.Fatal(err)
	}

	if status, body := postAgent(t, f, "", newSnapshotPayload("/a", "x"), ""); status != http.StatusUnauthorized {
		t.Fatalf("unauthenticated upload status = %d, want 401: %s", status, body)
	}

	request, err := http.NewRequest(http.MethodPost, f.server.URL+"/api/v1/agent/snapshots",
		strings.NewReader(`{"files":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+secret)
	request.Header.Set("Origin", "https://evil.example")
	response, err := f.client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-origin upload status = %d, want 403", response.StatusCode)
	}

	status, body := postAgent(t, f, secret, map[string]any{"files": "not-a-list"}, "")
	if status != http.StatusBadRequest {
		t.Fatalf("malformed upload status = %d, want 400: %s", status, body)
	}

	status, body = postAgent(t, f, secret, newSnapshotPayload("/a", "x"), "br")
	if status != http.StatusUnsupportedMediaType {
		t.Fatalf("unsupported encoding status = %d, want 415: %s", status, body)
	}

	big := newSnapshotPayload("/big", "")
	big.Files[0].Content = make([]byte, (1<<20)+1)
	status, body = postAgent(t, f, secret, big, "")
	if status != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized upload status = %d, want 413: %s", status, body)
	}
}

func TestSnapshotAdminRoutesRequireSession(t *testing.T) {
	f := newFixture(t, fixtureOptions{})

	for _, path := range []string{
		"/api/v1/servers/missing/snapshots",
		"/api/v1/snapshots/missing",
		"/api/v1/snapshots/missing/files/%2Fa",
	} {
		if status, _, body := f.get(t, path); status != http.StatusUnauthorized {
			t.Errorf("GET %s status = %d, want 401: %s", path, status, body)
		}
	}
}
