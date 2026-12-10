// Package snapshots stores bounded, content-addressed configuration snapshots
// uploaded by enrolled agents and serves their metadata and content.
package snapshots

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	// MaxBodyBytes bounds the compressed or raw HTTP request body.
	MaxBodyBytes = 6 << 20
	// MaxSnapshotBytes bounds the total uncompressed content of one snapshot.
	MaxSnapshotBytes = 4 << 20
	// MaxFileBytes bounds a single file's content.
	MaxFileBytes = 1 << 20
	// MaxFiles bounds the number of files in one snapshot.
	MaxFiles = 2000
	// MaxPathLength and MaxModeLength bound descriptor fields.
	MaxPathLength         = 1024
	MaxModeLength         = 16
	MaxAgentVersionLength = 64

	// DefaultPageSize and MaxPageSize bound snapshot listing.
	DefaultPageSize = 50
	MaxPageSize     = 200

	minCollectedAtUnix = 946684800 // 2000-01-01T00:00:00Z
)

// Sentinel errors. Callers map these to generic responses without details.
var (
	ErrNotFound     = errors.New("snapshots: not found")
	ErrInvalidInput = errors.New("snapshots: invalid input")
	ErrTooLarge     = errors.New("snapshots: snapshot exceeds size limits")
)

// File is snapshot file metadata. Content is never included in metadata
// responses.
type File struct {
	Path string
	Size int64
	Mode string
	Hash string
}

// Snapshot is immutable snapshot metadata.
type Snapshot struct {
	ID           string
	ServerID     string
	CollectedAt  time.Time
	ReceivedAt   time.Time
	AgentVersion string
	FileCount    int
	TotalBytes   int64
	ContentHash  string
}

// FileInput is one file in an upload.
type FileInput struct {
	Path    string `json:"path"`
	Content []byte `json:"content"`
	Mode    string `json:"mode"`
}

// Upload is a complete snapshot submission.
type Upload struct {
	CollectedAt  time.Time
	AgentVersion string
	Files        []FileInput
}

// FileContent is a stored file including its content.
type FileContent struct {
	Path    string
	Size    int64
	Mode    string
	Hash    string
	Content []byte
}

// Service stores snapshots in SQLite.
type Service struct {
	db  *sql.DB
	now func() time.Time
}

// NewService validates its inputs and returns a snapshot service.
func NewService(db *sql.DB) (*Service, error) {
	if db == nil {
		return nil, fmt.Errorf("snapshots: database handle is required")
	}
	return &Service{db: db, now: time.Now}, nil
}

