package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"configtwin/internal/auth"
	"configtwin/internal/database"
	"configtwin/internal/health"
	"configtwin/internal/httpapi"
	"configtwin/internal/servermgmt"
	"configtwin/internal/snapshots"
)

const (
	testEmail    = "admin@example.com"
	testPassword = "correct horse battery staple"
)

var testParams = auth.PasswordParams{Iterations: 1_000, SaltLength: 16, KeyLength: 32}

type probeFunc func() error

func (f probeFunc) Probe() error { return f() }

type fixture struct {
	server    *httptest.Server
	handler   http.Handler
	service   *auth.Service
	servers   *servermgmt.Service
	snapshots *snapshots.Service
	db        *database.DB
	client    *http.Client
}

type fixtureOptions struct {
	probeErr            error
	secureCookies       bool
	loginRateLimit      int
	enrollmentRateLimit int
}

func newFixture(t *testing.T, options fixtureOptions) *fixture {
	t.Helper()

	db, err := database.Open(context.Background(), filepath.Join(t.TempDir(), "api.db"))
	if err != nil {
		t.Fatalf("database.Open() error = %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("database.Close() error = %v", err)
		}
	})

	service, err := auth.NewService(db.SQL(), testParams, time.Hour)
	if err != nil {
		t.Fatalf("auth.NewService() error = %v", err)
	}

	serverService, err := servermgmt.NewService(db.SQL(), 15*time.Minute)
	if err != nil {
		t.Fatalf("servermgmt.NewService() error = %v", err)
	}

	snapshotService, err := snapshots.NewService(db.SQL())
	if err != nil {
		t.Fatalf("snapshots.NewService() error = %v", err)
	}

	healthHandler, err := health.New(health.Options{
		Service:    "configtwin-test",
		Version:    "test",
		Readiness:  probeFunc(func() error { return options.probeErr }),
		InstanceID: func() (string, error) { return "0123456789abcdef0123456789abcdef", nil },
	})
	if err != nil {
		t.Fatalf("health.New() error = %v", err)
	}

	handler, err := httpapi.New(httpapi.Options{
		Health:              healthHandler,
		Auth:                service,
		Servers:             serverService,
		Snapshots:           snapshotService,
		SecureCookies:       options.secureCookies,
		LoginRateLimit:      options.loginRateLimit,
		EnrollmentRateLimit: options.enrollmentRateLimit,
	})
	if err != nil {
		t.Fatalf("httpapi.New() error = %v", err)
	}

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}

	return &fixture{
		server:    server,
		handler:   handler,
		service:   service,
		servers:   serverService,
		snapshots: snapshotService,
		db:        db,
		client:    &http.Client{Jar: jar, Timeout: 5 * time.Second},
	}
}

func (f *fixture) createAdmin(t *testing.T) auth.User {
	t.Helper()
	user, err := f.service.CreateInitialAdmin(context.Background(), testEmail, testPassword)
	if err != nil {
		t.Fatalf("CreateInitialAdmin() error = %v", err)
	}
	return user
}

func (f *fixture) postJSON(t *testing.T, path string, payload any, origin string) (int, http.Header, []byte) {
	t.Helper()

	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodPost, f.server.URL+path, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	if origin != "" {
		request.Header.Set("Origin", origin)
	}

	response, err := f.client.Do(request)
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	defer response.Body.Close()

	responseBody, err := io.ReadAll(io.LimitReader(response.Body, 64*1024))
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, response.Header, responseBody
}

