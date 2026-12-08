// Command configtwin-agent is the ConfigTwin Linux agent. It enrolls with the
// central server using a one-time token, stores the resulting scoped credential
// in a protected file, and periodically reports heartbeats so the server can
// track online/offline status.
//
// The agent never prints or logs enrollment tokens or credential secrets, and
// its HTTP client exposes no certificate-verification bypass.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

const (
	// version is overridden at build time with -ldflags "-X main.version=...".
	version = "dev"

	// DefaultCredentialFile is where the redeemed credential secret is stored.
	DefaultCredentialFile = "configtwin-agent.json"
	// DefaultHeartbeatInterval is how often the agent reports a heartbeat.
	DefaultHeartbeatInterval = 30 * time.Second
	// DefaultScope is the enrollment scope requested by the agent.
	DefaultScope = "config:read"

	// MinHeartbeatInterval and MaxHeartbeatInterval bound the heartbeat cadence.
	MinHeartbeatInterval = 5 * time.Second
	MaxHeartbeatInterval = 1 * time.Hour

	// maxBackoff bounds the exponential backoff between heartbeat retries.
	maxBackoff = 5 * time.Minute
	// initialBackoff is the first retry delay after a heartbeat failure.
	initialBackoff = 2 * time.Second

	// httpTimeout is the per-request deadline for agent HTTP calls.
	httpTimeout = 10 * time.Second
)

// agentReport is the heartbeat payload sent to the central server. It contains
// only agent-reported, non-sensitive metadata.
type agentReport struct {
	ReportID     string `json:"report_id"`
	AgentVersion string `json:"agent_version"`
	Hostname     string `json:"hostname"`
	OS           string `json:"os"`
	Arch         string `json:"arch"`
	SentAt       int64  `json:"sent_at"`
}

