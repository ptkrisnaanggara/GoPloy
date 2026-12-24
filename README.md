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

Add an agent node from **Nodes → Connect Node** in the console, or run the command it
gives you:

```bash
curl -fsSL https://raw.githubusercontent.com/ptkrisnaanggara/goploy/main/install.sh | bash -s -- --agent \
  --token <TOKEN> --ca-fingerprint <SHA256> --master <MASTER_IP>:50051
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
| **Gateway** | Optional: point every domain at the master, which forwards each request over the mesh to the nodes that run the service |
| **GitLab CI/CD** | A per-service deploy hook: a pipeline builds and pushes the image, then tells GoPloy to roll out the new tag. *New Service* generates the `.gitlab-ci.yml` |
| **Operate** | Live build and runtime logs, node and service metrics, OOM-kill detection, web terminal, cron jobs and workers |
| **Data** | Managed databases, encrypted environment variables, S3 snapshots of the master state |
| **Teams** | Roles, invite links, passkeys, 2FA, audit log, deployment alerts to Discord, Slack and Telegram |
| **Updates** | Rolling update from the console, one node at a time, with checks and rollback; optional automatic daily update |

## Screenshots

Taken from a local GoPloy instance with sample data (four nodes, three projects).

<p align="center">
  <img src="docs/images/console-dashboard-light.png" alt="Dashboard: node, service and load summary with a failed service called out" width="100%" />
</p>

| | |
| :---: | :---: |
| <img src="docs/images/console-nodes-light.png" alt="Nodes list with CPU, RAM and disk per node" /> | <img src="docs/images/console-node-dark.png" alt="Node detail in dark mode with CPU and memory history" /> |
| Nodes | Node detail (dark) |
| <img src="docs/images/console-project-light.png" alt="Project with its services and their status" /> | <img src="docs/images/console-deployments-light.png" alt="Deployment queue and release history" /> |
| Project | Deployments |
| <img src="docs/images/console-monitor-dark.png" alt="Cluster monitor in dark mode" /> | |
| Cluster monitor (dark) | |

## How it works

The master runs the console, the API and the orchestrator, with all state in one SQLite file.
Every server, the master included, runs a small agent and its own Traefik. Agents dial out to the
master, so nodes need no inbound management port.

```mermaid
flowchart LR
    s1["Console<br/>Deploy button"]
    s2["GitHub<br/>push or tag"]
    s3["GitLab CI/CD<br/>deploy hook"]
    s4["Compose templates<br/>90+ ready stacks"]

    server["Master<br/>console · API · orchestrator<br/>SQLite"]

    subgraph n1["Node A"]
        a1["Agent"] --> d1["Your apps in Docker<br/>Traefik: routes, HTTPS"]
    end
    subgraph n2["Node B"]
        a2["Agent"] --> d2["Your apps in Docker<br/>Traefik: routes, HTTPS"]
    end

    s1 --> server
    s2 --> server
    s3 --> server
    s4 --> server
    server <-- "gRPC + mTLS<br/>opened by the agent" --> a1
    server <-- "gRPC + mTLS<br/>opened by the agent" --> a2

    classDef ctl fill:#e8f1ff,stroke:#0b64dd,color:#1d2a3e
    classDef box fill:#ffffff,stroke:#c3ccd9,color:#1d2a3e
    classDef ext fill:#eef2f8,stroke:#98a2b3,color:#1d2a3e
    class server ctl
    class a1,d1,a2,d2 box
    class s1,s2,s3,s4 ext
    style n1 fill:#f6f8fc,stroke:#c3ccd9,color:#1d2a3e
    style n2 fill:#f6f8fc,stroke:#c3ccd9,color:#1d2a3e
```

### How a request reaches your app

Point a domain straight at the nodes that run the service, or turn on the
[gateway](https://github.com/ptkrisnaanggara/goploy/blob/main/docs/guides/gateway.mdx) and point
every domain at the master. Either way, nodes that run the same service share its traffic over an
encrypted WireGuard mesh.

```mermaid
flowchart LR
    user(["Visitor"])
    user -- "gateway on:<br/>every domain" --> gw["Traefik on the master<br/>certificates"]
    user -- "gateway off:<br/>domain of the service" --> t1

    subgraph n1["Node A"]
        direction LR
        t1["Traefik"] --> c1["app replicas"]
    end
    subgraph n2["Node B"]
        direction LR
        t2["Traefik"] --> c2["app replicas"]
    end

    gw -. "mesh" .-> t1
    gw -. "mesh" .-> t2
    t1 <-. "WireGuard mesh<br/>UDP 51820" .-> t2

    classDef ctl fill:#e8f1ff,stroke:#0b64dd,color:#1d2a3e
    classDef box fill:#ffffff,stroke:#c3ccd9,color:#1d2a3e
    classDef ext fill:#eef2f8,stroke:#98a2b3,color:#1d2a3e
    class gw ctl
    class t1,c1,t2,c2 box
    class user ext
    style n1 fill:#f6f8fc,stroke:#c3ccd9,color:#1d2a3e
    style n2 fill:#f6f8fc,stroke:#c3ccd9,color:#1d2a3e
