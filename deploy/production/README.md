# Production deployment template

This directory contains a **template only**. It does not provision, modify, or
operate any production infrastructure.

The service exposes unauthenticated health endpoints plus cookie-authenticated
API endpoints. The production template therefore publishes **no host ports**
and places the container on an `internal: true` Docker network. A trusted,
TLS-terminating reverse proxy must join that network and route to
`health:8080`. Do not expose this service directly to the internet.

## Prerequisites

- Docker Engine with Compose v2.
- An image built from the repository `Dockerfile` and pushed by your delivery
  pipeline.
- A TLS-terminating reverse proxy running as a separate deployment. Preserve
  the original `Host` header so the application's Origin/Host check works.
- A password manager or secrets workflow for supplying the one-time initial
  administrator password over stdin. Do not place it in `.env` or Compose.

## 1. Build and publish an image

```sh
docker build --build-arg VERSION="$(git describe --always --dirty)" \
  -t registry.example.com/configtwin/health:phase00 .
docker push registry.example.com/configtwin/health:phase00
```

Record the immutable digest from the push output and use
`registry.example.com/configtwin/health@sha256:...` in `.env`. Do not deploy a
floating tag.

The image name still says `health` for continuity with Phase 00; it is now the
full backend service.

## 2. Configure

```sh
cp .env.example .env
# Edit .env and replace the placeholder image reference.
docker compose -f compose.prod.template.yaml --env-file .env config
```

The `config` command validates interpolation. It does not start containers.
There are no application credentials in `.env`; do not add any. The initial
administrator password is supplied separately over stdin.

## 3. Bootstrap the administrator (one time)

After the first `up`, create the single administrator. The command reads the
email and password as two stdin lines, so the password is not stored in Compose,
environment variables, or process arguments:

```sh
docker compose -f compose.prod.template.yaml --env-file .env \
  run --rm -T health -create-admin
```

Enter the administrator email, press Enter, then enter a password of at least
12 characters. Bootstrap is refused if any user already exists. Do not paste a
real password into shell history; use your password-manager workflow.

The service keeps running if you used `run --rm`; the command exits after
creating the account. If you create the administrator before the main service
starts, that is also safe because migrations run in both paths.

## 4. Deploy

```sh
docker compose -f compose.prod.template.yaml --env-file .env up -d
docker compose -f compose.prod.template.yaml --env-file .env ps
docker compose -f compose.prod.template.yaml --env-file .env \
  exec health /usr/local/bin/healthsvc -healthcheck
```

Verify from the reverse proxy's network, not from the public internet:

```sh
curl -fsS http://health:8080/healthz
curl -fsS http://health:8080/readyz
```

Expected responses:

```json
{"status":"ok","service":"configtwin-health","version":"..."}
{"status":"ready","service":"configtwin-health","version":"...","instance_id":"..."}
```

Authentication is cookie-based over the HTTPS proxy origin. The session cookie
is `Secure` by default. `SESSION_COOKIE_SECURE` must stay `true` in this
template; do not disable it for production.

## Reverse proxy network model

The template creates `configtwin-backend` with `internal: true`, which blocks
external egress while allowing container-to-container traffic. The reverse
proxy deployment must attach to this network as an external network, for
example:

```yaml
services:
  proxy:
    networks:
      - edge
      - configtwin-backend

networks:
  edge: {}
  configtwin-backend:
    external: true
    name: configtwin-backend
```

Do not add a `ports` mapping to the health service. Do not change
`internal: true` to `false`.

## Persistent storage

The named volume `configtwin-prod-data` (or `CONFIGTWIN_DATA_VOLUME`) holds the
SQLite database (`configtwin.db` plus WAL files), the administrator and session
records, and the service instance identifier. The container filesystem is
read-only; only this volume is writable.

The volume contains password hashes and session hashes. Treat backups as
sensitive, encrypt them at rest, and restrict access.

Back up the volume while the service is stopped or with a filesystem-consistent
snapshot:

```sh
docker compose -f compose.prod.template.yaml --env-file .env stop health
docker run --rm \
  -v configtwin-prod-data:/data:ro \
  -v "$PWD":/backup \
  alpine:3.22 \
  tar czf /backup/configtwin-data.tgz -C /data .
docker compose -f compose.prod.template.yaml --env-file .env start health
```

Restore only during a planned outage:

```sh
docker compose -f compose.prod.template.yaml --env-file .env stop health
docker run --rm \
  -v configtwin-prod-data:/data \
  -v "$PWD":/backup:ro \
  alpine:3.22 \
  sh -c 'rm -rf /data/* && tar xzf /backup/configtwin-data.tgz -C /data'
docker compose -f compose.prod.template.yaml --env-file .env start health
```

`docker compose down -v` deletes the volume. Do not use `-v` unless data loss is
intended.

## Rollback

Deploy the previous digest-pinned image with the same volume and network:

```sh
# Set CONFIGTWIN_IMAGE back to the previous digest in .env, then:
docker compose -f compose.prod.template.yaml --env-file .env up -d
```

## Hardening already applied

- Non-root UID/GID `65532:65532`.
- Read-only root filesystem and no-new-privileges.
- All Linux capabilities dropped.
- PID, memory, and CPU limits.
- No published ports and an internal-only network.
- Digest-pinned image reference required by Compose interpolation.
- Bounded container log rotation.
- Secure session cookies enabled explicitly.
- No secrets, environment files, seeded accounts, or credentials in the
  repository.
