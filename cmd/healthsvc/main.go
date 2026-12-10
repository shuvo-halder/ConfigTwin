// Command healthsvc is the ConfigTwin service entrypoint.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"configtwin/internal/auth"
	"configtwin/internal/config"
	"configtwin/internal/database"
	"configtwin/internal/health"
	"configtwin/internal/httpapi"
	"configtwin/internal/servermgmt"
	"configtwin/internal/snapshots"
	"configtwin/internal/storage"
)

const (
	serviceName             = "configtwin-health"
	adminInputLimit         = 4 << 10
	startupPurgeTimeout     = 3 * time.Second
	credentialReadErrorHint = "expected two stdin lines: administrator email, then password"
)

// version is overridden at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("healthsvc", flag.ContinueOnError)
	flags.SetOutput(stderr)
	healthcheck := flags.Bool("healthcheck", false, "probe the local health endpoint and exit")
	createAdmin := flags.Bool("create-admin", false, "create the initial administrator from stdin and exit")
	showVersion := flags.Bool("version", false, "print version and exit")
	if err := flags.Parse(args); err != nil {
		return 2
	}

	if *showVersion {
		fmt.Fprintln(stdout, version)
		return 0
	}

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(stderr, "configuration error: %v\n", err)
		return 1
	}

	if *healthcheck {
		if err := checkHealth(cfg.ListenAddr); err != nil {
			fmt.Fprintf(stderr, "healthcheck failed: %v\n", err)
			return 1
		}
		return 0
	}

	logger := slog.New(slog.NewJSONHandler(stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	if *createAdmin {
		return createInitialAdmin(cfg, stdin, stdout, stderr, logger)
	}

	store, err := storage.Open(cfg.DataDir)
	if err != nil {
		logger.Error("could not open persistent storage", "error", err)
		return 1
	}
	instanceID, err := store.InstanceID()
	if err != nil {
		logger.Error("could not load instance id", "error", err)
		return 1
	}

	db, err := database.Open(context.Background(), cfg.DBPath)
	if err != nil {
		logger.Error("could not open database", "error", err)
		return 1
	}
	defer func() {
		if err := db.Close(); err != nil {
			logger.Error("could not close database", "error", err)
		}
	}()

	authService, err := auth.NewService(db.SQL(), auth.DefaultPasswordParams, cfg.SessionTTL)
	if err != nil {
		logger.Error("could not initialise authentication", "error", err)
		return 1
	}

	serverService, err := servermgmt.NewService(db.SQL(), cfg.EnrollmentTTL)
	if err != nil {
		logger.Error("could not initialise server management", "error", err)
		return 1
	}

	snapshotService, err := snapshots.NewService(db.SQL())
	if err != nil {
		logger.Error("could not initialise snapshot storage", "error", err)
		return 1
	}

	purgeCtx, cancelPurge := context.WithTimeout(context.Background(), startupPurgeTimeout)
	removed, err := authService.PurgeExpiredSessions(purgeCtx)
	if err != nil {
		logger.Warn("could not purge expired sessions", "error", err)
	} else if removed > 0 {
		logger.Info("purged expired sessions", "count", removed)
	}
	removedTokens, err := serverService.PurgeExpiredEnrollmentTokens(purgeCtx)
	if err != nil {
		logger.Warn("could not purge expired enrollment tokens", "error", err)
	} else if removedTokens > 0 {
		logger.Info("purged expired enrollment tokens", "count", removedTokens)
	}
	removedBlobs, err := snapshotService.PurgeOrphanBlobs(purgeCtx)
	cancelPurge()
	if err != nil {
		logger.Warn("could not purge orphan snapshot blobs", "error", err)
	} else if removedBlobs > 0 {
		logger.Info("purged orphan snapshot blobs", "count", removedBlobs)
	}

	healthHandler, err := health.New(health.Options{
		Service:    serviceName,
		Version:    version,
		Readiness:  readiness{store: store, db: db},
		InstanceID: store.InstanceID,
	})
	if err != nil {
		logger.Error("could not build health handler", "error", err)
		return 1
	}

	handler, err := httpapi.New(httpapi.Options{
		Health:              healthHandler,
		Auth:                authService,
		Servers:             serverService,
		Snapshots:           snapshotService,
		Logger:              logger,
		SecureCookies:       cfg.SecureCookies,
		LoginRateLimit:      cfg.LoginRateLimit,
		EnrollmentRateLimit: cfg.EnrollmentRateLimit,
	})
	if err != nil {
		logger.Error("could not build HTTP handler", "error", err)
		return 1
	}

	server := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}

	listener, err := net.Listen("tcp", cfg.ListenAddr)
	if err != nil {
		logger.Error("could not bind listener", "addr", cfg.ListenAddr, "error", err)
		return 1
	}
	defer listener.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		errCh <- server.Serve(listener)
	}()

	logger.Info("service started",
		"service", serviceName,
		"version", version,
		"addr", listener.Addr().String(),
		"data_dir", cfg.DataDir,
		"instance_id", instanceID,
		"session_ttl", cfg.SessionTTL.String(),
		"enrollment_ttl", cfg.EnrollmentTTL.String(),
		"login_rate_limit", cfg.LoginRateLimit,
		"enrollment_rate_limit", cfg.EnrollmentRateLimit,
		"secure_cookies", cfg.SecureCookies,
	)

	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return 0
		}
		logger.Error("server stopped unexpectedly", "error", err)
		return 1
	case <-ctx.Done():
		logger.Info("shutdown signal received")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
		_ = server.Close()
		return 1
	}
	if err := <-errCh; err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("server shutdown returned an error", "error", err)
		return 1
	}

	logger.Info("service stopped")
	return 0
}

