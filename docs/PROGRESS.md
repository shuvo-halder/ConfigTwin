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
4. **No authentication or TLS exists yet.** This is intentional for Phase 00.
   The service must remain on loopback/private networks; public exposure
   requires a later, explicitly scoped phase.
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
3. Do **not** begin a future phase. Phase 00 verification is the stopping
   point.
