# Agent and contributor guide

## Current state

**Phase 03 — Agent Channel and Configuration Collection** is the implemented
phase. The code contains the Phase 00 deployment foundation, Phase 01
authentication/sessions, Phase 02 server registration, groups, one-time
enrollment, and scoped credential management, and Phase 03 credential
authentication, rate limiting, bounded content-addressed snapshot storage, the
agent/admin snapshot APIs, and the push-only collection agent.
`docs/ROADMAP.md` also defines Phase 04 (drift detection), Phase 05 (minimal UI),
and Phase 06 (operational hardening), but none of them is implemented. Do not
implement a later phase without an explicit instruction and its recorded
acceptance criteria and security review.

## Commands

| Task | Command |
|------|---------|
| Run locally | `go run ./cmd/healthsvc` |
| Run the collector once | `go run ./cmd/configtwin-agent -server <url> -paths <abs-path,...> -once` |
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
`LOGIN_RATE_LIMIT=10`, `ENROLLMENT_RATE_LIMIT=10`.

## Layout

- `cmd/healthsvc` — process wiring, flags, graceful shutdown, healthcheck mode.
- `cmd/configtwin-agent` — push-only allowlisted configuration collector.
- `internal/config` — environment parsing and validation.
- `internal/database` — SQLite connection, embedded migrations, checksums.
- `internal/health` — HTTP handlers and response/security headers.
- `internal/auth` — password hashing, initial admin, users, sessions.
- `internal/servermgmt` — server groups, registration, enrollment, credentials.
- `internal/snapshots` — content-addressed snapshot storage and retrieval.
- `internal/ratelimit` — in-memory token buckets for unauthenticated endpoints.
- `internal/httpapi` — top-level routing, JSON API, cookie/CSRF controls.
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
9. Passwords use salted PBKDF2-HMAC-SHA256; only session-token hashes are
   persisted. Never return password hashes or raw session tokens to clients.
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
16. Supported scopes are exactly `config:read` and `config:write`.
    `config:write` is required for snapshot upload; `config:read` for
    credential-authenticated connectivity checks.
17. Agent requests authenticate with `Authorization: Bearer <secret>`.
    Unknown, revoked, wrong-scope, and deleted-server credentials return one
    generic `401`; the presented secret is never logged.
18. Snapshot metadata and file content require an admin session. Agent and list
    responses never include file content, and logs/errors never include captured
    configuration.
19. Snapshot uploads stay bounded: 6 MiB compressed, 8 MiB decompressed, 4 MiB
    total content, 1 MiB per file, 2,000 files, and 1,024 bytes per normalized
    path. Reject control characters and `..` segments.
20. Snapshot content is stored as-is and may contain secrets. Never commit,
    print, or attach it; the data volume and backups must be encrypted.
21. Login and enrollment redemption stay rate limited with bounded per-minute
    configuration and generic `429` responses.

## Change discipline

- Inspect existing code before editing; preserve working behavior.
- Keep changes small and covered by tests.
- Do not add dependencies without need. The only external module is the
  pure-Go SQLite driver `modernc.org/sqlite`.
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

## Phase 03 definition of done

- Login and enrollment redemption are rate limited with generic `429` responses
  and bounded configuration.
- Server credentials authenticate agent requests by hash with a constant-time
  verification and one generic `401` for every invalid case.
- Migration 0003 creates content-addressed blobs, snapshots, and file rows
  idempotently, cascades from servers, and seeds no data.
- A `config:write` credential can upload a bounded snapshot; `config:read`
  cannot. Revoked and deleted-server credentials are rejected.
- Uploads are transactional, deduplicated by content hash, and bounded by
  request, content, file-count, and path limits.
- Snapshot metadata and file content require an admin session; captured content,
  raw credentials, and secrets never appear in lists, logs, or error bodies.
- `cmd/configtwin-agent` collects only allowlisted absolute paths, supports
  `-once` and interval modes, and never echoes its credential.
- Unit tests, vet, formatting, and the local smoke test pass.
- `docs/PROGRESS.md` records actual results and unresolved issues.
