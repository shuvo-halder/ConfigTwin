package httpapi_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func (f *fixture) requestJSON(t *testing.T, method, path string, payload any, origin string) (int, http.Header, []byte) {
	t.Helper()

	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		body = bytes.NewReader(encoded)
	}

	request, err := http.NewRequest(method, f.server.URL+path, body)
	if err != nil {
		t.Fatal(err)
	}
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if origin != "" {
		request.Header.Set("Origin", origin)
	}

	response, err := f.client.Do(request)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer response.Body.Close()

	responseBody, err := io.ReadAll(io.LimitReader(response.Body, 64*1024))
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, response.Header, responseBody
}

func (f *fixture) loginAdmin(t *testing.T) {
	t.Helper()

	f.createAdmin(t)
	status, _, body := f.postJSON(t, "/api/v1/auth/login", loginPayload(testEmail, testPassword), "")
	if status != http.StatusOK {
		t.Fatalf("login status = %d, want 200: %s", status, body)
	}
}

func TestServerManagementRequiresAdmin(t *testing.T) {
	f := newFixture(t, fixtureOptions{})

	for _, test := range []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodGet, "/api/v1/server-groups", nil},
		{http.MethodPost, "/api/v1/server-groups", map[string]string{"name": "web"}},
		{http.MethodGet, "/api/v1/servers", nil},
		{http.MethodPost, "/api/v1/servers", map[string]string{"name": "web-1"}},
	} {
		status, _, body := f.requestJSON(t, test.method, test.path, test.body, "")
		if status != http.StatusUnauthorized {
			t.Errorf("%s %s without a session status = %d, want 401: %s", test.method, test.path, status, body)
		}
	}

	f.loginAdmin(t)
	if status, _, body := f.requestJSON(t, http.MethodGet, "/api/v1/server-groups", nil, ""); status != http.StatusOK {
		t.Fatalf("GET server-groups after login status = %d, want 200: %s", status, body)
	}
}

func TestServerGroupAndServerHTTPLifecycle(t *testing.T) {
	f := newFixture(t, fixtureOptions{})
	f.loginAdmin(t)

	status, _, body := f.requestJSON(t, http.MethodPost, "/api/v1/server-groups", map[string]string{
		"name":        "  Web Servers  ",
		"description": "production web tier",
	}, "")
	if status != http.StatusCreated {
		t.Fatalf("create group status = %d, want 201: %s", status, body)
	}
	var group struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(body, &group); err != nil {
		t.Fatal(err)
	}
	if group.ID == "" || group.Name != "Web Servers" {
		t.Errorf("created group = %+v", group)
	}

	status, _, body = f.requestJSON(t, http.MethodPost, "/api/v1/server-groups", map[string]string{"name": "web servers"}, "")
	if status != http.StatusConflict {
		t.Fatalf("duplicate group status = %d, want 409: %s", status, body)
	}

	status, _, body = f.requestJSON(t, http.MethodGet, "/api/v1/server-groups", nil, "")
	if status != http.StatusOK || !strings.Contains(string(body), group.ID) {
		t.Fatalf("list groups status = %d, body = %s", status, body)
	}

	status, _, body = f.requestJSON(t, http.MethodPatch, "/api/v1/server-groups/"+group.ID, map[string]string{
		"name": "Web Tier",
	}, "")
	if status != http.StatusOK || !strings.Contains(string(body), "Web Tier") {
		t.Fatalf("patch group status = %d, body = %s", status, body)
	}

	status, _, body = f.requestJSON(t, http.MethodPost, "/api/v1/servers", map[string]any{
		"name":        "web-1",
		"description": "primary",
		"group_id":    group.ID,
	}, "")
	if status != http.StatusCreated {
		t.Fatalf("create server status = %d, want 201: %s", status, body)
	}
	var server struct {
		ID      string  `json:"id"`
		Name    string  `json:"name"`
		GroupID *string `json:"group_id"`
	}
	if err := json.Unmarshal(body, &server); err != nil {
		t.Fatal(err)
	}
	if server.ID == "" || server.GroupID == nil || *server.GroupID != group.ID {
		t.Errorf("created server = %+v", server)
	}

	status, _, body = f.requestJSON(t, http.MethodPatch, "/api/v1/servers/"+server.ID, map[string]any{
		"description": "patched",
	}, "")
	if status != http.StatusOK || !strings.Contains(string(body), "patched") {
		t.Fatalf("patch server status = %d, body = %s", status, body)
	}

	status, _, body = f.requestJSON(t, http.MethodPatch, "/api/v1/servers/"+server.ID, map[string]any{
		"group_id": nil,
	}, "")
	if status != http.StatusOK {
		t.Fatalf("clear server group status = %d, body = %s", status, body)
	}
	var cleared struct {
		GroupID *string `json:"group_id"`
	}
	if err := json.Unmarshal(body, &cleared); err != nil {
		t.Fatal(err)
	}
	if cleared.GroupID != nil {
		t.Errorf("server group_id = %v after clearing, want nil", *cleared.GroupID)
	}

	missing := "missing-group"
	status, _, body = f.requestJSON(t, http.MethodPatch, "/api/v1/servers/"+server.ID, map[string]any{
		"group_id": missing,
	}, "")
	if status != http.StatusNotFound {
		t.Fatalf("patch server with unknown group status = %d, want 404: %s", status, body)
	}

	status, _, body = f.requestJSON(t, http.MethodGet, "/api/v1/servers", nil, "")
	if status != http.StatusOK || !strings.Contains(string(body), server.ID) {
		t.Fatalf("list servers status = %d, body = %s", status, body)
	}

	if status, _, body := f.requestJSON(t, http.MethodDelete, "/api/v1/server-groups/"+group.ID, nil, ""); status != http.StatusNoContent {
		t.Fatalf("delete group status = %d, want 204: %s", status, body)
	}
	if status, _, _ := f.requestJSON(t, http.MethodGet, "/api/v1/server-groups/"+group.ID, nil, ""); status != http.StatusNotFound {
		t.Fatalf("get deleted group status = %d, want 404", status)
	}
	if status, _, body := f.requestJSON(t, http.MethodDelete, "/api/v1/servers/"+server.ID, nil, ""); status != http.StatusNoContent {
		t.Fatalf("delete server status = %d, want 204: %s", status, body)
	}
	if status, _, _ := f.requestJSON(t, http.MethodGet, "/api/v1/servers/"+server.ID, nil, ""); status != http.StatusNotFound {
		t.Fatalf("get deleted server status = %d, want 404", status)
	}
}

