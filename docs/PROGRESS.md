# Progress

## Phase 00 — Deployment Foundation

**Status:** Implementation complete; local verification passed. Container
build/Compose runtime verification is **pending** because no supported Docker
runtime is available in this environment.

**Date:** 2026-12-07

## Starting point

The workspace was empty. `AGENTS.md`, `docs/ROADMAP.md`, `docs/PROGRESS.md`,
`docs/SECURITY.md`, and any existing code or documentation referenced by the
task did not exist. No existing functionality was overwritten. Phase 00 was
implemented from scratch and the missing foundational documentation was
created so the repository has an accurate baseline.

## What was implemented

- Minimal Go health service using only the standard library:
  - `GET /healthz` liveness.
  - `GET /readyz` readiness backed by a writable persistent directory.
  - Loopback-only default listen address, safe server timeouts, graceful
    shutdown, JSON logs, and a binary `-healthcheck` mode.
  - Generic readiness failures that do not leak filesystem paths or errors.
- Persistent storage:
  - Creates and probes `DATA_DIR`.
  - Persists a random 128-bit `instance-id` atomically with mode `0440`.
  - Readiness returns `503` when storage becomes unavailable.
- Container/deployment foundation:
  - Multi-stage `Dockerfile` on Alpine with a non-root UID/GID `65532`,
    capability-free/read-only-friendly runtime, and a binary healthcheck.
  - Development `compose.yaml` with loopback-only publishing, a named volume,
    read-only root, dropped capabilities, no-new-privileges, and resource
    limits.
  - Production template, environment example, and runbook under
    `deploy/production/`. No published ports, internal-only network,
    digest-pinned image requirement, no secrets, and no infrastructure changes.
- Tests and verification:
  - Unit tests for configuration, HTTP handlers, and persistent storage.
  - Static deployment tests for loopback-only development publishing, no
    production host ports, internal-only networking, non-root/hardened image
    settings, and secret-free production environment examples.
  - End-to-end smoke test that builds the real binary, exercises endpoints,
    restarts against the same data directory, proves instance-ID persistence,
    and verifies readiness failure after storage loss.
  - PowerShell and POSIX local verification scripts.
- Documentation:
  - `AGENTS.md`, `README.md`, `docs/ROADMAP.md`, `docs/SECURITY.md`, this file.

## Changed files

All files are new; the workspace had no files at the start.

| File | Purpose |
|------|---------|
| `AGENTS.md` | Contributor/agent guide, commands, security invariants. |
| `README.md` | Project overview, endpoints, configuration, local and container usage. |
| `.gitignore` | Ignores runtime data, local env files, build output. |
| `.dockerignore` | Keeps runtime data, secrets, docs, and tests out of the image context. |
| `.env.example` | Development Compose overrides only; no secrets. |
| `go.mod` | Standard-library-only Go module (`configtwin`, Go 1.25.0). |
| `cmd/healthsvc/main.go` | Flags, config wiring, HTTP server, graceful shutdown, healthcheck client. |
| `cmd/healthsvc/main_test.go` | Healthcheck URL and CLI behavior tests. |
| `internal/config/config.go` | Environment loading and validation. |
| `internal/config/config_test.go` | Defaults, overrides, invalid values, loopback default. |
| `internal/health/health.go` | Liveness/readiness handlers, JSON/security headers. |
| `internal/health/health_test.go` | Endpoint, non-leakage, 404/405, option validation tests. |
| `internal/storage/storage.go` | Directory creation/probe and persistent instance ID. |
| `internal/storage/storage_test.go` | Persistence, concurrency, corrupt/unavailable storage tests. |
| `test/smoke/smoke_test.go` | Local end-to-end smoke test (`smoke` build tag). |
| `test/deploy/static_test.go` | Static regression tests for private/hardened deployment invariants. |
| `Dockerfile` | Multi-stage non-root runtime image with healthcheck. |
| `compose.yaml` | Development Compose, loopback-only, named data volume. |
| `deploy/production/compose.prod.template.yaml` | Production template: no ports, internal network, hardened runtime. |
| `deploy/production/.env.example` | Placeholder digest/network/volume variables; no credentials. |
| `deploy/production/README.md` | Production runbook: build, deploy, network, backup, rollback. |
| `scripts/verify.ps1` | Windows local verification. |
| `scripts/verify.sh` | POSIX local verification. |
| `data/.gitkeep` | Keeps the local data directory placeholder only. |
| `docs/ROADMAP.md` | Phase 00 scope, deliverables, acceptance criteria. |
| `docs/PROGRESS.md` | This record. |
| `docs/SECURITY.md` | Threat model, private-by-default posture, residual risks. |

## Verification commands and results

Run from the repository root on Windows with Go 1.25.1.

