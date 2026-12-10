// Command configtwin-agent collects allowlisted configuration files and pushes
// them to a ConfigTwin service using a scoped server credential.
package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"configtwin/internal/snapshots"
)

const (
	credentialEnv = "CONFIGTWIN_CREDENTIAL"
	uploadPath    = "/api/v1/agent/snapshots"
)

// version is overridden at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("configtwin-agent", flag.ContinueOnError)
	flags.SetOutput(stderr)

	server := flags.String("server", "", "ConfigTwin base URL, for example https://configtwin.internal")
	credential := flags.String("credential", os.Getenv(credentialEnv), "server credential secret (prefer the "+credentialEnv+" environment variable)")
	paths := flags.String("paths", "", "comma-separated allowlisted absolute file paths to collect")
	interval := flags.Duration("interval", 0, "collection interval; zero collects once")
	once := flags.Bool("once", false, "collect once even when -interval is set")
	timeout := flags.Duration("timeout", 30*time.Second, "HTTP request timeout")
	showVersion := flags.Bool("version", false, "print version and exit")

	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *showVersion {
		fmt.Fprintln(stdout, version)
		return 0
	}

	baseURL := strings.TrimRight(strings.TrimSpace(*server), "/")
	secret := strings.TrimSpace(*credential)
	list, err := parsePaths(*paths)
	if err != nil {
		fmt.Fprintf(stderr, "configuration error: %v\n", err)
		return 1
	}
	if baseURL == "" {
		fmt.Fprintln(stderr, "configuration error: -server is required")
		return 1
	}
	if secret == "" {
		fmt.Fprintf(stderr, "configuration error: a credential is required via -credential or %s\n", credentialEnv)
		return 1
	}
	if *timeout <= 0 {
		fmt.Fprintln(stderr, "configuration error: -timeout must be positive")
		return 1
	}
	if *interval < 0 {
		fmt.Fprintln(stderr, "configuration error: -interval must not be negative")
		return 1
	}

	client := &http.Client{Timeout: *timeout}
	collectAndUpload := func() error {
		files, err := collect(list)
		if err != nil {
			return err
		}
		return upload(client, baseURL, secret, files)
	}

	if *once || *interval == 0 {
		if err := collectAndUpload(); err != nil {
			fmt.Fprintf(stderr, "collection failed: %v\n", err)
			return 1
		}
		return 0
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := collectAndUpload(); err != nil {
		fmt.Fprintf(stderr, "collection failed: %v\n", err)
	}

	ticker := time.NewTicker(*interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return 0
		case <-ticker.C:
			if err := collectAndUpload(); err != nil {
				fmt.Fprintf(stderr, "collection failed: %v\n", err)
			}
		}
	}
}

func parsePaths(raw string) ([]string, error) {
	var paths []string
	for _, part := range strings.Split(raw, ",") {
		path := strings.TrimSpace(part)
		if path == "" {
			continue
		}
		if !filepath.IsAbs(path) {
			return nil, fmt.Errorf("path %q must be absolute", path)
		}
		paths = append(paths, path)
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("-paths must list at least one absolute file path")
	}
	return paths, nil
}

func collect(paths []string) ([]snapshots.FileInput, error) {
	files := make([]snapshots.FileInput, 0, len(paths))
	totalBytes := int64(0)

	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return nil, fmt.Errorf("stat %q: %w", path, err)
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("path %q is not a regular file", path)
		}
		if info.Size() > snapshots.MaxFileBytes {
			return nil, fmt.Errorf("file %q exceeds %d bytes", path, snapshots.MaxFileBytes)
		}

		content, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read %q: %w", path, err)
		}
		totalBytes += int64(len(content))
		if totalBytes > snapshots.MaxSnapshotBytes {
			return nil, fmt.Errorf("collected files exceed %d bytes", snapshots.MaxSnapshotBytes)
		}

		files = append(files, snapshots.FileInput{
			Path:    path,
			Content: content,
			Mode:    fmt.Sprintf("%04o", info.Mode().Perm()),
		})
	}
	return files, nil
}

type uploadPayload struct {
	CollectedAt  time.Time             `json:"collected_at"`
	AgentVersion string                `json:"agent_version"`
	Files        []snapshots.FileInput `json:"files"`
}

func upload(client *http.Client, baseURL, secret string, files []snapshots.FileInput) error {
	body, err := json.Marshal(uploadPayload{
		CollectedAt:  time.Now().UTC(),
		AgentVersion: version,
		Files:        files,
	})
	if err != nil {
		return fmt.Errorf("encode snapshot: %w", err)
	}

	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	if _, err := writer.Write(body); err != nil {
		return fmt.Errorf("compress snapshot: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("compress snapshot: %w", err)
	}

	request, err := http.NewRequest(http.MethodPost, baseURL+uploadPath, &compressed)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Content-Encoding", "gzip")
	request.Header.Set("Authorization", "Bearer "+secret)

	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("upload snapshot: %w", err)
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 64*1024))

	if response.StatusCode < 200 || response.StatusCode > 299 {
		return fmt.Errorf("upload snapshot: server returned %d", response.StatusCode)
	}
	return nil
}
