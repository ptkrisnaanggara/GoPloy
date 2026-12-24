# Changelog

All notable changes to GoPloy will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added
- **77 more Compose templates, which makes 92.** Among them are Immich, Jellyfin, Paperless-ngx,
  BookStack, Docmost, Odoo, Twenty, Chatwoot, Mattermost, PLANKA, Plausible, Matomo, Activepieces,
  Evolution API, Flowise, Keycloak, authentik, Penpot, Joomla, Drupal, pgAdmin and phpMyAdmin.
  Dokploy's template catalogue was the reference for which apps to offer.
- Search and categories in the template list of the create form.
- Templates can ask for a key of an exact length, for the apps that refuse any other.

### Changed
- The template table in the deployments guide is grouped by category.

## [0.1.7] - 2026-12-22

### Added
- **Twelve more Compose templates:** Umami, Metabase, Vaultwarden, NocoDB, Gitea, Directus, Ghost,
  Nextcloud, Grafana, Open WebUI, listmonk and Stirling PDF. That makes fifteen, under *New Service →
  Compose → Template*.
- Every template that needs passwords or encryption keys gets new random ones for every service. They
  are in the form's environment variables. Databases stay on the stack's own network.
- The deployments guide says how to get the first account of each app and which settings it needs.

### Changed
- The template list in the create form scrolls, so the compose file stays in reach.

## [0.1.6] - 2026-12-22

### Added
- **Compose templates that run as they are: Uptime Kuma, n8n and WordPress with MariaDB.** They
  replace the three samples, whose images could not be pulled. A template is deployed as soon as its
  service is created.
- The form shows the template's compose file, and it can be edited before the first deploy.
- The WordPress template gets new random database passwords for every service. They are in the
  form's environment variables.

### Changed
- **A domain added to a stack without a target goes to the only service that declares a port**
  (`expose` or `ports`), and to that port. Before, a stack with more than one service refused it. A
  database port does not count. The preview address of a stack follows the same rule.
- In the create form, `PORT` follows the container port until it is given its own value.

### Fixed
- **Environment variables entered while creating a service were lost.** They had to be entered again
  in the service's settings.
- Creating a stack from a template failed on its first deploy, because the server was told to clone a
  repository that does not exist.
- After an update of the agent, *Start* and *Restart* reached only one container of a stack. The
  agent now keeps the compose files of its stacks on its data volume. This applies to a stack from
  its next deploy on.

## [0.1.5] - 2026-12-22

### Fixed
- **The trash button on a service card or table row deleted the service at once.** It now asks for
  the service name first, like *Settings → Danger Zone*.

### Changed
- **Every delete in the console asks for confirmation.** This adds a dialog for domains, port
  mappings, backup plans, volume backup plans, user invites, the profile photo, the deploy hook and
  *Prune Docker Cache*. Cron jobs and Traefik files use the same dialog instead of the browser's.
  When the server refuses to delete a service, cron job, Traefik file or invite, the dialog stays
  open and shows the reason.

## [0.1.4] - 2026-12-22

### Changed
- **A dead container is noticed within about 5 seconds instead of 15** when its service runs on
  several nodes and has a health check path.
- **A request that cannot reach a container is sent to another node.** Page loads answered with 502
  or 503 are tried again too. Requests that change data, such as a submitted form, are repeated only
  when nothing was sent to a container yet.

### Fixed
- **Route files were not rewritten after an update.** Services on several nodes kept the routes the
  previous version wrote until their next deploy. A node now gets them again whenever its agent
  connects.
- A stopped service on several nodes no longer gets its routes back when one of its nodes returns
  after being offline.

## [0.1.3] - 2026-12-22

### Fixed
- **Traffic was never shared between nodes.** The firewall rule that keeps the mesh port (8088)
  closed to the internet also dropped the requests Traefik sends to other nodes, so every request
  was served by the node that received it. The agent now replaces that rule on update; the port
  stays closed to the internet.

### Changed
- **A visitor of a service on several nodes stays on one node.** Every node builds its own image,
  and two Next.js builds of one commit differ in asset names and Server Action IDs, so a form from
  one node could fail on another. Traefik now sets a `goploy_<service>` cookie; if the node goes
  down, the visitor moves to a healthy one.