| Command | Result |
|---------|--------|
| `gofmt -l` on all Go files | **Pass** — no output. |
| `go vet ./...` | **Pass** — no output. |
| `go test ./... -count=1` | **Pass** — `cmd/healthsvc` 12.814s, `internal/config` 5.376s, `internal/health` 10.769s, `internal/storage` 6.255s, `test/deploy` 3.870s. |
| `go test -tags=smoke -count=1 ./test/smoke` | **Pass** — `configtwin/test/smoke` 20.396s (includes building the binary, two service starts, and the binary healthcheck mode). |
| `powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\verify.ps1` | **Pass** — all local Phase 00 checks passed. |
| `bash -n scripts/verify.sh` | **Pass** — shell syntax OK. |
| `go build -trimpath -o <temp>\configtwin-healthsvc.exe ./cmd/healthsvc` | **Pass** — binary built; `-version` printed `dev`. A subsequent temp-file cleanup was blocked by a file lock, but the build itself succeeded and the file is outside the repository. |
| `docker --version` / `docker compose version` | **Not run** — `docker` is not installed/available on the Windows PATH. |
| WSL `docker --version` / `podman --version` | **Not run** — WSL reports both commands not found. |

The smoke test also confirmed:

- `/healthz` returns `200` JSON without an instance ID.
- `/readyz` returns `200` with a 32-character lowercase hex instance ID.
- Unknown paths return `404`; `POST /healthz` returns `405` with an `Allow`
  header.
- The binary's `-healthcheck` mode succeeds against the running service, which
  is the same command used by the image/Compose healthcheck.
- The instance ID is identical after restarting the binary against the same
  data directory.
- After the data directory is removed, `/readyz` returns `503` and does not
  leak the storage path.
- No credentials are required or sent by any request.

## Acceptance criteria status

| # | Criterion | Status |
|---|-----------|--------|
| 1 | `go build ./cmd/healthsvc` succeeds | **Met** — verified. |
| 2 | `go vet ./...` is clean | **Met** — verified. |
| 3 | Unit tests pass | **Met** — all five packages pass, including static deployment invariants. |
| 4 | Local smoke test passes against the real binary | **Met** — verified. |
| 5 | Defaults to `127.0.0.1:8080`; invalid config is rejected | **Met** — unit tests cover both. |
| 6 | `/healthz` 200; `/readyz` 200/503 based on storage | **Met** — handler and smoke tests. |
| 7 | Instance ID stable across restarts | **Met** — smoke test. |
| 8 | Dev Compose publishes loopback only and uses a named volume | **Static checks only** — automated invariant tests pass; Docker unavailable, runtime not verified. |
| 9 | Production templates publish no ports, use internal network, no secrets | **Static checks only** — automated invariant tests pass; Docker unavailable, templates not applied. |
| 10 | Dockerfile is non-root, hardened, and healthchecked | **Static checks only** — static tests pass; image not built because Docker is unavailable. |
| 11 | Container results recorded honestly | **Met** — gap recorded below. |
| 12 | PROGRESS.md reflects actual results and files | **Met** — this document. |

## Unresolved issues

1. **Container verification is pending.** Docker is not installed/available on
   the Windows PATH, and WSL reports `docker` and `podman` as not found, so the
   image build, `docker compose config`, development Compose startup, volume
   persistence in a container, and production template validation were not
   executed. The Dockerfile and Compose files are covered by static invariant
   tests and manual review only. Do not report them as runtime-verified until
   Docker is available.
2. **No YAML/Compose linter was available.** Compose syntax is based on the
   Compose Specification and manual review; `docker compose config` remains
   the required validation step.
3. **Production image reference is a placeholder.** It uses an `.invalid`
   registry and an all-zero digest. A real delivery pipeline must replace it
   with an immutable digest before any deployment.
4. **No TLS exists yet.** Phase 00 intentionally had no authentication; Phase
   01 adds authentication and sessions, but the service must remain on
   loopback/private networks until a TLS-terminating proxy and public-exposure
   review are added.
5. **No CI pipeline** was added. Local scripts exist and pass, but automated
   enforcement is out of Phase 00 scope.
6. **Smoke-test wall time varies** (observed roughly 20s to 73s) due to
   building and starting processes on this Windows host. Any future CI timeout
   should allow for this.

## Deviations and notes

- The referenced documentation and code did not exist; no working
  functionality was replaced. Foundational docs were created to make the
  repository self-describing.
- The runtime base is Alpine rather than a shell-less distroless image so the
  non-root data directory can be created and owned correctly at build time,
  which makes named-volume initialization reliable. The container remains
  non-root, read-only at runtime, capability-free, and internally networked.
- The instance ID is the only persisted data in Phase 00. It exists to test
  volume durability, not to provide product functionality.
- The `-healthcheck` binary mode probes liveness. Readiness is exposed
  separately for orchestrators and is exercised by the smoke test.

## Next steps

1. When a Docker runtime is available, run and record:
   - `docker build -t configtwin/health:dev .`
   - `docker compose config`
   - `docker compose up -d --build`
   - endpoint checks and a restart persistence check
   - `docker compose -f deploy/production/compose.prod.template.yaml --env-file deploy/production/.env config`
2. Resolve any issues found by those commands before declaring container
   acceptance criteria met.
3. Phase 00 verification was the stopping point at the time; Phase 01 was
   started only under a later explicit instruction.

## Phase 01 — Core Backend Foundation

