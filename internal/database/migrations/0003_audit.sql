-- Phase 02.5: append-only audit log for administrative and enrollment actions.
-- Metadata is JSON and must never contain passwords, token hashes, credential
-- secrets, or other sensitive values.

CREATE TABLE audit_logs (
    id            TEXT PRIMARY KEY,
    actor_user_id TEXT REFERENCES users(id) ON DELETE SET NULL,
    action        TEXT NOT NULL,
    resource_type TEXT NOT NULL,
    resource_id   TEXT NOT NULL DEFAULT '',
    metadata_json TEXT NOT NULL DEFAULT '{}',
    created_at    INTEGER NOT NULL
) STRICT;

CREATE INDEX audit_logs_created_at_idx ON audit_logs (created_at);
CREATE INDEX audit_logs_actor_user_id_idx ON audit_logs (actor_user_id);
