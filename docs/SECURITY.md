# Security

## Scope

This document covers Phase 02.5 — Baseline, Stack Alignment & Audit Foundation:
the Go service, Chi routing, SQLite schema, CLI administrator bootstrap,
Argon2id password authentication with legacy PBKDF2 verification, sessions,
server groups and registration, one-time enrollment, scoped server credentials,
append-only audit logging, development container configuration, and production
templates. Configuration collection/comparison, an agent, a UI, and
credential-use endpoints do not exist yet.

## Network surface

| Endpoint | Authentication | Notes |
|----------|----------------|-------|
| `GET /healthz` | None | Liveness; must stay private. |
| `GET /readyz` | None | Readiness (storage + database); must stay private. |
| `POST /api/v1/auth/login` | None (credential exchange) | Returns a session cookie. |
| `GET /api/v1/auth/session` | Session cookie | Returns the current administrator. |
| `POST /api/v1/auth/logout` | Session cookie | Idempotent; revokes the session. |
| `POST/GET /api/v1/server-groups` | Session cookie | Create or list groups. |
| `GET/PATCH/DELETE /api/v1/server-groups/{id}` | Session cookie | Manage a group. |
| `POST/GET /api/v1/servers` | Session cookie | Register or list servers. |
| `GET/PATCH/DELETE /api/v1/servers/{id}` | Session cookie | Manage a server. |
| `POST /api/v1/servers/{id}/enrollment-tokens` | Session cookie | Create a one-time token. |
| `POST /api/v1/enrollments/redeem` | Enrollment token | Consumes a token and issues a credential. |
| `GET/POST /api/v1/servers/{id}/credentials` | Session cookie | List metadata or issue a credential. |
| `POST /api/v1/credentials/{id}/rotate` | Session cookie | Revoke old, issue replacement. |
| `POST /api/v1/credentials/{id}/revoke` | Session cookie | Revoke; idempotent. |

Health responses are intentionally unauthenticated for orchestrators. They must
never be exposed to the public internet:

- Local runs bind to `127.0.0.1` by default.
- Development Compose publishes on `127.0.0.1` only.
- Production templates publish no host ports and attach to an `internal: true`
  network. A trusted TLS-terminating reverse proxy must front any exposed route.
- The router is `github.com/go-chi/chi/v5`. Unknown paths return `404`;
  unsupported methods return `405` with an `Allow` header.
- API and health responses set `Cache-Control: no-store`,
  `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`, and a
  restrictive `Content-Security-Policy`.
- Readiness failures return a generic `503` and do not expose filesystem paths,
  database errors, or internal text.

## Administrator bootstrap

- There are no default or seeded credentials. The initial migration creates an
  empty schema only.
- `healthsvc -create-admin` reads the email and password from two stdin lines,
  so the password never appears in process arguments.
- Bootstrap is a guarded single SQL statement: it succeeds only while the users
  table is empty. Concurrent bootstraps cannot create a second administrator.
- The email is trimmed, lowercased, and shape-validated. The password must be at
  least 12 characters and is never trimmed or logged.
- The command prints a fixed confirmation only; it never echoes credentials.
- There is no HTTP registration, password-reset, or account-management endpoint.

## Passwords

- New passwords are hashed with Argon2id using a PHC-style encoding:
  19 MiB memory, 2 iterations, 1 lane, a random 128-bit salt, and a 256-bit
  derived key by default. Cost parameters are bounded and validated.
- Legacy Phase 01/02 PBKDF2-HMAC-SHA256 hashes remain verifiable. After a
  successful login, a legacy hash (or an Argon2id hash with outdated parameters)
  is rehashed with the current Argon2id parameters and the user row is updated.
  A failed upgrade never weakens the stored hash.
- Password hashes are encoded with scheme, version, and cost parameters so
  future parameters can be migrated deliberately.
- Verification uses a constant-time comparison.
- Unknown accounts, wrong passwords, and malformed emails perform comparable
  hashing work and return the same `401` body to reduce enumeration and timing
  differences.
- Password composition rules are intentionally not imposed; length is enforced
  and whitespace-only values are rejected.

## Sessions

- Login issues a 256-bit random token. Only its SHA-256 hash is stored in SQLite.
- Sessions have an absolute `SESSION_TTL` (default `12h`, bounded to `5m`–`30d`)
  and are deleted when they expire or when the user logs out.
- Expired sessions are also purged best-effort at startup.
- Login always creates a new token rather than accepting a caller-supplied one,
  preventing session fixation.
- The cookie is `HttpOnly`, `SameSite=Lax`, `Path=/`, and `Secure` by default.
  Development Compose sets `SESSION_COOKIE_SECURE=false` only because it serves
  plain HTTP on loopback.
- The token is never returned in a JSON response or written to logs.
- SameSite cookies plus an `Origin`/`Host` check reject cross-origin
  state-changing requests. Non-browser clients that omit `Origin` remain
  supported.

## Server management authorization

