# Security

## Scope

This document covers Phase 01 — Core Backend Foundation: the Go service, SQLite
schema, CLI administrator bootstrap, password authentication, session
management, development container configuration, and production templates. No
product data, configuration comparison, or UI exists yet.

## Network surface

| Endpoint | Authentication | Notes |
|----------|----------------|-------|
| `GET /healthz` | None | Liveness; must stay private. |
| `GET /readyz` | None | Readiness (storage + database); must stay private. |
| `POST /api/v1/auth/login` | None (credential exchange) | Returns a session cookie. |
| `GET /api/v1/auth/session` | Session cookie | Returns the current administrator. |
| `POST /api/v1/auth/logout` | Session cookie | Idempotent; revokes the session. |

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

## Data handled

- Administrator email address and PBKDF2 password hash.
- SHA-256 hashes of session tokens, with user ID, creation, and expiry times.
- A random 128-bit instance identifier in `DATA_DIR/instance-id`, mode `0440`.
- A readiness probe writes and removes a temporary file in `DATA_DIR`.
- The SQLite database and WAL files live in `DATA_DIR`.
- No product configuration contents, customer data, or real credentials are
  collected in Phase 01.

Version strings, instance IDs, and administrator IDs are not secrets. Emails and
password/session hashes are sensitive and must not be logged or committed.

## Secrets and credentials

- The repository contains no secrets. Deployment templates use an `.invalid`
  placeholder image reference.
- `.env` files are git-ignored; only `.env.example` files are tracked.
- Administrator passwords are supplied interactively or piped from a password
  manager. Do not put real passwords in shell history, Compose files, images,
  test fixtures, or documentation.
- Never print environment dumps, Docker configs containing credentials, or
  production `.env` values in logs or reports.
- Do not mount the Docker socket into the service container.

## Database and backups

- SQLite runs with foreign keys enabled, WAL journaling, a busy timeout, and
  `synchronous=NORMAL`.
- Schema migrations are embedded and checksummed; editing an applied migration
  fails startup instead of silently diverging.
- The database volume contains password hashes and session hashes. Protect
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

| Risk | Phase 01 posture |
|------|------------------|
| Public exposure of health/auth endpoints | Prevented by loopback default, loopback-only dev publish, no production ports, and an internal-only network. Requires operator discipline. |
| Default or guessed credentials | No default accounts; first-run admin is CLI-only and password policy is enforced. |
| Password cracking after database theft | Salted PBKDF2-HMAC-SHA256 at 600,000 iterations; remains a residual risk if the volume is stolen. |
| Online brute force / credential stuffing | Not mitigated by rate limiting or account lockout yet. Keep deployment private; this is required before public exposure. |
| User enumeration | Generic `401`, comparable hashing work, and no account-existence API. Timing can still differ at the margin. |
| Session theft | `HttpOnly`/`Secure`/`SameSite` cookie, short absolute lifetime, hashed server-side storage, logout revocation. XSS or host compromise can still steal a session. |
| CSRF | SameSite=Lax plus Origin/Host checks on unsafe methods. No anti-CSRF token yet; JSON-only requests reduce classic form-based attacks. |
| SQL injection | All application queries use parameters. Migration SQL is embedded, not user-controlled. |
| Sensitive data leakage | Errors returned to clients are generic; passwords and tokens are excluded from responses and logs. |
| Database/volume compromise | Non-root, read-only container, private network. The volume is still readable by anyone who can access it; encrypt backups. |
| Denial of service | Resource limits bound impact; no request rate limiting yet. Keep the service private. |
| Transport interception | No TLS in the service. Production must use a TLS-terminating proxy on a private network; the proxy should preserve the original `Host` so the Origin check works. |
| Image supply-chain tampering | Production template requires a digest; process is a deployment responsibility. |
| Log leakage | Logs include listen address, data directory, version, instance ID, session TTL, and cookie-security mode. No emails, passwords, hashes, or tokens. |

## Before any public exposure

At minimum, a later phase must add:

1. Authentication rate limiting and account lockout or progressive delays.
2. A reviewed public network path with TLS termination and required security
   headers at the proxy.
3. MFA, password reset, and audit logging appropriate to the deployment.
4. Secret management that does not store credentials in images or Compose
   files.
5. A backup and restore procedure that accounts for SQLite WAL consistency and
   encryption at rest.
6. A decision on CSRF tokens for any future browser UI.

## Reporting

Report suspected vulnerabilities privately to the repository owner. Do not
include real credentials, production hostnames, or customer data in issues,
test fixtures, or logs.
