// Package httpapi exposes the service's HTTP routes: health probes and the
// Phase 01 authentication/session endpoints.
package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"configtwin/internal/auth"
	"configtwin/internal/ratelimit"
	"configtwin/internal/servermgmt"
	"configtwin/internal/snapshots"
)

const (
	// SessionCookieName is the browser session cookie for authenticated users.
	SessionCookieName = "configtwin_session"

	maxLoginBody = 16 * 1024
)

// Options configures the HTTP API.
type Options struct {
	Health        http.Handler
	Auth          *auth.Service
	Servers       *servermgmt.Service
	Snapshots     *snapshots.Service
	Logger        *slog.Logger
	SecureCookies bool
	// LoginRateLimit and EnrollmentRateLimit are per-minute request limits for
	// the corresponding unauthenticated endpoints. Non-positive values use the
	// default.
	LoginRateLimit      int
	EnrollmentRateLimit int
}

type handler struct {
	health            http.Handler
	auth              *auth.Service
	servers           *servermgmt.Service
	snapshots         *snapshots.Service
	logger            *slog.Logger
	secureCookies     bool
	loginLimiter      *ratelimit.Limiter
	enrollmentLimiter *ratelimit.Limiter
}

type userResponse struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

type loginResponse struct {
	User      userResponse `json:"user"`
	ExpiresAt time.Time    `json:"expires_at"`
}

type errorResponse struct {
	Error string `json:"error"`
}

// New builds the top-level router. Health probes remain unauthenticated and
// must stay private by binding/network controls.
func New(options Options) (http.Handler, error) {
	if options.Health == nil {
		return nil, fmt.Errorf("httpapi: health handler is required")
	}
	if options.Auth == nil {
		return nil, fmt.Errorf("httpapi: auth service is required")
	}
	if options.Servers == nil {
		return nil, fmt.Errorf("httpapi: server management service is required")
	}
	if options.Snapshots == nil {
		return nil, fmt.Errorf("httpapi: snapshot service is required")
	}

	logger := options.Logger
	if logger == nil {
		logger = slog.Default()
	}

	loginLimit := options.LoginRateLimit
	if loginLimit <= 0 {
		loginLimit = ratelimit.DefaultLimit
	}
	enrollmentLimit := options.EnrollmentRateLimit
	if enrollmentLimit <= 0 {
		enrollmentLimit = ratelimit.DefaultLimit
	}

	h := &handler{
		health:            options.Health,
		auth:              options.Auth,
		servers:           options.Servers,
		snapshots:         options.Snapshots,
		logger:            logger,
		secureCookies:     options.SecureCookies,
		loginLimiter:      ratelimit.New(loginLimit, rateLimitWindow),
		enrollmentLimiter: ratelimit.New(enrollmentLimit, rateLimitWindow),
	}

	mux := http.NewServeMux()
	mux.Handle("GET /healthz", h.health)
	mux.Handle("GET /readyz", h.health)
	mux.HandleFunc("POST /api/v1/auth/login", h.login)
	mux.HandleFunc("GET /api/v1/auth/session", h.session)
	mux.HandleFunc("POST /api/v1/auth/logout", h.logout)

	mux.Handle("POST /api/v1/server-groups", h.requireAdmin(h.createServerGroup))
	mux.Handle("GET /api/v1/server-groups", h.requireAdmin(h.listServerGroups))
	mux.Handle("GET /api/v1/server-groups/{id}", h.requireAdmin(h.getServerGroup))
	mux.Handle("PATCH /api/v1/server-groups/{id}", h.requireAdmin(h.updateServerGroup))
	mux.Handle("DELETE /api/v1/server-groups/{id}", h.requireAdmin(h.deleteServerGroup))

	mux.Handle("POST /api/v1/servers", h.requireAdmin(h.createServer))
	mux.Handle("GET /api/v1/servers", h.requireAdmin(h.listServers))
	mux.Handle("GET /api/v1/servers/{id}", h.requireAdmin(h.getServer))
	mux.Handle("PATCH /api/v1/servers/{id}", h.requireAdmin(h.updateServer))
	mux.Handle("DELETE /api/v1/servers/{id}", h.requireAdmin(h.deleteServer))
	mux.Handle("POST /api/v1/servers/{id}/enrollment-tokens", h.requireAdmin(h.createEnrollmentToken))
	mux.Handle("GET /api/v1/servers/{id}/credentials", h.requireAdmin(h.listServerCredentials))
	mux.Handle("POST /api/v1/servers/{id}/credentials", h.requireAdmin(h.issueServerCredential))

	mux.HandleFunc("POST /api/v1/enrollments/redeem", h.redeemEnrollment)

	mux.Handle("POST /api/v1/credentials/{id}/rotate", h.requireAdmin(h.rotateCredential))
	mux.Handle("POST /api/v1/credentials/{id}/revoke", h.requireAdmin(h.revokeCredential))

	mux.Handle("GET /api/v1/agent/whoami", h.requireCredential(servermgmt.ScopeConfigRead, h.agentWhoami))
	mux.Handle("POST /api/v1/agent/snapshots", h.requireCredential(servermgmt.ScopeConfigWrite, h.uploadSnapshot))

	mux.Handle("GET /api/v1/servers/{id}/snapshots", h.requireAdmin(h.listServerSnapshots))
	mux.Handle("GET /api/v1/snapshots/{id}", h.requireAdmin(h.getSnapshot))
	mux.Handle("GET /api/v1/snapshots/{id}/files/{path...}", h.requireAdmin(h.getSnapshotFile))

	return securityHeaders(sameOrigin(mux)), nil
}