func TestEnrollmentAndCredentialHTTPLifecycle(t *testing.T) {
	f := newFixture(t, fixtureOptions{})
	f.loginAdmin(t)

	status, _, body := f.requestJSON(t, http.MethodPost, "/api/v1/servers", map[string]string{"name": "web-1"}, "")
	if status != http.StatusCreated {
		t.Fatalf("create server status = %d, want 201: %s", status, body)
	}
	var server struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &server); err != nil {
		t.Fatal(err)
	}

	status, _, body = f.requestJSON(t, http.MethodPost, "/api/v1/servers/"+server.ID+"/enrollment-tokens", map[string]string{
		"scope": "config:read",
	}, "")
	if status != http.StatusCreated {
		t.Fatalf("create enrollment token status = %d, want 201: %s", status, body)
	}
	var enrollment struct {
		ID    string `json:"id"`
		Token string `json:"token"`
		Scope string `json:"scope"`
	}
	if err := json.Unmarshal(body, &enrollment); err != nil {
		t.Fatal(err)
	}
	if enrollment.ID == "" || enrollment.Token == "" || enrollment.Scope != "config:read" {
		t.Errorf("enrollment token = %+v", enrollment)
	}

	status, _, body = f.requestJSON(t, http.MethodPost, "/api/v1/servers/"+server.ID+"/enrollment-tokens", map[string]string{
		"scope": "admin",
	}, "")
	if status != http.StatusBadRequest {
		t.Fatalf("create enrollment token with invalid scope status = %d, want 400: %s", status, body)
	}

	status, _, body = f.requestJSON(t, http.MethodPost, "/api/v1/enrollments/redeem", map[string]string{
		"token": enrollment.Token,
	}, "")
	if status != http.StatusCreated {
		t.Fatalf("redeem enrollment status = %d, want 201: %s", status, body)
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
	if err := json.Unmarshal(body, &redemption); err != nil {
		t.Fatal(err)
	}
	if redemption.Server.ID != server.ID || redemption.Credential.ID == "" || redemption.Secret == "" {
		t.Errorf("redemption = %+v", redemption)
	}
	if redemption.Credential.Scope != "config:read" {
		t.Errorf("redeemed credential scope = %q", redemption.Credential.Scope)
	}

	status, _, body = f.requestJSON(t, http.MethodPost, "/api/v1/enrollments/redeem", map[string]string{
		"token": enrollment.Token,
	}, "")
	if status != http.StatusUnauthorized {
		t.Fatalf("second redeem status = %d, want 401: %s", status, body)
	}

	status, _, body = f.requestJSON(t, http.MethodGet, "/api/v1/servers/"+server.ID+"/credentials", nil, "")
	if status != http.StatusOK {
		t.Fatalf("list credentials status = %d, want 200: %s", status, body)
	}
	if strings.Contains(string(body), redemption.Secret) || strings.Contains(string(body), enrollment.Token) {
		t.Fatalf("credential list exposed a raw secret or enrollment token: %s", body)
	}
	if !strings.Contains(string(body), redemption.Credential.ID) {
		t.Errorf("credential list missing credential ID: %s", body)
	}

	status, _, body = f.requestJSON(t, http.MethodPost, "/api/v1/servers/"+server.ID+"/credentials", map[string]string{
		"scope": "config:write",
	}, "")
	if status != http.StatusCreated {
		t.Fatalf("issue credential status = %d, want 201: %s", status, body)
	}
	var issued struct {
		Credential struct {
			ID string `json:"id"`
		} `json:"credential"`
		Secret string `json:"secret"`
	}
	if err := json.Unmarshal(body, &issued); err != nil {
		t.Fatal(err)
	}
	if issued.Credential.ID == "" || issued.Secret == "" {
		t.Errorf("issued credential = %+v", issued)
	}

	status, _, body = f.requestJSON(t, http.MethodPost, "/api/v1/credentials/"+redemption.Credential.ID+"/rotate", nil, "")
	if status != http.StatusCreated {
		t.Fatalf("rotate credential status = %d, want 201: %s", status, body)
	}
	var rotated struct {
		Credential struct {
			ID string `json:"id"`
		} `json:"credential"`
		Secret string `json:"secret"`
	}
	if err := json.Unmarshal(body, &rotated); err != nil {
		t.Fatal(err)
	}
	if rotated.Credential.ID == "" || rotated.Secret == "" || rotated.Credential.ID == redemption.Credential.ID {
		t.Errorf("rotated credential = %+v", rotated)
	}

	status, _, body = f.requestJSON(t, http.MethodGet, "/api/v1/servers/"+server.ID+"/credentials", nil, "")
	if status != http.StatusOK {
		t.Fatalf("list credentials after rotation status = %d: %s", status, body)
	}
	if !strings.Contains(string(body), redemption.Credential.ID) || !strings.Contains(string(body), rotated.Credential.ID) {
		t.Errorf("credential list missing rotation metadata: %s", body)
	}
	if strings.Contains(string(body), rotated.Secret) || strings.Contains(string(body), issued.Secret) {
		t.Errorf("credential list exposed a raw secret: %s", body)
	}

	status, _, body = f.requestJSON(t, http.MethodPost, "/api/v1/credentials/"+redemption.Credential.ID+"/rotate", nil, "")
	if status != http.StatusConflict {
		t.Fatalf("rotate revoked credential status = %d, want 409: %s", status, body)
	}

	if status, _, body := f.requestJSON(t, http.MethodPost, "/api/v1/credentials/"+rotated.Credential.ID+"/revoke", nil, ""); status != http.StatusNoContent {
		t.Fatalf("revoke credential status = %d, want 204: %s", status, body)
	}
	if status, _, body := f.requestJSON(t, http.MethodPost, "/api/v1/credentials/"+rotated.Credential.ID+"/revoke", nil, ""); status != http.StatusNoContent {
		t.Fatalf("second revoke credential status = %d, want 204: %s", status, body)
	}
	if status, _, body := f.requestJSON(t, http.MethodPost, "/api/v1/credentials/"+rotated.Credential.ID+"/rotate", nil, ""); status != http.StatusConflict {
		t.Fatalf("rotate revoked credential status = %d, want 409: %s", status, body)
	}

	if status, _, body := f.requestJSON(t, http.MethodPost, "/api/v1/enrollments/redeem", map[string]string{"token": "not-a-token"}, ""); status != http.StatusUnauthorized {
		t.Fatalf("redeem unknown token status = %d, want 401: %s", status, body)
	}
	if status, _, _ := f.requestJSON(t, http.MethodGet, "/api/v1/servers/missing/credentials", nil, ""); status != http.StatusNotFound {
		t.Fatalf("list credentials for missing server status = %d, want 404", status)
	}
}

