// Package config loads and validates the service configuration.
package config

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultListenAddr binds to loopback so services are not reachable from
	// other hosts by default.
	DefaultListenAddr = "127.0.0.1:8080"
	// DefaultDataDir is the local, git-ignored persistent data directory.
	DefaultDataDir = "./data"
	// DefaultDBFile is the database filename inside DataDir.
	DefaultDBFile = "configtwin.db"
	// DefaultShutdownTimeout is the grace period for in-flight requests.
	DefaultShutdownTimeout = 10 * time.Second
	// DefaultSessionTTL is the absolute lifetime of an authenticated session.
	DefaultSessionTTL = 12 * time.Hour
	// DefaultSecureCookies requires HTTPS for session cookies. Local plain-HTTP
	// development must explicitly opt out.
	DefaultSecureCookies = true
	// DefaultEnrollmentTTL is the lifetime of a one-time server enrollment
	// token.
	DefaultEnrollmentTTL = 15 * time.Minute
	// DefaultAgentOfflineThreshold is the idle time after which an agent is
	// considered offline.
	DefaultAgentOfflineThreshold = 120 * time.Second

	// MinSessionTTL and MaxSessionTTL bound the session lifetime.
	MinSessionTTL = 5 * time.Minute
	MaxSessionTTL = 30 * 24 * time.Hour
	// MinEnrollmentTTL and MaxEnrollmentTTL bound enrollment-token lifetime.
	MinEnrollmentTTL = time.Minute
	MaxEnrollmentTTL = 24 * time.Hour
	// MinAgentOfflineThreshold and MaxAgentOfflineThreshold bound the offline
	// threshold.
	MinAgentOfflineThreshold = 30 * time.Second
	MaxAgentOfflineThreshold = 24 * time.Hour
)

// Config is the runtime configuration for the service.
type Config struct {
	ListenAddr            string
	DataDir               string
	DBPath                string
	ShutdownTimeout       time.Duration
	SessionTTL            time.Duration
	SecureCookies         bool
	EnrollmentTTL         time.Duration
	AgentOfflineThreshold time.Duration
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

	cfg.DBPath = envOr(lookup, "DB_PATH", filepath.Join(cfg.DataDir, DefaultDBFile))
	if strings.TrimSpace(cfg.DBPath) == "" {
		return Config{}, fmt.Errorf("config: DB_PATH must not be empty")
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

	rawSessionTTL := strings.TrimSpace(envOr(lookup, "SESSION_TTL", DefaultSessionTTL.String()))
	sessionTTL, err := time.ParseDuration(rawSessionTTL)
	if err != nil {
		return Config{}, fmt.Errorf("config: SESSION_TTL %q: %w", rawSessionTTL, err)
	}
	if sessionTTL < MinSessionTTL || sessionTTL > MaxSessionTTL {
		return Config{}, fmt.Errorf(
			"config: SESSION_TTL must be between %s and %s, got %q",
			MinSessionTTL, MaxSessionTTL, rawSessionTTL,
		)
	}
	cfg.SessionTTL = sessionTTL

	rawSecure := strings.TrimSpace(envOr(lookup, "SESSION_COOKIE_SECURE", strconv.FormatBool(DefaultSecureCookies)))
	secure, err := strconv.ParseBool(rawSecure)
	if err != nil {
		return Config{}, fmt.Errorf("config: SESSION_COOKIE_SECURE %q must be true or false", rawSecure)
	}
	cfg.SecureCookies = secure

	rawEnrollmentTTL := strings.TrimSpace(envOr(lookup, "ENROLLMENT_TTL", DefaultEnrollmentTTL.String()))
	enrollmentTTL, err := time.ParseDuration(rawEnrollmentTTL)
	if err != nil {
		return Config{}, fmt.Errorf("config: ENROLLMENT_TTL %q: %w", rawEnrollmentTTL, err)
	}
	if enrollmentTTL < MinEnrollmentTTL || enrollmentTTL > MaxEnrollmentTTL {
		return Config{}, fmt.Errorf(
			"config: ENROLLMENT_TTL must be between %s and %s, got %q",
			MinEnrollmentTTL, MaxEnrollmentTTL, rawEnrollmentTTL,
		)
	}
	cfg.EnrollmentTTL = enrollmentTTL

	rawAgentOfflineThreshold := strings.TrimSpace(envOr(lookup, "AGENT_OFFLINE_THRESHOLD", DefaultAgentOfflineThreshold.String()))
	agentOfflineThreshold, err := time.ParseDuration(rawAgentOfflineThreshold)
	if err != nil {
		return Config{}, fmt.Errorf("config: AGENT_OFFLINE_THRESHOLD %q: %w", rawAgentOfflineThreshold, err)
	}
	if agentOfflineThreshold < MinAgentOfflineThreshold || agentOfflineThreshold > MaxAgentOfflineThreshold {
		return Config{}, fmt.Errorf(
			"config: AGENT_OFFLINE_THRESHOLD must be between %s and %s, got %q",
			MinAgentOfflineThreshold, MaxAgentOfflineThreshold, rawAgentOfflineThreshold,
		)
	}
	cfg.AgentOfflineThreshold = agentOfflineThreshold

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