func (h *handler) login(w http.ResponseWriter, r *http.Request) {
	if !hasJSONContentType(r.Header.Get("Content-Type")) {
		writeError(w, http.StatusUnsupportedMediaType, "content type must be application/json")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxLoginBody)
	var request struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r.Body, &request); err != nil {
		var maxBytes *http.MaxBytesError
		if errors.As(err, &maxBytes) {
			writeError(w, http.StatusRequestEntityTooLarge, "request body is too large")
			return
		}
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if !h.allowLogin(w, r, request.Email) {
		return
	}

	user, err := h.auth.Authenticate(r.Context(), request.Email, request.Password)
	switch {
	case errors.Is(err, auth.ErrInvalidCredentials):
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	case err != nil:
		h.logger.Error("login failed", "error", err)
		writeError(w, http.StatusInternalServerError, "authentication is unavailable")
		return
	}

	token, session, err := h.auth.CreateSession(r.Context(), user.ID)
	if err != nil {
		h.logger.Error("could not create session", "error", err)
		writeError(w, http.StatusInternalServerError, "authentication is unavailable")
		return
	}

	h.setSessionCookie(w, token, session.ExpiresAt)
	writeJSON(w, http.StatusOK, loginResponse{
		User:      toUserResponse(user),
		ExpiresAt: session.ExpiresAt,
	})
}

func (h *handler) session(w http.ResponseWriter, r *http.Request) {
	user, ok := h.authenticatedUser(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": toUserResponse(user)})
}

func (h *handler) logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(SessionCookieName); err == nil {
		if err := h.auth.RevokeSession(r.Context(), cookie.Value); err != nil {
			h.logger.Error("could not revoke session", "error", err)
			writeError(w, http.StatusInternalServerError, "authentication is unavailable")
			return
		}
	}

	h.clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) authenticatedUser(w http.ResponseWriter, r *http.Request) (auth.User, bool) {
	cookie, err := r.Cookie(SessionCookieName)
	if err != nil || cookie.Value == "" {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return auth.User{}, false
	}

	user, _, err := h.auth.LookupSession(r.Context(), cookie.Value)
	if errors.Is(err, auth.ErrUnauthenticated) {
		h.clearSessionCookie(w)
		writeError(w, http.StatusUnauthorized, "authentication required")
		return auth.User{}, false
	}
	if err != nil {
		h.logger.Error("could not look up session", "error", err)
		writeError(w, http.StatusInternalServerError, "authentication is unavailable")
		return auth.User{}, false
	}
	return user, true
}

func (h *handler) setSessionCookie(w http.ResponseWriter, token string, expiresAt time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   h.secureCookies,
		SameSite: http.SameSiteLaxMode,
		Expires:  expiresAt,
		MaxAge:   int(h.auth.SessionTTL().Seconds()),
	})
}

func (h *handler) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   h.secureCookies,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
		Expires:  time.Unix(1, 0).UTC(),
	})
}

func toUserResponse(user auth.User) userResponse {
	return userResponse{
		ID:        user.ID,
		Email:     user.Email,
		Role:      user.Role,
		CreatedAt: user.CreatedAt,
	}
}

func hasJSONContentType(value string) bool {
	if strings.TrimSpace(value) == "" {
		return false
	}
	mediaType, _, err := mime.ParseMediaType(value)
	if err != nil {
		return false
	}
	return strings.EqualFold(mediaType, "application/json")
}

func decodeJSON(body io.Reader, target any) error {
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("request body must contain exactly one JSON value")
	}
	return nil
}

// sameOrigin rejects cross-origin state-changing requests. SameSite=Lax cookies
// already block cross-site POSTs in modern browsers; this adds defence in depth
// without requiring a CSRF token for the Phase 01 JSON API.
func sameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)
			return
		}

		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if origin == "" {
			next.ServeHTTP(w, r)
			return
		}

		parsed, err := url.Parse(origin)
		if err != nil ||
			(parsed.Scheme != "http" && parsed.Scheme != "https") ||
			!strings.EqualFold(parsed.Host, r.Host) {
			writeError(w, http.StatusForbidden, "cross-origin request rejected")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	body, err := json.Marshal(payload)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	body = append(body, '\n')

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorResponse{Error: message})
}
