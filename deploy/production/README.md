# Production deployment template

This directory contains a **template only**. It does not provision, modify, or
operate any production infrastructure.

The Phase 00 service exposes unauthenticated health endpoints. The production
template therefore publishes **no host ports** and places the container on an
`internal: true` Docker network. A trusted, TLS-terminating reverse proxy must
join that network and route to `health:8080`. Do not expose this service
directly to the internet.

## Prerequisites

- Docker Engine with Compose v2.
- An image built from the repository `Dockerfile` and pushed by your delivery
  pipeline.
- A TLS-terminating reverse proxy with authentication appropriate for your
  environment, running as a separate deployment.

## 1. Build and publish an image

```sh
docker build --build-arg VERSION="$(git describe --always --dirty)" \
  -t registry.example.com/configtwin/health:phase00 .
docker push registry.example.com/configtwin/health:phase00
```

Record the immutable digest from the push output and use
`registry.example.com/configtwin/health@sha256:...` in `.env`. Do not deploy a
floating tag.

## 2. Configure

```sh
cp .env.example .env
# Edit .env and replace the placeholder image reference.
docker compose -f compose.prod.template.yaml --env-file .env config
```

The `config` command validates interpolation. It does not start containers.
There are no application credentials in Phase 00; do not add any to `.env`.

## 3. Deploy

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
{"status":"ok","service":"configtwin-health","version":"...","instance_id":"..."}
{"status":"ready","service":"configtwin-health","version":"...","instance_id":"..."}
```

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
service instance identifier. The container filesystem is read-only; only this
volume is writable.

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
- No secrets, environment files, or credentials in the repository.