**Status:** Implementation complete; local verification passed. Container
runtime verification remains **pending** because no supported Docker runtime is
available in this environment.

**Date:** 2026-12-07

### Starting point

Phase 00 was complete and verified locally. Its health endpoints, storage
probe, instance ID, graceful shutdown, healthcheck mode, hardened image,
Compose files, and deployment templates were preserved. No existing
functionality was replaced.

### What was implemented

- Versioned SQLite persistence:
  - `modernc.org/sqlite`, the pure-Go driver, so the image still builds with
    `CGO_ENABLED=0`.
  - Embedded `NNNN_name.sql` migrations with SHA-256 checksums, ordered
    application, transactional rollback, duplicate/missing-version detection,
    and protection against an edited applied migration or newer schema.
  - `users` and `sessions` tables with foreign keys, STRICT typing, and indexes.
  - WAL journaling, foreign keys, busy timeout, and a single pooled connection.
- Configuration:
  - `DB_PATH`, defaulting to `DATA_DIR/configtwin.db`.
  - Bounded `SESSION_TTL` (`5m`–`30d`, default `12h`).
  - `SESSION_COOKIE_SECURE` with a secure default.
  - Existing listen address, data directory, and shutdown validation preserved.
- HTTP routing:
  - Phase 00 `/healthz` and `/readyz` preserved.
  - `POST /api/v1/auth/login`, `GET /api/v1/auth/session`, and
    `POST /api/v1/auth/logout`.
  - JSON request limits, strict decoding, JSON errors, and security headers.
  - Readiness now requires both writable storage and a database query.
- Initial administrator:
  - CLI-only `-create-admin`; email and password read from two stdin lines so
    the password never appears in argv or logs.
  - Guarded single-statement insert, permitted only while `users` is empty, so
    concurrent bootstraps cannot create two administrators.
  - Normalized and validated email; minimum 12-character password; no default
    accounts and no HTTP registration endpoint.
- Authentication and sessions:
  - PBKDF2-HMAC-SHA256 with random 128-bit salts, 256-bit keys, 600,000
    iterations, encoded parameters, and constant-time verification.
  - Comparable hashing work for unknown accounts, wrong passwords, and
    malformed emails; all return one generic `401` body.
  - 256-bit opaque session tokens stored only as SHA-256 hashes.
  - Absolute expiry, logout revocation, and startup purge of expired sessions.
  - `HttpOnly`, `SameSite=Lax`, `Path=/`, `Secure`-by-default session cookie.
  - Same-origin (`Origin`/`Host`) checks for state-changing requests.
- Tests:
  - Migration ordering, checksums, rollback, missing/newer schema, duplicate
    versions.
  - Password known vectors, unique salts, malformed hashes, policy.
  - Bootstrap success, duplicate refusal, concurrency, invalid input.
  - Authentication, user lookup, session creation, expiry, revocation, purge,
    foreign-key enforcement.
  - HTTP routing, login/session/logout, generic failures, input validation,
    cookie attributes, CSRF rejection, readiness/error non-leakage.
  - Readiness composite requiring storage and database.
  - Updated smoke test: bootstrap, duplicate refusal, database creation,
    unauthenticated start, login, session, restart persistence, logout.
  - Static checks for no seeded accounts and production secure cookies.

### Changed files

| File | Change |
|------|--------|
| `go.mod`, `go.sum` | Added `modernc.org/sqlite` and its pure-Go dependencies. |
| `.gitignore`, `.dockerignore` | Exclude SQLite database/WAL/SHM files from source and image context. |
| `internal/database/database.go` | SQLite open/DSN, WAL/foreign keys, readiness probe. |
| `internal/database/migrate.go` | Embedded, checksummed, transactional migrations. |
| `internal/database/migrations/0001_initial.sql` | `users` and `sessions` schema; no seed data. |
| `internal/database/database_test.go` | Open, persistence, probe, failure tests. |
| `internal/database/migrate_test.go` | Ordering, checksum, rollback, version tests. |
| `internal/auth/password.go` | PBKDF2 hashing, encoding, verification, policy. |
| `internal/auth/service.go` | Administrator bootstrap, authentication, sessions. |
| `internal/auth/password_test.go` | Known vectors, salts, malformed hashes, policy. |
| `internal/auth/service_test.go` | Bootstrap, auth, session lifecycle/expiry/concurrency. |
| `internal/httpapi/httpapi.go` | Router, JSON API, cookies, CSRF, security headers. |
| `internal/httpapi/httpapi_test.go` | Endpoint, cookie, CSRF, error, readiness tests. |
| `internal/config/config.go` | DB path, session TTL, secure-cookie configuration. |
| `internal/config/config_test.go` | New defaults, overrides, invalid values. |
| `cmd/healthsvc/main.go` | DB/auth wiring, admin CLI, composite readiness, shutdown. |
| `cmd/healthsvc/main_test.go` | Admin input/bootstrap, readiness, updated CLI tests. |
| `test/smoke/smoke_test.go` | Bootstrap, login/session/logout, restart persistence. |
| `test/deploy/static_test.go` | No seeded accounts; production secure cookies. |
| `Dockerfile` | Copies `go.sum` for reproducible module download; updated description label. |
| `compose.yaml` | Explicitly disables secure cookies for loopback HTTP. |
| `deploy/production/compose.prod.template.yaml` | Explicit secure cookies. |
| `deploy/production/.env.example` | Notes that credentials stay out of the environment file. |
| `deploy/production/README.md` | Admin bootstrap, DB backup/sensitivity, proxy Host. |
| `scripts/verify.ps1`, `scripts/verify.sh` | Phase 01 verification labels. |
| `AGENTS.md`, `README.md`, `docs/ROADMAP.md`, `docs/SECURITY.md` | Phase 01 scope, usage, security posture. |
| `docs/PROGRESS.md` | This record. |

