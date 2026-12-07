# Agent and contributor guide

## Current state

The repository is at **Phase 00 — Deployment Foundation** only. It contains a
minimal health-check Go service, a container image, a development Compose
configuration, production deployment templates, persistent storage, and local
smoke tests. Do not implement future phases without an explicit instruction and
an updated roadmap.

## Commands

| Task | Command |
|------|---------|
| Run locally | `go run ./cmd/healthsvc` |
| Unit tests | `go test ./... -count=1` |
| Smoke test | `go test -tags=smoke -count=1 ./test/smoke` |
| Vet | `go vet ./...` |
| Format check | `gofmt -l cmd internal test` |
| Full local verification | `./scripts/verify.ps1` (Windows) or `sh scripts/verify.sh` |
| Development containers | `docker compose up --build` |

Defaults: `LISTEN_ADDR=127.0.0.1:8080`, `DATA_DIR=./data`,
`SHUTDOWN_TIMEOUT=10s`.

## Layout

- `cmd/healthsvc` — process wiring, flags, graceful shutdown, healthcheck mode.
- `internal/config` — environment parsing and validation.
- `internal/health` — HTTP handlers and response/security headers.
- `internal/storage` — data-directory probe and persistent instance ID.
- `test/smoke` — end-to-end binary test behind the `smoke` build tag.
- `test/deploy` — static tests for private-by-default deployment invariants.
- `compose.yaml` — development-only Compose.
- `deploy/production` — templates and runbook; never applied automatically.
- `docs` — roadmap, progress, security.

## Security invariants

These must remain true unless a later phase explicitly changes them with its
own review and tests:

1. `/healthz` and `/readyz` are unauthenticated. Never publish them beyond
   loopback or a private, internal-only network.
2. Development Compose binds to `127.0.0.1`; production templates publish no
   ports and use `internal: true`.
3. Do not add, request, print, or commit real credentials, tokens, private
   keys, or production `.env` files. Placeholders only.
4. Containers stay non-root, read-only, capability-free, and
   `no-new-privileges`.
5. Do not modify production infrastructure, run production deployments, or
   add Docker socket mounts.
6. Health responses must not leak storage paths or internal error details.
7. The data volume is the only writable path in containers.

## Change discipline

- Inspect existing code before editing; preserve working behavior.
- Keep changes small and covered by tests.
- Do not add dependencies without need; the service uses only the standard
  library.
- Run `go vet`, unit tests, and the smoke test before reporting completion.
- Update `docs/PROGRESS.md` with actual commands, results, changed files,
  acceptance criteria status, and unresolved issues.
- If Docker is unavailable, say so explicitly rather than claiming container
  verification.
- Stop at the end of the current phase.

## Phase 00 definition of done

- Service builds, starts on loopback by default, and serves liveness and
  readiness.
- Readiness reflects storage availability and persists an instance ID across
  restarts.
- Unit tests, vet, and the local smoke test pass.
- Dockerfile and development Compose are present and hardened; container
  runtime verification is recorded honestly.
- Production templates are present, private by default, secret-free, and
  clearly marked as templates.
- `docs/PROGRESS.md` is accurate and complete.
