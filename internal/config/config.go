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

	"configtwin/internal/ratelimit"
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
	// DefaultLoginRateLimit and DefaultEnrollmentRateLimit are per-minute
	// request limits for the unauthenticated endpoints.
	DefaultLoginRateLimit      = ratelimit.DefaultLimit
	DefaultEnrollmentRateLimit = ratelimit.DefaultLimit

	// MinSessionTTL and MaxSessionTTL bound the session lifetime.
	MinSessionTTL = 5 * time.Minute
	MaxSessionTTL = 30 * 24 * time.Hour
	// MinEnrollmentTTL and MaxEnrollmentTTL bound enrollment-token lifetime.
	MinEnrollmentTTL = time.Minute
	MaxEnrollmentTTL = 24 * time.Hour
)

// Config is the runtime configuration for the service.
type Config struct {
	ListenAddr      string
	DataDir         string
	DBPath          string
	ShutdownTimeout time.Duration
	SessionTTL      time.Duration
	SecureCookies   bool
	EnrollmentTTL   time.Duration
	// LoginRateLimit and EnrollmentRateLimit are requests per minute for the
	// corresponding unauthenticated endpoints.
	LoginRateLimit      int
	EnrollmentRateLimit int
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

	loginLimit, err := parseRateLimit(lookup, "LOGIN_RATE_LIMIT", DefaultLoginRateLimit)
	if err != nil {
		return Config{}, err
	}
	cfg.LoginRateLimit = loginLimit

	enrollmentLimit, err := parseRateLimit(lookup, "ENROLLMENT_RATE_LIMIT", DefaultEnrollmentRateLimit)
	if err != nil {
		return Config{}, err
	}
	cfg.EnrollmentRateLimit = enrollmentLimit

	return cfg, nil
}

func parseRateLimit(lookup func(string) (string, bool), key string, fallback int) (int, error) {
	raw := strings.TrimSpace(envOr(lookup, key, strconv.Itoa(fallback)))

	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("config: %s %q must be an integer", key, raw)
	}
	if value < ratelimit.MinLimit || value > ratelimit.MaxLimit {
		return 0, fmt.Errorf(
			"config: %s must be between %d and %d, got %q",
			key, ratelimit.MinLimit, ratelimit.MaxLimit, raw,
		)
	}
	return value, nil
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