### Verification commands and results

Run from the repository root on Windows with Go 1.25.1.

| Command | Result |
|---------|--------|
| `gofmt -l cmd internal test` | **Pass** — no output. |
| `go vet ./...` | **Pass** — no output. |
| `go test ./... -count=1` | **Pass** — `cmd/healthsvc` 15.637s, `internal/auth` 4.004s, `internal/config` 2.051s, `internal/database` 4.869s, `internal/health` 3.003s, `internal/httpapi` 1.283s, `internal/storage` 2.900s, `test/deploy` 2.384s. |
| `go test -tags=smoke -count=1 ./test/smoke` | **Pass** — `configtwin/test/smoke` 35.063s. |
| `powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\verify.ps1` | **Pass** — all local Phase 01 checks passed. |
| `go build -trimpath -o <temp>\configtwin-healthsvc-phase01.exe ./cmd/healthsvc` | **Pass** — binary printed `dev` for `-version`. |
| `bash -n scripts/verify.sh` (Git Bash) | **Pass** — shell syntax OK. WSL `bash` failed to start its user session on the final attempt, so Git Bash was used. |
| `docker --version` / `docker compose version` | **Not run** — `docker` is not installed/available. |
| WSL `command -v docker` / `command -v podman` | **Not available** — both report not found; WSL also failed to start its user session. |

The smoke test also confirmed:

- `-create-admin` creates the database and administrator; a second attempt is
  refused with an already-exists error.
- `configtwin.db` exists in the data directory.
- `/healthz` and `/readyz` remain functional; readiness includes the database.
- Session lookup before login returns `401`.
- Login returns `200` without echoing the password or session token.
- Session lookup after login returns `200`; the session survives a restart of
  the real binary against the same data directory.
- Logout returns `204`; subsequent session lookup returns `401`.
- Instance ID persistence, `404`/`405` behavior, and binary `-healthcheck`
  still pass.
- The readiness-failure check after data-directory removal runs when the host
  permits removal; on some Windows runs the open database prevents removal and
  the test logs that it skipped the assertion.

### Acceptance criteria status

| # | Criterion | Status |
|---|-----------|--------|
| 1 | `go build ./cmd/healthsvc` succeeds | **Met** — verified. |
| 2 | `go vet ./...` clean and files formatted | **Met** — verified. |
| 3 | `go test ./... -count=1` passes | **Met** — all eight packages pass. |
| 4 | Smoke test passes against the real binary | **Met** — verified. |
| 5 | Migrations apply once, idempotently, checksum-checked, rollback on failure | **Met** — migration tests cover each case. |
| 6 | Readiness requires writable storage and a responsive database | **Met** — composite probe and tests. |
| 7 | Bootstrap only when empty; rejects weak/malformed input; never prints password | **Met** — service, CLI, and smoke tests. |
| 8 | Login works; only token hashes stored; session survives restart | **Met** — unit and smoke tests. |
| 9 | Cookie is HttpOnly, SameSite=Lax, Path=/, Secure by default; dev opts out | **Met** — cookie tests and Compose static checks. |
| 10 | Generic response for unknown/wrong/malformed credentials | **Met** — response equality test. |
| 11 | Logout revokes; expired sessions rejected/removed | **Met** — unit tests. |
| 12 | Mismatched Origin rejected on state-changing requests | **Met** — API tests. |
| 13 | No passwords, hashes, tokens, or internal errors leaked | **Met** — tests and manual review; logs contain no credentials. |
| 14 | PROGRESS.md records actual results, files, and unresolved issues | **Met** — this document. |

### Unresolved issues

1. **Container runtime verification is still pending.** Docker is unavailable
   and WSL cannot run it, so the image build, Compose startup, in-container
   migrations, administrator bootstrap, volume persistence, and production
   template validation were not executed. The files remain covered by static
   tests and review only.
2. **No login rate limiting or account lockout.** Online password guessing is
   bounded only by PBKDF2 cost and network privacy. This is required before any
   public exposure.
3. **No TLS in the service.** The `Secure` cookie and private-network posture
   assume a TLS-terminating reverse proxy. The proxy must preserve the original
   `Host` header for the Origin check.
4. **No MFA, password reset, email verification, audit logging, or account
   management API.** Only a single bootstrapped administrator exists.
