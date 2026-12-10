# ConfigTwin

ConfigTwin is currently at **Phase 03 — Agent Channel and Configuration
Collection**. It contains a hardened Go service with health probes, embedded
SQLite migrations, secure initial-administrator bootstrap, password
authentication, database-backed sessions, server groups, server registration,
one-time enrollment, scoped credential rotation/revocation, rate-limited
unauthenticated endpoints, and bounded, content-addressed configuration snapshot
collection from a push-only Go agent. Drift detection/comparison, a UI, and later
phases are not implemented.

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
| `GET /api/v1/agent/whoami` | Return the credential's server and scope | Server credential (`config:read`) |
| `POST /api/v1/agent/snapshots` | Upload a bounded configuration snapshot | Server credential (`config:write`) |
| `GET /api/v1/servers/{id}/snapshots` | List snapshot metadata (paginated) | Session cookie |
| `GET /api/v1/snapshots/{id}` | Return snapshot and file metadata | Session cookie |
| `GET /api/v1/snapshots/{id}/files/{path}` | Return one collected file | Session cookie |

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
| `LOGIN_RATE_LIMIT` | `10` | Login requests per minute per client address and per account, from `1` to `1000`. |
| `ENROLLMENT_RATE_LIMIT` | `10` | Redemption requests per minute per client address and per token prefix, from `1` to `1000`. |

Empty values fall back to defaults. Invalid addresses, ports, durations, or
boolean values stop startup with a non-zero exit code.

## Authentication and sessions

- Passwords are hashed with PBKDF2-HMAC-SHA256 (600,000 iterations by default)
  and a random 128-bit salt.
- Session tokens are 256-bit random values. Only their SHA-256 hashes are stored
  in SQLite.
- The session cookie is `HttpOnly`, `SameSite=Lax`, `Path=/`, and `Secure` by
  default. Sessions expire after `SESSION_TTL` and are revoked on logout.
- Invalid credentials return the same generic `401` for unknown accounts, wrong
  passwords, and malformed emails.
- State-changing requests with a mismatched `Origin` header are rejected in
  addition to `SameSite` cookie protection.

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

Supported scopes are `config:read` and `config:write`. Credentials are presented
as `Authorization: Bearer <secret>`; the service resolves them by SHA-256 hash
and returns the same generic `401` for unknown, revoked, wrong-scope, and
deleted-server credentials. Login and enrollment redemption are rate limited and
return `429` with `Retry-After` when the per-minute budget is exhausted.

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

## Agent collection

`cmd/configtwin-agent` is a push-only collector. It reads only the absolute file
paths you pass it, gzip-compresses a JSON snapshot, and uploads it with a
`config:write` credential. The service never connects back to the server and
never executes remote commands.

```sh
go build -o configtwin-agent ./cmd/configtwin-agent
CONFIGTWIN_CREDENTIAL='<placeholder-secret>' ./configtwin-agent \
  -server http://127.0.0.1:8080 \
  -paths /etc/app/config.yaml,/etc/app/secrets.env \
  -interval 15m
```

| Flag | Description |
|------|-------------|
| `-server` | ConfigTwin base URL (required). |
| `-credential` | Server credential; prefer the `CONFIGTWIN_CREDENTIAL` environment variable. |
| `-paths` | Comma-separated allowlisted absolute file paths (required). |
| `-interval` | Collection interval; `0` collects once. |
| `-once` | Collect once even when `-interval` is set. |
| `-timeout` | HTTP request timeout, default `30s`. |
| `-version` | Print the build version and exit. |

Limits are enforced by both the agent and the service: at most 4 MiB of
uncompressed content per snapshot, 1 MiB per file, 2,000 files, and 1,024 bytes
per normalized path. Identical file content is stored once as a content-addressed
blob. Snapshot metadata and file content are readable only through an
administrator session; file content is served as `text/plain; charset=utf-8`
when valid UTF-8 and `application/octet-stream` otherwise, always with
`X-Content-Type-Options: nosniff`.

Snapshot content is stored **as-is** and may contain secrets. Encrypt the data
volume and backups; redaction and client-side encryption are out of scope.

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
```

Or run everything:

```powershell
./scripts/verify.ps1
```

```sh
sh scripts/verify.sh
```

The smoke test builds the real service and agent binaries, bootstraps an
administrator, starts the service on loopback, exercises health, auth, server
registration, one-time enrollment, credential rotation/revocation, rate-limit
responses, agent upload, and administrator snapshot reads, then restarts it
against the same data directory and verifies instance-ID, session,
server-management, and snapshot persistence. It does not require Docker.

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
cmd/configtwin-agent/ Push-only configuration collector
internal/config/      Environment configuration and validation
internal/database/    SQLite connection and embedded migrations
internal/health/      Liveness/readiness HTTP handlers
internal/auth/        Password hashing, administrator, sessions
internal/servermgmt/  Server groups, registration, enrollment, credentials
internal/snapshots/   Content-addressed snapshot storage and retrieval
internal/ratelimit/   In-memory token buckets for unauthenticated endpoints
internal/httpapi/     Router, JSON API, cookie and CSRF controls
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
