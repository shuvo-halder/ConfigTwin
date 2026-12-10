//go:build smoke

// Package smoke contains a local end-to-end test for the built health service.
// It does not require Docker: run it with:
//
//	go test -tags=smoke -count=1 ./test/smoke
package smoke

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	readyTimeout = 15 * time.Second

	adminEmail    = "admin@example.com"
	adminPassword = "correct horse battery staple"
)

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestLocalHealthService(t *testing.T) {
	root := moduleRoot(t)
	binary := filepath.Join(t.TempDir(), "healthsvc")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}

	build := exec.Command("go", "build", "-trimpath", "-o", binary, "./cmd/healthsvc")
	build.Dir = root
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build failed: %v\n%s", err, output)
	}

	agentBinary := filepath.Join(t.TempDir(), "configtwin-agent")
	if runtime.GOOS == "windows" {
		agentBinary += ".exe"
	}
	agentBuild := exec.Command("go", "build", "-trimpath", "-o", agentBinary, "./cmd/configtwin-agent")
	agentBuild.Dir = root
	if output, err := agentBuild.CombinedOutput(); err != nil {
		t.Fatalf("agent build failed: %v\n%s", err, output)
	}

	port := freePort(t)
	addr := "127.0.0.1:" + port
	baseURL := "http://" + addr
	dataDir := filepath.Join(t.TempDir(), "data")

	createAdmin(t, binary, addr, dataDir)
	assertDuplicateAdminRejected(t, binary, addr, dataDir)
	if _, err := os.Stat(filepath.Join(dataDir, "configtwin.db")); err != nil {
		t.Fatalf("database file was not created: %v", err)
	}

	client := &http.Client{Timeout: 5 * time.Second}
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	authClient := &http.Client{Jar: jar, Timeout: 5 * time.Second}

	first, firstLogs := startService(t, binary, addr, dataDir)
	defer stopService(first)

	ready := waitReady(t, client, baseURL, firstLogs)
	instanceID, ok := ready["instance_id"].(string)
	if !ok || !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(instanceID) {
		t.Fatalf("unexpected instance_id = %v", ready["instance_id"])
	}

	status, headers, health := getJSON(t, client, baseURL+"/healthz")
	if status != http.StatusOK {
		t.Fatalf("/healthz status = %d, want 200\nlogs:\n%s", status, firstLogs)
	}
	if !strings.HasPrefix(headers.Get("Content-Type"), "application/json") {
		t.Errorf("/healthz Content-Type = %q", headers.Get("Content-Type"))
	}
	if health["status"] != "ok" {
		t.Errorf("/healthz status field = %v", health["status"])
	}

	assertNotFound(t, client, baseURL+"/metrics")
	assertMethodNotAllowed(t, client, baseURL+"/healthz")
	assertBinaryHealthcheck(t, binary, addr, dataDir)

	// Authentication must start unauthenticated, accept the bootstrapped
	// administrator, and keep the session server-side.
	if status, _, _ := getJSON(t, authClient, baseURL+"/api/v1/auth/session"); status != http.StatusUnauthorized {
		t.Fatalf("session before login status = %d, want 401", status)
	}

	status, _, loginBody := postJSON(t, authClient, baseURL+"/api/v1/auth/login", map[string]string{
		"email":    adminEmail,
		"password": adminPassword,
	})
	if status != http.StatusOK {
		t.Fatalf("login status = %d, want 200: %s\nlogs:\n%s", status, loginBody, firstLogs)
	}
	if strings.Contains(string(loginBody), adminPassword) || strings.Contains(string(loginBody), "token") {
		t.Fatalf("login response exposes credentials or tokens: %s", loginBody)
	}

	status, _, sessionBody := getJSON(t, authClient, baseURL+"/api/v1/auth/session")
	if status != http.StatusOK {
		t.Fatalf("session after login status = %d, want 200: %v", status, sessionBody)
	}

	// Phase 02: server groups, registration, one-time enrollment, and scoped
	// credential rotation/revocation.
	if status, _, _ := getJSON(t, client, baseURL+"/api/v1/server-groups"); status != http.StatusUnauthorized {
		t.Fatalf("server groups without a session status = %d, want 401", status)
	}

	status, _, groupBody := postJSON(t, authClient, baseURL+"/api/v1/server-groups", map[string]string{
		"name":        "web",
		"description": "web tier",
	})
	if status != http.StatusCreated {
		t.Fatalf("create group status = %d, want 201: %s", status, groupBody)
	}
	var group struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(groupBody, &group); err != nil {
		t.Fatal(err)
	}
	if group.ID == "" {
		t.Fatalf("create group response has no id: %s", groupBody)
	}

	status, _, serverBody := postJSON(t, authClient, baseURL+"/api/v1/servers", map[string]any{
		"name":     "web-1",
		"group_id": group.ID,
	})
	if status != http.StatusCreated {
		t.Fatalf("create server status = %d, want 201: %s", status, serverBody)
	}
	var server struct {
		ID      string  `json:"id"`
		GroupID *string `json:"group_id"`
	}
	if err := json.Unmarshal(serverBody, &server); err != nil {
		t.Fatal(err)
	}
	if server.ID == "" || server.GroupID == nil || *server.GroupID != group.ID {
		t.Fatalf("create server response = %s", serverBody)
	}

	status, _, enrollmentBody := postJSON(t, authClient, baseURL+"/api/v1/servers/"+server.ID+"/enrollment-tokens", map[string]string{
		"scope": "config:read",
	})
	if status != http.StatusCreated {
		t.Fatalf("create enrollment token status = %d, want 201: %s", status, enrollmentBody)
	}
	var enrollment struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(enrollmentBody, &enrollment); err != nil {
		t.Fatal(err)
	}
	if enrollment.Token == "" {
		t.Fatalf("create enrollment token response has no token: %s", enrollmentBody)
	}

	status, _, redeemBody := postJSON(t, client, baseURL+"/api/v1/enrollments/redeem", map[string]string{
		"token": enrollment.Token,
	})
	if status != http.StatusCreated {
		t.Fatalf("redeem enrollment status = %d, want 201: %s", status, redeemBody)
	}
	var redemption struct {
		Server struct {
			ID string `json:"id"`
		} `json:"server"`
		Credential struct {
			ID    string `json:"id"`
			Scope string `json:"scope"`
		} `json:"credential"`
		Secret string `json:"secret"`
	}
	if err := json.Unmarshal(redeemBody, &redemption); err != nil {
		t.Fatal(err)
	}
	if redemption.Server.ID != server.ID || redemption.Credential.ID == "" || redemption.Credential.Scope != "config:read" || redemption.Secret == "" {
		t.Fatalf("redeem enrollment response = %s", redeemBody)
	}
	if strings.Contains(string(redeemBody), enrollment.Token) {
		t.Fatal("redeem response echoed the raw enrollment token")
	}

	if status, _, body := postJSON(t, client, baseURL+"/api/v1/enrollments/redeem", map[string]string{
		"token": enrollment.Token,
	}); status != http.StatusUnauthorized {
		t.Fatalf("second redeem status = %d, want 401: %s", status, body)
	}

	status, _, credentialList := getJSON(t, authClient, baseURL+"/api/v1/servers/"+server.ID+"/credentials")
	if status != http.StatusOK {
		t.Fatalf("list credentials status = %d, want 200: %v", status, credentialList)
	}
	encodedList, _ := json.Marshal(credentialList)
	if strings.Contains(string(encodedList), redemption.Secret) {
		t.Fatal("credential list exposed the raw credential secret")
	}

	status, _, rotateBody := postJSON(t, authClient, baseURL+"/api/v1/credentials/"+redemption.Credential.ID+"/rotate", nil)
	if status != http.StatusCreated {
		t.Fatalf("rotate credential status = %d, want 201: %s", status, rotateBody)
	}
	var rotated struct {
		Credential struct {
			ID string `json:"id"`
		} `json:"credential"`
		Secret string `json:"secret"`
	}
	if err := json.Unmarshal(rotateBody, &rotated); err != nil {
		t.Fatal(err)
	}
	if rotated.Credential.ID == "" || rotated.Secret == "" || rotated.Credential.ID == redemption.Credential.ID {
		t.Fatalf("rotate credential response = %s", rotateBody)
	}

	if status, _, body := postJSON(t, authClient, baseURL+"/api/v1/credentials/"+redemption.Credential.ID+"/rotate", nil); status != http.StatusConflict {
		t.Fatalf("rotate revoked credential status = %d, want 409: %s", status, body)
	}
	if status, _, body := postJSON(t, authClient, baseURL+"/api/v1/credentials/"+rotated.Credential.ID+"/revoke", nil); status != http.StatusNoContent {
		t.Fatalf("revoke credential status = %d, want 204: %s", status, body)
	}

	// Phase 03: a write-scoped credential collects allowlisted files through the
	// agent binary, and an administrator reads the resulting snapshot.
	status, _, writeEnrollmentBody := postJSON(t, authClient, baseURL+"/api/v1/servers/"+server.ID+"/enrollment-tokens", map[string]string{
		"scope": "config:write",
	})
	if status != http.StatusCreated {
		t.Fatalf("create write enrollment token status = %d, want 201: %s", status, writeEnrollmentBody)
	}
	var writeEnrollment struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(writeEnrollmentBody, &writeEnrollment); err != nil {
		t.Fatal(err)
	}
	if writeEnrollment.Token == "" {
		t.Fatalf("create write enrollment token response = %s", writeEnrollmentBody)
	}

	status, _, writeRedeemBody := postJSON(t, client, baseURL+"/api/v1/enrollments/redeem", map[string]string{
		"token": writeEnrollment.Token,
	})
	if status != http.StatusCreated {
		t.Fatalf("redeem write enrollment status = %d, want 201: %s", status, writeRedeemBody)
	}
	var writeRedemption struct {
		Credential struct {
			Scope string `json:"scope"`
		} `json:"credential"`
		Secret string `json:"secret"`
	}
	if err := json.Unmarshal(writeRedeemBody, &writeRedemption); err != nil {
		t.Fatal(err)
	}
	if writeRedemption.Credential.Scope != "config:write" || writeRedemption.Secret == "" {
		t.Fatalf("write redemption response = %s", writeRedeemBody)
	}

	configFile := filepath.Join(t.TempDir(), "app.conf")
	const configContent = "enabled=true\n"
	if err := os.WriteFile(configFile, []byte(configContent), 0o600); err != nil {
		t.Fatal(err)
	}

	agent := exec.Command(agentBinary,
		"-server", baseURL,
		"-credential", writeRedemption.Secret,
		"-paths", configFile,
		"-once",
	)
	agentOutput, err := agent.CombinedOutput()
	if err != nil {
		t.Fatalf("agent collection failed: %v\n%s", err, agentOutput)
	}
	if bytes.Contains(agentOutput, []byte(writeRedemption.Secret)) {
		t.Fatal("agent output exposed the credential secret")
	}

	status, body := getRaw(t, authClient, baseURL+"/api/v1/servers/"+server.ID+"/snapshots")
	if status != http.StatusOK {
		t.Fatalf("list snapshots status = %d, want 200: %s", status, body)
	}
	var snapshotList struct {
		Snapshots []struct {
			ID        string `json:"id"`
			ServerID  string `json:"server_id"`
			FileCount int    `json:"file_count"`
		} `json:"snapshots"`
	}
	if strings.Contains(string(body), writeRedemption.Secret) {
		t.Fatal("snapshot list exposed the credential secret")
	}
	if err := json.Unmarshal(body, &snapshotList); err != nil {
		t.Fatal(err)
	}
	if len(snapshotList.Snapshots) != 1 {
		t.Fatalf("snapshot list = %s, want exactly one snapshot", body)
	}
	snapshot := snapshotList.Snapshots[0]
	if snapshot.ID == "" || snapshot.ServerID != server.ID || snapshot.FileCount != 1 {
		t.Fatalf("snapshot list entry = %+v", snapshot)
	}

	status, body = getRaw(t, authClient, baseURL+"/api/v1/snapshots/"+snapshot.ID)
	if status != http.StatusOK {
		t.Fatalf("get snapshot status = %d, want 200: %s", status, body)
	}
	if bytes.Contains(body, []byte(configContent)) {
		t.Fatal("snapshot metadata response included file content")
	}
	var snapshotDetail struct {
		Snapshot struct {
			ID          string `json:"id"`
			ContentHash string `json:"content_hash"`
		} `json:"snapshot"`
		Files []struct {
			Path string `json:"path"`
			Size int64  `json:"size"`
		} `json:"files"`
	}
	if err := json.Unmarshal(body, &snapshotDetail); err != nil {
		t.Fatal(err)
	}
	if snapshotDetail.Snapshot.ID != snapshot.ID || snapshotDetail.Snapshot.ContentHash == "" {
		t.Fatalf("snapshot detail = %s", body)
	}
	if len(snapshotDetail.Files) != 1 || snapshotDetail.Files[0].Size != int64(len(configContent)) {
		t.Fatalf("snapshot files = %+v", snapshotDetail.Files)
	}

	status, fileBody := getRaw(t, authClient, baseURL+"/api/v1/snapshots/"+snapshot.ID+"/files/"+url.PathEscape(snapshotDetail.Files[0].Path))
	if status != http.StatusOK {
		t.Fatalf("get snapshot file status = %d, want 200: %s", status, fileBody)
	}
	if string(fileBody) != configContent {
		t.Fatalf("snapshot file content = %q, want %q", fileBody, configContent)
	}

	// The agent credential is scoped to writes only.
	response, err := http.NewRequest(http.MethodGet, baseURL+"/api/v1/agent/whoami", nil)
	if err != nil {
		t.Fatal(err)
	}
	response.Header.Set("Authorization", "Bearer "+writeRedemption.Secret)
	writeResponse, err := client.Do(response)
	if err != nil {
		t.Fatal(err)
	}
	writeResponse.Body.Close()
	if writeResponse.StatusCode != http.StatusUnauthorized {
		t.Fatalf("read-only whoami with write scope status = %d, want 401", writeResponse.StatusCode)
	}

	// The unauthenticated endpoints must work without credentials. They are
	// kept private by binding to loopback / Docker private networks instead.
	stopService(first)

	second, secondLogs := startService(t, binary, addr, dataDir)
	defer stopService(second)

	restarted := waitReady(t, client, baseURL, secondLogs)
	if restarted["instance_id"] != instanceID {
		t.Fatalf("instance id did not persist across restart: %v != %s", restarted["instance_id"], instanceID)
	}

	// Sessions are database-backed, so they survive a service restart.
	if status, _, body := getJSON(t, authClient, baseURL+"/api/v1/auth/session"); status != http.StatusOK {
		t.Fatalf("session after restart status = %d, want 200: %v\nlogs:\n%s", status, body, secondLogs)
	}

	// Phase 03 snapshots are database-backed and survive the restart too.
	status, body = getRaw(t, authClient, baseURL+"/api/v1/servers/"+server.ID+"/snapshots")
	if status != http.StatusOK {
		t.Fatalf("snapshots after restart status = %d, want 200: %s", status, body)
	}
	var restartedSnapshots struct {
		Snapshots []struct {
			ID string `json:"id"`
		} `json:"snapshots"`
	}
	if err := json.Unmarshal(body, &restartedSnapshots); err != nil {
		t.Fatal(err)
	}
	if len(restartedSnapshots.Snapshots) != 1 || restartedSnapshots.Snapshots[0].ID != snapshot.ID {
		t.Fatalf("snapshots after restart = %s", body)
	}

	// Phase 02 state is also database-backed and must survive the restart.
	if status, _, body := getJSON(t, authClient, baseURL+"/api/v1/server-groups/"+group.ID); status != http.StatusOK {
		t.Fatalf("group after restart status = %d, want 200: %v", status, body)
	}
	if status, _, body := getJSON(t, authClient, baseURL+"/api/v1/servers/"+server.ID); status != http.StatusOK {
		t.Fatalf("server after restart status = %d, want 200: %v", status, body)
	}
	if status, _, body := getJSON(t, authClient, baseURL+"/api/v1/servers/"+server.ID+"/credentials"); status != http.StatusOK {
		t.Fatalf("credentials after restart status = %d, want 200: %v", status, body)
	}

	if status, _, body := postJSON(t, authClient, baseURL+"/api/v1/auth/logout", nil); status != http.StatusNoContent {
		t.Fatalf("logout status = %d, want 204: %s", status, body)
	}
	if status, _, _ := getJSON(t, authClient, baseURL+"/api/v1/auth/session"); status != http.StatusUnauthorized {
		t.Fatalf("session after logout status = %d, want 401", status)
	}

	// Readiness must fail when persistent storage disappears.
	if err := os.RemoveAll(dataDir); err != nil {
		t.Logf("could not remove data directory for readiness-failure check: %v", err)
	} else {
		status, _, payload := getJSON(t, client, baseURL+"/readyz")
		if status != http.StatusServiceUnavailable {
			t.Fatalf("/readyz after storage removal status = %d, want 503 (payload %v)\nlogs:\n%s", status, payload, secondLogs)
		}
		encoded, _ := json.Marshal(payload)
		if strings.Contains(string(encoded), dataDir) {
			t.Fatalf("/readyz leaked storage path: %s", encoded)
		}
	}
}