5. **Re-login does not revoke older sessions.** A user can hold multiple valid
   sessions until they expire or are logged out individually.
6. **No anti-CSRF token.** Phase 01 relies on `SameSite=Lax`, JSON-only
   requests, and Origin/Host checks; revisit for any future browser UI.
7. **SQLite file permissions depend on the host/container umask.** The data
   directory is mode `0750`, but WAL/SHM files inherit the process umask. The
   volume must be protected and backups encrypted.
8. **Smoke-test wall time varies significantly** (observed roughly 35s to 140s)
   because each bootstrap/login performs real PBKDF2 work and the host is slow.
   CI timeouts should allow several minutes.
9. **No CI pipeline.** Local scripts pass, but enforcement is out of scope.

### Deviations and notes

- Phase 00 deliberately used only the standard library. Phase 01 adds one
  external module, `modernc.org/sqlite`, because persistent migrations require a
  driver. The pure-Go driver avoids CGO and keeps the static image build.
- PBKDF2 is implemented locally because Go's standard library does not expose
  it and `golang.org/x/crypto` would add another dependency. The implementation
  is tested against published PBKDF2-HMAC-SHA256 vectors.
- The bootstrap CLI reads two stdin lines rather than accepting a password flag
  to keep credentials out of process arguments and logs.
- The session is cookie-only; no Bearer-token API mode was added.
- Development Compose opts out of secure cookies only for loopback HTTP.
  Production keeps the secure default and sets it explicitly.
- No production infrastructure was modified, and no real credentials were
  requested, generated, or stored.

### Next steps

1. When Docker is available, run and record:
   - `docker build -t configtwin/health:dev .`
   - `docker compose config`
   - `docker compose up -d --build`
   - `docker compose run --rm -T health -create-admin`
   - login/session/logout and restart persistence checks against the volume
   - `docker compose -f deploy/production/compose.prod.template.yaml --env-file deploy/production/.env config`
2. Resolve any issues those commands reveal before declaring container
   acceptance criteria met.
3. Do **not** begin a phase after Phase 01. Phase 01 verification is the
   stopping point.

## Phase 02 — Server Management

**Status:** Implementation complete; local verification passed. Container
runtime verification remains **pending** because no supported Docker runtime is
available in this environment.

**Date:** 2026-12-07

### Starting point

Phase 00 and Phase 01 were complete and verified locally. Their health probes,
storage instance ID, hardened image and templates, SQLite migration framework,
administrator bootstrap, password authentication, sessions, cookie controls, and
CSRF checks were preserved. No existing behavior was replaced.

### What was implemented

- Migration `0002_server_management.sql`:
  - `server_groups` with case-insensitive unique names.
  - `servers` with an optional `group_id` and `ON DELETE SET NULL`.
  - `enrollment_tokens` with token hashes, scope, expiry, and use time.
  - `server_credentials` with credential hashes, scope, revocation time, and
    rotation replacement.
  - Indexes for group membership and token/credential lookup; scope `CHECK`
    constraints.
  - No seeded groups, servers, tokens, or credentials.
- Server-management service (`internal/servermgmt`):
  - Group create/list/get/update/delete.
  - Server create/list/get/update/delete and group assignment.
  - Name/description validation and case-insensitive uniqueness.
  - Server deletion cascades enrollment tokens and credentials; group deletion
    ungroups servers.
  - One-time enrollment token creation with 256-bit tokens, SHA-256 hash
    storage, `ENROLLMENT_TTL` expiry, and atomic single use.
  - Credential issuance, metadata listing, rotation, and revocation.
  - Rotation inserts a same-scope replacement and revokes the old credential in
    one transaction; revoked credentials cannot be rotated.
  - Revocation is idempotent; missing credentials return a generic not-found.
  - Supported scopes are `config:read` and `config:write`.
  - Startup purge of expired enrollment tokens.
- Configuration:
  - Bounded `ENROLLMENT_TTL` (`1m`–`24h`, default `15m`).
  - Existing listen, data, database, shutdown, session, and cookie settings
    preserved.
- HTTP API:
  - Admin-session-protected server-group and server CRUD.
  - Enrollment-token creation.
  - Token-authenticated enrollment redemption.
  - Credential issuance, listing, rotation, and revocation.
  - JSON-only bodies, strict decoding, body limits, existing security headers,
    and existing same-origin checks.
  - Raw tokens and credential secrets appear only in the creation/rotation
    response; lists expose metadata only.
- Tests:
  - Migration expectations updated for schema version 2 and the four new
    tables.
  - Group/server lifecycle, validation, case-insensitive conflicts, group
    unassignment, and cascade deletion.
  - Enrollment token hash storage, single use, expiry, purge, invalid scopes,
    and concurrent redemption.
  - Credential issuance, listing, rotation metadata, revoked rotation rejection,
    idempotent revocation, and raw-secret absence from storage.
  - HTTP admin protection, CRUD, enrollment/credential flow, secret non-leakage,
    CSRF rejection, malformed/oversized/unknown-field requests.
  - Smoke test extended with groups, registration, one-time enrollment,
    credential rotation/revocation, and restart persistence.
  - Static check that migration 0002 stores only hashes and seeds no rows.

