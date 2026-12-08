-- Phase 03: agent heartbeat and online/offline tracking.
-- Agent metadata lives on servers; server_heartbeats records each received
-- heartbeat. report_id is unique so duplicate reports are idempotent.

ALTER TABLE servers ADD COLUMN agent_version TEXT NOT NULL DEFAULT '';
ALTER TABLE servers ADD COLUMN hostname TEXT NOT NULL DEFAULT '';
ALTER TABLE servers ADD COLUMN os TEXT NOT NULL DEFAULT '';
ALTER TABLE servers ADD COLUMN arch TEXT NOT NULL DEFAULT '';
ALTER TABLE servers ADD COLUMN last_seen_at INTEGER;

CREATE TABLE server_heartbeats (
    id            TEXT PRIMARY KEY,
    server_id     TEXT NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
    report_id     TEXT NOT NULL UNIQUE,
    agent_version TEXT NOT NULL DEFAULT '',
    hostname      TEXT NOT NULL DEFAULT '',
    os            TEXT NOT NULL DEFAULT '',
    arch          TEXT NOT NULL DEFAULT '',
    received_at   INTEGER NOT NULL
) STRICT;

CREATE INDEX server_heartbeats_server_id_idx ON server_heartbeats (server_id);
CREATE INDEX server_heartbeats_received_at_idx ON server_heartbeats (received_at);
CREATE INDEX server_heartbeats_report_id_idx ON server_heartbeats (report_id);
