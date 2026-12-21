# Multi-stage Dockerfile for GoPloy Server Control Plane
FROM golang:1.27-alpine AS builder

ENV GOTOOLCHAIN=auto

WORKDIR /src

RUN apk add --no-cache git ca-certificates tzdata

# Copy proto and go dependency files for caching
COPY api/proto/ /src/api/proto/
COPY server/go.mod server/go.sum* /src/server/

ENV GOWORK=off
WORKDIR /src/server
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

# Copy full server source
COPY server/ /src/server/

ARG GOPLOY_COMMIT=""
ARG GOPLOY_CHANNEL="dev"
ARG GOPLOY_BUILD_TIME=""
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w -X github.com/ptkrisnaanggara/goploy/internal/buildinfo.Commit=${GOPLOY_COMMIT} -X github.com/ptkrisnaanggara/goploy/internal/buildinfo.Channel=${GOPLOY_CHANNEL} -X github.com/ptkrisnaanggara/goploy/internal/buildinfo.BuildTime=${GOPLOY_BUILD_TIME}" -o /bin/goploy-server ./cmd/server

# Country database for the Live map (DB-IP Lite, CC BY 4.0). Fetched while the
# image is built, never at runtime. The newest published month is used; if none
# can be fetched the image still builds and the feature reports itself as
# unavailable. Pass --build-arg GEOIP_MONTH=$(date +%Y-%m) to refresh the layer.
FROM alpine:3.20 AS geoip
ARG GEOIP_MONTH=""
RUN apk add --no-cache curl && mkdir -p /geoip && \
    now=$(date -u +%s) && \
    for ts in "$now" "$((now - 2678400))" "$((now - 5356800))"; do \
      month=$(date -u -d "@$ts" +%Y-%m); \
      if curl -fsSL --retry 2 -o /tmp/c.gz "https://download.db-ip.com/free/dbip-country-lite-${month}.mmdb.gz" && gunzip -c /tmp/c.gz > /geoip/country.mmdb; then break; fi; \
      rm -f /geoip/country.mmdb; \
    done; true

FROM alpine:3.20 AS runner

RUN apk add --no-cache ca-certificates tzdata curl

WORKDIR /app
COPY --from=builder /bin/goploy-server /app/goploy-server
COPY --from=geoip /geoip /app/geoip

RUN mkdir -p /data
VOLUME /data

ENV GOPLOY_DB_PATH=/data/goploy.db
ENV GOPLOY_HTTP_PORT=8080
ENV GOPLOY_GRPC_PORT=50051

EXPOSE 8080 50051

ENTRYPOINT ["/app/goploy-server"]