### Changed files

| File | Change |
|------|--------|
| `internal/database/migrations/0002_server_management.sql` | New groups, servers, enrollment-token, and credential schema. |
| `internal/database/database_test.go` | Schema version 2 and new-table expectations. |
| `internal/database/migrate_test.go` | Fresh migration list now `[1 2]`. |
| `internal/servermgmt/service.go` | New server-management service. |
| `internal/servermgmt/service_test.go` | New lifecycle, enrollment, credential, cascade, and concurrency tests. |
| `internal/config/config.go` | Added bounded `ENROLLMENT_TTL`. |
| `internal/config/config_test.go` | Defaults, overrides, empty values, invalid TTL. |
| `internal/httpapi/httpapi.go` | Wired the server service and management routes. |
| `internal/httpapi/servers.go` | New management, enrollment, and credential handlers. |
| `internal/httpapi/httpapi_test.go` | Fixture now constructs the server service. |
| `internal/httpapi/servers_test.go` | New HTTP management, enrollment, CSRF, and validation tests. |
| `cmd/healthsvc/main.go` | Service wiring, enrollment purge, startup log field. |
| `test/smoke/smoke_test.go` | End-to-end Phase 02 flow and restart checks. |
| `test/deploy/static_test.go` | Migration hash-only and no-seed checks. |
| `scripts/verify.ps1`, `scripts/verify.sh` | Phase 02 verification labels. |
| `AGENTS.md`, `README.md`, `docs/ROADMAP.md`, `docs/SECURITY.md` | Phase 02 scope, endpoints, configuration, invariants, and threat model. |
| `docs/PROGRESS.md` | This record. |

### Verification commands and results

Run from the repository root on Windows with Go 1.25.1.

| Command | Result |
|---------|--------|
| `go build ./...` | **Pass** — all packages build. |
| `gofmt -l cmd internal test` | **Pass** — no output. |
| `go vet ./...` | **Pass** — no output. |
| `go test ./... -count=1` | **Pass** — `cmd/healthsvc` 15.500s, `internal/auth` 5.622s, `internal/config` 1.860s, `internal/database` 4.930s, `internal/health` 4.086s, `internal/httpapi` 2.041s, `internal/servermgmt` 3.798s, `internal/storage` 2.150s, `test/deploy` 2.649s. |
| `go test -tags=smoke -count=1 ./test/smoke` | **Pass** — `configtwin/test/smoke` 75.345s. |
| `powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\verify.ps1` | **Pass** — all local Phase 02 checks passed. |
| `bash -n scripts/verify.sh` (Git Bash) | **Pass** — shell syntax OK. |
| `docker --version` / `docker compose version` | **Not run** — `docker` is not installed/available. |

The smoke test also confirmed:

- Administrator bootstrap, duplicate refusal, database creation, and existing
  health/readiness behavior still work.
- Server-management endpoints reject requests without an admin session.
- A group and server can be created; the server records its group.
- A one-time enrollment token is created, redeemed exactly once, and rejected on
  a second redemption.
- Redemption returns the enrolled server and a `config:read` credential secret
  only once.
- Credential listing does not expose the raw secret or enrollment token.
- A credential can be rotated; rotating the now-revoked old credential returns
  `409`.
- Revocation returns `204`.
- Groups, servers, and credential metadata survive a service restart.
- Session persistence, instance-ID persistence, `404`/`405` behavior, and the
  binary `-healthcheck` still pass.

### Acceptance criteria status

| # | Criterion | Status |
|---|-----------|--------|
| 1 | `go build ./cmd/healthsvc` succeeds | **Met** — verified. |
| 2 | `go vet ./...` clean and files formatted | **Met** — verified. |
| 3 | `go test ./... -count=1` passes | **Met** — all nine packages pass. |
| 4 | Smoke test passes against the real binary | **Met** — verified. |
| 5 | Migration 0002 applies once and remains idempotent/checksum-checked | **Met** — migration tests updated and pass. |
| 6 | Group/server CRUD, case-insensitive conflicts, ungroup-on-delete | **Met** — service and HTTP tests. |
| 7 | 256-bit enrollment tokens, hash-only storage, bound expiry, atomic single use | **Met** — service, HTTP, and concurrency tests. |
| 8 | Redemption returns a scoped credential; secret shown once and stored hashed | **Met** — service, HTTP, and smoke tests. |
| 9 | Scopes limited to `config:read`/`config:write` | **Met** — service validation, schema `CHECK`, HTTP tests. |
| 10 | Rotation revokes old and issues same-scope replacement atomically; no reuse | **Met** — service and HTTP tests. |
| 11 | Revocation idempotent; missing credentials `404` | **Met** — service and HTTP tests. |
| 12 | Server deletion cascades tokens and credentials | **Met** — service cascade test. |
| 13 | Management endpoints require admin; redemption requires valid token | **Met** — HTTP and smoke tests. |
| 14 | Cross-origin requests rejected; secrets absent from lists/logs/errors | **Met** — HTTP tests and manual review. |
| 15 | PROGRESS.md records actual results/files/issues | **Met** — this document. |

