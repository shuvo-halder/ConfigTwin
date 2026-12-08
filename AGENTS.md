# Agent and contributor guide

## Current state

The repository is at **Phase 03 — Linux Agent, Heartbeat & Online/Offline**. It
contains the Phase 00 deployment foundation, Phase 01 authentication/sessions,
Phase 02 server registration, groups, one-time enrollment, and scoped credential
management, plus Phase 02.5 (Chi router, Argon2id hashing, audit logging). Phase
03 adds a least-privilege `cmd/configtwin-agent`, bearer-credential heartbeat
authentication, server agent metadata and `last_seen_at`, a `server_heartbeats`
history table, and computed online/offline status. It does not implement
configuration collection/comparison, drift detection, a UI, notifications, or
later phases. Phases 04–13 are defined in `docs/ROADMAP.md` but must not be
implemented without an explicit instruction and a roadmap update.

## Commands

| Task | Command |
|------|---------|
| Run locally | `go run ./cmd/healthsvc` |
| Create initial admin | `go run ./cmd/healthsvc -create-admin` (email then password on stdin) |
| Unit tests | `go test ./... -count=1` |
| Smoke test | `go test -tags=smoke -count=1 ./test/smoke` |
| Vet | `go vet ./...` |
| Format check | `gofmt -l cmd internal test` |
| Full local verification | `./scripts/verify.ps1` (Windows) or `sh scripts/verify.sh` |
| Development containers | `docker compose up --build` |

Defaults: `LISTEN_ADDR=127.0.0.1:8080`, `DATA_DIR=./data`,
`DB_PATH=./data/configtwin.db`, `SHUTDOWN_TIMEOUT=10s`,
`SESSION_TTL=12h`, `SESSION_COOKIE_SECURE=true`, `ENROLLMENT_TTL=15m`,
`AGENT_OFFLINE_THRESHOLD=120s`.

## Layout

- `cmd/healthsvc` — service entrypoint, admin bootstrap, healthcheck mode.
- `cmd/configtwin-agent` — agent: enrollment, protected credential storage,
  heartbeat loop with backoff and graceful shutdown.
- `internal/config` — environment parsing and validation.
- `internal/database` — SQLite connection, embedded migrations, checksums.
- `internal/health` — HTTP handlers and response/security headers.
- `internal/auth` — Argon2id password hashing (legacy PBKDF2 verify), initial
  admin, users, sessions.
- `internal/audit` — append-only, metadata-only audit log service.
- `internal/servermgmt` — server groups, registration, enrollment, credentials.
- `internal/httpapi` — Chi router, JSON API, cookie/CSRF controls, audit hooks.
- `internal/storage` — data-directory probe and persistent instance ID.
- `test/smoke` — end-to-end binary test behind the `smoke` build tag.
- `test/deploy` — static tests for private-by-default deployment invariants.
- `compose.yaml` — development-only Compose.
- `deploy/production` — templates and runbook; never applied automatically.
- `docs` — roadmap, progress, security.

## Security invariants

These must remain true unless a later phase explicitly changes them with its
own review and tests:

1. `/healthz` and `/readyz` are unauthenticated. Never publish them beyond
   loopback or a private, internal-only network.
2. Development Compose binds to `127.0.0.1`; production templates publish no
   ports and use `internal: true`.
3. Do not add, request, print, or commit real credentials, tokens, private
   keys, or production `.env` files. Placeholders only.
4. Containers stay non-root, read-only, capability-free, and
   `no-new-privileges`.
5. Do not modify production infrastructure, run production deployments, or
   add Docker socket mounts.
6. Health responses must not leak storage paths or internal error details.
7. The data volume is the only writable path in containers.
8. Initial administrator creation is CLI-only, permitted only while the users
   table is empty, reads the password from stdin, and never logs or echoes it.
9. Passwords use salted Argon2id. Legacy PBKDF2-HMAC-SHA256 hashes remain
   verifiable and are upgraded only after a successful login. Only session,
   enrollment-token, and credential hashes are persisted. Never return password
   hashes or raw session tokens to clients.
10. Session cookies stay `HttpOnly`, `SameSite=Lax`, and `Secure` by default.
    Only loopback development may set `SESSION_COOKIE_SECURE=false`.
11. Credential failures must return one generic response for unknown accounts,
    wrong passwords, and malformed emails.
12. Server-management endpoints require an admin session except one-time
    enrollment redemption, which is authenticated solely by a valid token.
13. Enrollment tokens and server credentials must be crypto-random, stored only
    as SHA-256 hashes, and returned in plaintext only in the response that
    creates them.
14. Enrollment tokens expire and are single-use. Redemption must consume the
    token atomically before issuing a credential.
15. Credential rotation must revoke the old credential and issue the replacement
    atomically. Revocation must remain idempotent.
16. Supported scopes are exactly `config:read` and `config:write`. Do not add a
    credential-use endpoint without a later phase and its own review.
