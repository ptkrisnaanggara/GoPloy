#!/usr/bin/env bash
# ==============================================================================
# GoPloy PaaS Universal Installer Script (stable images, or nightly from source)
# https://github.com/ptkrisnaanggara/goploy
#
# Usage:
#   Master Node:
#     curl -fsSL https://raw.githubusercontent.com/ptkrisnaanggara/goploy/main/install.sh | bash
#     # Or when running from a cloned repo:
#     ./install.sh
#
#   Channels (a node stays on the channel it was installed with):
#     stable (default)  pulls the published images of the latest release; --version vX.Y.Z pins one
#     --nightly         clones the repository, builds on the node and follows main
#     A checkout run as ./install.sh, or --branch, also installs nightly.
#
#   Let's Encrypt contact email (defaults to the admin email when it has a public domain):
#     --acme-email you@example.com
#
#   Worker Node:
#     curl -fsSL https://raw.githubusercontent.com/ptkrisnaanggara/goploy/main/install.sh | bash -s -- --agent --token <TOKEN> --ca-fingerprint <SHA256> --master <MASTER_IP:50051>
#
#   Uninstall (master or worker, auto-detected; keeps data unless --purge):
#     curl -fsSL https://raw.githubusercontent.com/ptkrisnaanggara/goploy/main/install.sh | bash -s -- --uninstall [--purge] [--yes] [--dry-run]
# ==============================================================================

set -euo pipefail

# Color styling
BOLD='\033[1m'
GREEN='\033[0;32m'
BLUE='\033[0;34m'
YELLOW='\033[0;33m'
CYAN='\033[0;36m'
RED='\033[0;31m'
NC='\033[0m' # No Color

normalize_bind_spec() {
  local val="$1"
  local def_port="$2"
  if [[ "$val" != *:* ]]; then
    echo "${val}:${def_port}"
  else
    echo "$val"
  fi
}

extract_bind_port() {
  local spec="$1"
  local def_port="$2"
  if [[ "$spec" == *:* ]]; then
    echo "${spec##*:}"
  else
    echo "$def_port"
  fi
}

check_port_listener() {
  local port="$1"
  local match=""
  if command -v ss &>/dev/null; then
    match="$(ss -tlnp "sport = :${port}" 2>/dev/null | awk 'NR>1 && NF>0')"
  elif command -v lsof &>/dev/null; then
    match="$(lsof -nP -iTCP:"${port}" -sTCP:LISTEN 2>/dev/null | awk 'NR>1 && NF>0')"
  elif command -v netstat &>/dev/null; then
    match="$(netstat -tlnp 2>/dev/null | awk -v p=":${port}" 'NR>2 && $4 ~ p"$"')"
  fi
  printf '%s' "$match"
}

preflight_port_check() {
  local conflicts=0
  local port listener
  for port in "$@"; do
    [[ -z "$port" ]] && continue
    listener="$(check_port_listener "$port")"
    if [[ -n "$listener" ]]; then
      if [[ $conflicts -eq 0 ]]; then
        echo -e "${RED}[ERROR] Preflight port check failed. Required ports are already in use:${NC}" >&2
      fi
      conflicts=$((conflicts + 1))
      echo -e "${RED}  - Port ${port} is already in use by:${NC}" >&2
      while IFS= read -r line; do
        echo "      ${line}" >&2
      done <<< "$listener"
    fi
  done

  if [[ $conflicts -gt 0 ]]; then
    if [[ "${IS_AGENT:-0}" == "1" ]]; then
      echo -e "${YELLOW}Another proxy owns these ports. To join this host as a worker without Traefik, re-run with --no-traefik.${NC}" >&2
      echo -e "${YELLOW}The node enrolls and deploys normally; domains and HTTPS are not routed on it until you enable Traefik (install.sh --enable-traefik).${NC}" >&2
    else
      echo -e "${YELLOW}Stop the conflicting service(s) above before installing GoPloy, or set GOPLOY_SKIP_PORT_CHECK=1 (--skip-port-check) if upgrading an existing GoPloy installation.${NC}" >&2
    fi
    return 1
  fi
  return 0
}

# Traefik service of a worker compose file (indented for the top-level services: map).
traefik_service_block() {
  cat << 'EOF'
  traefik:
    image: traefik:v3.8.3
    container_name: goploy-traefik
    restart: unless-stopped
    ports:
      - "80:80"
      - "443:443"
      # Traffic other nodes forward over the WireGuard mesh; the agent drops it from anywhere else.
      - "8088:8088"
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock:ro
      - /etc/goploy/traefik/traefik.yml:/etc/traefik/traefik.yml:ro
      - /etc/goploy/traefik/dynamic:/etc/traefik/dynamic
      - /etc/goploy/traefik/acme.json:/acme.json
    environment:
      - GOPLOY_ACME_EMAIL=${GOPLOY_ACME_EMAIL:-}
    networks:
      - goploy-network
EOF
}

# Let's Encrypt rejects a contact address whose domain has no public suffix (admin@goploy.local,
# user@localhost), and then issues no certificate at all. Accept only addresses that can reach someone.
acme_email_ok() {
  local email="$1" domain tld
  [[ "$email" =~ ^[^@[:space:]]+@[^@[:space:]]+\.[A-Za-z]{2,}$ ]] || return 1
  domain="${email##*@}"
  tld="${domain##*.}"
  tld="${tld,,}"
  case "$tld" in
    local|localhost|internal|lan|home|corp|test|example|invalid) return 1 ;;
  esac
  return 0
}

# Writes the contact email into the ACME resolver of traefik.yml, or leaves it out when empty:
# Let's Encrypt registers an account without a contact address.
set_traefik_acme_email() {
  local email="$1" file=/etc/goploy/traefik/traefik.yml
  [[ -f "$file" ]] || return 0
  sed -i '/^      email:/d' "$file"
  if [[ -n "$email" ]]; then
    sed -i "s|^    acme:\$|    acme:\n      email: \"${email}\"|" "$file"
  fi
}

# Turns a --no-traefik worker compose file into one with Traefik, keeping the agent service as is.
add_traefik_to_compose() {
  local compose="$1" block
  block="$(traefik_service_block)"
  awk -v blk="$block" '{ print } /^services:/ && !done { print blk; done = 1 }' "$compose" | sed '/GOPLOY_INGRESS=disabled/d' > "${compose}.new" \
    && mv "${compose}.new" "$compose"
}

# Waits for goploy-traefik to stay up; Traefik that cannot bind 80/443 restarts forever.
verify_traefik_running() {
  local i state
  for i in 1 2 3; do
    sleep 3
    state="$(docker inspect -f '{{.State.Status}}' goploy-traefik 2>/dev/null || echo missing)"
    [[ "$state" == "running" ]] || break
  done
  if [[ "$state" != "running" ]]; then
    echo -e "${RED}[ERROR] goploy-traefik is ${state}; this node has no working ingress.${NC}" >&2
    docker logs --tail 15 goploy-traefik 2>&1 | sed 's/^/    /' >&2 || true
    return 1
  fi
}

