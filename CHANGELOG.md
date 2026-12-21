# Changelog

All notable changes to GoPloy will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.1.0] - 2026-12-21

### Added
- **A service can run on several nodes.** *Service Settings → General → Nodes* (or
  `PUT /api/v1/services/{id}/placements`) adds nodes next to the primary one. A deploy goes to every
  node with a connected agent, each with its own `sslip.io` name next to the service's domains, and
  is live only when every node went live; one failed node fails the deploy and the usual
  auto-rollback runs everywhere. An offline node is skipped and keeps its release. Stop, start,
  restart, delete, limits and domain changes reach every node, and a service is unhealthy only when
  all its nodes are offline. Databases, Compose stacks and services with volumes stay on one node.
  See `docs/guides/multi-node.mdx`.
- **Load balancing across nodes over a WireGuard mesh.** Each agent brings up a `wg-goploy`
  interface (key kept on the host) and the master gives every node an address in `10.88.0.0/16`.
  Traefik on each node sends a multi-node service's traffic to its own replicas and to the other
  nodes that went live with the service, through a new `mesh` entry point on port 8088 that only
  takes connections from the mesh. Offline nodes and nodes without a release are left out within a
  few seconds. Needs UDP port 51820 between the nodes; `GOPLOY_MESH_DISABLED=true` opts a node out.
  Existing nodes need the `mesh` entry point and port 8088 in their Traefik setup (re-run the
  installer).

### Changed
- **New name and mark.** The project is now GoPloy, with its own logo. Go modules live under
  `github.com/ptkrisnaanggara/goploy`, the protocol package is `goploy.v1`, and every
  environment variable, path, Docker label, network and image uses the `goploy` prefix
  (`GOPLOY_*`, `/opt/goploy`, `/etc/goploy`, `goploy-network`, `ghcr.io/ptkrisnaanggara/goploy-*`).
  Clusters installed under the previous name cannot be upgraded in place: install fresh and
  restore services from a snapshot or by recreating them.
- The installer is served from this repository
  (`https://raw.githubusercontent.com/ptkrisnaanggara/goploy/main/install.sh`).

This release is developed from [Tako](https://github.com/gettako/tako) 0.5.0; see [NOTICE](NOTICE).
