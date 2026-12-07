package main

import (
	"bytes"
	"net"
	"strings"
	"testing"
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

func TestRunVersion(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"-version"}, &stdout, &stderr); code != 0 {
		t.Fatalf("run(-version) code = %d, stderr = %q", code, stderr.String())
	}
	if got := strings.TrimSpace(stdout.String()); got != version {
		t.Fatalf("version output = %q, want %q", got, version)
	}
}

func TestRunUnknownFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"-not-a-flag"}, &stdout, &stderr); code != 2 {
		t.Fatalf("run(unknown flag) code = %d, want 2", code)
	}
}

func TestRunInvalidConfig(t *testing.T) {
	t.Setenv("LISTEN_ADDR", "not-an-address")

	var stdout, stderr bytes.Buffer
	if code := run(nil, &stdout, &stderr); code != 1 {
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
	if code := run([]string{"-healthcheck"}, &stdout, &stderr); code != 1 {
		t.Fatalf("run(-healthcheck) code = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "healthcheck failed") {
		t.Fatalf("stderr = %q, want healthcheck failure", stderr.String())
	}
}
