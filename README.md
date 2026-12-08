# ConfigTwin

ConfigTwin is currently at **Phase 02.5 — Baseline, Stack Alignment & Audit
Foundation**. It contains a hardened Go service with health probes, embedded
SQLite migrations, secure initial-administrator bootstrap, Argon2id password
authentication, database-backed sessions, server groups, server registration,
one-time enrollment, scoped credential rotation/revocation, and append-only
audit logging. Routing uses Chi. Configuration collection/comparison, an agent,
a UI, notifications, and later phases are not implemented.

## Endpoints

| Endpoint | Purpose | Authentication |
|----------|---------|----------------|
| `GET /healthz` | Liveness | None |
| `GET /readyz` | Readiness (writable storage + responsive database) | None |
| `POST /api/v1/auth/login` | Authenticate and start a session | None |
| `GET /api/v1/auth/session` | Return the current administrator | Session cookie |
| `POST /api/v1/auth/logout` | Revoke the session | Session cookie |
| `POST/GET /api/v1/server-groups` | Create or list server groups | Session cookie |
| `GET/PATCH/DELETE /api/v1/server-groups/{id}` | Manage a server group | Session cookie |
| `POST/GET /api/v1/servers` | Register or list servers | Session cookie |
| `GET/PATCH/DELETE /api/v1/servers/{id}` | Manage a server | Session cookie |
| `POST /api/v1/servers/{id}/enrollment-tokens` | Create a one-time enrollment token | Session cookie |
| `POST /api/v1/enrollments/redeem` | Redeem a one-time token for a scoped credential | Enrollment token |
| `GET/POST /api/v1/servers/{id}/credentials` | List metadata or issue a credential | Session cookie |
| `POST /api/v1/credentials/{id}/rotate` | Rotate a credential and revoke the old one | Session cookie |
| `POST /api/v1/credentials/{id}/revoke` | Revoke a credential | Session cookie |

The health endpoints are **unauthenticated by design**. They must only be
reachable on loopback or a private container network. See
[docs/SECURITY.md](docs/SECURITY.md).

Readiness returns `200` with `{"status":"ready",...}` or a generic `503` with
`{"status":"unavailable",...}`. Failures never expose paths or internal errors.

## First-run administrator

There are no default credentials. Create the single administrator from stdin so
the password never appears in process arguments or logs:

```sh
go run ./cmd/healthsvc -create-admin
```

Enter the email on the first line and the password on the second line. The
password must be at least 12 characters. Bootstrap is refused once any user
exists.

For scripted local setup, pipe the two lines from a password manager rather than
typing a real password into shell history:

```sh
printf '%s\n%s\n' 'admin@example.com' '<placeholder-password>' |
  go run ./cmd/healthsvc -create-admin
```

The command prints only `initial administrator created`; it never echoes the
password.

## Configuration

| Variable | Default | Description |
|----------|---------|-------------|
| `LISTEN_ADDR` | `127.0.0.1:8080` | Listen address. The default is loopback-only. Containers set `0.0.0.0:8080`. |
| `DATA_DIR` | `./data` | Persistent data directory (local) or volume mount (container). |
| `DB_PATH` | `$DATA_DIR/configtwin.db` | SQLite database path. Migrations run automatically at startup. |
| `SHUTDOWN_TIMEOUT` | `10s` | Graceful shutdown deadline. |
| `SESSION_TTL` | `12h` | Absolute session lifetime, from `5m` to `30d`. |
| `SESSION_COOKIE_SECURE` | `true` | Require HTTPS for the session cookie. Development Compose sets `false` for loopback HTTP. |
| `ENROLLMENT_TTL` | `15m` | One-time enrollment-token lifetime, from `1m` to `24h`. |

Empty values fall back to defaults. Invalid addresses, ports, durations, or
boolean values stop startup with a non-zero exit code.

## Authentication and sessions

- Passwords are hashed with Argon2id (19 MiB memory, 2 iterations, 1 lane by
  default) and a random 128-bit salt. Legacy PBKDF2-HMAC-SHA256 hashes still
  verify and are rehashed with Argon2id on the next successful login.
- Session tokens are 256-bit random values. Only their SHA-256 hashes are stored
  in SQLite.
- The session cookie is `HttpOnly`, `SameSite=Lax`, `Path=/`, and `Secure` by
  default. Sessions expire after `SESSION_TTL` and are revoked on logout.
- Invalid credentials return the same generic `401` for unknown accounts, wrong
  passwords, and malformed emails.
- State-changing requests with a mismatched `Origin` header are rejected in
  addition to `SameSite` cookie protection.
- Administrators' login, logout, group/server changes, enrollment, and credential
  actions are recorded in the append-only `audit_logs` table. Audit metadata is
  metadata-only and never contains passwords, hashes, tokens, or secrets. There
  is no HTTP endpoint for reading audit rows in Phase 02.5.

Login example (replace the placeholder password; do not use a real credential
in shared scripts):

```sh
curl -c cookies.txt -H 'Content-Type: application/json' \
  -d '{"email":"admin@example.com","password":"<placeholder-password>"}' \
  http://127.0.0.1:8080/api/v1/auth/login

curl -b cookies.txt http://127.0.0.1:8080/api/v1/auth/session
curl -b cookies.txt -X POST http://127.0.0.1:8080/api/v1/auth/logout
```

## Server management