// Upload validates and stores one snapshot transactionally. Identical file
// content is stored once and shared through content-addressed blobs.
func (s *Service) Upload(ctx context.Context, serverID string, upload Upload) (Snapshot, error) {
	if strings.TrimSpace(serverID) == "" {
		return Snapshot{}, fmt.Errorf("%w: server id is required", ErrInvalidInput)
	}

	// Persisted timestamps have second resolution, so normalize in memory too.
	now := time.Unix(s.now().UTC().Unix(), 0).UTC()
	collectedAt := upload.CollectedAt.UTC()
	if collectedAt.IsZero() {
		collectedAt = now
	}
	collectedAt = time.Unix(collectedAt.Unix(), 0).UTC()
	if collectedAt.Unix() < minCollectedAtUnix || collectedAt.After(now.Add(24*time.Hour)) {
		return Snapshot{}, fmt.Errorf("%w: collected_at is out of range", ErrInvalidInput)
	}

	agentVersion, err := normalizeAgentVersion(upload.AgentVersion)
	if err != nil {
		return Snapshot{}, err
	}
	if len(upload.Files) > MaxFiles {
		return Snapshot{}, fmt.Errorf("%w: too many files", ErrTooLarge)
	}

	files := make([]FileInput, 0, len(upload.Files))
	blobs := make(map[string]FileInput)
	seenPaths := make(map[string]struct{}, len(upload.Files))
	totalBytes := int64(0)

	for _, input := range upload.Files {
		path, err := normalizePath(input.Path)
		if err != nil {
			return Snapshot{}, err
		}
		if _, exists := seenPaths[path]; exists {
			return Snapshot{}, fmt.Errorf("%w: duplicate path %q", ErrInvalidInput, path)
		}
		seenPaths[path] = struct{}{}

		mode, err := normalizeMode(input.Mode)
		if err != nil {
			return Snapshot{}, err
		}
		if len(input.Content) > MaxFileBytes {
			return Snapshot{}, fmt.Errorf("%w: file %q is too large", ErrTooLarge, path)
		}
		totalBytes += int64(len(input.Content))
		if totalBytes > MaxSnapshotBytes {
			return Snapshot{}, fmt.Errorf("%w: snapshot is too large", ErrTooLarge)
		}

		normalized := FileInput{Path: path, Content: input.Content, Mode: mode}
		files = append(files, normalized)
		blobs[contentHash(input.Content)] = normalized
	}

	snapshotDigest := snapshotContentHash(files)

	id, err := newID()
	if err != nil {
		return Snapshot{}, fmt.Errorf("snapshots: generate snapshot id: %w", err)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Snapshot{}, fmt.Errorf("snapshots: begin upload: %w", err)
	}
	defer tx.Rollback()

	var exists int
	err = tx.QueryRowContext(ctx, `SELECT 1 FROM servers WHERE id = ?`, serverID).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return Snapshot{}, ErrNotFound
	}
	if err != nil {
		return Snapshot{}, fmt.Errorf("snapshots: check server: %w", err)
	}

	for hash, blob := range blobs {
		encoding := "binary"
		if utf8.Valid(blob.Content) {
			encoding = "text"
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO config_blobs (hash, content, size, encoding, created_at)
			VALUES (?, ?, ?, ?, ?)
			ON CONFLICT(hash) DO NOTHING
		`, hash, blob.Content, len(blob.Content), encoding, now.Unix()); err != nil {
			return Snapshot{}, fmt.Errorf("snapshots: store blob: %w", err)
		}
	}

	snapshot := Snapshot{
		ID:           id,
		ServerID:     serverID,
		CollectedAt:  collectedAt,
		ReceivedAt:   now,
		AgentVersion: agentVersion,
		FileCount:    len(files),
		TotalBytes:   totalBytes,
		ContentHash:  snapshotDigest,
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO config_snapshots
			(id, server_id, collected_at, received_at, agent_version, file_count, total_bytes, content_hash)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, snapshot.ID, snapshot.ServerID, snapshot.CollectedAt.Unix(), snapshot.ReceivedAt.Unix(),
		snapshot.AgentVersion, snapshot.FileCount, snapshot.TotalBytes, snapshot.ContentHash); err != nil {
		return Snapshot{}, fmt.Errorf("snapshots: insert snapshot: %w", err)
	}

	for _, file := range files {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO snapshot_files (snapshot_id, path, blob_hash, size, mode)
			VALUES (?, ?, ?, ?, ?)
		`, snapshot.ID, file.Path, contentHash(file.Content), len(file.Content), file.Mode); err != nil {
			return Snapshot{}, fmt.Errorf("snapshots: insert snapshot file: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return Snapshot{}, fmt.Errorf("snapshots: commit upload: %w", err)
	}
	return snapshot, nil
}

// ListByServer returns snapshot metadata for a server, newest first.
func (s *Service) ListByServer(ctx context.Context, serverID string, limit, offset int) ([]Snapshot, error) {
	if strings.TrimSpace(serverID) == "" {
		return nil, fmt.Errorf("%w: server id is required", ErrInvalidInput)
	}
	limit, offset = pageBounds(limit, offset)

	var exists int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM servers WHERE id = ?`, serverID).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("snapshots: check server: %w", err)
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT id, server_id, collected_at, received_at, agent_version, file_count, total_bytes, content_hash
		FROM config_snapshots
		WHERE server_id = ?
		ORDER BY received_at DESC, id
		LIMIT ? OFFSET ?
	`, serverID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("snapshots: list snapshots: %w", err)
	}
	defer rows.Close()

	snapshots := make([]Snapshot, 0)
	for rows.Next() {
		snapshot, err := scanSnapshot(rows)
		if err != nil {
			return nil, fmt.Errorf("snapshots: scan snapshot: %w", err)
		}
		snapshots = append(snapshots, snapshot)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("snapshots: iterate snapshots: %w", err)
	}
	return snapshots, nil
}

// Get returns one snapshot's metadata.
func (s *Service) Get(ctx context.Context, snapshotID string) (Snapshot, error) {
	snapshot, err := scanSnapshot(s.db.QueryRowContext(ctx, `
		SELECT id, server_id, collected_at, received_at, agent_version, file_count, total_bytes, content_hash
		FROM config_snapshots
		WHERE id = ?
	`, snapshotID))
	if errors.Is(err, sql.ErrNoRows) {
		return Snapshot{}, ErrNotFound
	}
	if err != nil {
		return Snapshot{}, fmt.Errorf("snapshots: get snapshot: %w", err)
	}
	return snapshot, nil
}