// enrollmentResponse is the server's response to enrollment redemption.
type enrollmentResponse struct {
	Server struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"server"`
	Credential struct {
		ID    string `json:"id"`
		Scope string `json:"scope"`
	} `json:"credential"`
	Secret string `json:"secret"`
}

// config is the agent's runtime configuration. Values come from a JSON config
// file and are overridden by command-line flags.
type config struct {
	ServerURL         string        `json:"server_url"`
	CredentialFile    string        `json:"credential_file"`
	Scope             string        `json:"scope"`
	HeartbeatInterval time.Duration `json:"heartbeat_interval"`
}

func loadConfig(path string) (config, error) {
	cfg := config{
		CredentialFile:    DefaultCredentialFile,
		Scope:             DefaultScope,
		HeartbeatInterval: DefaultHeartbeatInterval,
	}
	if path == "" {
		return cfg, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return config{}, fmt.Errorf("agent: read config %q: %w", path, err)
	}
	if len(data) == 0 {
		return cfg, nil
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return config{}, fmt.Errorf("agent: parse config %q: %w", path, err)
	}
	if cfg.CredentialFile == "" {
		cfg.CredentialFile = DefaultCredentialFile
	}
	if cfg.Scope == "" {
		cfg.Scope = DefaultScope
	}
	if cfg.HeartbeatInterval < MinHeartbeatInterval || cfg.HeartbeatInterval > MaxHeartbeatInterval {
		return config{}, fmt.Errorf("agent: heartbeat_interval must be between %s and %s", MinHeartbeatInterval, MaxHeartbeatInterval)
	}
	return cfg, nil
}

// randomID returns a crypto-random hex identifier.
func randomID() (string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return hexEncode(raw), nil
}

func hexEncode(raw []byte) string {
	const chars = "0123456789abcdef"
	out := make([]byte, len(raw)*2)
	for i, b := range raw {
		out[i*2] = chars[b>>4]
		out[i*2+1] = chars[b&0xf]
	}
	return string(out)
}

// storeCredential writes the credential secret to file atomically. The file is
// created with mode 0600 and its parent directory with mode 0750. The secret is
// never logged or printed.
func storeCredential(path, secret string) error {
	if strings.TrimSpace(secret) == "" {
		return errors.New("agent: credential secret is empty")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("agent: create credential directory: %w", err)
	}

	tmp := filepath.Join(dir, fmt.Sprintf(".%s.tmp.%d", filepath.Base(path), os.Getpid()))
	if err := os.WriteFile(tmp, []byte(secret), 0o600); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("agent: write credential: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("agent: commit credential: %w", err)
	}
	return nil
}

// readCredential returns the stored credential secret. It never logs the value.
func readCredential(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("agent: read credential %q: %w", path, err)
	}
	return strings.TrimSpace(string(data)), nil
}

func mustParseServerURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("agent: invalid server URL %q: %w", raw, err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("agent: server URL %q must use http or https", raw)
	}
	if u.Host == "" {
		return nil, fmt.Errorf("agent: server URL %q must include a host", raw)
	}
	return u, nil
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) < 1 {
		fmt.Fprintln(stderr, "usage: configtwin-agent <version|enroll|run> [flags]")
		return 2
	}

	switch args[0] {
	case "version":
		fmt.Fprintln(stdout, version)
		return 0
	case "enroll":
		return runEnroll(args[1:], stdout, stderr)
	case "run":
		return runHeartbeat(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown subcommand %q\n", args[0])
		return 2
	}
}

func runEnroll(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("enroll", flag.ContinueOnError)
	flags.SetOutput(stderr)
	serverURL := flags.String("server-url", "", "central server base URL (required)")
	token := flags.String("token", "", "one-time enrollment token (required)")
	credentialFile := flags.String("credential-file", DefaultCredentialFile, "path to store the credential secret")
	scope := flags.String("scope", DefaultScope, "enrollment scope")
	configFile := flags.String("config", "", "path to JSON config file")
	if err := flags.Parse(args); err != nil {
		return 2
	}

	cfg, err := loadConfig(*configFile)
	if err != nil {
		fmt.Fprintf(stderr, "configuration error: %v\n", err)
		return 1
	}
	if *serverURL != "" {
		cfg.ServerURL = *serverURL
	}
	if *credentialFile != DefaultCredentialFile {
		cfg.CredentialFile = *credentialFile
	}
	if *scope != DefaultScope {
		cfg.Scope = *scope
	}
	if cfg.ServerURL == "" {
		fmt.Fprintln(stderr, "configuration error: --server-url is required")
		return 2
	}
	if *token == "" {
		fmt.Fprintln(stderr, "configuration error: --token is required")
		return 2
	}
	if err := validateScope(cfg.Scope); err != nil {
		fmt.Fprintf(stderr, "configuration error: invalid scope %q: %v\n", cfg.Scope, err)
		return 2
	}

	u, err := mustParseServerURL(cfg.ServerURL)
	if err != nil {
		fmt.Fprintf(stderr, "%v\n", err)
		return 2
	}

	redemption, err := redeem(u, *token, cfg.Scope, httpTimeout)
	if err != nil {
		// Generic failure so a wrong or used token is not distinguishable.
		fmt.Fprintln(stderr, "enrollment failed")
		return 1
	}

	if err := storeCredential(cfg.CredentialFile, redemption.Secret); err != nil {
		// Do not echo the secret.
		fmt.Fprintln(stderr, "could not store credential")
		return 1
	}

	fmt.Fprintf(stdout, "enrolled server %q (%s) with credential %s\n",
		redemption.Server.ID, redemption.Server.Name, redemption.Credential.ID)
	return 0
}

// redeemPOST redeems a one-time enrollment token and returns the credential.
// The raw secret is returned only here and is never logged.
func redeem(serverURL *url.URL, token string, scope string, timeout time.Duration) (enrollmentResponse, error) {
	endpoint := *serverURL
	endpoint.Path = "/api/v1/enrollments/redeem"

	payload, err := json.Marshal(map[string]string{"token": token})
	if err != nil {
		return enrollmentResponse{}, fmt.Errorf("agent: encode enrollment: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, endpoint.String(), bytes.NewReader(payload))
	if err != nil {
		return enrollmentResponse{}, fmt.Errorf("agent: build enrollment request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: timeout}
	response, err := client.Do(req)
	if err != nil {
		return enrollmentResponse{}, fmt.Errorf("agent: enrollment request: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusCreated {
		return enrollmentResponse{}, errors.New("agent: enrollment rejected")
	}

	var result enrollmentResponse
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		return enrollmentResponse{}, fmt.Errorf("agent: decode enrollment: %w", err)
	}
	if result.Secret == "" {
		return enrollmentResponse{}, errors.New("agent: enrollment did not issue a secret")
	}
	return result, nil
}

func runHeartbeat(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("run", flag.ContinueOnError)
	flags.SetOutput(stderr)
	serverURL := flags.String("server-url", "", "central server base URL (required)")
	credentialFile := flags.String("credential-file", DefaultCredentialFile, "path to the stored credential secret")
	interval := flags.Duration("heartbeat-interval", DefaultHeartbeatInterval, "heartbeat cadence")
	configFile := flags.String("config", "", "path to JSON config file")
	if err := flags.Parse(args); err != nil {
		return 2
	}

	cfg, err := loadConfig(*configFile)
	if err != nil {
		fmt.Fprintf(stderr, "configuration error: %v\n", err)
		return 1
	}
	if *serverURL != "" {
		cfg.ServerURL = *serverURL
	}
	if *credentialFile != DefaultCredentialFile {
		cfg.CredentialFile = *credentialFile
	}
	if *interval != DefaultHeartbeatInterval {
		cfg.HeartbeatInterval = *interval
	}
	if cfg.ServerURL == "" {
		fmt.Fprintln(stderr, "configuration error: --server-url is required")
		return 2
	}
	if err := validateScope(cfg.Scope); err != nil {
		fmt.Fprintf(stderr, "configuration error: invalid scope %q: %v\n", cfg.Scope, err)
		return 2
	}

	u, err := mustParseServerURL(cfg.ServerURL)
	if err != nil {
		fmt.Fprintf(stderr, "%v\n", err)
		return 2
	}

	logger := slog.New(slog.NewJSONHandler(stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	hostname, err := os.Hostname()
	if err != nil {
		hostname = "unknown"
	}

	report := agentReport{
		AgentVersion: version,
		Hostname:     hostname,
		OS:           runtime.GOOS,
		Arch:         runtime.GOARCH,
	}

	backoff := initialBackoff
	for {
		select {
		case <-ctx.Done():
			logger.Info("agent stopped")
			return 0
		default:
		}

		secret, err := readCredential(cfg.CredentialFile)
		if err != nil {
			logger.Warn("could not read credential", "error", "credential unavailable")
			select {
			case <-ctx.Done():
				return 0
			case <-time.After(backoff):
				backoff = nextBackoff(backoff)
				continue
			}
		}

		reportID, err := randomID()
		if err != nil {
			logger.Warn("could not generate report id", "error", "unavailable")
			select {
			case <-ctx.Done():
				return 0
			case <-time.After(backoff):
				backoff = nextBackoff(backoff)
				continue
			}
		}
		report.ReportID = reportID
		report.SentAt = time.Now().UTC().Unix()

		if err := postHeartbeat(u, secret, report, httpTimeout); err != nil {
			// Never log the secret; report only that the heartbeat failed.
			logger.Warn("heartbeat failed", "error", "heartbeat rejected")
			select {
			case <-ctx.Done():
				return 0
			case <-time.After(backoff):
				backoff = nextBackoff(backoff)
				continue
			}
		}

		backoff = initialBackoff
		logger.Info("heartbeat recorded", "report_id", reportID)

		select {
		case <-ctx.Done():
			logger.Info("agent stopped")
			return 0
		case <-time.After(cfg.HeartbeatInterval):
		}
	}
}

func postHeartbeat(serverURL *url.URL, secret string, report agentReport, timeout time.Duration) error {
	endpoint := *serverURL
	endpoint.Path = "/api/v1/agent/heartbeat"

	payload, err := json.Marshal(report)
	if err != nil {
		return fmt.Errorf("agent: encode heartbeat: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, endpoint.String(), bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("agent: build heartbeat request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	// The server identity is bound to the bearer credential; never send it in
	// the URL or body.
	req.Header.Set("Authorization", "Bearer "+secret)

	client := &http.Client{Timeout: timeout}
	response, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("agent: heartbeat request: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode == http.StatusUnauthorized {
		return errors.New("agent: credential invalid or revoked")
	}
	if response.StatusCode != http.StatusNoContent {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 256))
		return fmt.Errorf("agent: heartbeat returned %s: %s", response.Status, body)
	}
	return nil
}

func nextBackoff(d time.Duration) time.Duration {
	d *= 2
	if d > maxBackoff {
		d = maxBackoff
	}
	// Add jitter so concurrent agents do not retry in lockstep.
	jitter := randomJitter(d / 2)
	return d + jitter
}

func randomJitter(max time.Duration) time.Duration {
	if max <= 0 {
		return 0
	}
	raw := make([]byte, 8)
	if _, err := rand.Read(raw); err != nil {
		return 0
	}
	n := uint64(raw[0]) | uint64(raw[1])<<8 | uint64(raw[2])<<16 | uint64(raw[3])<<24
	return time.Duration(n % uint64(max))
}

// validateScope duplicates the server-side scope check so the agent rejects
// unsupported scopes locally without calling the server.
func validateScope(scope string) error {
	switch strings.TrimSpace(scope) {
	case "config:read", "config:write":
		return nil
	default:
		return errors.New("agent: invalid scope")
	}
}
