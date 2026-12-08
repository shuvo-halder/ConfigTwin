package config

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func lookupFrom(values map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		value, ok := values[key]
		return value, ok
	}
}

func TestLoadFromDefaults(t *testing.T) {
	cfg, err := LoadFrom(lookupFrom(nil))
	if err != nil {
		t.Fatalf("LoadFrom() error = %v", err)
	}

	if cfg.ListenAddr != DefaultListenAddr {
		t.Errorf("ListenAddr = %q, want %q", cfg.ListenAddr, DefaultListenAddr)
	}
	if cfg.DataDir != DefaultDataDir {
		t.Errorf("DataDir = %q, want %q", cfg.DataDir, DefaultDataDir)
	}
	if want := filepath.Join(DefaultDataDir, DefaultDBFile); cfg.DBPath != want {
		t.Errorf("DBPath = %q, want %q", cfg.DBPath, want)
	}
	if cfg.ShutdownTimeout != DefaultShutdownTimeout {
		t.Errorf("ShutdownTimeout = %v, want %v", cfg.ShutdownTimeout, DefaultShutdownTimeout)
	}
	if cfg.SessionTTL != DefaultSessionTTL {
		t.Errorf("SessionTTL = %v, want %v", cfg.SessionTTL, DefaultSessionTTL)
	}
	if !cfg.SecureCookies {
		t.Error("SecureCookies = false, want secure default")
	}
	if cfg.EnrollmentTTL != DefaultEnrollmentTTL {
		t.Errorf("EnrollmentTTL = %v, want %v", cfg.EnrollmentTTL, DefaultEnrollmentTTL)
	}
	if cfg.AgentOfflineThreshold != DefaultAgentOfflineThreshold {
		t.Errorf("AgentOfflineThreshold = %v, want %v", cfg.AgentOfflineThreshold, DefaultAgentOfflineThreshold)
	}
	if !strings.HasPrefix(cfg.ListenAddr, "127.0.0.1:") {
		t.Errorf("default ListenAddr %q is not loopback-only", cfg.ListenAddr)
	}
}

func TestLoadFromOverrides(t *testing.T) {
	cfg, err := LoadFrom(lookupFrom(map[string]string{
		"LISTEN_ADDR":             "0.0.0.0:9090",
		"DATA_DIR":                "/var/lib/configtwin",
		"DB_PATH":                 "/srv/configtwin/state.db",
		"SHUTDOWN_TIMEOUT":        "25s",
		"SESSION_TTL":             "2h",
		"SESSION_COOKIE_SECURE":   "false",
		"ENROLLMENT_TTL":          "30m",
		"AGENT_OFFLINE_THRESHOLD": "300s",
	}))
	if err != nil {
		t.Fatalf("LoadFrom() error = %v", err)
	}

	if cfg.ListenAddr != "0.0.0.0:9090" {
		t.Errorf("ListenAddr = %q", cfg.ListenAddr)
	}
	if cfg.DataDir != "/var/lib/configtwin" {
		t.Errorf("DataDir = %q", cfg.DataDir)
	}
	if cfg.DBPath != "/srv/configtwin/state.db" {
		t.Errorf("DBPath = %q", cfg.DBPath)
	}
	if cfg.ShutdownTimeout != 25*time.Second {
		t.Errorf("ShutdownTimeout = %v", cfg.ShutdownTimeout)
	}
	if cfg.SessionTTL != 2*time.Hour {
		t.Errorf("SessionTTL = %v", cfg.SessionTTL)
	}
	if cfg.SecureCookies {
		t.Error("SecureCookies = true, want false from override")
	}
	if cfg.EnrollmentTTL != 30*time.Minute {
		t.Errorf("EnrollmentTTL = %v", cfg.EnrollmentTTL)
	}
	if cfg.AgentOfflineThreshold != 300*time.Second {
		t.Errorf("AgentOfflineThreshold = %v", cfg.AgentOfflineThreshold)
	}
}

