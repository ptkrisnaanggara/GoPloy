# Changelog

All notable changes to GoPloy will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added
- **A service can run on several nodes.** *Service Settings → General → Nodes* (or
  `PUT /api/v1/services/{id}/placements`) adds nodes next to the primary one. A deploy goes to every
  node with a connected agent, each with its own `sslip.io` name next to the service's domains, and
  is live only when every node went live; one failed node fails the deploy and the usual
  auto-rollback runs everywhere. An offline node is skipped and keeps its release. Stop, start,
  restart, delete, limits and domain changes reach every node, and a service is unhealthy only when
  all its nodes are offline. Databases, Compose stacks and services with volumes stay on one node.
  See `docs/guides/multi-node.mdx`.

### Changed
- **New name and mark.** The project is now GoPloy, with its own logo. Go modules live under
  `github.com/ptkrisnaanggara/goploy`, the protocol package is `goploy.v1`, and every
  environment variable, path, Docker label, network and image uses the `goploy` prefix
  (`GOPLOY_*`, `/opt/goploy`, `/etc/goploy`, `goploy-network`, `ghcr.io/ptkrisnaanggara/goploy-*`).
  Clusters installed under the previous name cannot be upgraded in place: install fresh and
  restore services from a snapshot or by recreating them.
- The installer is served from this repository
  (`https://raw.githubusercontent.com/ptkrisnaanggara/goploy/main/install.sh`).

This release starts from upstream 0.5.0; see [NOTICE](NOTICE).
