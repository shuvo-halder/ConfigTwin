# Security

## Scope

This document covers Phase 03 — Agent Channel and Configuration Collection: the
Go service, SQLite schema, CLI administrator bootstrap, password authentication,
sessions, server groups and registration, one-time enrollment, scoped server
credentials, credential-authenticated agent uploads, bounded configuration
snapshots, rate limiting, the collection agent, development container
configuration, and production templates. Drift detection/comparison and a UI do
not exist yet.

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
| `GET /api/v1/agent/whoami` | Server credential (`config:read`) | Connectivity check; returns server and scope. |
| `POST /api/v1/agent/snapshots` | Server credential (`config:write`) | Bounded, deduplicated snapshot upload. |
| `GET /api/v1/servers/{id}/snapshots` | Session cookie | Paginated snapshot metadata. |
| `GET /api/v1/snapshots/{id}` | Session cookie | Snapshot and file metadata only. |
| `GET /api/v1/snapshots/{id}/files/{path}` | Session cookie | One file's content. |

Health responses are intentionally unauthenticated for orchestrators. They must
never be exposed to the public internet:

- Local runs bind to `127.0.0.1` by default.
- Development Compose publishes on `127.0.0.1` only.
- Production templates publish no host ports and attach to an `internal: true`
  network. A trusted TLS-terminating reverse proxy must front any exposed route.
- Unknown paths return `404`; unsupported methods return `405`.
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

- PBKDF2-HMAC-SHA256 with a random 128-bit salt, 256-bit derived key, and
  600,000 iterations.
- Password hashes are encoded with scheme, version, and iteration count so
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

## Rate limiting

- `POST /api/v1/auth/login` and `POST /api/v1/enrollments/redeem` use in-memory
  token buckets keyed by the transport peer address and by the lowercased
  account or a SHA-256 prefix of the presented token.
- Limits default to 10 requests per minute and are bounded to `1`–`1000` by
  `LOGIN_RATE_LIMIT` and `ENROLLMENT_RATE_LIMIT`.
- Exhausted budgets return a generic `429` with a whole-second `Retry-After`;
  neither the account nor the token is echoed.
- Forwarded headers are deliberately ignored because clients can spoof them.
  Behind a reverse proxy, limits apply to the proxy address, so the proxy should
  provide its own coarse protection if needed.
- State is process-local and resets on restart; a multi-instance deployment
  would need a shared limiter in a later phase.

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
- Agent endpoints accept `Authorization: Bearer <secret>`, resolve it by
  SHA-256 hash, and re-verify the hash in constant time.
- Unknown, revoked, wrong-scope, and deleted-server credentials all return one
  generic `401`. The presented secret is never logged or returned.
- `POST /api/v1/agent/snapshots` requires `config:write`;
  `GET /api/v1/agent/whoami` requires `config:read`.

## Snapshot collection

- The collection agent is push-only. The service never connects to registered
  servers and never executes remote commands.
- The agent reads only the absolute file paths supplied on its command line and
  rejects directories, missing files, and non-regular files.
- Request bodies are capped at 6 MiB compressed and 8 MiB decompressed. Snapshot
  content is capped at 4 MiB total, 1 MiB per file, 2,000 files, and 1,024 bytes
  per normalized path. Only `gzip` or identity content encoding is accepted.
- Paths are normalized to forward slashes; control characters, empty paths, and
  `..` segments are rejected, and duplicate normalized paths are refused.
- Snapshot metadata and file content are readable only with an administrator
  session. Upload and metadata responses never include file content.
- File responses are `text/plain; charset=utf-8` for valid UTF-8 and
  `application/octet-stream` otherwise, always with `nosniff`.
- Content is stored as-is, deduplicated by SHA-256 in `config_blobs`, and joined
  to snapshots through `snapshot_files`. Uploads run in one transaction.
- Deleting a server cascades its snapshots and file rows; orphaned blobs are
  purged best-effort at startup.
- Snapshot content may contain passwords, private keys, and tokens. It is not
  redacted, encrypted, or scanned in Phase 03.

## Data handled

- Administrator email address and PBKDF2 password hash.
- SHA-256 hashes of session tokens, with user ID, creation, and expiry times.
- Server-group and server names, descriptions, and group assignments.
- SHA-256 hashes of one-time enrollment tokens, with server ID, scope, creation,
  expiry, and use time.
- SHA-256 hashes of server credentials, with server ID, scope, creation time,
  revocation time, and rotation replacement.
- Collected configuration file paths, modes, sizes, content hashes, and the raw
  file contents uploaded by agents. Content may include secrets.
- A random 128-bit instance identifier in `DATA_DIR/instance-id`, mode `0440`.
- A readiness probe writes and removes a temporary file in `DATA_DIR`.
- The SQLite database and WAL files live in `DATA_DIR`.
- Phase 03 does not collect comparison results, drift reports, or UI state.

