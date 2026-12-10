# Roadmap

## Status at a glance

Updated 2026-12-10. "Implemented" means the code exists and local verification
has passed; it does not mean container runtime verification has been done.

| Phase | Scope | Status |
|-------|-------|--------|
| 00 | Deployment foundation | Implemented — local verification passed; container runtime pending |
| 01 | Core backend foundation | Implemented — local verification passed; container runtime pending |
| 02 | Server management | Implemented — local verification passed; container runtime pending |
| 03 | Agent channel and configuration collection | Implemented — local verification passed; container runtime pending |
| 04 | Drift detection and comparison | Defined — not started |
| 05 | Minimal web UI | Defined — not started |
| 06 | Operational hardening | Defined — not started |

Detailed completion and pending items live in `docs/PROGRESS.md`.

## Phase 00 — Deployment Foundation

**Goal:** establish a minimal, verifiable deployment foundation for ConfigTwin
without exposing unauthenticated services or introducing product features.

This roadmap file did not exist when Phase 00 began; it was created from the
Phase 00 instruction. At that time, later phases were intentionally left
unspecified. Phase 01 is defined below from its own explicit instruction.

### Deliverables

- Minimal Go service with:
  - liveness endpoint `GET /healthz`;
  - readiness endpoint `GET /readyz` backed by a writable persistent data
    directory;
  - loopback-only listen default;
  - graceful shutdown and safe HTTP timeouts.
- Multi-stage, non-root, read-only-compatible `Dockerfile` with a binary
  healthcheck.
- Development `compose.yaml` that publishes only on `127.0.0.1` and uses a named
  data volume.
- Production deployment templates under `deploy/production/` with:
  - no published host ports;
  - internal-only network;
  - digest-pinned image requirement;
  - non-root/read-only/capability-free runtime;
  - no credentials or secrets.
- Persistent storage that survives restarts and is verified by tests.
- Local unit and smoke tests, plus local verification scripts.
- Project documentation: `AGENTS.md`, `README.md`, `docs/SECURITY.md`,
  `docs/PROGRESS.md`.

### Acceptance criteria

1. `go build ./cmd/healthsvc` succeeds.
2. `go vet ./...` is clean.
3. `go test ./... -count=1` passes.
4. `go test -tags=smoke -count=1 ./test/smoke` passes against the real binary.
5. The service defaults to `127.0.0.1:8080` and rejects invalid configuration.
6. `/healthz` returns `200`; `/readyz` returns `200` when storage is writable
   and `503` when it is not.
7. The instance ID is stable across service restarts with the same data
   directory.
8. Development Compose publishes only to loopback and uses a named volume.
9. Production templates publish no ports, use an internal-only network, and
   contain no secrets.
10. Dockerfile uses a non-root user, a read-only-compatible layout, dropped
    capabilities, and a healthcheck.
11. Container build and Compose runtime verification results are recorded
    honestly; if Docker is unavailable, that is an explicit unresolved item.
12. `docs/PROGRESS.md` reflects actual results and changed files.

### Out of scope

- Authentication, authorization, TLS termination inside the service, business
  logic, config comparison, config storage APIs, UI, or any future phase.
- Provisioning or modifying production infrastructure.
- Real credentials or production environment values.
- CI/CD pipeline creation.

## Phase 01 — Core Backend Foundation

**Goal:** add the persistence, configuration, routing, and authentication
foundation required before any product feature, without implementing product
features themselves.

### Deliverables

- Versioned SQLite schema migrations embedded in the binary:
  - ordered `NNNN_name.sql` files;
  - checksum verification of already-applied migrations;
  - transactional application with rollback on failure;
  - `users` and `sessions` tables.
- Configuration loading for:
  - `DB_PATH` (defaults inside `DATA_DIR`);
  - bounded `SESSION_TTL`;
  - `SESSION_COOKIE_SECURE` (secure default).
- HTTP routing that preserves the Phase 00 health endpoints and adds:
  - `POST /api/v1/auth/login`;
  - `GET /api/v1/auth/session`;
  - `POST /api/v1/auth/logout`.
- Secure initial administrator creation:
  - CLI-only bootstrap (`-create-admin`);
  - credentials read from stdin, never argv or logs;
  - only permitted while the users table is empty;
  - normalized email and enforced password policy.
- Authentication and session management:
  - PBKDF2-HMAC-SHA256 password hashes with per-password random salts;
  - opaque 256-bit session tokens, stored only as SHA-256 hashes;
  - absolute session expiry, logout revocation, startup purge of expired
    sessions;
  - `HttpOnly`, `SameSite=Lax`, `Secure` (configurable) session cookie.
