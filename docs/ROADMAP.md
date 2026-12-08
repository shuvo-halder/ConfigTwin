# Roadmap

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

## Phase 02.5 — Baseline, Stack Alignment & Audit Foundation

**Goal:** re-verify Phase 02, migrate to the selected stack (Chi + Argon2id),
add an append-only audit-log foundation, and authorize later phases explicitly
without adding product features.

### Deliverables

- Re-run the Phase 02 baseline: formatting, `go vet`, unit tests, smoke test,
  and `CGO_ENABLED=0` build, recording actual results.
- Replace `net/http` `ServeMux` with `github.com/go-chi/chi/v5`, preserving every
  path, method, `Allow` header, status code, security header, and Origin check.
- Replace PBKDF2 password hashing with Argon2id:
  - PHC-style encoding with bounded parameters;
  - 16-byte salt, 32-byte key, constant-time comparison;
  - legacy PBKDF2 verification retained and rehashed on successful login;
  - comparable work for unknown accounts.
- Append-only migration `0003_audit.sql` adding `audit_logs` with indexes.
- Audit recording for login/logout, group/server CRUD, enrollment-token
  creation, enrollment redemption, and credential issue/rotate/revoke.
- Audit metadata is metadata-only; it must never contain passwords, raw tokens,
  credential secrets, or token hashes.
- Documentation updates for the stack and audit foundation.

### Acceptance criteria

1. Every existing test passes after the Chi migration.
2. New Argon2id hashes verify; legacy PBKDF2 hashes verify and upgrade on login.
3. No password, hash, raw token, or credential secret is returned or logged.
4. Audit rows are written for the intended actions and contain no secrets.
5. `CGO_ENABLED=0 go build ./...` succeeds.
6. `docs/PROGRESS.md` records actual commands, results, files, and unresolved
   issues, including that container verification remains pending.

### Out of scope

- Any new product feature beyond audit logging; no agent, collection, drift,
  notifications, UI, or credential-use endpoints.

## Phase 03 — Linux Agent, Heartbeat & Online/Offline

**Goal:** a least-privilege Linux agent enrolls, stores its credential securely,
and sends heartbeats so the server can report online/offline status.

### Deliverables

- Migration `0004_agent_heartbeat.sql`: server agent metadata plus a
  `server_heartbeats` history table.
- Credential-authenticated heartbeat endpoint (`Authorization: Bearer` only),
  credential-bound server identity, generic `401` for unknown/revoked/invalid.
- `POST /api/v1/agent/heartbeat` with bounded validation and duplicate-report
  safety.
- `AGENT_OFFLINE_THRESHOLD` configuration and computed online/offline status.
- `cmd/configtwin-agent` with `-version`, enrollment, protected credential
  storage (`0600`), HTTPS-only client, bounded heartbeat loop with backoff, and
  graceful shutdown.
- Hardened systemd unit template.

### Acceptance criteria

1. The agent enrolls exactly once and stores its credential with `0600`.
2. Heartbeats authenticate by credential hash and bind server identity.
3. Revoked/unknown credentials and duplicates are handled safely.
4. Online/offline status follows the threshold.
5. Linux amd64/arm64 binaries build; WSL results are recorded honestly.
6. No raw token or secret appears in logs, lists, or errors.

### Out of scope

- Configuration collection, drift detection, UI, notifications.

## Phase 04 — Configuration Collection Engine

**Goal:** collect only approved, non-sensitive configuration metadata and store
versioned, deduplicated snapshots.

### Deliverables

- Migration `0005_collection.sql`: monitoring profiles, rules, snapshots, and
  snapshot items.
- Agent collectors for file existence/permissions, approved fingerprints,
  allowlisted JSON/YAML fields, environment key presence only, and approved
  Compose/Nginx/Caddy/systemd metadata.
- Local path allowlists, traversal/symlink/device protection, and size, depth,
  CPU, and memory limits.
- Deterministic normalization and a versioned report schema with unique report
  IDs and per-item status.
- Credential-authenticated report endpoint requiring `config:write`.
- Profile management service and admin API.

### Acceptance criteria

1. Only allowlisted, non-sensitive values leave the agent.
2. Environment values never leave the agent; only presence is reported.
3. Unsafe paths, special files, oversized files, and symlink escapes are
   rejected.
4. Normalization is deterministic and type-aware.
5. Snapshots are versioned, validated, and deduplicated; incomplete scans stay
   incomplete.
6. No synthetic secret appears in any output.
7. `config:write` scope and revocation are enforced.

### Out of scope