func TestServerManagementRejectsCrossOriginRequests(t *testing.T) {
	f := newFixture(t, fixtureOptions{})
	f.loginAdmin(t)

	status, _, body := f.requestJSON(t, http.MethodPost, "/api/v1/server-groups", map[string]string{
		"name": "web",
	}, "https://evil.example")
	if status != http.StatusForbidden {
		t.Fatalf("cross-origin create group status = %d, want 403: %s", status, body)
	}

	status, _, body = f.requestJSON(t, http.MethodPost, "/api/v1/server-groups", map[string]string{
		"name": "web",
	}, f.server.URL)
	if status != http.StatusCreated {
		t.Fatalf("same-origin create group status = %d, want 201: %s", status, body)
	}
}

func TestServerManagementInputValidation(t *testing.T) {
	f := newFixture(t, fixtureOptions{})
	f.loginAdmin(t)

	tests := []struct {
		name        string
		body        string
		contentType string
		want        int
	}{
		{"missing content type", `{"name":"web"}`, "", http.StatusUnsupportedMediaType},
		{"wrong content type", `{"name":"web"}`, "text/plain", http.StatusUnsupportedMediaType},
		{"malformed json", `{"name":`, "application/json", http.StatusBadRequest},
		{"unknown field", `{"name":"web","extra":true}`, "application/json", http.StatusBadRequest},
		{"trailing value", `{"name":"web"} {}`, "application/json", http.StatusBadRequest},
		{
			"oversized body",
			`{"name":"` + strings.Repeat("a", 32*1024) + `"}`,
			"application/json",
			http.StatusRequestEntityTooLarge,
		},
		{"empty name", `{"name":"   "}`, "application/json", http.StatusBadRequest},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request, err := http.NewRequest(http.MethodPost, f.server.URL+"/api/v1/server-groups", strings.NewReader(test.body))
			if err != nil {
				t.Fatal(err)
			}
			for _, cookie := range f.client.Jar.Cookies(mustParse(t, f.server.URL)) {
				request.AddCookie(cookie)
			}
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