- Core tests for migrations, configuration, password hashing, bootstrap,
  authentication, session expiry/revocation, routing, cookies, and CSRF
  origin checks.
- Updated documentation and an end-to-end smoke test exercised against the
  real binary.

### Acceptance criteria

1. `go build ./cmd/healthsvc` succeeds.
2. `go vet ./...` is clean and every Go file is formatted.
3. `go test ./... -count=1` passes.
4. `go test -tags=smoke -count=1 ./test/smoke` passes against the real binary.
5. Migrations apply once, are idempotent, reject changed historical checksums,
   and roll back failed migrations.
6. Readiness requires both writable storage and a responsive database.
7. Initial administrator creation succeeds only when no user exists, rejects
   weak passwords and malformed emails, and never prints the password.
8. Login accepts the bootstrapped administrator, stores only a hash of the
   session token, and keeps the session valid across a service restart.
9. Session cookies are `HttpOnly`, `SameSite=Lax`, `Path=/`, and `Secure` by
   default; development Compose explicitly opts out for loopback HTTP.
10. Invalid credentials return the same generic response for unknown accounts,
    wrong passwords, and malformed emails.
11. Logout revokes the session; expired sessions are rejected and removed.
12. State-changing requests with a mismatched `Origin` are rejected.
13. Passwords, password hashes, session tokens, and internal errors are never
    returned to clients or written to logs.
14. `docs/PROGRESS.md` records actual commands, results, files, and unresolved
    issues.

### Out of scope

- Product features: configuration storage/comparison, UI, or APIs beyond auth.
- Roles beyond a single `admin` role, password reset, MFA, email verification,
  account management APIs, or audit logging.
- Application-level rate limiting or account lockout (recorded as residual
  risk), TLS termination inside the service, or CI/CD pipelines.
- Production infrastructure changes or real credentials.

## Phase 02 — Server Management

**Goal:** let an authenticated administrator register servers and groups, issue
one-time enrollment tokens, and manage scoped server credentials without
implementing configuration collection or comparison.

### Deliverables

- Versioned SQLite migration `0002_server_management.sql` adding:
  - `server_groups`;
  - `servers` with an optional group assignment;
  - `enrollment_tokens` storing only token hashes;
  - `server_credentials` storing only credential hashes and rotation metadata.
- Server-management service:
  - group and server create/read/update/delete;
  - case-insensitive unique names;
  - one-time enrollment tokens with bounded expiry and atomic single use;
  - credential issuance, metadata listing, rotation, and revocation;
  - scopes limited to `config:read` and `config:write`.
- Authenticated HTTP API:
  - server-group CRUD;
  - server CRUD and group assignment;
  - enrollment-token creation;
  - token-scoped enrollment redemption;
  - credential issuance, listing, rotation, and revocation.
- Configuration for bounded `ENROLLMENT_TTL` (default `15m`).
- Best-effort startup purge of expired enrollment tokens.
- Tests for migrations, services, HTTP behavior, CSRF, scope validation,
  one-time redemption, rotation/revocation, and secret non-leakage.
- Updated smoke test, security documentation, README, agent guide, and progress
  record.

### Acceptance criteria

1. `go build ./cmd/healthsvc` succeeds.
2. `go vet ./...` is clean and every Go file is formatted.
3. `go test ./... -count=1` passes.
4. `go test -tags=smoke -count=1 ./test/smoke` passes against the real binary.
5. Migration 0002 applies once, remains idempotent, and keeps checksum
   protection.
6. Groups and servers can be created, listed, fetched, updated, and deleted;
   duplicate names are rejected case-insensitively and deleting a group leaves
   its servers ungrouped.
7. One-time enrollment tokens are 256-bit, stored only as SHA-256 hashes,
   bounded by `ENROLLMENT_TTL`, and redeemable exactly once atomically.
8. Redemption returns the server and a scoped credential; the raw credential
   secret is returned only once while the database stores only its hash.
9. Credential scopes are limited to `config:read` and `config:write`; invalid
   scopes are rejected.
10. Rotation issues a replacement with the same scope and revokes the old
    credential atomically; a revoked credential cannot be rotated or reused.
11. Revocation is idempotent and missing credentials return `404`.
12. Server deletion cascades its enrollment tokens and credentials.
13. All server-management endpoints except enrollment redemption require an
    admin session; redemption requires a valid one-time token.
14. Cross-origin state-changing requests are rejected and secrets never appear
    in list responses, logs, or error bodies.
15. `docs/PROGRESS.md` records actual commands, results, files, and unresolved
    issues.

### Out of scope

- Credential consumption/use endpoints, configuration storage or comparison,
  server heartbeats, deployment execution, UI, or any later product feature.
