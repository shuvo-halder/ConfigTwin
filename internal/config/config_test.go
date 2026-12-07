package config

import (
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
	if cfg.ShutdownTimeout != DefaultShutdownTimeout {
		t.Errorf("ShutdownTimeout = %v, want %v", cfg.ShutdownTimeout, DefaultShutdownTimeout)
	}
	if !strings.HasPrefix(cfg.ListenAddr, "127.0.0.1:") {
		t.Errorf("default ListenAddr %q is not loopback-only", cfg.ListenAddr)
	}
}

func TestLoadFromOverrides(t *testing.T) {
	cfg, err := LoadFrom(lookupFrom(map[string]string{
		"LISTEN_ADDR":      "0.0.0.0:9090",
		"DATA_DIR":         "/var/lib/configtwin",
		"SHUTDOWN_TIMEOUT": "25s",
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
	if cfg.ShutdownTimeout != 25*time.Second {
		t.Errorf("ShutdownTimeout = %v", cfg.ShutdownTimeout)
	}
}

func TestLoadFromEmptyValuesUseDefaults(t *testing.T) {
	cfg, err := LoadFrom(lookupFrom(map[string]string{
		"LISTEN_ADDR":      "   ",
		"DATA_DIR":         "",
		"SHUTDOWN_TIMEOUT": "\t",
	}))
	if err != nil {
		t.Fatalf("LoadFrom() error = %v", err)
	}
	if cfg.ListenAddr != DefaultListenAddr || cfg.DataDir != DefaultDataDir || cfg.ShutdownTimeout != DefaultShutdownTimeout {
		t.Fatalf("empty env values did not fall back to defaults: %+v", cfg)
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

func TestLoadFromRequiresLookup(t *testing.T) {
	if _, err := LoadFrom(nil); err == nil {
		t.Fatal("LoadFrom(nil) returned no error")
	}
}
