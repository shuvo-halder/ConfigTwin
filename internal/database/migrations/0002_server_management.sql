-- Phase 02: server registration, groups, one-time enrollment, and scoped
-- credentials. Only hashes of enrollment tokens and credentials are stored.

CREATE TABLE server_groups (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL COLLATE NOCASE UNIQUE,
    description TEXT NOT NULL DEFAULT '',
    created_at  INTEGER NOT NULL,
    updated_at  INTEGER NOT NULL
) STRICT;

CREATE TABLE servers (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL COLLATE NOCASE UNIQUE,
    group_id    TEXT REFERENCES server_groups(id) ON DELETE SET NULL,
    description TEXT NOT NULL DEFAULT '',
    created_at  INTEGER NOT NULL,
    updated_at  INTEGER NOT NULL
) STRICT;

CREATE INDEX servers_group_id_idx ON servers (group_id);

CREATE TABLE enrollment_tokens (
    id         TEXT PRIMARY KEY,
    server_id  TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    scope      TEXT NOT NULL CHECK (scope IN ('config:read', 'config:write')),
    created_at INTEGER NOT NULL,
    expires_at INTEGER NOT NULL,
    used_at    INTEGER
) STRICT;

CREATE INDEX enrollment_tokens_server_id_idx ON enrollment_tokens (server_id);
CREATE INDEX enrollment_tokens_expires_at_idx ON enrollment_tokens (expires_at);

CREATE TABLE server_credentials (
    id            TEXT PRIMARY KEY,
    server_id     TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
    credential_hash TEXT NOT NULL UNIQUE,
    scope         TEXT NOT NULL CHECK (scope IN ('config:read', 'config:write')),
    created_at    INTEGER NOT NULL,
    revoked_at    INTEGER,
    replaced_by   TEXT REFERENCES server_credentials(id) ON DELETE SET NULL
) STRICT;

CREATE INDEX server_credentials_server_id_idx ON server_credentials (server_id);
CREATE INDEX server_credentials_revoked_at_idx ON server_credentials (revoked_at);