Version strings, instance IDs, administrator IDs, group/server IDs, and names are
not secrets. Emails, password hashes, enrollment-token hashes, credential hashes,
raw enrollment/credential secrets, and collected configuration content are
sensitive and must not be logged or committed.

## Secrets and credentials

- The repository contains no secrets. Deployment templates use an `.invalid`
  placeholder image reference.
- `.env` files are git-ignored; only `.env.example` files are tracked.
- Administrator passwords are supplied interactively or piped from a password
  manager. Do not put real passwords in shell history, Compose files, images,
  test fixtures, or documentation.
- Enrollment tokens and credential secrets are shown only once. Do not paste real
  values into tickets, logs, or shared scripts.
- Collected configuration snapshots can contain passwords, keys, and tokens. Do
  not download them into shared scripts or attach them to tickets, and encrypt
  the data volume and backups.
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
  hashes, credential hashes, and raw configuration snapshot content. Protect
  backups as sensitive infrastructure data and encrypt them at rest.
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
| Password cracking after database theft | Salted PBKDF2-HMAC-SHA256 at 600,000 iterations; remains a residual risk if the volume is stolen. |
| Online brute force / credential stuffing | Login and enrollment redemption use per-address and per-account/token in-memory token buckets (default 10/min). Keep deployment private; account lockout and shared limiting remain future work. |
| Enrollment-token theft or replay | 256-bit token, short bounded expiry, SHA-256 hash at rest, and atomic single use. The raw token is returned once and redemption is rate limited. |
| Enrollment-token guessing | 256-bit random tokens make guessing infeasible; redemption is additionally rate limited. |
| Credential theft | 256-bit credential, hash-only storage, explicit rotation/revocation, and per-request scope checks. A stolen credential remains valid until revoked; it is rate limited only indirectly by the endpoint's request bounds. |
| Scope escalation | Scopes are fixed to `config:read`/`config:write` in service validation and the schema; uploads require `config:write` and connectivity checks require `config:read`. |
| Credential replay | Each agent request re-checks the credential hash, revocation status, server existence, and required scope. TLS is still required on the wire; see transport interception. |
| Snapshot content disclosure | Snapshot metadata and file content require an administrator session; agent responses never include file content. Raw content may still hold secrets and is stored unencrypted unless the volume is encrypted. |
| Malicious or oversized uploads | Credential-authenticated, size-bounded, file-count-bounded, path-validated, and encoding-restricted; JSON decoding is strict. Rate limiting of uploads is not added in Phase 03. |
| Unauthorized server/group changes | All management endpoints require an admin session; names and IDs are not public. |
| Server deletion or group deletion abuse | Admin-only; deletion cascades credentials/tokens only when the operator deletes the server. |
| User/session enumeration | Generic `401` for auth and enrollment failures. Timing can still differ at the margin. |
| Session theft | `HttpOnly`/`Secure`/`SameSite` cookie, short absolute lifetime, hashed server-side storage, logout revocation. XSS or host compromise can still steal a session. |
| CSRF | SameSite=Lax plus Origin/Host checks on unsafe methods. No anti-CSRF token yet; JSON-only requests reduce classic form-based attacks. |
| SQL injection | All application queries use parameters. Migration SQL is embedded and not user-controlled. |
| Sensitive data leakage | Lists expose metadata only; raw enrollment tokens and credential secrets appear only in creation responses. Error responses are generic. |
| Database/volume compromise | Non-root, read-only container, private network. The volume is still readable by anyone who can access it; encrypt backups. |
| Denial of service | Resource limits and upload bounds cap impact; login and redemption are rate limited. Snapshot upload and other authenticated endpoints are not rate limited yet. Keep the service private. |
| Transport interception | No TLS in the service. Production must use a TLS-terminating proxy on a private network; the proxy should preserve the original `Host` so the Origin check works. |
| Image supply-chain tampering | Production template requires a digest; process is a deployment responsibility. |
| Log leakage | Logs include listen address, data directory, version, instance ID, session TTL, enrollment TTL, rate limits, cookie-security mode, and generic server-management/snapshot failures. No emails, passwords, token hashes, credential hashes, raw tokens, credential secrets, or configuration content. |

## Before any public exposure

At minimum, a later phase must add:

1. Account lockout or progressive delays, and a shared rate limiter for
   multi-instance deployments.
2. A reviewed public network path with TLS termination and required security
   headers at the proxy.
3. MFA, password reset, and audit logging appropriate to the deployment.
4. Secret management that does not store credentials in images or Compose
   files.
5. A backup and restore procedure that accounts for SQLite WAL consistency and
   encryption at rest, including collected configuration content.
6. A decision on CSRF tokens for any future browser UI.
7. Credential expiry and upload rate limiting.
8. Audit records for enrollment, credential issuance, rotation, revocation,
   server/group changes, and snapshot receipt.

## Reporting

Report suspected vulnerabilities privately to the repository owner. Do not
include real credentials, enrollment tokens, credential secrets, production
hostnames, or customer data in issues, test fixtures, or logs.
