-- Phase 03: content-addressed configuration snapshots uploaded by enrolled
-- agents. Raw credential secrets are never stored here; blobs are deduplicated
-- by SHA-256 and snapshots cascade when their server is deleted.

CREATE TABLE config_blobs (
    hash       TEXT PRIMARY KEY,
    content    BLOB NOT NULL,
    size       INTEGER NOT NULL CHECK (size >= 0),
    encoding   TEXT NOT NULL DEFAULT 'text' CHECK (encoding IN ('text', 'binary')),
    created_at INTEGER NOT NULL
) STRICT;

CREATE TABLE config_snapshots (
    id            TEXT PRIMARY KEY,
    server_id     TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
    collected_at  INTEGER NOT NULL,
    received_at   INTEGER NOT NULL,
    agent_version TEXT NOT NULL DEFAULT '',
    file_count    INTEGER NOT NULL CHECK (file_count >= 0),
    total_bytes   INTEGER NOT NULL CHECK (total_bytes >= 0),
    content_hash  TEXT NOT NULL
) STRICT;

CREATE INDEX config_snapshots_server_received_idx
    ON config_snapshots (server_id, received_at DESC);
CREATE INDEX config_snapshots_received_idx ON config_snapshots (received_at);

CREATE TABLE snapshot_files (
    snapshot_id TEXT NOT NULL REFERENCES config_snapshots(id) ON DELETE CASCADE,
    path        TEXT NOT NULL,
    blob_hash   TEXT NOT NULL REFERENCES config_blobs(hash) ON DELETE RESTRICT,
    size        INTEGER NOT NULL CHECK (size >= 0),
    mode        TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (snapshot_id, path)
) STRICT;

CREATE INDEX snapshot_files_blob_hash_idx ON snapshot_files (blob_hash);