func TestLoadFromEmptyValuesUseDefaults(t *testing.T) {
	cfg, err := LoadFrom(lookupFrom(map[string]string{
		"LISTEN_ADDR":             "   ",
		"DATA_DIR":                "",
		"DB_PATH":                 "\t",
		"SHUTDOWN_TIMEOUT":        " ",
		"SESSION_TTL":             "",
		"SESSION_COOKIE_SECURE":   " ",
		"ENROLLMENT_TTL":          "",
		"AGENT_OFFLINE_THRESHOLD": "",
	}))
	if err != nil {
		t.Fatalf("LoadFrom() error = %v", err)
	}
	if cfg.ListenAddr != DefaultListenAddr || cfg.DataDir != DefaultDataDir || cfg.ShutdownTimeout != DefaultShutdownTimeout {
		t.Fatalf("empty env values did not fall back to defaults: %+v", cfg)
	}
	if cfg.DBPath != filepath.Join(DefaultDataDir, DefaultDBFile) {
		t.Errorf("DBPath = %q", cfg.DBPath)
	}
	if cfg.SessionTTL != DefaultSessionTTL || !cfg.SecureCookies {
		t.Errorf("session defaults not applied: %+v", cfg)
	}
	if cfg.EnrollmentTTL != DefaultEnrollmentTTL {
		t.Errorf("EnrollmentTTL = %v, want default", cfg.EnrollmentTTL)
	}
	if cfg.AgentOfflineThreshold != DefaultAgentOfflineThreshold {
		t.Errorf("AgentOfflineThreshold = %v, want default", cfg.AgentOfflineThreshold)
	}
}

func TestLoadFromInvalidListenAddr(t *testing.T) {
	tests := []string{
		"127.0.0.1",
		"127.0.0.1:",
		"127.0.0.1:0",
		"127.0.0.1:65536",
		"127.0.0.1:http",
		"http://127.0.0.1:8080",
		"bad host:8080",
	}

	for _, addr := range tests {
		t.Run(addr, func(t *testing.T) {
			_, err := LoadFrom(lookupFrom(map[string]string{"LISTEN_ADDR": addr}))
			if err == nil {
				t.Fatalf("LoadFrom() with LISTEN_ADDR=%q returned no error", addr)
			}
		})
	}
}

func TestLoadFromInvalidShutdownTimeout(t *testing.T) {
	tests := []string{"soon", "0s", "-1s", "10"}

	for _, value := range tests {
		t.Run(value, func(t *testing.T) {
			_, err := LoadFrom(lookupFrom(map[string]string{"SHUTDOWN_TIMEOUT": value}))
			if err == nil {
				t.Fatalf("LoadFrom() with SHUTDOWN_TIMEOUT=%q returned no error", value)
			}
		})
	}
}

func TestLoadFromInvalidSessionTTL(t *testing.T) {
	tests := []string{"soon", "0s", "1m", "721h"}

	for _, value := range tests {
		t.Run(value, func(t *testing.T) {
			_, err := LoadFrom(lookupFrom(map[string]string{"SESSION_TTL": value}))
			if err == nil {
				t.Fatalf("LoadFrom() with SESSION_TTL=%q returned no error", value)
			}
		})
	}
}

func TestLoadFromInvalidSecureCookieValue(t *testing.T) {
	_, err := LoadFrom(lookupFrom(map[string]string{"SESSION_COOKIE_SECURE": "sometimes"}))
	if err == nil {
		t.Fatal("LoadFrom() with invalid SESSION_COOKIE_SECURE returned no error")
	}
}

func TestLoadFromInvalidEnrollmentTTL(t *testing.T) {
	tests := []string{"soon", "0s", "30s", "25h"}

	for _, value := range tests {
		t.Run(value, func(t *testing.T) {
			_, err := LoadFrom(lookupFrom(map[string]string{"ENROLLMENT_TTL": value}))
			if err == nil {
				t.Fatalf("LoadFrom() with ENROLLMENT_TTL=%q returned no error", value)
			}
		})
	}
}

func TestLoadFromInvalidAgentOfflineThreshold(t *testing.T) {
	tests := []string{"soon", "0s", "10s", "25h"}

	for _, value := range tests {
		t.Run(value, func(t *testing.T) {
			_, err := LoadFrom(lookupFrom(map[string]string{"AGENT_OFFLINE_THRESHOLD": value}))
			if err == nil {
				t.Fatalf("LoadFrom() with AGENT_OFFLINE_THRESHOLD=%q returned no error", value)
			}
		})
	}
}

func TestLoadFromRequiresLookup(t *testing.T) {
	if _, err := LoadFrom(nil); err == nil {
		t.Fatal("LoadFrom(nil) returned no error")
	}
}