- Group, server, enrollment-token, and credential-management endpoints require a
  valid administrator session. Phase 02 has no roles beyond `admin`.
- One-time enrollment redemption is the only server-management route that does
  not use the administrator session. It is authenticated solely by the
  unguessable, single-use enrollment token.
- Enrollment redemption still passes through the same-origin check. Server
  clients that send no `Origin` header are supported, matching the existing
  non-browser client behavior.

## Server groups and registration

- Group and server names are trimmed, length-bounded, and reject control
  characters. Uniqueness is case-insensitive within each table.
- Descriptions are trimmed, length-bounded, and reject control characters.
- Deleting a group sets its servers' `group_id` to `NULL`; it does not delete
  servers.
- Deleting a server cascades its enrollment tokens and server credentials through
  foreign keys.
- All queries are parameterized. Identifiers are 128-bit random hex values.

## One-time enrollment tokens

- Tokens are 256-bit random values encoded as unpadded base64url. Only their
  SHA-256 hashes are stored.
- A token belongs to one server and one scope. It expires after
  `ENROLLMENT_TTL` (default `15m`, bounded to `1m`–`24h`).
- Redemption is a single SQLite transaction. The token is marked used before a
  credential is inserted, and the update is guarded by `used_at IS NULL`, so
  concurrent or repeated redemptions succeed at most once.
- Unknown, expired, and already-used tokens all return the same generic `401`
  response.
- The raw token is returned only in response to token creation. It is not
  included in any list, log, or error.
- Expired tokens are purged best-effort at startup.

## Server credentials

- Credentials are 256-bit random values encoded as unpadded base64url. Only
  their SHA-256 hashes are stored.
- Supported scopes are exactly `config:read` and `config:write`, enforced in the
  service and by a SQLite `CHECK` constraint.
- The raw secret is returned exactly once: on enrollment redemption, direct
  issuance, or rotation. Credential lists expose metadata only.
- Rotation inserts a replacement with the same scope and revokes the old
  credential in one transaction, recording `replaced_by`. Revoked credentials
  cannot be rotated again.
- Revocation is idempotent. Missing credentials return `404`.
- Credentials do not expire automatically in Phase 02; they remain valid until
  rotated or revoked.
- No endpoint accepts a server credential yet. A later phase that consumes these
  credentials must enforce the scope and revocation status per request.

## Audit logging

- Migration `0003_audit.sql` creates an append-only `audit_logs` table with an
  actor reference, action, resource type/id, JSON metadata, and UTC timestamp.
- Login, logout, group/server create/update/delete, enrollment-token creation,
  enrollment redemption, and credential issue/rotate/revoke are recorded.
- Audit rows are metadata-only. They never contain passwords, password hashes,
  raw tokens, credential secrets, or token hashes. A regression test issues a
  token and credential and asserts that neither raw value appears in any audit
  row.
- Enrollment redemption is not performed by an administrator session, so its
  actor is `NULL`; the affected server and credential IDs are recorded instead.
- Audit failures are logged and do not fail the primary action. Audit rows are
  not exposed over HTTP in Phase 02.5.
- The table is append-only by convention: application code never updates or
  deletes audit rows. A future retention policy must preserve the documented
  retention window and must not rewrite history.

## Data handled

- Administrator email address and Argon2id password hash (legacy PBKDF2 hashes
  are upgraded on login).
- SHA-256 hashes of session tokens, with user ID, creation, and expiry times.
- Server-group and server names, descriptions, and group assignments.
- SHA-256 hashes of one-time enrollment tokens, with server ID, scope, creation,
  expiry, and use time.
- SHA-256 hashes of server credentials, with server ID, scope, creation time,
  revocation time, and rotation replacement.
- Append-only audit rows with actor user ID, action, resource type/id, non-secret
  JSON metadata, and UTC timestamp.
- A random 128-bit instance identifier in `DATA_DIR/instance-id`, mode `0440`.
- A readiness probe writes and removes a temporary file in `DATA_DIR`.
- The SQLite database and WAL files live in `DATA_DIR`.
- No configuration contents, customer data, or real credentials are collected
  in Phase 02.

Version strings, instance IDs, administrator IDs, group/server IDs, and names are
not secrets. Emails, password hashes, enrollment-token hashes, credential hashes,
and raw enrollment/credential secrets are sensitive and must not be logged or
committed.

## Secrets and credentials

- The repository contains no secrets. Deployment templates use an `.invalid`
  placeholder image reference.
- `.env` files are git-ignored; only `.env.example` files are tracked.
- Administrator passwords are supplied interactively or piped from a password
  manager. Do not put real passwords in shell history, Compose files, images,
  test fixtures, or documentation.
- Enrollment tokens and credential secrets are shown only once. Do not paste real
  values into tickets, logs, or shared scripts.
- Never print environment dumps, Docker configs containing credentials,
  enrollment tokens, credential secrets, or production `.env` values in logs or
  reports.
- Do not mount the Docker socket into the service container.

## Database and backups

