// Package health exposes unauthenticated liveness and readiness endpoints.
//
// These endpoints must only be reachable on loopback or a private network.
package health

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// ReadinessProbe reports whether the service's persistent state is usable.
type ReadinessProbe interface {
	Probe() error
}

// Options configures the health handler.
type Options struct {
	Service    string
	Version    string
	Readiness  ReadinessProbe
	InstanceID func() (string, error)
}

type response struct {
	Status     string `json:"status"`
	Service    string `json:"service"`
	Version    string `json:"version"`
	InstanceID string `json:"instance_id,omitempty"`
}

type handler struct {
	service    string
	version    string
	readiness  ReadinessProbe
	instanceID func() (string, error)
}

// New builds an http.Handler serving GET /healthz and GET /readyz.
func New(options Options) (http.Handler, error) {
	if options.Readiness == nil {
		return nil, fmt.Errorf("health: readiness probe is required")
	}
	if options.InstanceID == nil {
		return nil, fmt.Errorf("health: instance id function is required")
	}

	h := &handler{
		service:    strings.TrimSpace(options.Service),
		version:    strings.TrimSpace(options.Version),
		readiness:  options.Readiness,
		instanceID: options.InstanceID,
	}
	if h.service == "" {
		h.service = "configtwin-health"
	}
	if h.version == "" {
		h.version = "dev"
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", h.liveness)
	mux.HandleFunc("GET /readyz", h.readinessHandler)

	return securityHeaders(mux), nil
}

func (h *handler) liveness(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, response{
		Status:  "ok",
		Service: h.service,
		Version: h.version,
	})
}

func (h *handler) readinessHandler(w http.ResponseWriter, r *http.Request) {
	if err := h.readiness.Probe(); err != nil {
		// Do not leak storage paths or underlying errors to callers.
		writeJSON(w, http.StatusServiceUnavailable, response{
			Status:  "unavailable",
			Service: h.service,
			Version: h.version,
		})
		return
	}

	id, err := h.instanceID()
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, response{
			Status:  "unavailable",
			Service: h.service,
			Version: h.version,
		})
		return
	}

	writeJSON(w, http.StatusOK, response{
		Status:     "ready",
		Service:    h.service,
		Version:    h.version,
		InstanceID: id,
	})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, payload response) {
	body, err := json.Marshal(payload)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	body = append(body, '\n')

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}