- Baselines, drift events, UI.

## Phase 05 — Drift Detection Engine

**Goal:** compare snapshots against approved baselines and across compatible
servers with a deduplicated event lifecycle.

### Deliverables

- Migration `0006_drift.sql`: baselines, baseline items, and drift events with
  dedup constraints and indexes.
- Versioned baseline management with explicit approval and group assignment.
- Comparison engine for snapshot-to-baseline, server-to-server, and
  group comparisons; type-aware results and ignored fields.
- Drift types: added, modified, missing, required env key missing, permission
  changed, cross-server mismatch, collection failure, recovered.
- `OPEN → ACKNOWLEDGED → RESOLVED` lifecycle with recurrence history.
- Transactional, idempotent processing; stale or incomplete reports cannot
  resolve drift.

### Acceptance criteria

1. Identical configuration yields no drift.
2. Each drift type is detected correctly.
3. Duplicate reports do not duplicate events.
4. Incomplete/stale reports cannot resolve drift.
5. Baseline version changes are deterministic.
6. Recurring drift links to prior history.
7. Event processing is transactional and idempotent.

### Out of scope

- Notifications, UI.

## Phase 06 — Web Dashboard

**Goal:** a responsive, accessible DevOps dashboard built on real backend data.

### Deliverables

- Go templates + HTMX + locally bundled Tailwind/Lucide; no React/Next.js, no
  CDN, and no Node.js production runtime.
- Pages for login, overview, servers, server details, groups, profiles,
  baselines, comparison, drift events, audit logs, settings, and system health.
- Automatic HTML escaping, CSRF tokens for browser forms, authorization on every
  page and action, and no authorization based on hidden fields.
- Loading, empty, and error states; keyboard navigation and status text
  alongside color.

### Acceptance criteria

1. Every page uses real backend data and no fake controls.
2. All pages and actions require authentication.
3. CSRF and auto-escaping are enforced.
4. No sensitive values leak into HTML.
5. Pages are responsive and accessible.
6. Search/filter/pagination work where implemented.
7. Audit logs are visible.

### Out of scope

- Notification configuration UI beyond a reserved page; backup UI.

## Phase 07 — Notification Engine

**Goal:** reliable Telegram and SMTP notifications for drift and connectivity
events.

### Deliverables

- Migration `0007_notifications.sql`: channels, policies, and delivery outbox.
- Channel secrets encrypted at rest with AES-256-GCM and a key kept out of the
  database; never displayed back to the user.
- Target/severity/event-type policies, persistent outbox, bounded workers,
  exponential-backoff retries, cooldown/dedup, and delivery history.
- Test-notification action, quiet hours, dashboard integration.
- Events for drift detected, env key missing, permission changed, server
  offline/recovered, collection failure, and drift resolved.

### Acceptance criteria

1. Notifications persist before delivery.
2. Failures do not block monitoring.
3. Retries are bounded and recorded.
4. Duplicates/cooldown are enforced.
5. Secrets never appear in messages, logs, or the UI.
6. Restart recovers pending deliveries.

### Out of scope

- Real external provider credentials in tests; mocks or user-authorized test
  credentials only.

## Phase 08 — Backup, Restore & Maintenance

**Goal:** recoverable, maintainable long-running self-hosted operation.

### Deliverables

- Migration `0008_backup.sql`: backup metadata and maintenance run history.
- Consistent SQLite backup (`VACUUM INTO` or supported mechanism) with
  integrity verification.
- Daily automatic and manual backup; bounded retention that never deletes active
  baselines, required snapshots, open drift events, or pending notifications.
- Maintenance for expired sessions/tokens, snapshot/event/history cleanup, and
  storage monitoring.
- Backup dashboard page, authorized download, path-traversal prevention, and a
  documented restore workflow that never overwrites the live database in use.

### Acceptance criteria

1. Backups are consistent and integrity-checked.
2. Restore works in an isolated environment.
3. Retention never deletes required data.
4. Failed backups are recorded honestly.
5. Backup access requires authorization.
6. Maintenance is bounded and transactional.

### Out of scope

- Automatic restore over the live database; restore is an operator workflow.

## Phase 09 — Security Hardening & Audit

**Goal:** identify and fix security weaknesses before release.

### Deliverables

- Review of auth, hashing, sessions, CSRF, authorization, enrollment,
  credential lifecycle, identity binding, report replay/ordering, SQL safety,
  HTML escaping, validation, rate limits, timeouts, TLS, secret protection, file
  restrictions, notifications, backups, containers, systemd, dependencies, and
  log redaction.