17. Audit rows are append-only and metadata-only. They must never contain
    passwords, password hashes, raw tokens, credential secrets, or token hashes.
    Audit services are not exposed over HTTP in Phase 02.5.

## Change discipline

- Inspect existing code before editing; preserve working behavior.
- Keep changes small and covered by tests.
- Do not add dependencies without need. The only external modules are the
  pure-Go SQLite driver `modernc.org/sqlite`, the `github.com/go-chi/chi/v5`
  router, and `golang.org/x/crypto` for Argon2id.
- Keep routing on Chi and password hashing on Argon2id unless a later phase
  changes them with its own review, migration, and tests.
- Run `go vet`, unit tests, and the smoke test before reporting completion.
- Update `docs/PROGRESS.md` with actual commands, results, changed files,
  acceptance criteria status, and unresolved issues.
- If Docker is unavailable, say so explicitly rather than claiming container
  verification.
- Stop at the end of the current phase.

## Phase 00 definition of done

- Service builds, starts on loopback by default, and serves liveness and
  readiness.
- Readiness reflects storage availability and persists an instance ID across
  restarts.
- Unit tests, vet, and the local smoke test pass.
- Dockerfile and development Compose are present and hardened; container
  runtime verification is recorded honestly.
- Production templates are present, private by default, secret-free, and
  clearly marked as templates.
- `docs/PROGRESS.md` is accurate and complete.

## Phase 01 definition of done

- Embedded migrations create `users` and `sessions` idempotently and safely.
- A single administrator can be bootstrapped only while no user exists.
- Login, session lookup, and logout work with hashed server-side sessions.
- Passwords and session tokens are never stored or returned in plaintext.
- Session expiry, revocation, cookie attributes, and CSRF origin checks are
  covered by tests.
- Health/readiness behavior is preserved; readiness also checks the database.
- Unit tests, vet, and the local smoke test pass.
- `docs/PROGRESS.md` records actual results and unresolved issues.

## Phase 02 definition of done

- Migration 0002 creates groups, servers, enrollment tokens, and credentials
  idempotently without seeding data.
- Administrators can register and manage servers and groups.
- One-time enrollment tokens expire, are stored only as hashes, and are
  consumed atomically exactly once.
- Redemption issues a scoped credential whose secret is returned only once and
  stored only as a hash.
- Credential rotation revokes the previous credential atomically; revocation is
  idempotent; server deletion cascades tokens and credentials.
- Server-management endpoints require an admin session, CSRF origin checks
  still apply, and secrets never appear in lists, logs, or errors.
- Unit tests, vet, formatting, and the local smoke test pass.
- `docs/PROGRESS.md` records actual results and unresolved issues.

## Phase 02.5 definition of done

- The Phase 02 baseline is re-verified and the results are recorded honestly.
- Routing uses `github.com/go-chi/chi/v5` while preserving every path, method,
  `Allow` header, status code, security header, and Origin check.
- Passwords use Argon2id with bounded parameters; legacy PBKDF2 hashes still
  verify and are upgraded on successful login.
- Migration 0003 creates an append-only `audit_logs` table with indexes.
- Login/logout, group/server CRUD, enrollment-token creation, enrollment
  redemption, and credential issue/rotate/revoke write audit rows.
- Audit metadata never contains passwords, hashes, raw tokens, or credential
  secrets, and is not exposed over HTTP.
- Unit tests, vet, formatting, the local smoke test, and a `CGO_ENABLED=0` build
  pass.
- `docs/PROGRESS.md` records actual results and unresolved issues, including
  that container verification remains pending until Docker is available.

## Phase 03 definition of done

- Migration 0004 adds agent metadata columns to `servers` and a
  `server_heartbeats` table with a unique `report_id` index.
- `cmd/configtwin-agent` enrolls via the existing token redemption endpoint,
  stores its credential in a `0600` file atomically, and never logs or prints
  the token or secret.
- Heartbeats authenticate solely by bearer server credential (`Authorization:
  Bearer`); server identity is credential-bound and never trusted from the body.
- The agent reports only agent version, hostname, OS, architecture, report ID,
  and heartbeat time; no extra host data.
- `POST /api/v1/agent/heartbeat` validates and bounds the body, rejects
  unknown/revoked/missing credentials generically, and ignores duplicate
  `report_id`s idempotently.
- Online/offline status is computed from `last_seen_at` and
  `AGENT_OFFLINE_THRESHOLD`; heartbeats refresh server metadata and last-seen.
- Linux amd64/arm64 binaries build with `CGO_ENABLED=0`; heartbeat loop uses
  bounded exponential backoff with jitter and graceful shutdown on SIGINT/
  SIGTERM.
- Unit tests, vet, formatting, the local smoke test, and a `CGO_ENABLED=0` build
  pass.
- `docs/PROGRESS.md` records actual results and unresolved issues, including
  that container verification remains pending until Docker is available.