### Unresolved issues

1. **Container runtime verification is still pending.** Docker is unavailable,
   so the image build, Compose startup, in-container migration 0002,
   enrollment/credential flow against the volume, and production template
   validation were not executed. Static tests and review only.
2. **Enrollment redemption has no rate limiting.** Tokens are 256-bit and
   single-use, but the endpoint is unauthenticated and should stay private until
   rate limiting is added.
3. **Server credentials do not expire automatically.** They remain valid until
   rotated or revoked.
4. **No credential-use endpoint exists**, so scope and revocation enforcement per
   request has not been implemented or tested. That belongs to a later phase.
5. **No audit logging** for group/server changes, enrollment, issuance, rotation,
   or revocation.
6. **No pagination or bulk operations.** Lists return all groups, servers, or
   credentials for a server.
7. **Case-insensitive uniqueness uses SQLite `NOCASE`,** which covers ASCII
   letters; non-ASCII case variants are treated as distinct.
8. **No per-server permissions beyond the credential scope.** There is a single
   administrator role.
9. **Smoke-test wall time varies significantly** (observed roughly 30s to 140s)
   because it performs real PBKDF2 work and multiple process restarts; CI
   timeouts should allow several minutes.
10. **No CI pipeline.** Local scripts pass, but enforcement is out of scope.

### Deviations and notes

- Enrollment redemption is unauthenticated by administrator session but is
  authenticated by the one-time token. This supports bootstrapping a server that
  does not yet have a credential.
- One credential carries one scope. Multi-scope credentials were not added.
- Credentials have no expiry in Phase 02; rotation and revocation are the
  explicit lifecycle controls.
- Deleting a group ungroups its servers rather than deleting them; deleting a
  server cascades its tokens and credentials.
- Raw enrollment tokens and credential secrets are never stored, logged, or
  listed; only their SHA-256 hashes are persisted.
- No production infrastructure was modified, and no real credentials were
  requested, generated, or stored.

### Next steps

1. When Docker is available, run and record:
   - `docker build -t configtwin/health:dev .`
   - `docker compose config`
   - `docker compose up -d --build`
   - `docker compose run --rm -T health -create-admin`
   - Phase 02 enrollment/credential flow and restart persistence against the
     volume
   - `docker compose -f deploy/production/compose.prod.template.yaml --env-file deploy/production/.env config`
2. Resolve any issues those commands reveal before declaring container
   acceptance criteria met.
3. Do **not** begin a phase after Phase 02. Phase 02 verification is the
   stopping point.

## Phase 02.5 — Baseline, Stack Alignment & Audit Foundation

**Status:** Implementation complete; local verification passed. Container
verification remains **pending** because Docker is unavailable.

**Date:** 2026-12-08

### Starting point

Phase 02 was already implemented. This phase re-verified it, replaced the
standard-library router with Chi, replaced PBKDF2 password hashing with
Argon2id while keeping legacy verification, added an append-only audit-log
foundation, and updated the roadmap and security documentation. No product
feature (agent, collection, drift, UI, notifications) was added.

### Commands and actual results

All commands were run from the repository root on Windows with Go 1.25.1 and
`GOTOOLCHAIN=local`.

| Command | Result |
|---------|--------|
| `gofmt -l cmd internal test` | No output (clean). |
| `go vet ./...` | No output (clean). |
| `go test ./... -count=1` | Passed: `cmd/healthsvc`, `internal/audit`, `internal/auth`, `internal/config`, `internal/database`, `internal/health`, `internal/httpapi`, `internal/servermgmt`, `internal/storage`, `test/deploy`. |
| `CGO_ENABLED=0 go build ./...` | Succeeded. |
| `go test -tags=smoke -count=1 ./test/smoke` | Passed in 110.805s against the real binary. |
| `go mod tidy` | No changes required. |

The earliest working-tree files had CRLF endings because
`core.autocrlf=true`; `gofmt -w` normalized them to LF so the format check is
clean. Untouched files may still appear as modified in `git status` due to that
line-ending conversion, but `git diff` contains only the intended changes.

### Dependency change

- Added `github.com/go-chi/chi/v5 v5.5.0` (direct).
- Added `golang.org/x/crypto v0.45.0` (direct) for Argon2id.
- `modernc.org/sqlite v1.53.0` remains the only database dependency.
- `go` directive pinned to `1.25.1`. The latest `x/crypto` required Go 1.26, so
  version `v0.45.0` (Go 1.24-compatible) was pinned deliberately.

### What was implemented

- **Chi router** (`internal/httpapi/httpapi.go`): replaced `http.ServeMux` with
  `chi.NewRouter()`, preserving every path, method, `Allow` header, status code,
  security header, and Origin check. Path parameters use `chi.URLParam`.
  Handlers now receive the resolved administrator through the request context.
