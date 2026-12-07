# syntax=docker/dockerfile:1.7

FROM golang:1.25-alpine AS build
WORKDIR /src

ENV CGO_ENABLED=0

COPY go.mod go.sum ./
RUN go mod download

COPY . .
ARG VERSION=dev
RUN go build -trimpath -buildvcs=false \
    -ldflags="-s -w -X main.version=${VERSION}" \
    -o /out/healthsvc ./cmd/healthsvc

FROM alpine:3.22
ARG VERSION=dev

LABEL org.opencontainers.image.title="configtwin-health" \
      org.opencontainers.image.description="ConfigTwin backend service with health probes, authentication, and sessions" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.base.name="alpine:3.22"

RUN addgroup -S -g 65532 configtwin \
 && adduser -S -D -H -u 65532 -G configtwin configtwin \
 && mkdir -p /var/lib/configtwin \
 && chown 65532:65532 /var/lib/configtwin \
 && chmod 0750 /var/lib/configtwin

COPY --from=build --chown=65532:65532 /out/healthsvc /usr/local/bin/healthsvc

ENV LISTEN_ADDR=0.0.0.0:8080 \
    DATA_DIR=/var/lib/configtwin

EXPOSE 8080
USER 65532:65532

HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
  CMD ["/usr/local/bin/healthsvc", "-healthcheck"]

ENTRYPOINT ["/usr/local/bin/healthsvc"]
