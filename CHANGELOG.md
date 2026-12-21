# Changelog

All notable changes to GoPloy will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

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