- **Argon2id** (`internal/auth/password.go`):
  - New hashes use `$argon2id$v=19$m=...,t=...,p=...$<salt>$<hash>`.
  - Defaults: 19 MiB memory, 2 iterations, 1 lane, 16-byte salt, 32-byte key.
  - Parameter bounds are validated; comparison is constant-time.
  - Legacy PBKDF2 hashes still verify.
- **Rehash on login** (`internal/auth/service.go`): after a successful
  verification, legacy or outdated hashes are rehashed with current Argon2id
  parameters and the user row is updated. Failed upgrades do not weaken the
  stored hash.
- **Audit foundation**:
  - `internal/database/migrations/0003_audit.sql` adds `audit_logs`, indexed by
    `created_at` and `actor_user_id`.
  - `internal/audit` records and lists metadata-only entries with bounded
    validation and size limits.
  - `internal/httpapi` records login, logout, group/server create/update/delete,
    enrollment-token creation, enrollment redemption, and credential
    issue/rotate/revoke.
  - Audit failures are logged and never fail the primary action. No audit
    endpoint is exposed.
- **Wiring** (`cmd/healthsvc/main.go`): creates the audit service and passes it
  to the HTTP API.
- **Tests**:
  - Argon2id round-trip, unique salts, parameter bounds, legacy PBKDF2 verify,
    and rehash detection.
  - Audit record/list validation and rejection of invalid or oversized events.
  - HTTP audit coverage for admin actions, plus a regression test that an
    enrollment token and credential secrets never appear in audit rows.
  - Database version/table expectations updated for migration 0003.

### Files changed

- `go.mod`, `go.sum`
- `cmd/healthsvc/main.go`
- `internal/auth/password.go`, `internal/auth/password_test.go`,
  `internal/auth/service.go`, `internal/auth/service_test.go`
- `internal/audit/audit.go`, `internal/audit/audit_test.go` (new package)
- `internal/database/migrations/0003_audit.sql` (new)
- `internal/database/database_test.go`, `internal/database/migrate_test.go`
- `internal/httpapi/httpapi.go`, `internal/httpapi/servers.go`,
  `internal/httpapi/httpapi_test.go`, `internal/httpapi/audit_test.go` (new)
- `AGENTS.md`, `README.md`, `docs/ROADMAP.md`, `docs/SECURITY.md`,
  `docs/PROGRESS.md`

### Acceptance criteria

| # | Criterion | Status |
|---|-----------|--------|
| 1 | All existing tests pass after the Chi migration | **Met** — full unit suite passes; 405/`Allow`, 404, headers, and Origin checks retained. |
| 2 | Argon2id hashes verify; legacy PBKDF2 verifies and upgrades on login | **Met** — unit tests cover both paths and rehash detection. |
| 3 | No password, hash, raw token, or credential secret is returned or logged | **Met** — existing secret-non-leakage tests plus new audit-secret regression test. |
| 4 | Audit rows are written for the intended actions and contain no secrets | **Met** — HTTP audit tests and `TestAuditLogNeverStoresSecrets`. |
| 5 | `CGO_ENABLED=0 go build ./...` succeeds | **Met** — verified. |
| 6 | `docs/PROGRESS.md` records actual results and unresolved issues | **Met** — this section. |
| 7 | Docker-dependent items remain explicitly pending | **Met** — container verification is still not claimed. |

### Baseline re-verification (before changes)

`go test ./... -count=1` passed across the nine Phase 02 packages and
`go vet ./...` was clean. `gofmt -l cmd internal test` initially flagged files
purely because of CRLF working-tree endings; after `gofmt -w` it was clean.

### Unresolved issues

1. **Container runtime verification remains pending.** Docker is unavailable, so
   the image build, Compose startup, in-container migration 0003, audit rows in
   a container volume, and production template runtime validation were not
   executed. Static tests and review only.
2. **Legacy PBKDF2 verification has no removal date.** It remains intentionally
   to avoid locking out existing administrators; a future phase may remove it
   after all accounts are observed rehashed.
3. **Audit rows are not exposed or reviewed through any UI/API.** `List` exists
   in the service package for a later phase; retention/export policy is not
   implemented.
4. **No rate limiting or account lockout** for login or enrollment redemption.
5. **Server credentials do not expire**, and no credential-use endpoint exists
   yet, so per-request scope/revocation enforcement is still future work.
6. **No CI pipeline.**
7. **Smoke-test wall time varies** (roughly 30s–140s observed across phases);
   allow several minutes in automation.

### Deviations and notes

- `go mod tidy` initially pulled `golang.org/x/crypto v0.60.0`, which requires
  Go 1.26. It was pinned to `v0.45.0` and the `go` directive restored to
  `1.25.1` to match the installed toolchain.
- Audit records are written at the HTTP layer rather than inside every service
  method. This keeps the audit context (actor session) available and avoids
  recording attempts that fail validation before a state change.
- Enrollment redemption records a `NULL` actor because it is authenticated by
  token, not an administrator session.
- No production infrastructure was modified, and no real credentials were
  requested, generated, or stored.

### Next step

Phase 02.5 is the stopping point. Do **not** begin Phase 03 without explicit
instruction. Phase 03 is defined in `docs/ROADMAP.md`.
