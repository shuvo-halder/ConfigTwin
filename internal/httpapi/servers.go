package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"configtwin/internal/audit"
	"configtwin/internal/servermgmt"
)

const maxServerManagementBody = 16 * 1024

type groupRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type updateGroupRequest struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
}

type serverRequest struct {
	Name        string  `json:"name"`
	Description string  `json:"description"`
	GroupID     *string `json:"group_id"`
}

type updateServerRequest struct {
	Name        *string         `json:"name"`
	Description *string         `json:"description"`
	GroupID     json.RawMessage `json:"group_id"`
}

type enrollmentTokenRequest struct {
	Scope string `json:"scope"`
}

type credentialRequest struct {
	Scope string `json:"scope"`
}

type redeemEnrollmentRequest struct {
	Token string `json:"token"`
}

type groupResponse struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type serverResponse struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	GroupID     *string   `json:"group_id,omitempty"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type enrollmentTokenResponse struct {
	ID        string    `json:"id"`
	ServerID  string    `json:"server_id"`
	Scope     string    `json:"scope"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
	Token     string    `json:"token"`
}

type credentialResponse struct {
	ID         string     `json:"id"`
	ServerID   string     `json:"server_id"`
	Scope      string     `json:"scope"`
	CreatedAt  time.Time  `json:"created_at"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	ReplacedBy *string    `json:"replaced_by,omitempty"`
}

type issuedCredentialResponse struct {
	Credential credentialResponse `json:"credential"`
	Secret     string             `json:"secret"`
}

type redemptionResponse struct {
	Server     serverResponse     `json:"server"`
	Credential credentialResponse `json:"credential"`
	Secret     string             `json:"secret"`
}

// requireAdmin rejects unauthenticated requests and otherwise passes the
// request and the resolved administrator to the handler. Authorization in
// Phase 02 is a single admin role.
func (h *handler) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := h.authenticatedUser(w, r)
		if !ok {
			return
		}
		next(w, r.WithContext(withUser(r.Context(), user)))
	}
}

func (h *handler) createServerGroup(w http.ResponseWriter, r *http.Request) {
	var request groupRequest
	if !h.decodeBody(w, r, &request) {
		return
	}

	group, err := h.servers.CreateGroup(r.Context(), request.Name, request.Description)
	if err != nil {
		h.writeServerError(w, err)
		return
	}
	h.recordAudit(r, "", audit.ActionGroupCreate, "server_group", group.ID, nil)
	writeJSON(w, http.StatusCreated, toGroupResponse(group))
}

func (h *handler) listServerGroups(w http.ResponseWriter, r *http.Request) {
	groups, err := h.servers.ListGroups(r.Context())
	if err != nil {
		h.writeServerError(w, err)
		return
	}

	response := make([]groupResponse, 0, len(groups))
	for _, group := range groups {
		response = append(response, toGroupResponse(group))
	}
	writeJSON(w, http.StatusOK, map[string]any{"groups": response})
}

func (h *handler) getServerGroup(w http.ResponseWriter, r *http.Request) {
	group, err := h.servers.GetGroup(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		h.writeServerError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toGroupResponse(group))
}

func (h *handler) updateServerGroup(w http.ResponseWriter, r *http.Request) {
	var request updateGroupRequest
	if !h.decodeBody(w, r, &request) {
		return
	}

	current, err := h.servers.GetGroup(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		h.writeServerError(w, err)
		return
	}
	name := current.Name
	if request.Name != nil {
		name = *request.Name
	}
	description := current.Description
	if request.Description != nil {
		description = *request.Description
	}

	group, err := h.servers.UpdateGroup(r.Context(), chi.URLParam(r, "id"), name, description)
	if err != nil {
		h.writeServerError(w, err)
		return
	}
	h.recordAudit(r, "", audit.ActionGroupUpdate, "server_group", group.ID, nil)
	writeJSON(w, http.StatusOK, toGroupResponse(group))
}

func (h *handler) deleteServerGroup(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.servers.DeleteGroup(r.Context(), id); err != nil {
		h.writeServerError(w, err)
		return
	}
	h.recordAudit(r, "", audit.ActionGroupDelete, "server_group", id, nil)
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) createServer(w http.ResponseWriter, r *http.Request) {
	var request serverRequest
	if !h.decodeBody(w, r, &request) {
		return
	}

	server, err := h.servers.CreateServer(r.Context(), request.Name, request.Description, request.GroupID)
	if err != nil {
		h.writeServerError(w, err)
		return
	}
	h.recordAudit(r, "", audit.ActionServerCreate, "server", server.ID, map[string]any{"group_id": server.GroupID})
	writeJSON(w, http.StatusCreated, toServerResponse(server))
}

func (h *handler) listServers(w http.ResponseWriter, r *http.Request) {
	servers, err := h.servers.ListServers(r.Context())
	if err != nil {
		h.writeServerError(w, err)
		return
	}

	response := make([]serverResponse, 0, len(servers))
	for _, server := range servers {
		response = append(response, toServerResponse(server))
	}
	writeJSON(w, http.StatusOK, map[string]any{"servers": response})
}

func (h *handler) getServer(w http.ResponseWriter, r *http.Request) {
	server, err := h.servers.GetServer(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		h.writeServerError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toServerResponse(server))
}

func (h *handler) updateServer(w http.ResponseWriter, r *http.Request) {
	var request updateServerRequest
	if !h.decodeBody(w, r, &request) {
		return
	}

	current, err := h.servers.GetServer(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		h.writeServerError(w, err)
		return
	}

	name := current.Name
	if request.Name != nil {
		name = *request.Name
	}
	description := current.Description
	if request.Description != nil {
		description = *request.Description
	}
	groupID := current.GroupID
	if request.GroupID != nil {
		var value *string
		if err := json.Unmarshal(request.GroupID, &value); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		groupID = value
	}

	server, err := h.servers.UpdateServer(r.Context(), chi.URLParam(r, "id"), name, description, groupID)
	if err != nil {
		h.writeServerError(w, err)
		return
	}
	h.recordAudit(r, "", audit.ActionServerUpdate, "server", server.ID, map[string]any{"group_id": server.GroupID})
	writeJSON(w, http.StatusOK, toServerResponse(server))
}

func (h *handler) deleteServer(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.servers.DeleteServer(r.Context(), id); err != nil {
		h.writeServerError(w, err)
		return
	}
	h.recordAudit(r, "", audit.ActionServerDelete, "server", id, nil)
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) createEnrollmentToken(w http.ResponseWriter, r *http.Request) {
	var request enrollmentTokenRequest
	if !h.decodeBody(w, r, &request) {
		return
	}

	raw, token, err := h.servers.CreateEnrollmentToken(r.Context(), chi.URLParam(r, "id"), request.Scope)
	if err != nil {
		h.writeServerError(w, err)
		return
	}
	h.recordAudit(r, "", audit.ActionEnrollmentTokenCreate, "server", token.ServerID, map[string]any{
		"scope":    token.Scope,
		"token_id": token.ID,
	})
	writeJSON(w, http.StatusCreated, enrollmentTokenResponse{
		ID:        token.ID,
		ServerID:  token.ServerID,
		Scope:     token.Scope,
		CreatedAt: token.CreatedAt,
		ExpiresAt: token.ExpiresAt,
		Token:     raw,
	})
}

func (h *handler) redeemEnrollment(w http.ResponseWriter, r *http.Request) {
	var request redeemEnrollmentRequest
	if !h.decodeBody(w, r, &request) {
		return
	}

	redemption, err := h.servers.RedeemEnrollment(r.Context(), request.Token)
	if err != nil {
		h.writeServerError(w, err)
		return
	}
	h.recordAudit(r, "", audit.ActionEnrollmentRedeem, "server", redemption.Server.ID, map[string]any{
		"scope":         redemption.Credential.Scope,
		"credential_id": redemption.Credential.ID,
	})
	writeJSON(w, http.StatusCreated, redemptionResponse{
		Server:     toServerResponse(redemption.Server),
		Credential: toCredentialResponse(redemption.Credential),
		Secret:     redemption.CredentialSecret,
	})
}

func (h *handler) issueServerCredential(w http.ResponseWriter, r *http.Request) {
	var request credentialRequest
	if !h.decodeBody(w, r, &request) {
		return
	}

	raw, credential, err := h.servers.IssueCredential(r.Context(), chi.URLParam(r, "id"), request.Scope)
	if err != nil {
		h.writeServerError(w, err)
		return
	}
	h.recordAudit(r, "", audit.ActionCredentialIssue, "server", credential.ServerID, map[string]any{
		"scope":         credential.Scope,
		"credential_id": credential.ID,
	})
	writeJSON(w, http.StatusCreated, issuedCredentialResponse{
		Credential: toCredentialResponse(credential),
		Secret:     raw,
	})
}

func (h *handler) listServerCredentials(w http.ResponseWriter, r *http.Request) {
	credentials, err := h.servers.ListCredentials(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		h.writeServerError(w, err)
		return
	}

	response := make([]credentialResponse, 0, len(credentials))
	for _, credential := range credentials {
		response = append(response, toCredentialResponse(credential))
	}
	writeJSON(w, http.StatusOK, map[string]any{"credentials": response})
}

func (h *handler) rotateCredential(w http.ResponseWriter, r *http.Request) {
	previousID := chi.URLParam(r, "id")
	raw, credential, err := h.servers.RotateCredential(r.Context(), previousID)
	if err != nil {
		h.writeServerError(w, err)
		return
	}
	h.recordAudit(r, "", audit.ActionCredentialRotate, "credential", previousID, map[string]any{
		"scope":       credential.Scope,
		"replaced_by": credential.ID,
	})
	writeJSON(w, http.StatusCreated, issuedCredentialResponse{
		Credential: toCredentialResponse(credential),
		Secret:     raw,
	})
}

func (h *handler) revokeCredential(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.servers.RevokeCredential(r.Context(), id); err != nil {
		h.writeServerError(w, err)
		return
	}
	h.recordAudit(r, "", audit.ActionCredentialRevoke, "credential", id, nil)
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) decodeBody(w http.ResponseWriter, r *http.Request, target any) bool {
	if !hasJSONContentType(r.Header.Get("Content-Type")) {
		writeError(w, http.StatusUnsupportedMediaType, "content type must be application/json")
		return false
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxServerManagementBody)
	if err := decodeJSON(r.Body, target); err != nil {
		var maxBytes *http.MaxBytesError
		if errors.As(err, &maxBytes) {
			writeError(w, http.StatusRequestEntityTooLarge, "request body is too large")
			return false
		}
		writeError(w, http.StatusBadRequest, "invalid request body")
		return false
	}
	return true
}

func (h *handler) writeServerError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, servermgmt.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid input")
	case errors.Is(err, servermgmt.ErrInvalidScope):
		writeError(w, http.StatusBadRequest, "invalid scope")
	case errors.Is(err, servermgmt.ErrEnrollmentInvalid):
		writeError(w, http.StatusUnauthorized, "invalid or expired enrollment token")
	case errors.Is(err, servermgmt.ErrNotFound):
		writeError(w, http.StatusNotFound, "not found")
	case errors.Is(err, servermgmt.ErrConflict):
		writeError(w, http.StatusConflict, "name already exists")
	case errors.Is(err, servermgmt.ErrCredentialRevoked):
		writeError(w, http.StatusConflict, "credential is already revoked")
	default:
		h.logger.Error("server management request failed", "error", err)
		writeError(w, http.StatusInternalServerError, "server management is unavailable")
	}
}

func toGroupResponse(group servermgmt.Group) groupResponse {
	return groupResponse{
		ID:          group.ID,
		Name:        group.Name,
		Description: group.Description,
		CreatedAt:   group.CreatedAt,
		UpdatedAt:   group.UpdatedAt,
	}
}

func toServerResponse(server servermgmt.Server) serverResponse {
	return serverResponse{
		ID:          server.ID,
		Name:        server.Name,
		GroupID:     server.GroupID,
		Description: server.Description,
		CreatedAt:   server.CreatedAt,
		UpdatedAt:   server.UpdatedAt,
	}
}

func toCredentialResponse(credential servermgmt.Credential) credentialResponse {
	return credentialResponse{
		ID:         credential.ID,
		ServerID:   credential.ServerID,
		Scope:      credential.Scope,
		CreatedAt:  credential.CreatedAt,
		RevokedAt:  credential.RevokedAt,
		ReplacedBy: credential.ReplacedBy,
	}
}
