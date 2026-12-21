# Multi-stage Dockerfile for GoPloy Agent Daemon
FROM golang:1.27-alpine AS builder

ENV GOTOOLCHAIN=auto

WORKDIR /src

RUN apk add --no-cache git ca-certificates tzdata

# Copy proto and go dependency files for caching
COPY api/proto/ /src/api/proto/
COPY agent/go.mod agent/go.sum* /src/agent/

ENV GOWORK=off
WORKDIR /src/agent
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

# Copy full agent source
COPY agent/ /src/agent/

ARG GOPLOY_COMMIT=""
ARG GOPLOY_CHANNEL="dev"
ARG GOPLOY_BUILD_TIME=""
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w -X github.com/ptkrisnaanggara/goploy/agent/internal/buildinfo.Commit=${GOPLOY_COMMIT} -X github.com/ptkrisnaanggara/goploy/agent/internal/buildinfo.Channel=${GOPLOY_CHANNEL} -X github.com/ptkrisnaanggara/goploy/agent/internal/buildinfo.BuildTime=${GOPLOY_BUILD_TIME}" -o /bin/goploy-agent ./cmd/agent

FROM alpine:3.20 AS runner

RUN apk add --no-cache ca-certificates tzdata curl docker-cli docker-cli-compose git iproute2 wireguard-tools

WORKDIR /app
COPY --from=builder /bin/goploy-agent /app/goploy-agent

RUN mkdir -p /data
VOLUME /data

ENV GOPLOY_SERVER_ADDR="goploy-server:50051"
ENV GOPLOY_DATA_DIR="/data"
ENV GOPLOY_METRICS_INTERVAL="3s"

ENTRYPOINT ["/app/goploy-agent"]