// ListFiles returns file metadata for a snapshot ordered by path.
func (s *Service) ListFiles(ctx context.Context, snapshotID string) ([]File, error) {
	if _, err := s.Get(ctx, snapshotID); err != nil {
		return nil, err
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT path, size, mode, blob_hash
		FROM snapshot_files
		WHERE snapshot_id = ?
		ORDER BY path
	`, snapshotID)
	if err != nil {
		return nil, fmt.Errorf("snapshots: list files: %w", err)
	}
	defer rows.Close()

	files := make([]File, 0)
	for rows.Next() {
		var file File
		if err := rows.Scan(&file.Path, &file.Size, &file.Mode, &file.Hash); err != nil {
			return nil, fmt.Errorf("snapshots: scan file: %w", err)
		}
		files = append(files, file)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("snapshots: iterate files: %w", err)
	}
	return files, nil
}

// GetFile returns one file's content and metadata.
func (s *Service) GetFile(ctx context.Context, snapshotID, rawPath string) (FileContent, error) {
	path, err := normalizePathForLookup(rawPath)
	if err != nil {
		return FileContent{}, ErrNotFound
	}

	var file FileContent
	err = s.db.QueryRowContext(ctx, `
		SELECT f.path, f.size, f.mode, f.blob_hash, b.content
		FROM snapshot_files f
		JOIN config_blobs b ON b.hash = f.blob_hash
		WHERE f.snapshot_id = ? AND f.path = ?
	`, snapshotID, path).Scan(&file.Path, &file.Size, &file.Mode, &file.Hash, &file.Content)
	if errors.Is(err, sql.ErrNoRows) {
		return FileContent{}, ErrNotFound
	}
	if err != nil {
		return FileContent{}, fmt.Errorf("snapshots: get file: %w", err)
	}
	return file, nil
}

// PurgeOrphanBlobs removes blobs no longer referenced by any snapshot. It is
// best-effort housekeeping for blobs orphaned by server deletion.
func (s *Service) PurgeOrphanBlobs(ctx context.Context) (int64, error) {
	result, err := s.db.ExecContext(ctx, `
		DELETE FROM config_blobs
		WHERE NOT EXISTS (
			SELECT 1 FROM snapshot_files f WHERE f.blob_hash = config_blobs.hash
		)
	`)
	if err != nil {
		return 0, fmt.Errorf("snapshots: purge orphan blobs: %w", err)
	}
	removed, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("snapshots: count orphan blobs: %w", err)
	}
	return removed, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanSnapshot(scanner rowScanner) (Snapshot, error) {
	var (
		snapshot                Snapshot
		collectedAt, receivedAt int64
	)
	if err := scanner.Scan(
		&snapshot.ID,
		&snapshot.ServerID,
		&collectedAt,
		&receivedAt,
		&snapshot.AgentVersion,
		&snapshot.FileCount,
		&snapshot.TotalBytes,
		&snapshot.ContentHash,
	); err != nil {
		return Snapshot{}, err
	}
	snapshot.CollectedAt = time.Unix(collectedAt, 0).UTC()
	snapshot.ReceivedAt = time.Unix(receivedAt, 0).UTC()
	return snapshot, nil
}

func normalizePath(raw string) (string, error) {
	path := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	if path == "" || path == "." {
		return "", fmt.Errorf("%w: path must not be empty", ErrInvalidInput)
	}
	if !utf8.ValidString(path) {
		return "", fmt.Errorf("%w: path must be valid UTF-8", ErrInvalidInput)
	}
	if len(path) > MaxPathLength {
		return "", fmt.Errorf("%w: path is too long", ErrInvalidInput)
	}
	for _, r := range path {
		if unicode.IsControl(r) {
			return "", fmt.Errorf("%w: path must not contain control characters", ErrInvalidInput)
		}
	}
	for _, segment := range strings.Split(path, "/") {
		if segment == ".." {
			return "", fmt.Errorf("%w: path must not contain '..'", ErrInvalidInput)
		}
	}
	return path, nil
}

// normalizePathForLookup treats an invalid path as a miss rather than an input
// error so lookup responses stay generic.
func normalizePathForLookup(raw string) (string, error) {
	return normalizePath(raw)
}

func normalizeMode(raw string) (string, error) {
	mode := strings.TrimSpace(raw)
	if len(mode) > MaxModeLength {
		return "", fmt.Errorf("%w: mode is too long", ErrInvalidInput)
	}
	for _, r := range mode {
		if unicode.IsControl(r) {
			return "", fmt.Errorf("%w: mode must not contain control characters", ErrInvalidInput)
		}
	}
	return mode, nil
}

func normalizeAgentVersion(raw string) (string, error) {
	version := strings.TrimSpace(raw)
	if len(version) > MaxAgentVersionLength {
		return "", fmt.Errorf("%w: agent version is too long", ErrInvalidInput)
	}
	for _, r := range version {
		if unicode.IsControl(r) {
			return "", fmt.Errorf("%w: agent version must not contain control characters", ErrInvalidInput)
		}
	}
	return version, nil
}

func contentHash(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

// snapshotContentHash hashes the ordered file descriptors so identical
// snapshots produce an identical content hash.
func snapshotContentHash(files []FileInput) string {
	sorted := append([]FileInput(nil), files...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Path < sorted[j].Path })

	digest := sha256.New()
	for _, file := range sorted {
		digest.Write([]byte(file.Path))
		digest.Write([]byte{0})
		digest.Write([]byte(contentHash(file.Content)))
		digest.Write([]byte{0})
		digest.Write([]byte(file.Mode))
		digest.Write([]byte{'\n'})
	}
	return hex.EncodeToString(digest.Sum(nil))
}

func pageBounds(limit, offset int) (int, int) {
	if limit <= 0 {
		limit = DefaultPageSize
	}
	if limit > MaxPageSize {
		limit = MaxPageSize
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

func newID() (string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw), nil
}
