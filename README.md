<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/logo/dark.png" />
    <img src="docs/logo/light.png" alt="GoPloy" width="212" />
  </picture>
</p>

<h1 align="center">Ship to every server you own.</h1>

<p align="center">
  A self-hosted deploy platform. Push to GitHub and GoPloy builds your
  Dockerfile, health-checks the release and routes your domain over HTTPS,
  on your own VPSes.
</p>

<p align="center">
  <sub>GoPloy is built on <a href="https://github.com/gettako/tako">Tako</a>: it started from
  Tako 0.5.0 and adds running a service on several nodes, with load balancing across them over a
  WireGuard mesh. It is a separate project, not affiliated with or endorsed by Tako.</sub>
</p>

<p align="center">
  <a href="https://github.com/ptkrisnaanggara/goploy/releases"><img alt="Release" src="https://img.shields.io/github/v/release/ptkrisnaanggara/goploy?style=for-the-badge" /></a>
  <a href="LICENSE"><img alt="License" src="https://img.shields.io/github/license/ptkrisnaanggara/goploy?style=for-the-badge" /></a>
  <a href="https://github.com/ptkrisnaanggara/goploy/actions/workflows/server.yml"><img alt="Server CI" src="https://img.shields.io/github/actions/workflow/status/ptkrisnaanggara/goploy/server.yml?branch=main&style=for-the-badge&label=server" /></a>
  <a href="server/go.mod"><img alt="Go" src="https://img.shields.io/github/go-mod/go-version/ptkrisnaanggara/goploy?filename=server%2Fgo.mod&style=for-the-badge" /></a>
</p>

<p align="center">
  <a href="https://ptkrisnaanggara.github.io/GoPloy/">Website</a> ·
  <a href="https://github.com/ptkrisnaanggara/goploy/tree/main/docs">Documentation</a> ·
  <a href="CHANGELOG.md">Changelog</a>
</p>

## Why GoPloy

Most self-hosted PaaS tools manage your servers over SSH. GoPloy does not. A
small Go agent on each server dials out to the master over gRPC with mutual
TLS, so agent nodes open no inbound management ports and can sit behind NAT or a
strict firewall. State lives in embedded SQLite: there is no PostgreSQL or
Redis to run next to it.

- **One master, many nodes.** Add a server with one command and deploy to it
  from the same console.
- **Small footprint.** 1 CPU and 1 GB RAM is enough for the master.
- **Honest scope.** Docker and Traefik, not Kubernetes. See the
  [limitations](https://github.com/ptkrisnaanggara/goploy/blob/main/docs/limitations.mdx) before you commit.

## Quick start

On a Linux server (x86_64 or arm64) with root access:

```bash
curl -fsSL https://raw.githubusercontent.com/ptkrisnaanggara/goploy/main/install.sh | bash
```

The installer sets up Docker, Traefik, the master and the console, then
prints the console URL and your first-login credentials.

Add an agent node from **Nodes → Add Node** in the console, or run the command it
gives you:

```bash
curl -fsSL https://raw.githubusercontent.com/ptkrisnaanggara/goploy/main/install.sh | bash -s -- --agent \
  --token <TOKEN> --master <MASTER_IP>:50051
```

The [quickstart](https://github.com/ptkrisnaanggara/goploy/blob/main/docs/quickstart.mdx) walks through the first
deployment.

## Features

| | |
| :--- | :--- |
| **Deploy** | Git repositories (GitHub App or token), Dockerfiles, Compose stacks and pre-built images, including private registries |
| **Releases** | Health-checked switchover, automatic rollback, deploy on push or tag |
| **Routing** | Traefik per node, automatic HTTPS with Let's Encrypt, several domains per service |
| **Scale out** | One service on several nodes, with traffic balanced across them over a WireGuard mesh |
| **Operate** | Live build and runtime logs, node and service metrics, OOM-kill detection, web terminal, cron jobs and workers |
| **Data** | Managed databases, encrypted environment variables, S3 snapshots of the master state |
| **Teams** | Roles, invite links, passkeys, 2FA, audit log, deployment alerts to Discord, Slack and Telegram |
| **Updates** | Rolling update from the console, one node at a time, with checks and rollback |

## How it works

```mermaid
flowchart LR
    Operator["Operator"] -->|HTTPS| Master
    subgraph Master["Master node"]
        Console["Console"] --> Server["Server + SQLite"]
    end
    Server <-->|"gRPC (mTLS), dialed out by the agent"| A1["Agent"]
    Server <-->|"gRPC (mTLS)"| A2["Agent"]
    A1 --> D1["Docker + Traefik"]
    A2 --> D2["Docker + Traefik"]
```

The [architecture guide](https://github.com/ptkrisnaanggara/goploy/blob/main/docs/architecture.mdx) covers
the master, routing and agent security in detail.

## Repository

| Path | What is in it |
| :--- | :--- |
| [`server/`](server) | Master in Go: REST API, gRPC, orchestrator, SQLite |
| [`agent/`](agent) | Node agent in Go: Docker, metrics, Traefik routes |
| [`console/`](console) | Dashboard in Next.js and React |
| [`api/`](api) | Protocol Buffers and the OpenAPI specification |
| [`deploy/`](deploy) | Compose stacks and Traefik configuration |
| [`docs/`](docs) | Documentation site |

## Status

GoPloy is pre-1.0 and actively developed. It runs real workloads, but expect
breaking changes: take a snapshot before every update and read the
[changelog](CHANGELOG.md).

## Contributing

Pull requests are welcome. [CONTRIBUTING.md](CONTRIBUTING.md) explains how to
run the project locally and what CI checks. Report vulnerabilities privately,
as described in [SECURITY.md](SECURITY.md).

## License

[Apache 2.0](LICENSE). GoPloy is developed from
[Tako](https://github.com/gettako/tako) (Copyright 2026 Tako Authors, Apache 2.0); see
[NOTICE](NOTICE) for the original copyright and attribution.