- Per-server permissions beyond the single credential scope, multiple
  credentials per scope limit, credential expiry, audit logging, pagination, or
  bulk operations.
- Application-level rate limiting for enrollment redemption or authentication,
  TLS termination inside the service, or CI/CD pipelines.
- Production infrastructure changes or real credentials.

## Phase 03 — Agent Channel and Configuration Collection

**Status:** Implemented; local verification recorded in `docs/PROGRESS.md`
(2026-12-10). Container runtime verification remains pending.

**Goal:** let an enrolled server authenticate with its credential and upload
bounded, allowlisted configuration snapshots that an administrator can inspect,
without implementing comparison, drift detection, or a UI.

### Locked decisions

- Collection is **push-only**: a Go agent runs beside the configuration and
  uploads it. The service never opens connections to registered servers and
  never executes remote commands.
- Snapshot content is stored **as-is**. Because it can contain passwords, keys,
  and tokens, the data volume and backups must be encrypted; redaction and
  client-side encryption are out of scope.
- Delivery order is product-first: Phase 03, then 04, 05, and 06.

### Deliverables

- Rate limiting before agent endpoints are exposed:
  - in-memory token buckets for `POST /api/v1/auth/login` and
    `POST /api/v1/enrollments/redeem`, keyed by client address and by
    account/token prefix;
  - generic `429` with `Retry-After`, configurable bounds, no new dependency.
- Credential authentication middleware:
  - `Authorization: Bearer <secret>` resolved by SHA-256 hash;
  - revoked, unknown, wrong-scope, and deleted-server credentials share one
    generic `401`;
  - constant-time comparison; the presented secret is never logged.
- Migration `0003_config_snapshots.sql`:
  - `config_blobs(hash PRIMARY KEY, content BLOB, size, encoding, created_at)`
    for content-addressed deduplication;
  - `config_snapshots` with server, collection/receipt times, agent version,
    file count, total bytes, and content hash;
  - `snapshot_files` with normalized path, blob hash, size, and mode, unique per
    snapshot and cascading from the snapshot;
  - cascade from `servers`, lookup indexes, and no seeded rows.
- Agent API:
  - `POST /api/v1/agent/snapshots` (`config:write`) accepting a bounded,
    gzip-compressed snapshot (defaults: ≤ 4 MiB, ≤ 2,000 files, bounded paths);
  - `GET /api/v1/agent/whoami` (`config:read`) returning the bound server and
    scope for connectivity checks.
- Admin API (administrator session):
  - `GET /api/v1/servers/{id}/snapshots` — paginated metadata only;
  - `GET /api/v1/snapshots/{id}` — file metadata only;
  - `GET /api/v1/snapshots/{id}/files/{path}` — one file as
    `text/plain; charset=utf-8` with `nosniff`.
- Collection agent `cmd/configtwin-agent`:
  - single static binary configured by flags/environment (server URL,
    credential, allowlisted absolute paths, interval);
  - reads only allowlisted files, hashes, compresses, and pushes with
    `config:write`; supports `-once` and interval modes;
  - never prints the credential and exits non-zero on error.
- Tests:
  - credential authorization matrix, rate-limit behavior, upload bounds, path
    validation, deduplication, transaction rollback, server-deletion cascade,
    secret non-leakage, and admin/agent route separation;
  - smoke test: enroll → agent upload → admin metadata and file read →
    restart persistence.
- Documentation: README, SECURITY data/threat-model, PROGRESS, and AGENTS
  invariants.

### Acceptance criteria

1. `go build ./cmd/healthsvc` and `go build ./cmd/configtwin-agent` succeed.
2. `go vet ./...` is clean and every Go file is formatted.
3. `go test ./... -count=1` and the smoke test pass.
4. Login and enrollment redemption are rate limited and still return generic
   failures.
5. A `config:write` credential can upload a bounded snapshot; a `config:read`
   credential cannot; revoked and deleted-server credentials are rejected on
   every request.
6. Snapshots are stored transactionally, deduplicated by content hash, and
   cascade when their server is deleted.
7. Snapshot content, raw credentials, and secrets never appear in logs, list
   responses, or error bodies; file content requires an admin session.
8. The agent pushes only allowlisted files and never echoes its credential.
9. `docs/PROGRESS.md` records actual commands, results, files, and unresolved
   issues.

### Out of scope

- Drift/comparison, baselines, remediation, remote execution, UI.
- Credential expiry, full audit logging/UI, pagination beyond snapshot lists.
- TLS termination in the service, CI/CD, public exposure.

## Phase 04 — Drift Detection and Comparison

**Status:** Defined; not started (2026-12-10).

**Goal:** compare stored snapshots and report configuration drift.