Server-management endpoints require the administrator session. Names are
case-insensitively unique; deleting a group leaves its servers ungrouped, and
deleting a server cascades its enrollment tokens and credentials.

A typical enrollment flow:

1. Create a group and register a server.

   ```sh
   curl -b cookies.txt -H 'Content-Type: application/json' \
     -d '{"name":"web","description":"web tier"}' \
     http://127.0.0.1:8080/api/v1/server-groups

   curl -b cookies.txt -H 'Content-Type: application/json' \
     -d '{"name":"web-1","group_id":"<group-id>"}' \
     http://127.0.0.1:8080/api/v1/servers
   ```

2. Create a one-time enrollment token and note the `token` value, which is
   shown only once.

   ```sh
   curl -b cookies.txt -H 'Content-Type: application/json' \
     -d '{"scope":"config:read"}' \
     http://127.0.0.1:8080/api/v1/servers/<server-id>/enrollment-tokens
   ```

3. Redeem it on the server. This request does not use the administrator cookie;
   it is authenticated by the one-time token.

   ```sh
   curl -H 'Content-Type: application/json' \
     -d '{"token":"<enrollment-token>"}' \
     http://127.0.0.1:8080/api/v1/enrollments/redeem
   ```

   The response contains the server, credential metadata, and a `secret` shown
   only once. Store it securely; the database keeps only its SHA-256 hash.

Supported scopes are `config:read` and `config:write`. There is no endpoint yet
that accepts a server credential; that belongs to a later phase.

Credential metadata can be listed without exposing secrets:

```sh
curl -b cookies.txt http://127.0.0.1:8080/api/v1/servers/<server-id>/credentials
```

Rotate a credential to issue a same-scope replacement and revoke the old one
atomically:

```sh
curl -b cookies.txt -X POST \
  http://127.0.0.1:8080/api/v1/credentials/<credential-id>/rotate
```

Revoke a credential at any time; revocation is idempotent:

```sh
curl -b cookies.txt -X POST \
  http://127.0.0.1:8080/api/v1/credentials/<credential-id>/revoke
```

Enrollment tokens expire after `ENROLLMENT_TTL`, are single-use, and are
removed best-effort at startup once expired. Credentials do not expire
automatically; rotate or revoke them explicitly.

## Local development

Local plain HTTP cannot use a `Secure` cookie, so opt out explicitly for
loopback development:

```sh
SESSION_COOKIE_SECURE=false go run ./cmd/healthsvc
```

PowerShell:

```powershell
$env:SESSION_COOKIE_SECURE="false"; go run ./cmd/healthsvc
```

State is written to `./data` (git-ignored): `configtwin.db` plus the Phase 00
instance identifier. The database and sessions survive restarts. Development
Compose already sets `SESSION_COOKIE_SECURE=false`.

## Verification

```sh
gofmt -l cmd internal test
go vet ./...
go test ./... -count=1
go test -tags=smoke -count=1 ./test/smoke
CGO_ENABLED=0 go build ./...
```

Or run everything:

```powershell
./scripts/verify.ps1
```

```sh
sh scripts/verify.sh
```

The smoke test builds the real binary, bootstraps an administrator, starts the
service on loopback, exercises health, auth, server registration, one-time
enrollment, credential rotation/revocation, restarts it against the same data
directory, and verifies instance-ID, session, and server-management
persistence. It does not require Docker.

## Containers

Development Compose publishes the service on `127.0.0.1` only and disables the
secure-cookie requirement for loopback HTTP:

```sh
docker compose up --build
docker compose run --rm -T health -create-admin
curl -fsS http://127.0.0.1:8080/readyz
```

The named volume `configtwin-dev-data` persists the database across restarts.
Stop without deleting data with `docker compose down`. Never use
`docker compose down -v` unless deleting the volume is intended.

The image runs as UID/GID `65532:65532`, uses a read-only root filesystem
compatible layout, drops all capabilities, and includes a binary-based
`HEALTHCHECK`.

## Production

Production is a **template only** and is not deployed by this repository. It
publishes no ports, uses an internal-only network, requires a digest-pinned
image, and keeps secure cookies enabled. See
[deploy/production/README.md](deploy/production/README.md).

Do not expose the service directly to the internet. TLS termination and any
public routing belong to a trusted reverse proxy in a later phase.

## Repository layout

```
cmd/healthsvc/        Service entrypoint, admin bootstrap, healthcheck client
internal/config/      Environment configuration and validation
internal/database/    SQLite connection and embedded migrations
internal/health/      Liveness/readiness HTTP handlers
internal/auth/        Argon2id hashing, administrator, sessions
internal/audit/       Append-only audit log service
internal/servermgmt/  Server groups, registration, enrollment, credentials
internal/httpapi/     Chi router, JSON API, cookie and CSRF controls
internal/storage/     Persistent directory probe and instance ID
test/smoke/           Local end-to-end smoke test (build tag: smoke)
test/deploy/          Static deployment security invariant tests
compose.yaml          Development Compose configuration
Dockerfile            Multi-stage, non-root runtime image
deploy/production/    Production templates and runbook (not applied)
scripts/              Local verification scripts
docs/                 Roadmap, progress, and security documentation
```

## Documentation

- [docs/ROADMAP.md](docs/ROADMAP.md)
- [docs/PROGRESS.md](docs/PROGRESS.md)
- [docs/SECURITY.md](docs/SECURITY.md)
- [AGENTS.md](AGENTS.md)
