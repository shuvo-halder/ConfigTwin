# Roadmap

## Phase 00 — Deployment Foundation

**Goal:** establish a minimal, verifiable deployment foundation for ConfigTwin
without exposing unauthenticated services or introducing product features.

This roadmap file did not exist when Phase 00 began; it was created from the
Phase 00 instruction. Future phases are intentionally unspecified here so that
scope is not invented.

### Deliverables

- Minimal Go service with:
  - liveness endpoint `GET /healthz`;
  - readiness endpoint `GET /readyz` backed by a writable persistent data
    directory;
  - loopback-only listen default;
  - graceful shutdown and safe HTTP timeouts.
- Multi-stage, non-root, read-only-compatible `Dockerfile` with a binary
  healthcheck.
- Development `compose.yaml` that publishes only on `127.0.0.1` and uses a named
  data volume.
- Production deployment templates under `deploy/production/` with:
  - no published host ports;
  - internal-only network;
  - digest-pinned image requirement;
  - non-root/read-only/capability-free runtime;
  - no credentials or secrets.
- Persistent storage that survives restarts and is verified by tests.
- Local unit and smoke tests, plus local verification scripts.
- Project documentation: `AGENTS.md`, `README.md`, `docs/SECURITY.md`,
  `docs/PROGRESS.md`.

### Acceptance criteria

1. `go build ./cmd/healthsvc` succeeds.
2. `go vet ./...` is clean.
3. `go test ./... -count=1` passes.
4. `go test -tags=smoke -count=1 ./test/smoke` passes against the real binary.
5. The service defaults to `127.0.0.1:8080` and rejects invalid configuration.
6. `/healthz` returns `200`; `/readyz` returns `200` when storage is writable
   and `503` when it is not.
7. The instance ID is stable across service restarts with the same data
   directory.
8. Development Compose publishes only to loopback and uses a named volume.
9. Production templates publish no ports, use an internal-only network, and
   contain no secrets.
10. Dockerfile uses a non-root user, a read-only-compatible layout, dropped
    capabilities, and a healthcheck.
11. Container build and Compose runtime verification results are recorded
    honestly; if Docker is unavailable, that is an explicit unresolved item.
12. `docs/PROGRESS.md` reflects actual results and changed files.

### Out of scope

- Authentication, authorization, TLS termination inside the service, business
  logic, config comparison, config storage APIs, UI, or any future phase.
- Provisioning or modifying production infrastructure.
- Real credentials or production environment values.
- CI/CD pipeline creation.

## Future phases

Not defined in this repository yet. Do not infer or begin a future phase
without an explicit instruction and an update to this roadmap.