func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not find go.mod above %q", dir)
		}
		dir = parent
	}
}

func freePort(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	_, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	return port
}

func serviceEnv(addr, dataDir string) []string {
	environ := make(map[string]string, len(os.Environ())+3)
	for _, entry := range os.Environ() {
		key, value, found := strings.Cut(entry, "=")
		if found {
			environ[key] = value
		}
	}
	for key, value := range map[string]string{
		"LISTEN_ADDR":           addr,
		"DATA_DIR":              dataDir,
		"SHUTDOWN_TIMEOUT":      "5s",
		"SESSION_COOKIE_SECURE": "false",
	} {
		environ[key] = value
	}

	result := make([]string, 0, len(environ))
	for key, value := range environ {
		result = append(result, key+"="+value)
	}
	return result
}

func startService(t *testing.T, binary, addr, dataDir string) (*exec.Cmd, *syncBuffer) {
	t.Helper()
	logs := &syncBuffer{}
	cmd := exec.Command(binary)
	cmd.Env = serviceEnv(addr, dataDir)
	cmd.Stdout = logs
	cmd.Stderr = logs
	if err := cmd.Start(); err != nil {
		t.Fatalf("start service: %v", err)
	}
	return cmd, logs
}

func stopService(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
}

func waitReady(t *testing.T, client *http.Client, baseURL string, logs *syncBuffer) map[string]any {
	t.Helper()
	deadline := time.Now().Add(readyTimeout)
	var lastErr error

	for time.Now().Before(deadline) {
		response, err := client.Get(baseURL + "/readyz")
		if err != nil {
			lastErr = err
			time.Sleep(100 * time.Millisecond)
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		response.Body.Close()

		if response.StatusCode == http.StatusOK {
			var payload map[string]any
			if err := json.Unmarshal(body, &payload); err != nil {
				t.Fatalf("ready response is not JSON: %v\n%s", err, body)
			}
			return payload
		}
		lastErr = fmt.Errorf("status %d: %s", response.StatusCode, body)
		time.Sleep(100 * time.Millisecond)
	}

	t.Fatalf("service was not ready within %s: %v\nlogs:\n%s", readyTimeout, lastErr, logs.String())
	return nil
}

func getJSON(t *testing.T, client *http.Client, url string) (int, http.Header, map[string]any) {
	t.Helper()
	response, err := client.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer response.Body.Close()

	body, err := io.ReadAll(io.LimitReader(response.Body, 4096))
	if err != nil {
		t.Fatalf("read %s: %v", url, err)
	}

	var payload map[string]any
	if strings.HasPrefix(response.Header.Get("Content-Type"), "application/json") {
		if err := json.Unmarshal(body, &payload); err != nil {
			t.Fatalf("decode %s: %v\n%s", url, err, body)
		}
	}
	return response.StatusCode, response.Header, payload
}

func getRaw(t *testing.T, client *http.Client, url string) (int, []byte) {
	t.Helper()

	response, err := client.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer response.Body.Close()

	body, err := io.ReadAll(io.LimitReader(response.Body, 64*1024))
	if err != nil {
		t.Fatalf("read %s: %v", url, err)
	}
	return response.StatusCode, body
}

func assertNotFound(t *testing.T, client *http.Client, url string) {
	t.Helper()
	status, _, _ := getJSON(t, client, url)
	if status != http.StatusNotFound {
		t.Fatalf("GET %s status = %d, want 404", url, status)
	}
}

func assertMethodNotAllowed(t *testing.T, client *http.Client, url string) {
	t.Helper()
	response, err := client.Post(url, "application/json", nil)
	if err != nil {
		t.Fatalf("POST %s: %v", url, err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST %s status = %d, want 405", url, response.StatusCode)
	}
	if allow := response.Header.Get("Allow"); !strings.Contains(allow, http.MethodGet) {
		t.Errorf("POST %s Allow = %q, want GET", url, allow)
	}
}

func assertBinaryHealthcheck(t *testing.T, binary, addr, dataDir string) {
	t.Helper()
	cmd := exec.Command(binary, "-healthcheck")
	cmd.Env = serviceEnv(addr, dataDir)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("binary -healthcheck failed: %v\n%s", err, output)
	}
}

func createAdmin(t *testing.T, binary, addr, dataDir string) {
	t.Helper()

	cmd := exec.Command(binary, "-create-admin")
	cmd.Env = serviceEnv(addr, dataDir)
	cmd.Stdin = strings.NewReader(adminEmail + "\n" + adminPassword + "\n")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("binary -create-admin failed: %v\n%s", err, output)
	}
	if bytes.Contains(output, []byte(adminPassword)) {
		t.Fatal("binary -create-admin printed the plaintext password")
	}
}

func assertDuplicateAdminRejected(t *testing.T, binary, addr, dataDir string) {
	t.Helper()

	cmd := exec.Command(binary, "-create-admin")
	cmd.Env = serviceEnv(addr, dataDir)
	cmd.Stdin = strings.NewReader("second@example.com\n" + adminPassword + "\n")
	output, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatal("second binary -create-admin succeeded, want refusal")
	}
	if !strings.Contains(strings.ToLower(string(output)), "already exists") {
		t.Fatalf("second binary -create-admin output = %q, want already-exists error", output)
	}
}

func postJSON(t *testing.T, client *http.Client, url string, payload any) (int, http.Header, []byte) {
	t.Helper()

	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")

	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("POST %s: %v", url, err)
	}
	defer response.Body.Close()

	responseBody, err := io.ReadAll(io.LimitReader(response.Body, 64*1024))
	if err != nil {
		t.Fatalf("read %s: %v", url, err)
	}
	return response.StatusCode, response.Header, responseBody
}