// readiness combines the Phase 00 storage probe with a database query so the
// service only reports ready when both persistent systems are usable.
type readiness struct {
	store *storage.Store
	db    *database.DB
}

func (r readiness) Probe() error {
	if err := r.store.Probe(); err != nil {
		return err
	}
	return r.db.Probe()
}

func createInitialAdmin(cfg config.Config, stdin io.Reader, stdout, stderr io.Writer, logger *slog.Logger) int {
	db, err := database.Open(context.Background(), cfg.DBPath)
	if err != nil {
		logger.Error("could not open database", "error", err)
		return 1
	}
	defer func() {
		if err := db.Close(); err != nil {
			logger.Error("could not close database", "error", err)
		}
	}()

	authService, err := auth.NewService(db.SQL(), auth.DefaultPasswordParams, cfg.SessionTTL)
	if err != nil {
		logger.Error("could not initialise authentication", "error", err)
		return 1
	}

	email, password, err := readAdminCredentials(stdin)
	if err != nil {
		fmt.Fprintf(stderr, "could not read administrator credentials: %v (%s)\n", err, credentialReadErrorHint)
		return 1
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if _, err := authService.CreateInitialAdmin(ctx, email, password); err != nil {
		if errors.Is(err, auth.ErrAdminExists) {
			fmt.Fprintln(stderr, "an administrator already exists; refusing to create another")
			return 1
		}
		fmt.Fprintf(stderr, "could not create initial administrator: %v\n", err)
		return 1
	}

	fmt.Fprintln(stdout, "initial administrator created")
	return 0
}

// readAdminCredentials reads email and password from separate stdin lines so
// the password never appears in process arguments or logs.
func readAdminCredentials(stdin io.Reader) (string, string, error) {
	reader := bufio.NewReader(io.LimitReader(stdin, adminInputLimit))

	readLine := func(label string) (string, error) {
		line, err := reader.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return "", err
		}
		if line == "" && errors.Is(err, io.EOF) {
			return "", fmt.Errorf("missing %s", label)
		}
		line = strings.TrimSuffix(line, "\n")
		line = strings.TrimSuffix(line, "\r")
		return line, nil
	}

	email, err := readLine("administrator email")
	if err != nil {
		return "", "", err
	}
	password, err := readLine("administrator password")
	if err != nil {
		return "", "", err
	}
	return email, password, nil
}

func checkHealth(listenAddr string) error {
	url, err := healthURL(listenAddr)
	if err != nil {
		return err
	}

	client := &http.Client{Timeout: 3 * time.Second}
	response, err := client.Get(url)
	if err != nil {
		return err
	}
	defer response.Body.Close()

	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s returned %s", url, response.Status)
	}
	return nil
}

func healthURL(listenAddr string) (string, error) {
	host, port, err := net.SplitHostPort(listenAddr)
	if err != nil {
		return "", fmt.Errorf("invalid listen address %q: %w", listenAddr, err)
	}

	switch host {
	case "", "0.0.0.0", "::":
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port) + "/healthz", nil
}
