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

## Future phases

Not defined in this repository yet. Do not infer or begin a phase after Phase 02
without an explicit instruction and an update to this roadmap.