# Writes the worker docker-compose.yml. Without Traefik (NO_TRAEFIK=1) the agent reports ingress as disabled.
write_agent_compose() {
  local out="$1" traefik_block="" ingress_env=""
  if [[ "${NO_TRAEFIK:-0}" == "1" ]]; then
    ingress_env="      - GOPLOY_INGRESS=disabled"
  else
    traefik_block="$(traefik_service_block)"
  fi
  cat << EOF > "$out"
services:
${traefik_block}

  agent:
$(goploy_image_lines agent agent/Dockerfile "${GOPLOY_SRC_DIR:-}")
    container_name: goploy-agent
    stop_grace_period: 6m
    restart: unless-stopped
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock
      - /etc/os-release:/etc/os-release:ro
      - /etc/goploy/traefik/dynamic:/etc/goploy/traefik/dynamic
      - ./data/agent:/data
      - /proc/sysrq-trigger:/host-sysrq-trigger
    environment:
      - GOPLOY_SERVER_ADDR=\${GOPLOY_SERVER_ADDR:-\${GOPLOY_MASTER_URL:-${MASTER_URL}}}
      - GOPLOY_MASTER_URL=\${GOPLOY_MASTER_URL:-\${GOPLOY_SERVER_ADDR:-${MASTER_URL}}}
      - GOPLOY_ENROLL_TOKEN=\${GOPLOY_ENROLL_TOKEN:-\${GOPLOY_AGENT_TOKEN:-${AGENT_TOKEN}}}
      - GOPLOY_CA_FINGERPRINT=\${GOPLOY_CA_FINGERPRINT:-${CA_FINGERPRINT}}
      - GOPLOY_NODE_NAME=\${GOPLOY_NODE_NAME:-${NODE_NAME}}
      - GOPLOY_NODE_ROLE=\${GOPLOY_NODE_ROLE:-worker}
      - GOPLOY_PUBLIC_IP=\${GOPLOY_PUBLIC_IP:-${NODE_IP}}
      - GOPLOY_IP_ADDRESS=\${GOPLOY_IP_ADDRESS:-\${GOPLOY_PRIVATE_IP:-${NODE_PRIVATE_IP}}}
      - GOPLOY_STATE_FILE=/data/agent.json
      - GOPLOY_METRICS_INTERVAL=\${GOPLOY_METRICS_INTERVAL:-3s}
      - GOPLOY_TRAEFIK_DYNAMIC_DIR=/etc/goploy/traefik/dynamic
${ingress_env}
    networks:
      - goploy-network

networks:
  goploy-network:
    external: true
EOF
}

# ==============================================================================
# Channels. stable pulls the images published for a release tag; nightly builds the
# repository on the node. CHANNEL is resolved from the flags and the recorded state;
# a caller that has not resolved it gets the source build.
# ==============================================================================
GOPLOY_IMAGE_PREFIX="${GOPLOY_IMAGE_PREFIX:-ghcr.io/ptkrisnaanggara/goploy}"
GOPLOY_RELEASES_API="${GOPLOY_RELEASES_API:-https://api.github.com/repos/ptkrisnaanggara/goploy/releases?per_page=5}"

# The image or build lines of one GoPloy service in a compose file.
goploy_image_lines() {
  local name="$1" dockerfile="$2" context="$3"
  if [[ "${CHANNEL:-nightly}" == "stable" ]]; then
    printf '    image: %s-%s:%s\n' "$GOPLOY_IMAGE_PREFIX" "$name" "$GOPLOY_VERSION_TAG"
  else
    printf '    build:\n      context: %s\n      dockerfile: %s\n    image: goploy-%s:local\n' "$context" "$dockerfile" "$name"
  fi
}

# The newest release tag in a GitHub releases listing on stdin, pre-releases included.
first_release_tag() {
  grep -o '"tag_name": *"v[0-9][^"]*"' | head -n 1 | sed 's/.*"\(v[^"]*\)"/\1/'
}

