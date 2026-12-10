package httpapi

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"configtwin/internal/snapshots"
)

const (
	maxDecompressedSnapshotBody = 8 << 20
)

type snapshotUploadRequest struct {
	CollectedAt  time.Time             `json:"collected_at"`
	AgentVersion string                `json:"agent_version"`
	Files        []snapshotFileRequest `json:"files"`
}

type snapshotFileRequest struct {
	Path    string `json:"path"`
	Content []byte `json:"content"`
	Mode    string `json:"mode"`
}

type snapshotResponse struct {
	ID           string    `json:"id"`
	ServerID     string    `json:"server_id"`
	CollectedAt  time.Time `json:"collected_at"`
	ReceivedAt   time.Time `json:"received_at"`
	AgentVersion string    `json:"agent_version"`
	FileCount    int       `json:"file_count"`
	TotalBytes   int64     `json:"total_bytes"`
	ContentHash  string    `json:"content_hash"`
}

type snapshotFileResponse struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
	Mode string `json:"mode"`
	Hash string `json:"hash"`
}

func (h *handler) uploadSnapshot(w http.ResponseWriter, r *http.Request) {
	if !hasJSONContentType(r.Header.Get("Content-Type")) {
		writeError(w, http.StatusUnsupportedMediaType, "content type must be application/json")
		return
	}

	body, status, message := readSnapshotBody(w, r)
	if status != 0 {
		writeError(w, status, message)
		return
	}

	var request snapshotUploadRequest
	if err := decodeJSON(bytes.NewReader(body), &request); err != nil {
		var maxBytes *http.MaxBytesError
		if errors.As(err, &maxBytes) {
			writeError(w, http.StatusRequestEntityTooLarge, "request body is too large")
			return
		}
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	files := make([]snapshots.FileInput, 0, len(request.Files))
	for _, file := range request.Files {
		files = append(files, snapshots.FileInput{
			Path:    file.Path,
			Content: file.Content,
			Mode:    file.Mode,
		})
	}

	identity := identityFrom(r)
	snapshot, err := h.snapshots.Upload(r.Context(), identity.Server.ID, snapshots.Upload{
		CollectedAt:  request.CollectedAt,
		AgentVersion: request.AgentVersion,
		Files:        files,
	})
	if err != nil {
		h.writeSnapshotError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toSnapshotResponse(snapshot))
}

// readSnapshotBody enforces the compressed, decompressed, and JSON limits. A
// non-zero status means the body was rejected.
func readSnapshotBody(w http.ResponseWriter, r *http.Request) ([]byte, int, string) {
	raw := http.MaxBytesReader(w, r.Body, snapshots.MaxBodyBytes)

	var reader io.Reader = raw
	switch encoding := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Encoding"))); encoding {
	case "", "identity":
	case "gzip":
		compressed, err := gzip.NewReader(raw)
		if err != nil {
			return nil, http.StatusBadRequest, "invalid compressed request body"
		}
		defer compressed.Close()
		reader = compressed
	default:
		return nil, http.StatusUnsupportedMediaType, "unsupported content encoding"
	}

	body, err := io.ReadAll(io.LimitReader(reader, maxDecompressedSnapshotBody+1))
	if err != nil {
		var maxBytes *http.MaxBytesError
		if errors.As(err, &maxBytes) {
			return nil, http.StatusRequestEntityTooLarge, "request body is too large"
		}
		return nil, http.StatusBadRequest, "could not read request body"
	}
	if len(body) > maxDecompressedSnapshotBody {
		return nil, http.StatusRequestEntityTooLarge, "request body is too large"
	}
	return body, 0, ""
}

func (h *handler) listServerSnapshots(w http.ResponseWriter, r *http.Request) {
	limit, offset, ok := pagingFromQuery(w, r)
	if !ok {
		return
	}

	snapshotsList, err := h.snapshots.ListByServer(r.Context(), r.PathValue("id"), limit, offset)
	if err != nil {
		h.writeSnapshotError(w, err)
		return
	}

	response := make([]snapshotResponse, 0, len(snapshotsList))
	for _, snapshot := range snapshotsList {
		response = append(response, toSnapshotResponse(snapshot))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"snapshots": response,
		"limit":     limit,
		"offset":    offset,
	})
}

func (h *handler) getSnapshot(w http.ResponseWriter, r *http.Request) {
	snapshot, err := h.snapshots.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		h.writeSnapshotError(w, err)
		return
	}
	files, err := h.snapshots.ListFiles(r.Context(), snapshot.ID)
	if err != nil {
		h.writeSnapshotError(w, err)
		return
	}

	response := make([]snapshotFileResponse, 0, len(files))
	for _, file := range files {
		response = append(response, snapshotFileResponse{
			Path: file.Path,
			Size: file.Size,
			Mode: file.Mode,
			Hash: file.Hash,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"snapshot": toSnapshotResponse(snapshot),
		"files":    response,
	})
}

func (h *handler) getSnapshotFile(w http.ResponseWriter, r *http.Request) {
	file, err := h.snapshots.GetFile(r.Context(), r.PathValue("id"), r.PathValue("path"))
	if err != nil {
		h.writeSnapshotError(w, err)
		return
	}

	contentType := "application/octet-stream"
	if utf8.Valid(file.Content) {
		contentType = "text/plain; charset=utf-8"
	}
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(file.Content)
}

func (h *handler) writeSnapshotError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, snapshots.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid input")
	case errors.Is(err, snapshots.ErrTooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, "snapshot is too large")
	case errors.Is(err, snapshots.ErrNotFound):
		writeError(w, http.StatusNotFound, "not found")
	default:
		h.logger.Error("snapshot request failed", "error", err)
		writeError(w, http.StatusInternalServerError, "snapshots are unavailable")
	}
}

func pagingFromQuery(w http.ResponseWriter, r *http.Request) (int, int, bool) {
	query := r.URL.Query()

	limit := 0
	if raw := strings.TrimSpace(query.Get("limit")); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 0 {
			writeError(w, http.StatusBadRequest, "invalid limit")
			return 0, 0, false
		}
		limit = value
	}

	offset := 0
	if raw := strings.TrimSpace(query.Get("offset")); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 0 {
			writeError(w, http.StatusBadRequest, "invalid offset")
			return 0, 0, false
		}
		offset = value
	}
	return limit, offset, true
}

func toSnapshotResponse(snapshot snapshots.Snapshot) snapshotResponse {
	return snapshotResponse{
		ID:           snapshot.ID,
		ServerID:     snapshot.ServerID,
		CollectedAt:  snapshot.CollectedAt,
		ReceivedAt:   snapshot.ReceivedAt,
		AgentVersion: snapshot.AgentVersion,
		FileCount:    snapshot.FileCount,
		TotalBytes:   snapshot.TotalBytes,
		ContentHash:  snapshot.ContentHash,
	}
}
