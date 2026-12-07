package main

import (
	"bytes"
	"context"
	"net"
	"path/filepath"
	"strings"
	"testing"

	"configtwin/internal/database"
	"configtwin/internal/storage"
)

func TestHealthURL(t *testing.T) {
	tests := []struct {
		addr string
		want string
	}{
		{"127.0.0.1:8080", "http://127.0.0.1:8080/healthz"},
		{"0.0.0.0:8080", "http://127.0.0.1:8080/healthz"},
		{":8080", "http://127.0.0.1:8080/healthz"},
		{"[::]:8080", "http://127.0.0.1:8080/healthz"},
		{"[::1]:8080", "http://[::1]:8080/healthz"},
		{"localhost:9090", "http://localhost:9090/healthz"},
	}

	for _, test := range tests {
		t.Run(test.addr, func(t *testing.T) {
			got, err := healthURL(test.addr)
			if err != nil {
				t.Fatalf("healthURL(%q) error = %v", test.addr, err)
			}
			if got != test.want {
				t.Fatalf("healthURL(%q) = %q, want %q", test.addr, got, test.want)
			}
		})
	}
}

func TestHealthURLInvalid(t *testing.T) {
	if _, err := healthURL("127.0.0.1"); err == nil {
		t.Fatal("healthURL() with missing port returned no error")
	}
}

func TestReadAdminCredentials(t *testing.T) {
	tests := []struct {
		name         string
		input        string
		wantEmail    string
		wantPassword string
		wantErr      bool
	}{
		{
			name:         "valid with trailing newline",
			input:        "admin@example.com\ncorrect horse battery staple\n",
			wantEmail:    "admin@example.com",
			wantPassword: "correct horse battery staple",
		},
		{
			name:         "valid without trailing newline",
			input:        "admin@example.com\ncorrect horse battery staple",
			wantEmail:    "admin@example.com",
			wantPassword: "correct horse battery staple",
		},
		{
			name:         "windows line endings",
			input:        "admin@example.com\r\ncorrect horse battery staple\r\n",
			wantEmail:    "admin@example.com",
			wantPassword: "correct horse battery staple",
		},
		{
			name:         "password preserves spaces",
			input:        "admin@example.com\n  padded password value  \n",
			wantEmail:    "admin@example.com",
			wantPassword: "  padded password value  ",
		},
		{name: "missing password", input: "admin@example.com\n", wantErr: true},
		{name: "empty input", input: "", wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			email, password, err := readAdminCredentials(strings.NewReader(test.input))
			if test.wantErr {
				if err == nil {
					t.Fatal("readAdminCredentials() returned no error")
				}
				return
			}
			if err != nil {
				t.Fatalf("readAdminCredentials() error = %v", err)
			}
			if email != test.wantEmail || password != test.wantPassword {
				t.Fatalf("readAdminCredentials() = (%q, %q), want (%q, %q)", email, password, test.wantEmail, test.wantPassword)
			}
		})
	}
}

func TestReadinessRequiresDatabase(t *testing.T) {
	dataDir := t.TempDir()
	store, err := storage.Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}

	db, err := database.Open(context.Background(), filepath.Join(dataDir, "readiness.db"))
	if err != nil {
		t.Fatal(err)
	}

	probe := readiness{store: store, db: db}
	if err := probe.Probe(); err != nil {
		t.Fatalf("Probe() error = %v", err)
	}

	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if err := probe.Probe(); err == nil {
		t.Fatal("Probe() with a closed database returned no error")
	}
}

func TestRunVersion(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"-version"}, strings.NewReader(""), &stdout, &stderr); code != 0 {
		t.Fatalf("run(-version) code = %d, stderr = %q", code, stderr.String())
	}
	if got := strings.TrimSpace(stdout.String()); got != version {
		t.Fatalf("version output = %q, want %q", got, version)
	}
}

func TestRunUnknownFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"-not-a-flag"}, strings.NewReader(""), &stdout, &stderr); code != 2 {
		t.Fatalf("run(unknown flag) code = %d, want 2", code)
	}
}

func TestRunInvalidConfig(t *testing.T) {
	t.Setenv("LISTEN_ADDR", "not-an-address")

	var stdout, stderr bytes.Buffer
	if code := run(nil, strings.NewReader(""), &stdout, &stderr); code != 1 {
		t.Fatalf("run() with invalid config code = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "configuration error") {
		t.Fatalf("stderr = %q, want configuration error", stderr.String())
	}
}

func TestRunHealthcheckWhenServiceIsDown(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LISTEN_ADDR", addr)
	t.Setenv("DATA_DIR", t.TempDir())

	var stdout, stderr bytes.Buffer
	if code := run([]string{"-healthcheck"}, strings.NewReader(""), &stdout, &stderr); code != 1 {
		t.Fatalf("run(-healthcheck) code = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "healthcheck failed") {
		t.Fatalf("stderr = %q, want healthcheck failure", stderr.String())
	}
}

func TestRunCreateAdmin(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("DATA_DIR", dataDir)
	t.Setenv("DB_PATH", filepath.Join(dataDir, "configtwin.db"))

	var stdout, stderr bytes.Buffer
	code := run(
		[]string{"-create-admin"},
		strings.NewReader("Admin@Example.com\ncorrect horse battery staple\n"),
		&stdout,
		&stderr,
	)
	if code != 0 {
		t.Fatalf("run(-create-admin) code = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "initial administrator created") {
		t.Fatalf("stdout = %q, want creation confirmation", stdout.String())
	}
	if strings.Contains(stdout.String()+stderr.String(), "correct horse battery staple") {
		t.Fatal("command output contains the plaintext password")
	}

	db, err := database.Open(context.Background(), filepath.Join(dataDir, "configtwin.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var email string
	if err := db.SQL().QueryRow(`SELECT email FROM users`).Scan(&email); err != nil {
		t.Fatal(err)
	}
	if email != "admin@example.com" {
		t.Errorf("stored email = %q, want normalized address", email)
	}

	stdout.Reset()
	stderr.Reset()
	code = run(
		[]string{"-create-admin"},
		strings.NewReader("second@example.com\ncorrect horse battery staple\n"),
		&stdout,
		&stderr,
	)
	if code != 1 {
		t.Fatalf("second run(-create-admin) code = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "already exists") {
		t.Fatalf("stderr = %q, want already-exists error", stderr.String())
	}
}

func TestRunCreateAdminRejectsMalformedInput(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("DATA_DIR", dataDir)
	t.Setenv("DB_PATH", filepath.Join(dataDir, "configtwin.db"))

	var stdout, stderr bytes.Buffer
	if code := run([]string{"-create-admin"}, strings.NewReader("admin@example.com\n"), &stdout, &stderr); code != 1 {
		t.Fatalf("run(-create-admin) with missing password code = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "administrator email") {
		t.Fatalf("stderr = %q, want stdin format hint", stderr.String())
	}
}