func (f *fixture) get(t *testing.T, path string) (int, http.Header, []byte) {
	t.Helper()

	request, err := http.NewRequest(http.MethodGet, f.server.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := f.client.Do(request)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	defer response.Body.Close()

	body, err := io.ReadAll(io.LimitReader(response.Body, 64*1024))
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, response.Header, body
}

func loginPayload(email, password string) map[string]string {
	return map[string]string{"email": email, "password": password}
}

func TestLoginSessionAndLogout(t *testing.T) {
	f := newFixture(t, fixtureOptions{})
	user := f.createAdmin(t)

	status, headers, body := f.postJSON(t, "/api/v1/auth/login", loginPayload(testEmail, testPassword), "")
	if status != http.StatusOK {
		t.Fatalf("login status = %d, want 200: %s", status, body)
	}
	if !strings.HasPrefix(headers.Get("Content-Type"), "application/json") {
		t.Errorf("login Content-Type = %q", headers.Get("Content-Type"))
	}
	if !strings.Contains(string(body), testEmail) {
		t.Errorf("login body does not contain the user: %s", body)
	}
	if strings.Contains(string(body), testPassword) {
		t.Error("login response contains the plaintext password")
	}
	if strings.Contains(string(body), "session") && strings.Contains(string(body), "token") {
		t.Error("login response appears to expose a session token")
	}

	status, _, body = f.get(t, "/api/v1/auth/session")
	if status != http.StatusOK {
		t.Fatalf("session status = %d, want 200: %s", status, body)
	}
	var sessionPayload struct {
		User struct {
			ID    string `json:"id"`
			Email string `json:"email"`
			Role  string `json:"role"`
		} `json:"user"`
	}
	if err := json.Unmarshal(body, &sessionPayload); err != nil {
		t.Fatal(err)
	}
	if sessionPayload.User.ID != user.ID || sessionPayload.User.Email != testEmail || sessionPayload.User.Role != auth.RoleAdmin {
		t.Errorf("session user = %+v", sessionPayload.User)
	}

	status, _, body = f.postJSON(t, "/api/v1/auth/logout", nil, f.server.URL)
	if status != http.StatusNoContent {
		t.Fatalf("logout status = %d, want 204: %s", status, body)
	}

	status, _, _ = f.get(t, "/api/v1/auth/session")
	if status != http.StatusUnauthorized {
		t.Fatalf("session after logout status = %d, want 401", status)
	}
}

func TestLoginRejectsBadCredentialsWithoutEnumeration(t *testing.T) {
	f := newFixture(t, fixtureOptions{})
	f.createAdmin(t)

	wrongStatus, _, wrongBody := f.postJSON(t, "/api/v1/auth/login", loginPayload(testEmail, "wrong password value"), "")
	unknownStatus, _, unknownBody := f.postJSON(t, "/api/v1/auth/login", loginPayload("nobody@example.com", testPassword), "")
	invalidEmailStatus, _, invalidEmailBody := f.postJSON(t, "/api/v1/auth/login", loginPayload("not-an-email", testPassword), "")

	for name, status := range map[string]int{
		"wrong password": wrongStatus,
		"unknown user":   unknownStatus,
		"invalid email":  invalidEmailStatus,
	} {
		if status != http.StatusUnauthorized {
			t.Errorf("%s status = %d, want 401", name, status)
		}
	}
	if string(wrongBody) != string(unknownBody) || string(wrongBody) != string(invalidEmailBody) {
		t.Errorf("credential failures differ: wrong=%s unknown=%s invalid=%s", wrongBody, unknownBody, invalidEmailBody)
	}
	if strings.Contains(string(wrongBody), testEmail) || strings.Contains(string(wrongBody), "nobody@example.com") {
		t.Error("credential failure response echoes the submitted email")
	}
	if status, _, _ := f.get(t, "/api/v1/auth/session"); status != http.StatusUnauthorized {
		t.Errorf("session after failed logins status = %d, want 401", status)
	}
}

func TestLoginInputValidation(t *testing.T) {
	f := newFixture(t, fixtureOptions{})
	f.createAdmin(t)

	tests := []struct {
		name        string
		body        string
		contentType string
		want        int
	}{
		{"missing content type", `{"email":"admin@example.com","password":"x"}`, "", http.StatusUnsupportedMediaType},
		{"wrong content type", `{"email":"admin@example.com","password":"x"}`, "text/plain", http.StatusUnsupportedMediaType},
		{"malformed json", `{"email":`, "application/json", http.StatusBadRequest},
		{"unknown field", `{"email":"admin@example.com","password":"x","extra":true}`, "application/json", http.StatusBadRequest},
		{"trailing value", `{"email":"admin@example.com","password":"x"} {}`, "application/json", http.StatusBadRequest},
		{
			"oversized body",
			`{"email":"admin@example.com","password":"` + strings.Repeat("a", 32*1024) + `"}`,
			"application/json",
			http.StatusRequestEntityTooLarge,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, f.server.URL+"/api/v1/auth/login", strings.NewReader(test.body))
			if test.contentType != "" {
				request.Header.Set("Content-Type", test.contentType)
			}
			recorder := httptest.NewRecorder()
			f.handler.ServeHTTP(recorder, request)

			if recorder.Code != test.want {
				t.Fatalf("status = %d, want %d: %s", recorder.Code, test.want, recorder.Body.String())
			}
			if !strings.HasPrefix(recorder.Header().Get("Content-Type"), "application/json") {
				t.Errorf("Content-Type = %q, want JSON error", recorder.Header().Get("Content-Type"))
			}
		})
	}
}

