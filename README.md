# ConfigTwin

ConfigTwin is currently at **Phase 01 — Core Backend Foundation**. It contains
a hardened Go service with health probes, embedded SQLite migrations, secure
initial-administrator bootstrap, password authentication, and database-backed
sessions. Product features, a UI, and later phases are not implemented.

## Endpoints

| Endpoint | Purpose | Authentication |
|----------|---------|----------------|
| `GET /healthz` | Liveness | None |
| `GET /readyz` | Readiness (writable storage + responsive database) | None |
| `POST /api/v1/auth/login` | Authenticate and start a session | None |
| `GET /api/v1/auth/session` | Return the current administrator | Session cookie |
| `POST /api/v1/auth/logout` | Revoke the session | Session cookie |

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

The smoke test builds the real binary, bootstraps an administrator, starts the
service on loopback, exercises health and auth endpoints, restarts it against
the same data directory, and verifies instance-ID and session persistence. It
does not require Docker.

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
internal/auth/        Password hashing, administrator, sessions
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
