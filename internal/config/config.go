// Package config loads and validates the health service configuration.
package config

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultListenAddr binds to loopback so an unauthenticated service is not
	// reachable from other hosts by default.
	DefaultListenAddr = "127.0.0.1:8080"
	// DefaultDataDir is the local, git-ignored persistent data directory.
	DefaultDataDir = "./data"
	// DefaultShutdownTimeout is the grace period for in-flight requests.
	DefaultShutdownTimeout = 10 * time.Second
)

// Config is the runtime configuration for the health service.
type Config struct {
	ListenAddr      string
	DataDir         string
	ShutdownTimeout time.Duration
}

// Load reads configuration from the process environment.
func Load() (Config, error) {
	return LoadFrom(os.LookupEnv)
}

// LoadFrom reads configuration using lookup. It is exported so tests can
// supply an isolated environment.
func LoadFrom(lookup func(string) (string, bool)) (Config, error) {
	if lookup == nil {
		return Config{}, fmt.Errorf("config: lookup function is required")
	}

	cfg := Config{
		ListenAddr: envOr(lookup, "LISTEN_ADDR", DefaultListenAddr),
		DataDir:    envOr(lookup, "DATA_DIR", DefaultDataDir),
	}

	if err := validateListenAddr(cfg.ListenAddr); err != nil {
		return Config{}, err
	}
	if strings.TrimSpace(cfg.DataDir) == "" {
		return Config{}, fmt.Errorf("config: DATA_DIR must not be empty")
	}

	rawTimeout := strings.TrimSpace(envOr(lookup, "SHUTDOWN_TIMEOUT", DefaultShutdownTimeout.String()))
	timeout, err := time.ParseDuration(rawTimeout)
	if err != nil {
		return Config{}, fmt.Errorf("config: SHUTDOWN_TIMEOUT %q: %w", rawTimeout, err)
	}
	if timeout <= 0 {
		return Config{}, fmt.Errorf("config: SHUTDOWN_TIMEOUT must be positive, got %q", rawTimeout)
	}
	cfg.ShutdownTimeout = timeout

	return cfg, nil
}

func envOr(lookup func(string) (string, bool), key, fallback string) string {
	value, ok := lookup(key)
	if !ok || strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func validateListenAddr(addr string) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("config: LISTEN_ADDR %q: %w", addr, err)
	}
	if strings.ContainsAny(host, "/\\ \t") {
		return fmt.Errorf("config: LISTEN_ADDR %q: invalid host", addr)
	}

	number, err := strconv.Atoi(port)
	if err != nil || number < 1 || number > 65535 {
		return fmt.Errorf("config: LISTEN_ADDR %q: port must be an integer between 1 and 65535", addr)
	}
	return nil
}