func TestCrossOriginStateChangingRequestsRejected(t *testing.T) {
	f := newFixture(t, fixtureOptions{})
	f.createAdmin(t)

	status, _, body := f.postJSON(t, "/api/v1/auth/login", loginPayload(testEmail, testPassword), "https://evil.example")
	if status != http.StatusForbidden {
		t.Fatalf("cross-origin login status = %d, want 403: %s", status, body)
	}

	status, _, body = f.postJSON(t, "/api/v1/auth/login", loginPayload(testEmail, testPassword), f.server.URL)
	if status != http.StatusOK {
		t.Fatalf("same-origin login status = %d, want 200: %s", status, body)
	}

	status, _, body = f.postJSON(t, "/api/v1/auth/logout", nil, "https://evil.example")
	if status != http.StatusForbidden {
		t.Fatalf("cross-origin logout status = %d, want 403: %s", status, body)
	}
	if status, _, _ := f.get(t, "/api/v1/auth/session"); status != http.StatusOK {
		t.Fatalf("session after blocked logout status = %d, want 200", status)
	}
}

func TestSessionRequiresValidCookie(t *testing.T) {
	f := newFixture(t, fixtureOptions{})

	if status, _, _ := f.get(t, "/api/v1/auth/session"); status != http.StatusUnauthorized {
		t.Fatalf("session without cookie status = %d, want 401", status)
	}

	f.client.Jar.SetCookies(
		mustParse(t, f.server.URL),
		[]*http.Cookie{{Name: httpapi.SessionCookieName, Value: "forged-session-token", Path: "/"}},
	)
	status, _, body := f.get(t, "/api/v1/auth/session")
	if status != http.StatusUnauthorized {
		t.Fatalf("session with forged cookie status = %d, want 401: %s", status, body)
	}
}

func TestSecureSessionCookieAttributes(t *testing.T) {
	f := newFixture(t, fixtureOptions{secureCookies: true})
	f.createAdmin(t)

	request := httptest.NewRequest(
		http.MethodPost,
		"https://example.com/api/v1/auth/login",
		strings.NewReader(`{"email":"`+testEmail+`","password":"`+testPassword+`"}`),
	)
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	f.handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("login status = %d, want 200: %s", recorder.Code, recorder.Body.String())
	}

	cookies := recorder.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("Set-Cookie count = %d, want 1", len(cookies))
	}
	cookie := cookies[0]
	if cookie.Name != httpapi.SessionCookieName {
		t.Errorf("cookie name = %q", cookie.Name)
	}
	if !cookie.HttpOnly {
		t.Error("session cookie is not HttpOnly")
	}
	if !cookie.Secure {
		t.Error("session cookie is not Secure")
	}
	if cookie.SameSite != http.SameSiteLaxMode {
		t.Errorf("session cookie SameSite = %v, want Lax", cookie.SameSite)
	}
	if cookie.Path != "/" {
		t.Errorf("session cookie Path = %q, want /", cookie.Path)
	}
	if cookie.MaxAge <= 0 {
		t.Errorf("session cookie MaxAge = %d, want positive", cookie.MaxAge)
	}
	if cookie.Value == "" {
		t.Error("session cookie value is empty")
	}
	if strings.Contains(recorder.Body.String(), cookie.Value) {
		t.Error("response body contains the session token")
	}
}

func TestRoutingHealthAndSecurityHeaders(t *testing.T) {
	f := newFixture(t, fixtureOptions{})

	for _, path := range []string{"/healthz", "/readyz"} {
		status, headers, body := f.get(t, path)
		if status != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200: %s", path, status, body)
		}
		if headers.Get("Cache-Control") != "no-store" {
			t.Errorf("GET %s Cache-Control = %q", path, headers.Get("Cache-Control"))
		}
		if headers.Get("Content-Security-Policy") == "" {
			t.Errorf("GET %s has no Content-Security-Policy", path)
		}
	}

	response, err := f.client.Post(f.server.URL+"/healthz", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("POST /healthz status = %d, want 405", response.StatusCode)
	}
	if allow := response.Header.Get("Allow"); !strings.Contains(allow, http.MethodGet) {
		t.Errorf("POST /healthz Allow = %q, want GET", allow)
	}

	if status, _, _ := f.get(t, "/api/v1/auth/login"); status != http.StatusMethodNotAllowed {
		t.Errorf("GET /api/v1/auth/login status = %d, want 405", status)
	}
	if status, _, _ := f.get(t, "/api/v1/unknown"); status != http.StatusNotFound {
		t.Errorf("GET /api/v1/unknown status = %d, want 404", status)
	}
}

func TestReadinessFailureIsGeneric(t *testing.T) {
	f := newFixture(t, fixtureOptions{probeErr: errors.New("secret storage path /srv/private")})

	status, _, body := f.get(t, "/readyz")
	if status != http.StatusServiceUnavailable {
		t.Fatalf("readyz status = %d, want 503: %s", status, body)
	}
	if strings.Contains(string(body), "secret storage path") || strings.Contains(string(body), "/srv/private") {
		t.Fatalf("readyz leaked internal error details: %s", body)
	}
}

func mustParse(t *testing.T, rawURL string) *url.URL {
	t.Helper()
	parsed, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}