- SQLite runs with foreign keys enabled, WAL journaling, a busy timeout, and
  `synchronous=NORMAL`.
- Schema migrations are embedded and checksummed; editing an applied migration
  fails startup instead of silently diverging.
- The database volume contains password hashes, session hashes, enrollment-token
  hashes, and credential hashes. Protect backups as sensitive infrastructure
  data and encrypt them at rest.
- Stop the service or take a filesystem-consistent snapshot before backing up;
  copying a live WAL database file-by-file can capture an inconsistent state.

## Container controls

The runtime image and templates apply:

- Non-root UID/GID `65532:65532`.
- Read-only root filesystem; only the data volume and `/tmp` tmpfs are writable.
- All Linux capabilities dropped.
- `no-new-privileges`.
- PID, memory, and CPU limits.
- No published ports in production.
- Bounded `json-file` log rotation in production.
- Digest-pinned production image reference enforced by Compose interpolation.
- A binary healthcheck, so no shell or extra utilities are required at runtime.

The runtime base is Alpine, which includes a shell for operational debugging.
The container still runs unprivileged, read-only, and capability-free. Do not
run arbitrary commands from untrusted input inside it.

## Threat model and residual risks

| Risk | Phase 02 posture |
|------|------------------|
| Public exposure of health/auth/server-management endpoints | Prevented by loopback default, loopback-only dev publish, no production ports, and an internal-only network. Requires operator discipline. |
| Default or guessed administrator credentials | No default accounts; first-run admin is CLI-only and password policy is enforced. |
| Password cracking after database theft | Salted Argon2id with memory-hard parameters; remains a residual risk if the volume is stolen. |
| Online brute force / credential stuffing | Not mitigated by rate limiting or account lockout yet. Keep deployment private; this is required before public exposure. |
| Enrollment-token theft or replay | 256-bit token, short bounded expiry, SHA-256 hash at rest, and atomic single use. The raw token is returned once. No redemption rate limiting yet. |
| Enrollment-token guessing | 256-bit random tokens make guessing infeasible. No rate limiting is added, so keep the endpoint private. |
| Credential theft | 256-bit credential, hash-only storage, explicit rotation/revocation, and no credential-use endpoint yet. A stolen credential remains valid until revoked. |
| Scope escalation | Scopes are fixed to `config:read`/`config:write` in service validation and the schema; there is no scope-change endpoint and rotation preserves scope. |
| Credential replay | No endpoint consumes credentials in Phase 02. A later phase must check hash, revocation, and scope on every request. |
| Unauthorized server/group changes | All management endpoints require an admin session; names and IDs are not public. |
| Server deletion or group deletion abuse | Admin-only; deletion cascades credentials/tokens only when the operator deletes the server. |
| User/session enumeration | Generic `401` for auth and enrollment failures. Timing can still differ at the margin. |
| Session theft | `HttpOnly`/`Secure`/`SameSite` cookie, short absolute lifetime, hashed server-side storage, logout revocation. XSS or host compromise can still steal a session. |
| CSRF | SameSite=Lax plus Origin/Host checks on unsafe methods. No anti-CSRF token yet; JSON-only requests reduce classic form-based attacks. |
| SQL injection | All application queries use parameters. Migration SQL is embedded and not user-controlled. |
| Sensitive data leakage | Lists expose metadata only; raw enrollment tokens and credential secrets appear only in creation responses. Error responses are generic. |
| Database/volume compromise | Non-root, read-only container, private network. The volume is still readable by anyone who can access it; encrypt backups. |
| Denial of service | Resource limits bound impact; no request rate limiting yet. Keep the service private. |
| Transport interception | No TLS in the service. Production must use a TLS-terminating proxy on a private network; the proxy should preserve the original `Host` so the Origin check works. |
| Image supply-chain tampering | Production template requires a digest; process is a deployment responsibility. |
| Log leakage | Logs include listen address, data directory, version, instance ID, session TTL, enrollment TTL, cookie-security mode, and generic server-management failures. Audit failures are logged by action name only. No emails, passwords, token hashes, credential hashes, raw tokens, or secrets. |

## Before any public exposure

At minimum, a later phase must add:

1. Authentication and enrollment-redemption rate limiting, account lockout or
   progressive delays.
2. A reviewed public network path with TLS termination and required security
   headers at the proxy.
3. MFA, password reset, and audit-log review/export appropriate to the
   deployment.
4. Secret management that does not store credentials in images or Compose
   files.
5. A backup and restore procedure that accounts for SQLite WAL consistency and
   encryption at rest.
6. A decision on CSRF tokens for any future browser UI.
7. Credential expiry and per-request scope/revocation enforcement in the endpoint
   that eventually consumes server credentials.
8. An audit-log retention policy and a reviewed audit-log UI/export; the
   underlying audit records for enrollment and administrative changes already
   exist in Phase 02.5.

## Reporting

Report suspected vulnerabilities privately to the repository owner. Do not
include real credentials, enrollment tokens, credential secrets, production
hostnames, or customer data in issues, test fixtures, or logs.