## [0.1.2] - 2026-12-22

### Fixed
- **A deploy to several nodes was marked live as soon as the primary node finished.** When another
  node needed about ten seconds longer, for example to build without a cache, its result was lost
  and it never received traffic. The deploy now ends when every node has finished. An agent that
  restarts mid-deploy, or a master restart, settles each node on its own.
- **A domain added without a port returned 503.** It was stored with port 80 and overrode the
  service's port on the next route sync. Such a domain now follows the service's port. Existing
  domains with port 80 are corrected on update when the service does not list port 80.

## [0.1.1] - 2026-12-21

### Added
- **Automatic updates.** *Settings → Overview → Automatic updates* installs new releases by
  itself once a day, in an hour you pick. It runs the same ordered cluster update as *Update
  Platform* (snapshot, checks on every node, workers first, master last, rollback of a node that
  does not come back), never while a deployment runs, and shows what its last check did.
- **Deploy from GitLab CI/CD.** *New Service → Application → GitLab CI/CD* creates a service that
  its pipeline deploys: GitLab builds and pushes the image, then calls the service's deploy hook
  with the new tag. The dialog shows the deploy URL, a one-time token and a ready
  `.gitlab-ci.yml`. Every application and image service has a *CI/CD deploy hook* card in its
  settings to issue, rotate or disable the token, with the GitLab template and a curl command for
  any other CI. The hook (`POST /api/v1/hooks/deploy/{id}`) only accepts a new tag of the
  service's own image repository, or a commit for a git service; the token is stored as a hash.
  See `docs/guides/gitlab-ci.mdx`.

### Changed
- The installer shows the GoPloy logo.

### Fixed
- **HTTPS certificates were never issued.** The installer wrote `admin@goploy.local` as the
  Let's Encrypt contact, which Let's Encrypt refuses (`invalidContact`), so every domain kept
  Traefik's default certificate. The contact is now the admin email when it has a public domain,
  or the new `--acme-email` flag (`GOPLOY_ACME_EMAIL`); without one the account is registered
  with no contact. Existing installs: set `email:` in `/etc/goploy/traefik/traefik.yml`, empty
  `acme.json` and restart `goploy-traefik`, or re-run the installer.
- The installer's closing summary pointed at `http://<server-ip>`, which answers 404 until the
  console has a domain. It now shows the SSH tunnel to open the console and where to set its
  domain, and the gRPC address workers join with.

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
- **Gateway on the master.** *Settings → Domains & gateway* (or `PUT /api/v1/gateway`) sends
  every service domain to the master: point all DNS records at one address, and Traefik on the
  master holds the certificates and forwards each request over the mesh to the nodes that run
  the service, balanced across them. The other nodes keep only their `sslip.io` names and no
  longer need ports 80 and 443 open. It waits until the master is in the mesh; databases and
  Compose stacks keep routing on their own node. See `docs/guides/gateway.mdx`.

### Changed
- **New name and mark.** The project is now GoPloy, with its own logo. Go modules live under
  `github.com/ptkrisnaanggara/goploy`, the protocol package is `goploy.v1`, and every
  environment variable, path, Docker label, network and image uses the `goploy` prefix
  (`GOPLOY_*`, `/opt/goploy`, `/etc/goploy`, `goploy-network`, `ghcr.io/ptkrisnaanggara/goploy-*`).
  Clusters installed under the previous name cannot be upgraded in place: install fresh and
  restore services from a snapshot or by recreating them.
- The installer is served from this repository
  (`https://raw.githubusercontent.com/ptkrisnaanggara/goploy/main/install.sh`).
- **Redesigned console.** A full-width top bar with breadcrumbs and search (⌘K), a grouped side
  navigation that keeps the current page marked when collapsed, a blue-grey canvas with white
  panels, Inter for text and Iosevka for values, and charts in a teal and blue palette. Light and
  dark themes. "Logs" in the navigation is now "Audit log".

### Fixed
- Cluster charts on the Monitoring page showed a single point instead of their history: the
  per-minute timestamps came back from SQLite as text and failed to scan.

This release is developed from [Tako](https://github.com/gettako/tako) 0.5.0; see [NOTICE](NOTICE).
