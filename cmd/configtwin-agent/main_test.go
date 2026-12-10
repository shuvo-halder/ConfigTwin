package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTempFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestParsePaths(t *testing.T) {
	if _, err := parsePaths("relative/file.conf"); err == nil {
		t.Fatal("parsePaths() accepted a relative path")
	}
	if _, err := parsePaths(" "); err == nil {
		t.Fatal("parsePaths() accepted an empty list")
	}

	first := filepath.Join(t.TempDir(), "a")
	second := filepath.Join(t.TempDir(), "b")
	paths, err := parsePaths(" " + first + " , " + second + " ")
	if err != nil {
		t.Fatalf("parsePaths() error = %v", err)
	}
	if len(paths) != 2 || paths[0] != first || paths[1] != second {
		t.Errorf("parsePaths() = %v", paths)
	}
}

func TestCollectReadsAllowlistedFiles(t *testing.T) {
	path := writeTempFile(t, "app.conf", "enabled=true\n")

	files, err := collect([]string{path})
	if err != nil {
		t.Fatalf("collect() error = %v", err)
	}
	if len(files) != 1 {
		t.Fatalf("collect() returned %d files", len(files))
	}
	if files[0].Path != path || string(files[0].Content) != "enabled=true\n" {
		t.Errorf("collected file = %+v", files[0])
	}
	if len(files[0].Mode) != 4 {
		t.Errorf("collected mode = %q, want four octal characters", files[0].Mode)
	}

	if _, err := collect([]string{t.TempDir()}); err == nil {
		t.Error("collect() accepted a directory")
	}
	if _, err := collect([]string{filepath.Join(t.TempDir(), "missing")}); err == nil {
		t.Error("collect() accepted a missing file")
	}
}

func TestRunUploadsGzipSnapshot(t *testing.T) {
	path := writeTempFile(t, "app.conf", "enabled=true\n")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != uploadPath {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-secret" {
			t.Errorf("Authorization = %q", got)
		}
		if got := r.Header.Get("Content-Encoding"); got != "gzip" {
			t.Errorf("Content-Encoding = %q", got)
		}

		reader, err := gzip.NewReader(r.Body)
		if err != nil {
			t.Errorf("gzip.NewReader() error = %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		defer reader.Close()

		var payload uploadPayload
		if err := json.NewDecoder(reader).Decode(&payload); err != nil {
			t.Errorf("decode payload: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if len(payload.Files) != 1 || payload.Files[0].Path != path || string(payload.Files[0].Content) != "enabled=true\n" {
			t.Errorf("payload files = %+v", payload.Files)
		}
		if payload.AgentVersion != version {
			t.Errorf("agent version = %q", payload.AgentVersion)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"snapshot-id"}`))
	}))
	defer server.Close()

	var stdout, stderr bytes.Buffer
	code := run([]string{
		"-server", server.URL,
		"-credential", "test-secret",
		"-paths", path,
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run() = %d, stderr = %s", code, stderr.String())
	}
	if strings.Contains(stdout.String(), "test-secret") || strings.Contains(stderr.String(), "test-secret") {
		t.Error("agent output contains the credential")
	}
}

func TestRunUsesCredentialFromEnvironment(t *testing.T) {
	path := writeTempFile(t, "app.conf", "x=1\n")
	t.Setenv(credentialEnv, "env-secret")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer env-secret" {
			t.Errorf("Authorization = %q", got)
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	var stdout, stderr bytes.Buffer
	if code := run([]string{"-server", server.URL, "-paths", path}, &stdout, &stderr); code != 0 {
		t.Fatalf("run() = %d, stderr = %s", code, stderr.String())
	}
}

func TestRunRejectsUploadFailure(t *testing.T) {
	path := writeTempFile(t, "app.conf", "x=1\n")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "denied", http.StatusUnauthorized)
	}))
	defer server.Close()

	var stdout, stderr bytes.Buffer
	code := run([]string{
		"-server", server.URL,
		"-credential", "test-secret",
		"-paths", path,
	}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("run() = %d, want 1", code)
	}
	if strings.Contains(stdout.String(), "test-secret") || strings.Contains(stderr.String(), "test-secret") {
		t.Error("agent output contains the credential")
	}
}

func TestRunConfigurationErrors(t *testing.T) {
	path := writeTempFile(t, "app.conf", "x=1\n")

	tests := [][]string{
		{"-paths", path},
		{"-server", "http://127.0.0.1:1", "-paths", path},
		{"-server", "http://127.0.0.1:1", "-credential", "secret"},
		{"-server", "http://127.0.0.1:1", "-credential", "secret", "-paths", "relative.conf"},
	}

	for _, args := range tests {
		var stdout, stderr bytes.Buffer
		if code := run(args, &stdout, &stderr); code != 1 {
			t.Errorf("run(%v) = %d, want 1", args, code)
		}
	}
}

func TestRunVersion(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"-version"}, &stdout, &stderr); code != 0 {
		t.Fatalf("run(-version) = %d", code)
	}
	if strings.TrimSpace(stdout.String()) != version {
		t.Errorf("version output = %q", stdout.String())
	}
}