- Login/enrollment rate limiting and progressive delay/lockout.
- CSRF tokens for browser forms; audit coverage for all administrative actions.
- `govulncheck ./...` with recorded results.
- `docs/SECURITY_AUDIT.md` with finding IDs, severity, evidence, recommendation,
  status, and verification; regression tests for fixes.
- Release gate: no unresolved critical/high findings.

### Acceptance criteria

1. No unresolved critical/high findings.
2. Rate limiting and lockout work.
3. CSRF tokens work for browser forms.
4. Every credential-use endpoint enforces hash, revocation, and scope.
5. Audit log covers administrative actions.
6. `govulncheck` results are recorded.
7. Security docs are accurate.

## Phase 10 — QA, Reliability & Performance

**Goal:** verify the complete workflow and measure actual reliability and
performance.

### Deliverables

- Fixtures for healthy, drifting, missing-config, collection-error, and offline
  servers using synthetic data only.
- End-to-end scenario from admin bootstrap through enrollment, collection,
  baseline, drift, notification, acknowledgement/resolution, and backup/restore.
- Multi-agent integration, race detection where supported, a 100-agent load
  test, and dashboard response-time measurement.
- Agent RAM/CPU/binary-size measurements recorded honestly.
- Updated `docs/TESTING.md` and `docs/PROGRESS.md`.

### Acceptance criteria

1. End-to-end workflow works with real binaries.
2. Race tests pass where supported.
3. Load and performance results are recorded honestly.
4. Resource targets are compared against measurements, not assumed.
5. No test is disabled to make a build pass.

## Phase 11 — Installation & Release

**Goal:** idempotent installation and reproducible releases.

### Deliverables

- Idempotent install, upgrade, backup/restore, and safe uninstall scripts that
  preserve data by default.
- Server and agent systemd units; Caddy configuration template.
- GoReleaser configuration, cross-compiled Linux amd64/arm64 server and agent
  binaries, `-ldflags` version injection, and checksums.
- Release checklist and rollback procedure; install/upgrade tested in WSL.

### Acceptance criteria

1. Install/upgrade/uninstall are idempotent and safe.
2. Data is preserved by default.
3. Linux amd64/arm64 binaries build and run in WSL.
4. Version and checksums are correct.
5. Release documentation is complete.
6. Docker image/Compose runtime verification remains explicitly pending if
   Docker is unavailable.

## Phase 12 — Production Deployment (Docker-gated)

**Goal:** production-ready Caddy + Compose deployment, verified only when Docker
is actually available.

### Deliverables

- Caddy reverse proxy with TLS.
- Production Compose template: no published ports, internal-only network,
  digest-pinned image, secure cookies, healthchecks, log rotation, resource
  limits, read-only root, non-root, capability drop, and `no-new-privileges`.
- Container runtime verification of image build, Compose, migrations, admin
  bootstrap, enrollment, heartbeat, collection, drift, notifications, and
  backup/restore; volume persistence across restart.
- Backup/restore and rollback runbooks.

### Acceptance criteria

1. All container criteria are actually verified when Docker is available.
2. No published ports; internal-only network.
3. Secure cookies and TLS path verified.
4. Volume persistence verified.
5. If Docker is unavailable, templates and static tests remain and every
   container criterion stays explicitly pending.

## Phase 13 — Documentation & Launch

**Goal:** complete product documentation and launch readiness.

### Deliverables

- `docs/PRD.md`, `docs/ARCHITECTURE.md`, `docs/DATABASE.md`, `docs/API.md`,
  `docs/SECURITY_AUDIT.md`, `docs/DECISIONS.md`, `docs/DEPLOYMENT.md`,
  `docs/TESTING.md`, `docs/TROUBLESHOOTING.md`, and `docs/BACKUP_RESTORE.md`.
- Updated `README.md`, `AGENTS.md`, `docs/ROADMAP.md`, `docs/SECURITY.md`, and
  `docs/PROGRESS.md`.
- Launch checklist covering the security gate, backup/restore drill, upgrade
  test, performance results, checksums, licensing, secret hygiene, and honest
  container status.

### Acceptance criteria

1. Documentation matches the implemented system.
2. Every phase's unresolved issues are recorded.
3. The launch checklist is complete or explicitly blocked with reasons.

## Phase discipline

Work on one phase at a time. Update this roadmap before starting a new phase.
Stop at the end of the current phase and record actual results in
`docs/PROGRESS.md`. Do not claim Docker-dependent verification until Docker is
available and the checks have actually run.
