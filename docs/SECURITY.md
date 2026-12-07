# Security

## Scope

This document covers the Phase 00 deployment foundation: the minimal Go health
service, its development container configuration, and production templates.
There is no application authentication or business data yet.

## Unauthenticated surface

Only two endpoints exist:

- `GET /healthz` — liveness.
- `GET /readyz` — readiness; verifies storage is writable.

They are intentionally unauthenticated so orchestrators and load balancers can
probe them. Consequences:

- **They must never be exposed directly to the public internet.**
- Local runs bind to `127.0.0.1` by default.
- Development Compose publishes on `127.0.0.1` only.
- Production templates publish no host ports and attach the container to an
  `internal: true` network. A trusted TLS-terminating reverse proxy with
  authentication must front any future public route.
- Unknown paths return `404`; unsupported methods return `405`. Responses use
  `Cache-Control: no-store`, `X-Content-Type-Options: nosniff`, and
  `Referrer-Policy: no-referrer`.
- Readiness failures return a generic `503` and do not expose filesystem paths
  or internal error text.

## Data handled

- A random 128-bit instance identifier in `DATA_DIR/instance-id`, mode `0440`,
  used only to demonstrate persistence across restarts.
- A readiness probe writes and removes a temporary file in `DATA_DIR`.
- No credentials, tokens, personal data, or configuration contents are
  collected in Phase 00.
- Version strings and instance IDs appear in health responses. They are not
  secrets and must not be treated as such.

## Secrets and credentials

- The repository contains no secrets. Deployment templates use an
  `.invalid` placeholder image reference.
- `.env` files are git-ignored; only `.env.example` files are tracked.
- Phase 00 requires no application credentials. Do not add any to the health
  service environment.
- Never print environment dumps, Docker configs containing credentials, or
  production `.env` values in logs or reports.
- Do not mount the Docker socket into the service container.

## Container controls

The runtime image and templates apply:

- Non-root UID/GID `65532:65532`.
- Read-only root filesystem; only the data volume and `/tmp` tmpfs are
  writable (in Compose).
- All Linux capabilities dropped.
- `no-new-privileges`.
- PID, memory, and CPU limits.
- No published ports in production.
- Bounded `json-file` log rotation in production.
- Digest-pinned production image reference enforced by Compose interpolation.
- A binary healthcheck, so no shell or extra utilities are required at
  runtime.

The runtime base is Alpine, which includes a shell for operational debugging.
The container still runs unprivileged, read-only, and capability-free. Do not
run arbitrary commands from untrusted input inside it.

## Threat model and residual risks

| Risk | Phase 00 posture |
|------|------------------|
| Public exposure of unauthenticated health data | Prevented by loopback default, loopback-only dev publish, and no production ports. Requires operator discipline for network changes. |
| Sensitive data leakage | Service persists only a random ID; errors are not returned to clients. |
| Container compromise | Non-root, read-only, capability-free, resource-limited; no Docker socket. |
| Image supply-chain tampering | Production template requires a digest; process is a deployment responsibility. |
| Volume/backup exposure | Backups contain only the instance ID in Phase 00; protect them as infrastructure data. |
| Denial of service | Resource limits bound impact, but there is no rate limiting or authentication yet. Keep the service private. |
| Transport interception | No TLS in the service. Production must use a TLS-terminating proxy on a private network. |
| Log leakage | Logs include listen address, data directory, version, and instance ID; no secrets. |

## Before any public exposure

At minimum, a future phase must add:

1. Authentication and authorization appropriate to the exposed surface.
2. TLS termination (normally at a managed reverse proxy) and secure headers.
3. Rate limiting and request logging/auditing.
4. A reviewed public network path; the Phase 00 service itself must remain
   private.
5. Secret management that does not store credentials in images or Compose
   files.

## Reporting

Report suspected vulnerabilities privately to the repository owner. Do not
include real credentials, production hostnames, or customer data in issues,
test fixtures, or logs.