valid_version_tag() {
  [[ "$1" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]
}

# The channel this directory was installed with: the state file, else nightly for an
# install that predates it and has a source checkout, else nothing.
recorded_channel() {
  local dir="$1"
  if [[ -f "${dir}/channel" ]]; then
    sed -n 's/^channel=//p' "${dir}/channel" | head -n 1
  elif [[ -d "${dir}/src/.git" ]]; then
    echo nightly
  fi
}

# Gets the images of the given services: pulled at the release tag on stable, built from the
# checkout on nightly. A failed pull stops the install; it never falls back to a source build.
fetch_goploy_images() {
  if [[ "$CHANNEL" == "stable" ]]; then
    local svc
    echo -e "\n${YELLOW}Pulling GoPloy ${GOPLOY_VERSION_TAG} images...${NC}"
    for svc in "$@"; do
      if ! docker pull "${GOPLOY_IMAGE_PREFIX}-${svc}:${GOPLOY_VERSION_TAG}"; then
        echo -e "${RED}[ERROR] Could not pull ${GOPLOY_IMAGE_PREFIX}-${svc}:${GOPLOY_VERSION_TAG}.${NC}" >&2
        echo "The release may not have images yet, or GHCR is unreachable. Try again later, pin another release with --version, or install from source with --nightly." >&2
        exit 1
      fi
    done
    record_channel "$GOPLOY_DIR" stable "$GOPLOY_VERSION_TAG"
  else
    echo -e "\n${YELLOW}Building GoPloy containers from source code...${NC}"
    (cd "${GOPLOY_DIR}" && docker compose build --build-arg "GOPLOY_COMMIT=$(git -C "${GOPLOY_SRC_DIR}" rev-parse HEAD 2>/dev/null || true)" --build-arg "GOPLOY_CHANNEL=nightly" --build-arg "GOPLOY_BUILD_TIME=$(date -u +%Y-%m-%dT%H:%M:%SZ)")
    record_channel "$GOPLOY_DIR" nightly
  fi
}

record_channel() {
  local dir="$1" channel="$2" version="${3:-}"
  { echo "channel=${channel}"; [[ -z "$version" ]] || echo "version=${version}"; } > "${dir}/channel"
}

# ==============================================================================
# Uninstaller (install.sh --uninstall [--purge] [--yes] [--dry-run])
# Works for master and worker. Default keeps data so a reinstall restores the node;
# --purge removes everything, including the database and CA on a master.
# ==============================================================================
GOPLOY_CLI_PATH="${GOPLOY_CLI_PATH:-/usr/local/bin/goploy}"
GOPLOY_CLI_MARK="# managed by the GoPloy installer"

# Installs `goploy`, a thin wrapper that runs goploy-server's subcommands inside the master container.
install_goploy_cli() {
  cat > "$GOPLOY_CLI_PATH" <<'CLI'
#!/usr/bin/env bash
# managed by the GoPloy installer
exec docker exec -it goploy-server /app/goploy-server "$@"
CLI
  chmod 755 "$GOPLOY_CLI_PATH"
}

UNINSTALL=0
PURGE=0
ASSUME_YES=0
DRY_RUN=0
GOPLOY_TRAEFIK_ROOT="${GOPLOY_TRAEFIK_ROOT:-/etc/goploy/traefik}"
GOPLOY_CONTAINERS=(goploy-server goploy-console goploy-agent goploy-traefik)

uninstall_run() {
  if [[ "$DRY_RUN" == "1" ]]; then
    echo "  [dry-run] $*"
    return 0
  fi
  "$@"
}

# Refuse to rm -rf anything that does not look like a GoPloy directory.
safe_rm_dir() {
  local dir="${1%/}"
  if [[ -z "$dir" || "$dir" != /* || "$(awk -F/ '{print NF-1}' <<< "$dir")" -lt 2 || "$dir" != *goploy* ]]; then
    echo -e "${RED}[ERROR] Refusing to delete suspicious path: '${1}'${NC}" >&2
    return 1
  fi
  uninstall_run rm -rf -- "$dir"
}

detect_install_mode() {
  local compose="${GOPLOY_DIR}/docker-compose.yml"
  if [[ -f "$compose" ]] && grep -q 'container_name: goploy-server' "$compose"; then
    echo master; return
  fi
  if [[ -f "$compose" ]] && grep -q 'container_name: goploy-agent' "$compose"; then
    echo worker; return
  fi
  local names
  names="$(docker ps -a --format '{{.Names}}' 2>/dev/null || true)"
  if grep -qx 'goploy-server' <<< "$names"; then echo master; return; fi
  if grep -qx 'goploy-agent' <<< "$names"; then echo worker; return; fi
  echo none
}

# Containers created by deployments (labelled by the agent, or named goploy-app-*).
list_app_containers() {
  {
    docker ps -a --filter 'label=goploy.service.id' --format '{{.Names}}' 2>/dev/null || true
    docker ps -a --filter 'name=^goploy-app-' --format '{{.Names}}' 2>/dev/null || true
  } | awk 'NF' | sort -u
}

# Named volumes mounted by the given containers (only these are ever purged).
list_app_volumes() {
  local c
  for c in "$@"; do
    docker inspect -f '{{range .Mounts}}{{if eq .Type "volume"}}{{.Name}}{{"\n"}}{{end}}{{end}}' "$c" 2>/dev/null || true
  done | awk 'NF' | sort -u
}

confirm_uninstall() {
  [[ "$ASSUME_YES" == "1" || "$DRY_RUN" == "1" ]] && return 0
  local want="uninstall" answer=""
  [[ "$PURGE" == "1" ]] && want="delete all data"
  if ! { : </dev/tty; } 2>/dev/null; then
    echo -e "${RED}[ERROR] No terminal to confirm on. Re-run with --yes to proceed non-interactively.${NC}" >&2
    return 1
  fi
  echo -ne "Type ${BOLD}${want}${NC} to continue: " >/dev/tty
  read -r answer </dev/tty || true
  if [[ "$answer" != "$want" ]]; then
    echo "Aborted. Nothing was changed."
    return 1
  fi
}

goploy_uninstall() {
  local mode
  mode="$(detect_install_mode)"
  if [[ "$mode" == "none" ]]; then
    echo -e "${GREEN}No GoPloy installation found (looked in ${GOPLOY_DIR} and Docker). Nothing to do.${NC}"
    return 0
  fi

  local -a apps=() volumes=() present=()
  local c
  while IFS= read -r c; do [[ -n "$c" ]] && apps+=("$c"); done < <(list_app_containers)
  for c in "${GOPLOY_CONTAINERS[@]}"; do
    docker inspect "$c" >/dev/null 2>&1 && present+=("$c")
  done
  if [[ "$PURGE" == "1" && ${#apps[@]} -gt 0 ]]; then
    while IFS= read -r c; do [[ -n "$c" ]] && volumes+=("$c"); done < <(list_app_volumes "${apps[@]}")
  fi

  echo -e "${BOLD}GoPloy ${mode} uninstall${NC}$([[ "$DRY_RUN" == "1" ]] && echo ' (dry run)')"
  echo "  Will remove:"
  echo "    - GoPloy containers: ${present[*]:-none running}"
  echo "    - Deployed service containers: ${#apps[@]}${apps[*]:+ (${apps[*]})}"
  echo "    - GoPloy images, network goploy-network, generated Traefik routes, ${GOPLOY_DIR}/src and compose file"
  if [[ "$PURGE" == "1" ]]; then
    echo -e "    - ${RED}PURGE:${NC} ${GOPLOY_DIR} (config, secrets$([[ "$mode" == "master" ]] && echo ', database and CA')), ${GOPLOY_TRAEFIK_ROOT} (incl. TLS certs), ${#volumes[@]} service volume(s)${volumes[*]:+ (${volumes[*]})}"
  else
    echo "  Will keep (re-run without --purge restores this node on reinstall):"
    echo "    - ${GOPLOY_DIR}/data and ${GOPLOY_DIR}/.env, TLS certs in ${GOPLOY_TRAEFIK_ROOT}/acme.json, service volumes"
  fi
  if [[ "$mode" == "master" ]]; then
    echo -e "  ${YELLOW}Workers enrolled to this master keep running but can no longer connect.${NC}"
    echo -e "  ${YELLOW}Remove them from the console first (Nodes > Remove node) or run this uninstaller on each worker.${NC}"
    [[ "$PURGE" == "1" ]] && echo -e "  ${YELLOW}Consider a snapshot backup first: the database and CA cannot be recovered after --purge.${NC}"
  fi

  confirm_uninstall || return 1

  echo "Removing deployed service containers..."
  for c in "${apps[@]}"; do
    uninstall_run docker rm -f "$c" >/dev/null || echo -e "${YELLOW}  warning: could not remove ${c}${NC}"
  done

  echo "Stopping GoPloy..."
  if [[ -f "${GOPLOY_DIR}/docker-compose.yml" ]]; then
    uninstall_run docker compose -f "${GOPLOY_DIR}/docker-compose.yml" --project-directory "${GOPLOY_DIR}" down --remove-orphans || true
  fi
  for c in "${present[@]}"; do
    uninstall_run docker rm -f "$c" >/dev/null 2>&1 || true
  done
  uninstall_run docker network rm goploy-network >/dev/null 2>&1 || true
  for c in goploy-server goploy-console goploy-agent; do
    uninstall_run docker rmi -f "${c}:local" >/dev/null 2>&1 || true
  done

  # Derived state: routes point at containers that no longer exist.
  if [[ -d "${GOPLOY_TRAEFIK_ROOT}/dynamic" ]]; then
    uninstall_run find "${GOPLOY_TRAEFIK_ROOT}/dynamic" -mindepth 1 -delete
  fi
  uninstall_run rm -f -- "${GOPLOY_TRAEFIK_ROOT}/goploy.yml"

  if [[ "$PURGE" == "1" ]]; then
    for c in "${volumes[@]}"; do
      uninstall_run docker volume rm -f "$c" >/dev/null 2>&1 || echo -e "${YELLOW}  warning: could not remove volume ${c}${NC}"
    done
    safe_rm_dir "$GOPLOY_TRAEFIK_ROOT"
    safe_rm_dir "$GOPLOY_DIR"
    [[ "$DRY_RUN" == "1" ]] || rmdir /etc/goploy 2>/dev/null || true
  else
    safe_rm_dir "${GOPLOY_DIR}/src"
    uninstall_run rm -f -- "${GOPLOY_DIR}/docker-compose.yml"
  fi

  if [[ "$mode" == "master" ]] && grep -qs "$GOPLOY_CLI_MARK" "$GOPLOY_CLI_PATH" 2>/dev/null; then
    uninstall_run rm -f -- "$GOPLOY_CLI_PATH"
  fi

  echo -e "${GREEN}${BOLD}✓ GoPloy ${mode} uninstalled.${NC}"
  if [[ "$mode" == "worker" ]]; then
    echo "The node still appears offline in the console; remove it there (Nodes > Remove node)."
  fi
  [[ "$PURGE" == "1" ]] || echo "Data kept in ${GOPLOY_DIR}. Re-run the installer to bring this node back, or add --purge to delete it."
}

if [[ "${GOPLOY_INSTALLER_LIB_ONLY:-0}" == "1" ]]; then
  return 0 2>/dev/null || exit 0
fi

GOPLOY_REPO="${GOPLOY_REPO:-https://github.com/ptkrisnaanggara/goploy.git}"
GOPLOY_BRANCH="${GOPLOY_BRANCH:-main}"
GOPLOY_DIR="${GOPLOY_DIR:-/opt/goploy}"
IS_AGENT=0
if [[ "${GOPLOY_MODE:-}" == "agent" || "${0:-}" =~ agent ]]; then
  IS_AGENT=1
fi
AGENT_TOKEN="${GOPLOY_AGENT_TOKEN:-${GOPLOY_ENROLLMENT_TOKEN:-${GOPLOY_TOKEN:-}}}"
CA_FINGERPRINT="${GOPLOY_CA_FINGERPRINT:-}"
MASTER_URL="${GOPLOY_MASTER_URL:-${GOPLOY_SERVER_URL:-${GOPLOY_MASTER:-}}}"
ADMIN_EMAIL="${GOPLOY_EMAIL:-}"
ADMIN_PASSWORD="${GOPLOY_PASSWORD:-}"
ACME_EMAIL="${GOPLOY_ACME_EMAIL:-}"
GOPLOY_CONSOLE_BIND="${GOPLOY_CONSOLE_BIND:-127.0.0.1:3000}"
GOPLOY_HTTP_BIND="${GOPLOY_HTTP_BIND:-127.0.0.1:8080}"
GOPLOY_GRPC_BIND="${GOPLOY_GRPC_BIND:-127.0.0.1:50051}"
EXPOSE_GRPC=0
SKIP_PORT_CHECK="${GOPLOY_SKIP_PORT_CHECK:-0}"
NO_TRAEFIK="${GOPLOY_NO_TRAEFIK:-0}"
ENABLE_TRAEFIK=0
REQUESTED_CHANNEL="${GOPLOY_CHANNEL:-}"
GOPLOY_VERSION_TAG="${GOPLOY_VERSION:-}"

# Parse command line flags
while [[ $# -gt 0 ]]; do
  case "$1" in
    --agent|-a)
      IS_AGENT=1
      shift
      ;;
    --token|-t)
      AGENT_TOKEN="$2"
      shift 2
      ;;
    --ca-fingerprint)
      CA_FINGERPRINT="$2"
      shift 2
      ;;
    --master|-m)
      MASTER_URL="$2"
      shift 2
      ;;
    --branch|-b)
      GOPLOY_BRANCH="$2"
      REQUESTED_CHANNEL=nightly
      shift 2
      ;;
    --nightly)
      REQUESTED_CHANNEL=nightly
      shift
      ;;
    --version)
      GOPLOY_VERSION_TAG="$2"
      shift 2
      ;;
    --repo|-r)
      GOPLOY_REPO="$2"
      shift 2
      ;;
    --dir|-d)
      GOPLOY_DIR="$2"
      shift 2
      ;;
    --email|-e)
      ADMIN_EMAIL="$2"
      shift 2
      ;;
    --password|-p)
      ADMIN_PASSWORD="$2"
      shift 2
      ;;
    --expose-grpc)
      EXPOSE_GRPC=1
      GOPLOY_GRPC_BIND="0.0.0.0:50051"
      shift
      ;;
    --acme-email)
      ACME_EMAIL="$2"
      shift 2
      ;;
    --skip-port-check)
      SKIP_PORT_CHECK=1
      shift
      ;;
    --no-traefik)
      NO_TRAEFIK=1
      shift
      ;;
    --enable-traefik)
      ENABLE_TRAEFIK=1
      IS_AGENT=1
      shift
      ;;
    --uninstall)
      UNINSTALL=1
      shift
      ;;
    --purge)
      PURGE=1
      shift
      ;;
    --yes|-y)
      ASSUME_YES=1
      shift
      ;;
    --dry-run)
      DRY_RUN=1
      shift
      ;;
    *)
      shift
      ;;
  esac
done

if [[ "$UNINSTALL" == "1" ]]; then
  if [[ $EUID -ne 0 && "$DRY_RUN" != "1" ]]; then
    echo -e "${RED}[ERROR] The uninstaller must be run as root (or via sudo).${NC}" >&2
    exit 1
  fi
  command -v docker &>/dev/null || { echo -e "${RED}[ERROR] Docker is not installed; nothing to uninstall.${NC}" >&2; exit 1; }
  goploy_uninstall
  exit $?
fi

if [[ "$NO_TRAEFIK" == "1" && $IS_AGENT -ne 1 ]]; then
  echo -e "${RED}[ERROR] --no-traefik is only for worker nodes (--agent). The master always runs Traefik.${NC}" >&2
  exit 1
fi
if [[ "$NO_TRAEFIK" == "1" && "$ENABLE_TRAEFIK" == "1" ]]; then
  echo -e "${RED}[ERROR] --no-traefik and --enable-traefik cannot be used together.${NC}" >&2
  exit 1
fi

# Resolve the channel. A node keeps the channel it was installed with: asking for the
# other one is refused, because switching needs the schema checks the installer cannot do.
if [[ -n "$REQUESTED_CHANNEL" && "$REQUESTED_CHANNEL" != "stable" && "$REQUESTED_CHANNEL" != "nightly" ]]; then
  echo -e "${RED}[ERROR] GOPLOY_CHANNEL must be stable or nightly, not '${REQUESTED_CHANNEL}'.${NC}" >&2
  exit 1
fi
if [[ -n "$GOPLOY_VERSION_TAG" ]]; then
  if [[ "$REQUESTED_CHANNEL" == "nightly" ]]; then
    echo -e "${RED}[ERROR] --version pins a stable release; it cannot be combined with --nightly or --branch.${NC}" >&2
    exit 1
  fi
  if ! valid_version_tag "$GOPLOY_VERSION_TAG"; then
    echo -e "${RED}[ERROR] --version must look like v1.2.3, not '${GOPLOY_VERSION_TAG}'.${NC}" >&2
    exit 1
  fi
  REQUESTED_CHANNEL=stable
fi
RECORDED_CHANNEL="$(recorded_channel "$GOPLOY_DIR")"
if [[ -n "$REQUESTED_CHANNEL" && -n "$RECORDED_CHANNEL" && "$REQUESTED_CHANNEL" != "$RECORDED_CHANNEL" ]]; then
  echo -e "${RED}[ERROR] ${GOPLOY_DIR} runs the ${RECORDED_CHANNEL} channel; this installer will not switch it to ${REQUESTED_CHANNEL}.${NC}" >&2
  echo "To move the cluster to the other channel, open Settings, then Update GoPloy Platform Core, in the console: it takes a snapshot, checks that the other channel can read this cluster's data, and moves every node together." >&2
  echo "To start over on the other channel instead, uninstall with --purge (this deletes the data)." >&2
  exit 1
fi
if [[ -n "$REQUESTED_CHANNEL" ]]; then
  CHANNEL="$REQUESTED_CHANNEL"
elif [[ -n "$RECORDED_CHANNEL" ]]; then
  CHANNEL="$RECORDED_CHANNEL"
elif [[ -f "./server/Dockerfile" && -f "./console/Dockerfile" ]]; then
  CHANNEL=nightly
else
  CHANNEL=stable
fi
# A stable reinstall stays on the release it runs unless told otherwise.
if [[ "$CHANNEL" == "stable" && -z "$GOPLOY_VERSION_TAG" && -f "${GOPLOY_DIR}/channel" && "$RECORDED_CHANNEL" == "stable" ]]; then
  GOPLOY_VERSION_TAG="$(sed -n 's/^version=//p' "${GOPLOY_DIR}/channel" | head -n 1)"
fi

CONSOLE_BIND="$(normalize_bind_spec "$GOPLOY_CONSOLE_BIND" 3000)"
HTTP_BIND="$(normalize_bind_spec "$GOPLOY_HTTP_BIND" 8080)"
GRPC_BIND="$(normalize_bind_spec "$GOPLOY_GRPC_BIND" 50051)"
CONSOLE_PORT="$(extract_bind_port "$CONSOLE_BIND" 3000)"
HTTP_PORT="$(extract_bind_port "$HTTP_BIND" 8080)"
GRPC_PORT="$(extract_bind_port "$GRPC_BIND" 50051)"

echo -e "${BLUE}${BOLD}"
cat << 'LOGO'
  ____       ____  _
 / ___| ___ |  _ \| | ___  _   _
| |  _ / _ \| |_) | |/ _ \| | | |
| |_| | (_) |  __/| | (_) | |_| |
 \____|\___/|_|   |_|\___/ \__, |
                           |___/
LOGO
echo -e "${NC}"
if [[ "$CHANNEL" == "stable" ]]; then
  echo -e "${BOLD}GoPloy PaaS Installer (stable release images)${NC}"
  echo "Channel: stable | Target Directory: ${GOPLOY_DIR}"
else
  echo -e "${BOLD}GoPloy PaaS Installer (nightly, source clone & local build)${NC}"
  echo "Channel: nightly | Branch: ${GOPLOY_BRANCH} | Target Directory: ${GOPLOY_DIR}"
fi
echo "--------------------------------------------------"

# 1. Root & OS Verification
if [[ $EUID -ne 0 ]]; then
  echo -e "${RED}[ERROR] This installer must be run as root (or via sudo).${NC}"
  exit 1
fi

OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
ARCH="$(uname -m)"

case "$ARCH" in
  x86_64) ARCH="amd64" ;;
  aarch64|arm64) ARCH="arm64" ;;
  *)
    echo -e "${RED}[ERROR] Unsupported architecture: $ARCH${NC}"
    exit 1
    ;;
esac

echo -e "${GREEN}✓ Host detected:${NC} OS=$OS, Arch=$ARCH"

# 1a. Enable Traefik on an existing worker (no enrollment token needed: the agent keeps its identity).
if [[ "$ENABLE_TRAEFIK" == "1" ]]; then
  command -v docker &>/dev/null || { echo -e "${RED}[ERROR] Docker is not installed.${NC}" >&2; exit 1; }
  WORKER_COMPOSE="${GOPLOY_DIR}/docker-compose.yml"
  if ! grep -qs 'container_name: goploy-agent' "$WORKER_COMPOSE"; then
    echo -e "${RED}[ERROR] No worker install found in ${GOPLOY_DIR}. Install the worker first (with --no-traefik if ports 80/443 are taken).${NC}" >&2
    exit 1
  fi
  if grep -q 'container_name: goploy-traefik' "$WORKER_COMPOSE"; then
    echo -e "${GREEN}Traefik is already part of this worker.${NC}"
    exit 0
  fi
  if [[ "$SKIP_PORT_CHECK" != "1" ]]; then
    preflight_port_check 80 443 || exit 1
  fi
  add_traefik_to_compose "$WORKER_COMPOSE"
  docker network inspect goploy-network >/dev/null 2>&1 || docker network create --driver bridge goploy-network
  (cd "${GOPLOY_DIR}" && docker compose up -d)
  if ! verify_traefik_running; then
    echo -e "${YELLOW}Free ports 80/443 and run this command again. The agent stays connected meanwhile.${NC}" >&2
    exit 1
  fi
  echo -e "${GREEN}${BOLD}✓ Traefik enabled on this worker.${NC} The node reports ingress as active within a few seconds."
  exit 0
fi

# 1b. Early Port Preflight Check (before installing/building/starting containers)
if [[ "$SKIP_PORT_CHECK" != "1" && "$NO_TRAEFIK" != "1" ]]; then
  if [[ $IS_AGENT -eq 1 ]]; then
    preflight_port_check 80 443 || exit 1
  else
    preflight_port_check 80 443 "$CONSOLE_PORT" "$HTTP_PORT" "$GRPC_PORT" || exit 1
  fi
  echo -e "${GREEN}✓ Port preflight check passed.${NC}"
fi

# 2. Git Check & Auto-Installation (nightly builds from a clone; stable only pulls images)
if [[ "$CHANNEL" == "stable" ]]; then
  command -v curl &> /dev/null || { echo -e "${RED}[ERROR] curl is required to find the latest release. Install it, or pass --version vX.Y.Z.${NC}"; exit 1; }
elif ! command -v git &> /dev/null; then
  echo -e "${YELLOW}Git not found. Installing git...${NC}"
  if command -v apt-get &> /dev/null; then
    apt-get update -qq && apt-get install -y -qq git
  elif command -v yum &> /dev/null; then
    yum install -y git
  elif command -v dnf &> /dev/null; then
    dnf install -y git
  elif command -v pacman &> /dev/null; then
    pacman -Sy --noconfirm git
  elif command -v apk &> /dev/null; then
    apk add --no-cache git
  else
    echo -e "${RED}[ERROR] Please install git manually on your system.${NC}"
    exit 1
  fi
  echo -e "${GREEN}✓ Git installed successfully.${NC}"
else
  echo -e "${GREEN}✓ Git is already installed.${NC}"
fi

# 3. Docker Check & Auto-Installation
if ! command -v docker &> /dev/null; then
  echo -e "${YELLOW}Docker not found. Installing Docker engine...${NC}"
  curl -fsSL https://get.docker.com | sh
  if command -v systemctl &> /dev/null; then
    systemctl enable --now docker
  fi
  echo -e "${GREEN}✓ Docker engine installed successfully.${NC}"
else
  echo -e "${GREEN}✓ Docker engine is already installed.${NC}"
fi

# Ensure docker compose plugin is available
if ! docker compose version &> /dev/null; then
  echo -e "${RED}[ERROR] Docker Compose v2 plugin is required.${NC}"
  exit 1
fi
echo -e "${GREEN}✓ Docker Compose v2 verified.${NC}"

# 4. Detect Host IPs (Public & Private)
detect_public_ip() {
  local ip=""
  if [[ -n "${GOPLOY_PUBLIC_IP:-}" ]]; then
    echo "$GOPLOY_PUBLIC_IP"
    return
  fi
  ip=$(curl -s -4 --connect-timeout 2 https://ifconfig.co 2>/dev/null) || true
  if [[ -z "$ip" ]]; then
    ip=$(curl -s -4 --connect-timeout 2 https://api.ipify.org 2>/dev/null) || true
  fi
  if [[ -z "$ip" ]]; then
    ip=$(curl -s -4 --connect-timeout 2 https://icanhazip.com 2>/dev/null) || true
  fi
  if [[ -z "$ip" ]]; then
    ip=$(hostname -I 2>/dev/null | awk '{print $1}') || true
  fi
  if [[ -z "$ip" ]]; then
    ip="127.0.0.1"
  fi
  echo "$ip" | tr -d '\n '
}

detect_private_ip() {
  local ip=""
  if [[ -n "${GOPLOY_PRIVATE_IP:-}" ]]; then
    echo "$GOPLOY_PRIVATE_IP"
    return
  fi
  ip=$(ip -4 route get 1.1.1.1 2>/dev/null | awk '{for(i=1;i<=NF;i++) if($i=="src") print $(i+1)}') || true
  if [[ -z "$ip" ]]; then
    ip=$(ip -4 route show default 2>/dev/null | awk '{for(i=1;i<=NF;i++) if($i=="src") print $(i+1)}') || true
  fi
  if [[ -z "$ip" ]]; then
    for cand in $(hostname -I 2>/dev/null); do
      if [[ ! "$cand" =~ ^127\. ]] && [[ ! "$cand" =~ ^172\.(1[6-9]|2[0-9]|3[0-1])\. ]] && [[ ! "$cand" =~ ^10\.0\.0\. ]]; then
        ip="$cand"
        break
      fi
    done
  fi
  if [[ -z "$ip" ]]; then
    ip="127.0.0.1"
  fi
  echo "$ip" | tr -d '\n '
}

PUBLIC_IP="$(detect_public_ip)"
PRIVATE_IP="$(detect_private_ip)"

# Cryptographically Secure Random String Generator
generate_random_secret() {
  local len="${1:-32}"
  if command -v openssl &>/dev/null; then
    openssl rand -base64 48 | tr -dc 'a-zA-Z0-9' | head -c "$len"
  else
    head -c 64 /dev/urandom | base64 | tr -dc 'a-zA-Z0-9' | head -c "$len"
  fi
}

# Interactive Helpers
# True when a terminal can really be opened. [[ -c /dev/tty ]] is true without one (curl | bash
# from cron, CI or ssh without -t), and opening it then fails.
have_tty() { { : </dev/tty; } 2>/dev/null; }

prompt_input() {
  local prompt_text="$1"
  local default_val="$2"
  local var_name="$3"
  local input=""

  if have_tty; then
    echo -en "${BOLD}${prompt_text} [${default_val}]: ${NC}" > /dev/tty
    read -r input < /dev/tty || true
  fi

  if [[ -z "$input" ]]; then
    input="$default_val"
  fi
  eval "$var_name=\"$input\""
}

prompt_secret() {
  local prompt_text="$1"
  local default_val="$2"
  local var_name="$3"
  local input=""

  if have_tty; then
    echo -en "${BOLD}${prompt_text}: ${NC}" > /dev/tty
    read -rs input < /dev/tty || true
    echo "" > /dev/tty
  fi

  if [[ -z "$input" ]]; then
    input="$default_val"
  fi
  eval "$var_name=\"$input\""
}

# 5. Setup Source Code Directory (Clone or Reuse Existing Working Directory)
mkdir -p "${GOPLOY_DIR}/data"
mkdir -p /etc/goploy/traefik/dynamic

GOPLOY_SRC_DIR=""
if [[ "$CHANNEL" == "stable" ]]; then
  if [[ -z "$GOPLOY_VERSION_TAG" ]]; then
    GOPLOY_VERSION_TAG="$(curl -fsSL --max-time 20 "$GOPLOY_RELEASES_API" | first_release_tag || true)"
  fi
  if ! valid_version_tag "$GOPLOY_VERSION_TAG"; then
    echo -e "${RED}[ERROR] Could not find the latest release (GitHub unreachable or rate limited).${NC}" >&2
    echo "Pin one with --version vX.Y.Z, or install the nightly channel from source with --nightly." >&2
    exit 1
  fi
  echo -e "${GREEN}✓ Stable release:${NC} ${GOPLOY_VERSION_TAG}"
elif [[ -f "./server/Dockerfile" ]] && [[ -f "./console/Dockerfile" ]]; then
  GOPLOY_SRC_DIR="$(pwd)"
  echo -e "${GREEN}✓ Using existing local repository directory:${NC} ${GOPLOY_SRC_DIR}"
else
  GOPLOY_SRC_DIR="${GOPLOY_DIR}/src"
  if [[ ! -d "${GOPLOY_SRC_DIR}/.git" ]]; then
    echo -e "${YELLOW}Cloning GoPloy repository (${GOPLOY_REPO} @ ${GOPLOY_BRANCH})...${NC}"
    mkdir -p "${GOPLOY_DIR}"
    git clone --depth 1 -b "${GOPLOY_BRANCH}" "${GOPLOY_REPO}" "${GOPLOY_SRC_DIR}"
  else
    echo -e "${YELLOW}Updating repository source code in ${GOPLOY_SRC_DIR}...${NC}"
    (cd "${GOPLOY_SRC_DIR}" && git fetch origin "${GOPLOY_BRANCH}" && git reset --hard "origin/${GOPLOY_BRANCH}")
  fi
fi

# A re-run keeps a working Let's Encrypt contact that is already in traefik.yml.
if [[ -z "$ACME_EMAIL" && -f /etc/goploy/traefik/traefik.yml ]]; then
  ACME_EMAIL="$(sed -n 's/^      email: *"\{0,1\}\([^"]*\)"\{0,1\} *$/\1/p' /etc/goploy/traefik/traefik.yml | head -n1)"
  acme_email_ok "$ACME_EMAIL" || ACME_EMAIL=""
fi

# Write Traefik baseline config
cat << 'EOF' > /etc/goploy/traefik/traefik.yml
global:
  checkNewVersion: false
  sendAnonymousUsage: false

accessLog:
  format: json

api:
  dashboard: false

providers:
  docker:
    exposedByDefault: false
    network: goploy-network
    watch: true
  file:
    directory: /etc/traefik/dynamic
    watch: true

entryPoints:
  web:
    address: ":80"
  websecure:
    address: ":443"
  # Traffic other GoPloy nodes forward over the WireGuard mesh (wg-goploy). The agent's firewall
  # rule drops connections to this port that do not come in over the mesh.
  mesh:
    address: ":8088"

certificatesResolvers:
  letsencrypt:
    acme:
      storage: "/acme.json"
      httpChallenge:
        entryPoint: web
EOF

touch /etc/goploy/traefik/acme.json
chmod 600 /etc/goploy/traefik/acme.json

if [[ -n "$ACME_EMAIL" ]] && ! acme_email_ok "$ACME_EMAIL"; then
  echo -e "${RED}[ERROR] --acme-email ${ACME_EMAIL} has no public domain; Let's Encrypt would refuse it and issue no certificate.${NC}" >&2
  exit 1
fi
set_traefik_acme_email "$ACME_EMAIL"

# Create docker network if not exists
docker network inspect goploy-network >/dev/null 2>&1 || docker network create --driver bridge goploy-network

# ==============================================================================
# MODE: WORKER AGENT
# ==============================================================================
if [[ $IS_AGENT -eq 1 ]]; then
  echo -e "\n${BOLD}=== Configure GoPloy Worker Node ===${NC}\n"

  NODE_NAME="${GOPLOY_NODE_NAME:-$(hostname)}"
  NODE_IP="${GOPLOY_PUBLIC_IP:-$PUBLIC_IP}"
  NODE_PRIVATE_IP="${GOPLOY_PRIVATE_IP:-$PRIVATE_IP}"

  if [[ -z "$MASTER_URL" ]] && ! have_tty; then
    echo -e "${RED}[ERROR] No terminal to ask for the master address. Pass --master <MASTER_IP:50051>, or copy the full install command from the console (Nodes > Add node).${NC}" >&2
    exit 1
  fi
  if [[ -z "$MASTER_URL" ]]; then
    prompt_input "Enter Master gRPC URL (<master-ip>:50051)" "${PUBLIC_IP}:50051" MASTER_URL
  fi

  if [[ -z "$AGENT_TOKEN" ]]; then
    prompt_secret "Enter Enrollment Token from Master Server" "" AGENT_TOKEN
    if [[ -z "$AGENT_TOKEN" ]]; then
      echo -e "${RED}[ERROR] Enrollment Token is required for worker node: pass --token <TOKEN> (or set GOPLOY_AGENT_TOKEN) when there is no terminal to ask on.${NC}"
      exit 1
    fi
  fi

  if [[ -z "$CA_FINGERPRINT" ]]; then
    echo -e "${RED}[ERROR] --ca-fingerprint is required: copy the full install command from the console (Nodes > Add node).${NC}"
    exit 1
  fi

  if [[ -z "${GOPLOY_PUBLIC_IP:-}" ]]; then
    prompt_input "Enter Node Public IP" "$NODE_IP" NODE_IP
  fi

  if [[ -z "${GOPLOY_PRIVATE_IP:-}" ]]; then
    prompt_input "Enter Node Private IP" "$NODE_PRIVATE_IP" NODE_PRIVATE_IP
  fi

  # Save worker configuration
  cat << EOF > "${GOPLOY_DIR}/.env"
GOPLOY_MASTER_URL=${MASTER_URL}
GOPLOY_AGENT_TOKEN=${AGENT_TOKEN}
GOPLOY_CA_FINGERPRINT=${CA_FINGERPRINT}
GOPLOY_NODE_NAME=${NODE_NAME}
GOPLOY_PUBLIC_IP=${NODE_IP}
GOPLOY_PRIVATE_IP=${NODE_PRIVATE_IP}
GOPLOY_ACME_EMAIL=${ACME_EMAIL}
EOF
  chmod 600 "${GOPLOY_DIR}/.env"

  write_agent_compose "${GOPLOY_DIR}/docker-compose.yml"

  fetch_goploy_images agent

  echo -e "\n${YELLOW}Starting GoPloy Worker Agent...${NC}"
  (cd "${GOPLOY_DIR}" && docker compose up -d)

  if [[ "$NO_TRAEFIK" != "1" ]] && ! verify_traefik_running; then
    echo -e "${RED}${BOLD}GoPloy Worker Agent is running, but Traefik failed to start, so this node cannot route domains or HTTPS.${NC}" >&2
    echo -e "Usually ports 80/443 are taken. Free them and run: ${BOLD}install.sh --enable-traefik${NC}, or reinstall the worker with ${BOLD}--no-traefik${NC}." >&2
    exit 1
  fi

  echo -e "\n--------------------------------------------------"
  echo -e "${GREEN}${BOLD}✓ GoPloy Worker Agent installed successfully!${NC}"
  echo -e "--------------------------------------------------"
  echo -e "Node Name        : ${BOLD}${NODE_NAME}${NC}"
  echo -e "Connected to     : ${BOLD}${MASTER_URL}${NC}"
  echo -e "Working Dir      : ${BOLD}${GOPLOY_DIR}${NC}"
  echo -e "--------------------------------------------------"
  echo -e "Service Control (Docker Compose):"
  echo -e "  Status : ${BOLD}cd ${GOPLOY_DIR} && docker compose ps${NC}"
  echo -e "  Logs   : ${BOLD}cd ${GOPLOY_DIR} && docker compose logs -f${NC}"
  if [[ "$NO_TRAEFIK" == "1" ]]; then
    echo -e "${YELLOW}${BOLD}Ingress is OFF on this node (--no-traefik).${NC}"
    echo -e "${YELLOW}Domains and HTTPS are NOT routed to services on this node yet.${NC}"
    echo -e "To turn it on after the other proxy released ports 80/443 (the node is not enrolled again):"
    if [[ -n "$GOPLOY_SRC_DIR" ]]; then
      echo -e "  ${BOLD}sudo GOPLOY_DIR=${GOPLOY_DIR} bash ${GOPLOY_SRC_DIR}/install.sh --enable-traefik${NC}"
    else
      echo -e "  ${BOLD}curl -fsSL https://raw.githubusercontent.com/ptkrisnaanggara/goploy/main/install.sh | sudo GOPLOY_DIR=${GOPLOY_DIR} bash -s -- --enable-traefik${NC}"
    fi
  fi
  echo -e "--------------------------------------------------"
  exit 0
fi

# ==============================================================================
# MODE: MASTER SERVER
# ==============================================================================
echo -e "\n${BOLD}=== Configure GoPloy Master Server ===${NC}\n"

# Security Hardening: Generate Strong Default Secrets
# A kept data dir is encrypted with the old secret (database secrets, CA key): reuse it on reinstall.
EXISTING_AUTH_SECRET=""
if [[ -f "${GOPLOY_DIR}/.env" ]]; then
  EXISTING_AUTH_SECRET="$(grep -m1 '^GOPLOY_AUTH_SECRET=' "${GOPLOY_DIR}/.env" | cut -d= -f2- || true)"
fi
AUTH_SECRET="${GOPLOY_AUTH_SECRET:-${EXISTING_AUTH_SECRET:-$(generate_random_secret 32)}}"
DEFAULT_ADMIN_PASS="$(generate_random_secret 16)"

SERVER_IP="${GOPLOY_PUBLIC_IP:-$PUBLIC_IP}"
SERVER_PRIVATE_IP="${GOPLOY_PRIVATE_IP:-$PRIVATE_IP}"

if [[ -z "$ADMIN_EMAIL" ]]; then
  prompt_input "Enter Admin Email" "admin@goploy.local" ADMIN_EMAIL
fi

if [[ -z "$ADMIN_PASSWORD" ]]; then
  prompt_secret "Enter Admin Password (Press Enter to use secure random password)" "$DEFAULT_ADMIN_PASS" ADMIN_PASSWORD
fi

if [[ -z "$ACME_EMAIL" ]]; then
  if acme_email_ok "$ADMIN_EMAIL"; then
    ACME_EMAIL="$ADMIN_EMAIL"
  else
    echo -e "${YELLOW}[WARN] Admin email ${ADMIN_EMAIL} has no public domain, so it is not sent to Let's Encrypt. Certificates are still issued, without expiry contact. Pass --acme-email to set one.${NC}"
  fi
fi
set_traefik_acme_email "$ACME_EMAIL"

if [[ -z "${GOPLOY_PUBLIC_IP:-}" ]]; then
  prompt_input "Enter Server Public IP" "$SERVER_IP" SERVER_IP
fi

if [[ -z "${GOPLOY_PRIVATE_IP:-}" ]]; then
  prompt_input "Enter Server Private IP" "$SERVER_PRIVATE_IP" SERVER_PRIVATE_IP
fi

# A re-run keeps the console domain the server already set; read it before the file is rewritten.
EXISTING_CONSOLE_DOMAIN=""
if [[ -f /etc/goploy/traefik/goploy.yml ]]; then
  EXISTING_CONSOLE_DOMAIN="$(grep -o -m1 'Host(`[^`]*`)' /etc/goploy/traefik/goploy.yml | sed 's/^Host(`//; s/`)$//' || true)"
fi

# Write dynamic GoPloy Console routing config for Traefik
cat << 'EOF' > /etc/goploy/traefik/goploy.yml
http:
  routers:
    goploy-console-secure:
      rule: "PathPrefix(`/`)"
      entryPoints:
        - websecure
      priority: 1
      tls:
        certResolver: letsencrypt
      service: goploy-console

    goploy-console:
      rule: "PathPrefix(`/`)"
      entryPoints:
        - web
      priority: 1
      service: goploy-console

  services:
    goploy-console:
      loadBalancer:
        servers:
          - url: "http://goploy-console:3000"
EOF

# Save credentials & environment variables to .env with 600 permissions
cat << EOF > "${GOPLOY_DIR}/.env"
GOPLOY_AUTH_SECRET=${AUTH_SECRET}
GOPLOY_INITIAL_ADMIN_EMAIL=${ADMIN_EMAIL}
GOPLOY_INITIAL_ADMIN_PASSWORD=${ADMIN_PASSWORD}
GOPLOY_PUBLIC_IP=${SERVER_IP}
GOPLOY_PRIVATE_IP=${SERVER_PRIVATE_IP}
GOPLOY_CONSOLE_BIND=${CONSOLE_BIND}
GOPLOY_HTTP_BIND=${HTTP_BIND}
GOPLOY_GRPC_BIND=${GRPC_BIND}
EOF
chmod 600 "${GOPLOY_DIR}/.env"

if [[ $EXPOSE_GRPC -eq 1 || "${GRPC_BIND}" == 0.0.0.0:* ]]; then
  echo -e "${YELLOW}[WARN] gRPC port (${GRPC_BIND}) is exposed publicly for worker node enrollment. Restrict TCP port ${GRPC_PORT} via firewall (UFW / Security Group) to trusted worker IPs.${NC}"
fi

cat << EOF > "${GOPLOY_DIR}/docker-compose.yml"
services:
  server:
$(goploy_image_lines server server/Dockerfile "${GOPLOY_SRC_DIR:-}")
    container_name: goploy-server
    restart: unless-stopped
    ports:
      - "${GRPC_BIND}:50051"
      - "${HTTP_BIND}:8080"
    volumes:
      - ./data/sqlite:/data
      - ./data/bootstrap:/bootstrap
      - /etc/goploy/traefik:/etc/goploy/traefik
    environment:
      - GOPLOY_HTTP_PORT=8080
      - GOPLOY_GRPC_PORT=50051
      - GOPLOY_DB_PATH=/data/goploy.db
      - GOPLOY_AUTH_SECRET=${AUTH_SECRET}
      - GOPLOY_INITIAL_ADMIN_EMAIL=${ADMIN_EMAIL}
      - GOPLOY_INITIAL_ADMIN_PASSWORD=${ADMIN_PASSWORD}
      - GOPLOY_NODE_NAME=goploy-master-01
      - GOPLOY_BOOTSTRAP_DIR=/bootstrap
    networks:
      - goploy-network

  console:
$(goploy_image_lines console Dockerfile "${GOPLOY_SRC_DIR:-}/console")
    container_name: goploy-console
    restart: unless-stopped
    ports:
      - "${CONSOLE_BIND}:3000"
    environment:
      - GOPLOY_SERVER_URL=http://goploy-server:8080
    depends_on:
      - server
    networks:
      - goploy-network

  traefik:
    image: traefik:v3.8.3
    container_name: goploy-traefik
    restart: unless-stopped
    ports:
      - "80:80"
      - "443:443"
      # Traffic other nodes forward over the WireGuard mesh; the agent drops it from anywhere else.
      - "8088:8088"
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock:ro
      - /etc/goploy/traefik/traefik.yml:/etc/traefik/traefik.yml:ro
      - /etc/goploy/traefik/goploy.yml:/etc/traefik/dynamic/goploy.yml:ro
      - /etc/goploy/traefik/dynamic:/etc/traefik/dynamic
      - /etc/goploy/traefik/acme.json:/acme.json
    environment:
      - GOPLOY_ACME_EMAIL=${ACME_EMAIL}
    networks:
      - goploy-network

  agent:
$(goploy_image_lines agent agent/Dockerfile "${GOPLOY_SRC_DIR:-}")
    container_name: goploy-agent
    stop_grace_period: 6m
    restart: unless-stopped
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock
      - /etc/os-release:/etc/os-release:ro
      - /etc/goploy/traefik/dynamic:/etc/goploy/traefik/dynamic
      - ./data/agent:/data
      - ./data/bootstrap:/bootstrap:ro
      - /proc/sysrq-trigger:/host-sysrq-trigger
    environment:
      - GOPLOY_SERVER_ADDR=\${GOPLOY_SERVER_ADDR:-\${GOPLOY_MASTER_URL:-goploy-server:50051}}
      - GOPLOY_MASTER_URL=\${GOPLOY_MASTER_URL:-\${GOPLOY_SERVER_ADDR:-goploy-server:50051}}
      - GOPLOY_BOOTSTRAP_DIR=/bootstrap
      - GOPLOY_NODE_NAME=\${GOPLOY_NODE_NAME:-goploy-master-01}
      - GOPLOY_NODE_ROLE=\${GOPLOY_NODE_ROLE:-leader}
      - GOPLOY_PUBLIC_IP=\${GOPLOY_PUBLIC_IP:-${SERVER_IP}}
      - GOPLOY_IP_ADDRESS=\${GOPLOY_IP_ADDRESS:-\${GOPLOY_PRIVATE_IP:-${SERVER_PRIVATE_IP}}}
      - GOPLOY_STATE_FILE=/data/agent.json
      - GOPLOY_METRICS_INTERVAL=\${GOPLOY_METRICS_INTERVAL:-3s}
      - GOPLOY_TRAEFIK_DYNAMIC_DIR=/etc/goploy/traefik/dynamic
    networks:
      - goploy-network

networks:
  goploy-network:
    external: true
EOF

fetch_goploy_images server console agent

echo -e "\n${YELLOW}Starting GoPloy Master stack...${NC}"
(cd "${GOPLOY_DIR}" && docker compose up -d)

install_goploy_cli || echo -e "${YELLOW}Could not install ${GOPLOY_CLI_PATH}; run: docker exec -it goploy-server /app/goploy-server user reset-password <email>${NC}"

echo -e "\n=================================================="
if [[ "$CHANNEL" == "stable" ]]; then
  echo -e "${GREEN}${BOLD}✓ GoPloy Master ${GOPLOY_VERSION_TAG} Installed Successfully!${NC}"
else
  echo -e "${GREEN}${BOLD}✓ GoPloy Master Installed Successfully from Source (nightly)!${NC}"
fi
echo -e "=================================================="
if [[ -n "$EXISTING_CONSOLE_DOMAIN" ]]; then
  echo -e "Console Dashboard : ${BOLD}https://${EXISTING_CONSOLE_DOMAIN}${NC} (local bind: http://${CONSOLE_BIND})"
else
  echo -e "Console Dashboard : ${BOLD}http://${CONSOLE_BIND}${NC} (bound to this server only)"
fi
echo -e "Admin Email       : ${BOLD}${ADMIN_EMAIL}${NC}"
echo -e "Admin Password    : ${YELLOW}${BOLD}${ADMIN_PASSWORD}${NC}  ${RED}(Save this password!)${NC}"
echo -e "Working Dir       : ${BOLD}${GOPLOY_DIR}${NC}"
echo -e "Credentials File  : ${BOLD}${GOPLOY_DIR}/.env (chmod 600)${NC}"
echo -e "--------------------------------------------------"
echo -e "Reset a password : ${BOLD}goploy user reset-password <email>${NC}"
echo -e "Service Control (Docker Compose):"
echo -e "  Status : ${BOLD}cd ${GOPLOY_DIR} && docker compose ps${NC}"
echo -e "  Logs   : ${BOLD}cd ${GOPLOY_DIR} && docker compose logs -f${NC}"
echo -e "--------------------------------------------------"
if [[ -z "$EXISTING_CONSOLE_DOMAIN" ]]; then
  echo -e "${YELLOW}Open the console:${NC} until it has a domain, ports 80 and 443 answer 404 once the server is up."
  echo -e "  1. From your computer: ${BOLD}ssh -L 3000:${CONSOLE_BIND} <user>@${SERVER_IP}${NC}, then open ${BOLD}http://localhost:3000${NC}"
  echo -e "  2. Point an A record at ${SERVER_IP}, or use ${BOLD}${SERVER_IP//./-}.sslip.io${NC}, and save it in Settings > Domains & gateway > Console domain."
  echo -e "     Traefik then serves the console there over HTTPS."
fi
if [[ -n "$ACME_EMAIL" ]]; then
  echo -e "Let's Encrypt contact : ${BOLD}${ACME_EMAIL}${NC}"
fi
if [[ "${GRPC_BIND}" == 127.0.0.1:* ]]; then
  echo -e "${YELLOW}Note (Multi-Node Workers):${NC} Console (${CONSOLE_BIND}), HTTP API (${HTTP_BIND}), and gRPC (${GRPC_BIND}) are bound to localhost by default."
  echo -e "To enroll remote worker nodes, re-run with ${BOLD}GOPLOY_GRPC_BIND=${SERVER_PRIVATE_IP:-<private-ip>}:50051${NC} (or ${BOLD}--expose-grpc${NC} for all interfaces) and allow TCP ${GRPC_PORT} from the workers in your firewall."
else
  GRPC_JOIN_HOST="${GRPC_BIND%:*}"
  if [[ "$GRPC_JOIN_HOST" == "0.0.0.0" ]]; then
    GRPC_JOIN_HOST="${SERVER_PRIVATE_IP:-$SERVER_IP}"
  fi
  echo -e "Workers join over gRPC at ${BOLD}${GRPC_JOIN_HOST}:${GRPC_PORT}${NC}: use that address for --master in the Add node command."
fi
echo -e "To add a Worker Node, open the console (Nodes > Add node) and run the generated install command on the worker."
echo -e "Agent traffic is mutual TLS; the install command pins this master's CA fingerprint, so serve the console over HTTPS before using it from a public network."
echo -e "=================================================="
