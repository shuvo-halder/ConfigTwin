package health

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type probeFunc func() error

func (f probeFunc) Probe() error { return f() }

func newTestHandler(t *testing.T, probe ReadinessProbe, id func() (string, error)) http.Handler {
	t.Helper()
	h, err := New(Options{
		Service:    "configtwin-health",
		Version:    "test-version",
		Readiness:  probe,
		InstanceID: id,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return h
}

func decode(t *testing.T, recorder *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var payload map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("response is not JSON: %v (body %q)", err, recorder.Body.String())
	}
	return payload
}

func TestLiveness(t *testing.T) {
	h := newTestHandler(t, probeFunc(func() error { return nil }), func() (string, error) { return "id", nil })

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	recorder := httptest.NewRecorder()
	h.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
	if got := recorder.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Errorf("Content-Type = %q", got)
	}
	if got := recorder.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q", got)
	}
	if got := recorder.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q", got)
	}

	payload := decode(t, recorder)
	if payload["status"] != "ok" || payload["service"] != "configtwin-health" || payload["version"] != "test-version" {
		t.Errorf("unexpected payload: %v", payload)
	}
	if _, ok := payload["instance_id"]; ok {
		t.Errorf("liveness response should not include instance_id: %v", payload)
	}
}

func TestReadiness(t *testing.T) {
	h := newTestHandler(t, probeFunc(func() error { return nil }), func() (string, error) { return "abc123", nil })

	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	recorder := httptest.NewRecorder()
	h.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
	payload := decode(t, recorder)
	if payload["status"] != "ready" {
		t.Errorf("status = %v", payload["status"])
	}
	if payload["instance_id"] != "abc123" {
		t.Errorf("instance_id = %v", payload["instance_id"])
	}
}

func TestReadinessFailureDoesNotLeakDetails(t *testing.T) {
	h := newTestHandler(t, probeFunc(func() error { return errors.New("disk /secret/path is full") }), func() (string, error) { return "abc123", nil })

	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	recorder := httptest.NewRecorder()
	h.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusServiceUnavailable)
	}
	if strings.Contains(recorder.Body.String(), "secret") || strings.Contains(recorder.Body.String(), "disk") {
		t.Fatalf("readiness response leaked error details: %q", recorder.Body.String())
	}
	payload := decode(t, recorder)
	if payload["status"] != "unavailable" {
		t.Errorf("status = %v", payload["status"])
	}
}

func TestReadinessFailsWhenInstanceIDFails(t *testing.T) {
	h := newTestHandler(t, probeFunc(func() error { return nil }), func() (string, error) { return "", errors.New("corrupt") })

	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	recorder := httptest.NewRecorder()
	h.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusServiceUnavailable)
	}
}

func TestMethodNotAllowed(t *testing.T) {
	h := newTestHandler(t, probeFunc(func() error { return nil }), func() (string, error) { return "id", nil })

	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		t.Run(method, func(t *testing.T) {
			req := httptest.NewRequest(method, "/healthz", nil)
			recorder := httptest.NewRecorder()
			h.ServeHTTP(recorder, req)

			if recorder.Code != http.StatusMethodNotAllowed {
				t.Fatalf("status = %d, want %d", recorder.Code, http.StatusMethodNotAllowed)
			}
			if allow := recorder.Header().Get("Allow"); !strings.Contains(allow, http.MethodGet) {
				t.Errorf("Allow = %q, want GET", allow)
			}
		})
	}
}

func TestUnknownPathNotFound(t *testing.T) {
	h := newTestHandler(t, probeFunc(func() error { return nil }), func() (string, error) { return "id", nil })

	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	recorder := httptest.NewRecorder()
	h.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusNotFound)
	}
}

func TestNewValidatesOptions(t *testing.T) {
	if _, err := New(Options{InstanceID: func() (string, error) { return "id", nil }}); err == nil {
		t.Error("New() without readiness probe returned no error")
	}
	if _, err := New(Options{Readiness: probeFunc(func() error { return nil })}); err == nil {
		t.Error("New() without instance id function returned no error")
	}
}