```

- **Visitors stay on one node.** A cookie keeps each visitor on the node that answered first, and
  moves them to a healthy one if that node goes down.
- **Failures are routed around.** A request that cannot reach a container goes to another node.
  With a health check path set, Traefik drops a failing replica within about 5 seconds.
- **Databases, Compose stacks and services with volumes** stay on one node, because their data does.

### What happens in a deploy

```mermaid
sequenceDiagram
    autonumber
    participant S as Console, Git or CI
    participant M as Master
    participant A as Agent (each node)
    participant D as Docker
    participant T as Traefik (same node)

    S->>M: Deploy
    M->>A: Deploy command over the open gRPC stream
    A->>D: Clone and build, or pull the image
    A->>D: Start the new containers next to the old ones
    A->>D: Health check every new replica
    alt healthy
        A->>T: Switch the domains to the new containers
        A->>M: This node is live
    else unhealthy
        A->>D: Remove the new containers
        A->>M: This node failed, the old release keeps serving
    end
    Note over M: Waits until every node has answered
    alt every node is live
        M->>A: Routes to the other nodes
        Note over M: Release is live
    else a node failed
        M->>A: Roll back to the last good release on every node
    end
```

An offline node is skipped and keeps its release. Recent releases stay on the node, so a rollback
does not have to build again. A Compose stack is started with `docker compose up` on its node
instead, without the health-checked switch.

### How GoPloy updates itself

**Update Platform**, or **Automatic updates** once a day in an hour you pick, updates the whole
cluster in order. Your apps keep running, and an automatic update waits for running deployments.

```mermaid
flowchart LR
    u1["Check every node<br/>nothing touched yet"] --> u2["Snapshot<br/>of the master"] --> u3["Workers<br/>one at a time"] --> u4["Master last"] --> u5["Done"]
    u3 -. "does not come back" .-> r["Restore that node<br/>and stop"]
    u4 -. "does not come back" .-> r

    classDef ctl fill:#e8f1ff,stroke:#0b64dd,color:#1d2a3e
    classDef box fill:#ffffff,stroke:#c3ccd9,color:#1d2a3e
    classDef bad fill:#fdecea,stroke:#c4443a,color:#1d2a3e
    class u1,u2,u5 ctl
    class u3,u4 box
    class r bad
```

The [architecture guide](https://github.com/ptkrisnaanggara/goploy/blob/main/docs/architecture.mdx) covers
the master, routing and agent security in detail,
[Running a service on several nodes](https://github.com/ptkrisnaanggara/goploy/blob/main/docs/guides/multi-node.mdx)
covers the mesh, and
[Upgrading](https://github.com/ptkrisnaanggara/goploy/blob/main/docs/guides/upgrading.mdx) covers updates.

## How to use

### 1. Install the master

On a Linux server (x86_64 or arm64) with root access:

```bash
curl -fsSL https://raw.githubusercontent.com/ptkrisnaanggara/goploy/main/install.sh | bash
```

The installer asks for an admin email and password, then prints the console URL. Open ports
`80` and `443` for traffic, `3000` for the console and `50051` for agents.

### 2. Sign in

Open `http://<SERVER_IP>:3000` and sign in. The master is already listed under **Nodes** as
the first node, so you can deploy to it right away.

### 3. Add more servers (optional)

Go to **Nodes → Connect Node** and run the command it shows on the new server:

```bash
curl -fsSL https://raw.githubusercontent.com/ptkrisnaanggara/goploy/main/install.sh | bash -s -- --agent \
  --token <TOKEN> --ca-fingerprint <SHA256> --master <MASTER_IP>:50051
```

The token works once and expires after an hour. The node shows as **Online** within a few
seconds. Between nodes, open **UDP 51820** for the WireGuard mesh.

### 4. Create a project and a service

1. **Projects → New Project**, give it a name and an environment.
2. **New Service**, then pick a source: a Git repository with a Dockerfile, a Compose stack,
   or an image such as `nginx:alpine`.
3. Set the container port and the node to run on.
4. Click **Deploy Now**. Build and runtime logs stream in the **Deployments** tab. The new
   release gets traffic only after its health check passes; otherwise GoPloy rolls back.

### 5. Add a domain

Point a DNS `A` record at the node, then add the domain under
**Service Settings → Domains & routing**. Traefik gets a Let's Encrypt certificate on its own.

### 6. Run the service on several nodes

Under **Service Settings → Nodes**, tick the extra nodes and deploy again. Every node runs the
same release, and any node that receives a request can hand it to the others over the mesh.
Point the domain at one node or at all of them (DNS round-robin or a load balancer).
Databases, Compose stacks and services with volumes stay on one node.

### 7. Put every domain on one address (optional)

Under **Settings → Domains & gateway**, switch on **Route all domains through the master**.
Every service domain then points at the master's IP; Traefik on the master holds the
certificates and forwards each request over the mesh to the nodes that run the service. The
other nodes no longer need ports 80 and 443 open. The master becomes the single entry point, so
size it for the traffic. See the
[gateway guide](https://github.com/ptkrisnaanggara/goploy/blob/main/docs/guides/gateway.mdx).

### 8. Operate

- **Dashboard** and **Monitoring** show load per node and for the whole cluster.
- **Deployments** lists the queue and release history; **Inspect** opens the logs of a release.
- **Audit log** records who changed what. **Settings** holds users, notifications and S3 backups.
- Press **⌘K** (or **Ctrl K**) anywhere to jump to a project, service or node.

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
