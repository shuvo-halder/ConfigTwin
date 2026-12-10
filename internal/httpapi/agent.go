package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"configtwin/internal/servermgmt"
)

type identityContextKey struct{}

// requireCredential authenticates an agent request with a server credential.
// Unknown, revoked, wrong-scope, and deleted-server credentials return the same
// generic 401 response.
func (h *handler) requireCredential(scope string, next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		const prefix = "Bearer "

		header := strings.TrimSpace(r.Header.Get("Authorization"))
		if len(header) <= len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}

		secret := strings.TrimSpace(header[len(prefix):])
		identity, err := h.servers.AuthenticateCredential(r.Context(), secret, scope)
		switch {
		case errors.Is(err, servermgmt.ErrCredentialInvalid):
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		case err != nil:
			h.logger.Error("credential authentication failed", "error", err)
			writeError(w, http.StatusInternalServerError, "authentication is unavailable")
			return
		}

		next(w, r.WithContext(context.WithValue(r.Context(), identityContextKey{}, identity)))
	})
}

func identityFrom(r *http.Request) servermgmt.CredentialIdentity {
	identity, _ := r.Context().Value(identityContextKey{}).(servermgmt.CredentialIdentity)
	return identity
}

func (h *handler) agentWhoami(w http.ResponseWriter, r *http.Request) {
	identity := identityFrom(r)
	writeJSON(w, http.StatusOK, map[string]any{
		"server": toServerResponse(identity.Server),
		"scope":  identity.Credential.Scope,
	})
}
