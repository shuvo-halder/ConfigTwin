package httpapi_test

import (
	"net/http"
	"strings"
	"testing"
)

func TestLoginRateLimited(t *testing.T) {
	f := newFixture(t, fixtureOptions{loginRateLimit: 1})
	f.createAdmin(t)

	status, _, body := f.postJSON(t, "/api/v1/auth/login", loginPayload(testEmail, testPassword), "")
	if status != http.StatusOK {
		t.Fatalf("first login status = %d, want 200: %s", status, body)
	}

	status, headers, body := f.postJSON(t, "/api/v1/auth/login", loginPayload(testEmail, testPassword), "")
	if status != http.StatusTooManyRequests {
		t.Fatalf("second login status = %d, want 429: %s", status, body)
	}
	if headers.Get("Retry-After") == "" {
		t.Error("rate-limited response is missing Retry-After")
	}
	if strings.Contains(string(body), testEmail) || strings.Contains(string(body), testPassword) {
		t.Errorf("rate-limit response leaked credentials: %s", body)
	}
}

func TestEnrollmentRedemptionRateLimited(t *testing.T) {
	f := newFixture(t, fixtureOptions{enrollmentRateLimit: 1})

	payload := map[string]string{"token": "not-a-real-token"}
	status, _, body := f.postJSON(t, "/api/v1/enrollments/redeem", payload, "")
	if status != http.StatusUnauthorized {
		t.Fatalf("first redemption status = %d, want 401: %s", status, body)
	}

	status, headers, body := f.postJSON(t, "/api/v1/enrollments/redeem", payload, "")
	if status != http.StatusTooManyRequests {
		t.Fatalf("second redemption status = %d, want 429: %s", status, body)
	}
	if headers.Get("Retry-After") == "" {
		t.Error("rate-limited response is missing Retry-After")
	}
	if strings.Contains(string(body), "not-a-real-token") {
		t.Errorf("rate-limit response leaked the token: %s", body)
	}
}
