// Package httpapi exposes the service's HTTP routes: health probes,
// authentication/session endpoints, server management, enrollment, scoped
// credentials, and audit hooks.
package httpapi

import (
	"context"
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

	"github.com/go-chi/chi/v5"

	"configtwin/internal/audit"
	"configtwin/internal/auth"
	"configtwin/internal/servermgmt"
)

const (
	// SessionCookieName is the browser session cookie for authenticated users.
	SessionCookieName = "configtwin_session"

	maxLoginBody = 16 * 1024
)

// Options configures the HTTP API.
type Options struct {
	Health                http.Handler
	Auth                  *auth.Service
	Servers               *servermgmt.Service
	Audit                 *audit.Service
	Logger                *slog.Logger
	SecureCookies         bool
	AgentOfflineThreshold time.Duration
}

type handler struct {
	health                http.Handler
	auth                  *auth.Service
	servers               *servermgmt.Service
	audit                 *audit.Service
	logger                *slog.Logger
	secureCookies         bool
	agentOfflineThreshold time.Duration
}

type contextKey int

const userContextKey contextKey = iota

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
	if options.Audit == nil {
		return nil, fmt.Errorf("httpapi: audit service is required")
	}

	logger := options.Logger
	if logger == nil {
		logger = slog.Default()
	}

	h := &handler{
		health:                options.Health,
		auth:                  options.Auth,
		servers:               options.Servers,
		audit:                 options.Audit,
		logger:                logger,
		secureCookies:         options.SecureCookies,
		agentOfflineThreshold: options.AgentOfflineThreshold,
	}

	router := chi.NewRouter()
	router.Get("/healthz", h.health.ServeHTTP)
	router.Get("/readyz", h.health.ServeHTTP)
	router.Post("/api/v1/auth/login", h.login)
	router.Get("/api/v1/auth/session", h.session)
	router.Post("/api/v1/auth/logout", h.logout)

	router.Post("/api/v1/server-groups", h.requireAdmin(h.createServerGroup))
	router.Get("/api/v1/server-groups", h.requireAdmin(h.listServerGroups))
	router.Get("/api/v1/server-groups/{id}", h.requireAdmin(h.getServerGroup))
	router.Patch("/api/v1/server-groups/{id}", h.requireAdmin(h.updateServerGroup))
	router.Delete("/api/v1/server-groups/{id}", h.requireAdmin(h.deleteServerGroup))

	router.Post("/api/v1/servers", h.requireAdmin(h.createServer))
	router.Get("/api/v1/servers", h.requireAdmin(h.listServers))
	router.Get("/api/v1/servers/{id}", h.requireAdmin(h.getServer))
	router.Patch("/api/v1/servers/{id}", h.requireAdmin(h.updateServer))
	router.Delete("/api/v1/servers/{id}", h.requireAdmin(h.deleteServer))
	router.Post("/api/v1/servers/{id}/enrollment-tokens", h.requireAdmin(h.createEnrollmentToken))
	router.Get("/api/v1/servers/{id}/credentials", h.requireAdmin(h.listServerCredentials))
	router.Post("/api/v1/servers/{id}/credentials", h.requireAdmin(h.issueServerCredential))

	router.Post("/api/v1/enrollments/redeem", h.redeemEnrollment)

	router.Post("/api/v1/credentials/{id}/rotate", h.requireAdmin(h.rotateCredential))
	router.Post("/api/v1/credentials/{id}/revoke", h.requireAdmin(h.revokeCredential))

	// Agent heartbeat is authenticated solely by a bearer server credential,
	// not by an administrator session.
	router.Post("/api/v1/agent/heartbeat", h.heartbeat)

	return securityHeaders(sameOrigin(router)), nil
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
	h.recordAudit(r, user.ID, audit.ActionLogin, "session", "", nil)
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
	var actorID string
	if cookie, err := r.Cookie(SessionCookieName); err == nil {
		if user, _, lookupErr := h.auth.LookupSession(r.Context(), cookie.Value); lookupErr == nil {
			actorID = user.ID
		}
		if err := h.auth.RevokeSession(r.Context(), cookie.Value); err != nil {
			h.logger.Error("could not revoke session", "error", err)
			writeError(w, http.StatusInternalServerError, "authentication is unavailable")
			return
		}
	}

	if actorID != "" {
		h.recordAudit(r, actorID, audit.ActionLogout, "session", "", nil)
	}
	h.clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

// recordAudit writes one audit entry. An empty actorUserID falls back to the
// administrator resolved by requireAdmin. Audit failures are logged but never
// fail the completed action.
func (h *handler) recordAudit(r *http.Request, actorUserID, action, resourceType, resourceID string, metadata map[string]any) {
	actorID := actorUserID
	if actorID == "" {
		if user, ok := userFromContext(r.Context()); ok {
			actorID = user.ID
		}
	}

	var actor *string
	if actorID != "" {
		actor = &actorID
	}
	if err := h.audit.Record(r.Context(), audit.Event{
		ActorUserID:  actor,
		Action:       action,
		ResourceType: resourceType,
		ResourceID:   resourceID,
		Metadata:     metadata,
	}); err != nil {
		h.logger.Error("could not record audit event", "action", action, "error", err)
	}
}

func withUser(ctx context.Context, user auth.User) context.Context {
	return context.WithValue(ctx, userContextKey, user)
}

func userFromContext(ctx context.Context) (auth.User, bool) {
	user, ok := ctx.Value(userContextKey).(auth.User)
	return user, ok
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