### Locked decisions

- Baselines: compare against the server's previous snapshot and against an
  explicitly promoted group baseline. Golden-template comparison is deferred.
- Diffs are computed on read from stored blobs and are size-capped; no separate
  diff table unless profiling requires one.

### Deliverables

- Migration `0004_baselines.sql`: group baseline designation and audit metadata,
  with no seeded rows.
- Comparison engine:
  - per-file added/removed/changed classification;
  - bounded line-level unified diff, with binary files compared by hash only;
  - deterministic ordering.
- Admin API:
  - `GET /api/v1/servers/{id}/drift` (previous snapshot and group baseline);
  - `GET /api/v1/server-groups/{id}/drift` (fleet summary);
  - `POST /api/v1/snapshots/{id}/baseline` and `DELETE` to promote or clear a
    group baseline.
- Pagination and filtering for drift results.
- Tests: identical snapshots, added/removed/changed files, binary files, empty
  snapshots, capped large diffs, baseline authorization, and server-deletion
  cleanup.
- Documentation updates.

### Acceptance criteria

1. Build, vet, formatting, unit tests, and smoke test pass.
2. Drift classification is deterministic and covered by fixtures.
3. Diff output is bounded and never logged with content.
4. Baseline changes are admin-only and survive restart.
5. `docs/PROGRESS.md` records results and unresolved issues.

### Out of scope

- Automatic remediation or config push, approval workflows, UI, golden
  templates.

## Phase 05 — Minimal Web UI

**Status:** Defined; not started (2026-12-10).

**Goal:** let an administrator use the product without curl.

### Deliverables

- Server-rendered Go `html/template` UI for login/logout, dashboard, groups and
  servers, enrollment tokens, credential metadata/rotate/revoke, snapshots, and
  drift.
- Strict CSP with a per-response nonce; no third-party scripts or CDNs.
- CSRF token for cookie-authenticated unsafe requests, in addition to the
  existing Origin check.
- Generic error pages, escaped output, and no secrets in HTML.
- Handler tests for authorization, CSRF, escaping/XSS fixtures, redirects,
  secret non-leakage, and a smoke UI flow.

### Acceptance criteria

1. Every Phase 02–04 admin action is reachable in the UI with the same
   authorization rules.
2. No unescaped user content; CSP enforced; CSRF token required.
3. Build, vet, formatting, unit tests, and smoke test pass.
4. `docs/PROGRESS.md` records results and unresolved issues.

### Out of scope

- JavaScript frameworks, real-time updates, multi-user roles, theming.

## Phase 06 — Operational Hardening and Public-Exposure Readiness

**Status:** Defined; not started (2026-12-10).

**Goal:** close the residual risks that block non-private deployment.

### Deliverables

- Audit events for login, enrollment, credential lifecycle, server/group
  changes, snapshot ingestion, baseline changes, and admin content reads.
- Credential expiry with per-request checks; optional administrator password
  change.
- Account lockout or progressive delay on top of Phase 03 rate limits.
- MFA (TOTP) and a password-reset flow with a documented out-of-band delivery
  decision.
- Pagination and bulk operations for all list endpoints.
- CI pipeline running formatting, vet, unit tests, smoke test, and static
  deployment checks.
- Container runtime verification (image build, Compose startup, in-container
  migrations/bootstrap/volume persistence, production template validation), or
  an explicitly accepted, documented waiver.
- TLS-terminating reverse-proxy template and runbook; backup/restore procedure
  with encryption at rest.
- Re-review of the `docs/SECURITY.md` "Before any public exposure" list.

### Acceptance criteria

1. Every item in the SECURITY "Before any public exposure" list is implemented
   or explicitly accepted as residual risk.
2. CI passes on a clean checkout and blocks merges on failure.
3. Container build/Compose/runtime results are recorded honestly.
4. Build, vet, formatting, unit tests, and smoke test pass.
5. `docs/PROGRESS.md` records results and unresolved issues.

### Out of scope

- Multi-tenant isolation, SSO/OIDC, HA clustering, remote remediation.

## Delivery gates

1. Container runtime verification from Phases 00–02 remains pending because no
   Docker runtime is available. It must be completed, or explicitly waived as a
   documented release blocker, before Phase 03 acceptance is declared met.
2. No phase may be declared complete without local build, vet, formatting, unit
   and smoke tests, and a `docs/PROGRESS.md` record.
3. Phase 06 must complete before any non-private deployment.

## Future phases

Phases after 06 — such as multi-user roles, SSO/OIDC, high availability, remote
remediation, or multi-tenant isolation — are not defined. Do not infer or begin
them without an explicit instruction and an update to this roadmap.
