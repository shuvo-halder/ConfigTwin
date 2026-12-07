# ConfigTwin

ConfigTwin is currently at **Phase 00 — Deployment Foundation**. It contains a
minimal Go health-check service plus development and production deployment
templates. It does not implement product features, authentication, or any
future phase.

## Health endpoints

| Endpoint   | Purpose   | Response |
|------------|-----------|----------|
| `GET /healthz` | Liveness | `200` with `{"status":"ok",...}` |
| `GET /readyz`  | Readiness (checks that persistent storage is writable) | `200` with `{"status":"ready",...}`, or `503` with `{"status":"unavailable",...}` |

Both endpoints are **unauthenticated by design**. They must only be reachable
on loopback or a private container network. See [docs/SECURITY.md](docs/SECURITY.md).

Example:

```json
{"status":"ok","service":"configtwin-health","version":"dev"}
{"status":"ready","service":"configtwin-health","version":"dev","instance_id":"0f1e2d3c4b5a69788796a5b4c3d2e1f0"}
```

## Configuration

| Variable | Default | Description |
|----------|---------|-------------|
| `LISTEN_ADDR` | `127.0.0.1:8080` | Listen address. The default is loopback-only. Containers set `0.0.0.0:8080`. |
| `DATA_DIR` | `./data` | Persistent data directory (local) or volume mount (container). |
| `SHUTDOWN_TIMEOUT` | `10s` | Graceful shutdown deadline. |

Empty values fall back to defaults. Invalid addresses, ports, or durations stop
startup with a non-zero exit code.

## Local development

```sh
go run ./cmd/healthsvc
```

In another terminal:

```sh
curl -fsS http://127.0.0.1:8080/healthz
curl -fsS http://127.0.0.1:8080/readyz
```

On Windows PowerShell:

```powershell
Invoke-RestMethod http://127.0.0.1:8080/healthz
Invoke-RestMethod http://127.0.0.1:8080/readyz
```

State is written to `./data` (git-ignored). The service persists a random
instance identifier so restarts can be verified against the same storage.

## Verification

```sh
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

The smoke test builds the real binary, starts it on loopback, exercises the
endpoints, restarts it against the same data directory, verifies that the
instance ID survived, and checks readiness failure after storage loss. It does
not require Docker.

## Containers

Development Compose publishes the service on `127.0.0.1` only:

```sh
docker compose up --build
docker compose ps
curl -fsS http://127.0.0.1:8080/readyz
```

The named volume `configtwin-dev-data` persists across restarts:

```sh
docker compose restart health
curl -fsS http://127.0.0.1:8080/readyz   # same instance_id
```

Stop without deleting data:

```sh
docker compose down
```

Never use `docker compose down -v` unless deleting the volume is intended.

The image runs as UID/GID `65532:65532`, uses a read-only root filesystem
compatible layout, drops all capabilities, and includes a binary-based
`HEALTHCHECK`.

## Production

Production is a **template only** and is not deployed by this repository. It
publishes no ports, uses an internal-only network, and requires a
digest-pinned image. See
[deploy/production/README.md](deploy/production/README.md).

Do not expose the unauthenticated service directly to the internet.

## Repository layout

```
cmd/healthsvc/        Service entrypoint and healthcheck client
internal/config/      Environment configuration and validation
internal/health/      Liveness/readiness HTTP handlers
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
