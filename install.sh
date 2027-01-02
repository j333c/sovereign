#!/usr/bin/env bash
# ==============================================================================
# Sovereign Appliance: One-Line Linux Turnkey Host Installer
# Repository: https://github.com/j333c/sovereign
# License: Apache 2.0
# ==============================================================================

set -euo pipefail

# Configuration Defaults
REPO_URL="https://github.com/j333c/sovereign.git"
INSTALL_DIR="${INSTALL_DIR:-/opt/sovereign}"
DATA_DIR="${DATA_DIR:-/data}"
SYSTEMD_UNIT="${SYSTEMD_UNIT:-/etc/systemd/system/sovereign.service}"
NON_INTERACTIVE=false
SKIP_DOCKER=false
UNINSTALL=false
UPGRADE=false
PURGE_DATA=false
DRY_RUN=false
CHANNEL=""

# Styling & Colors (disabled if not terminal or NO_COLOR set)
if [ -t 1 ] && [ -z "${NO_COLOR:-}" ]; then
  BOLD="\033[1m"
  GREEN="\033[0;32m"
  BLUE="\033[0;34m"
  YELLOW="\033[0;33m"
  RED="\033[0;31m"
  CYAN="\033[0;36m"
  RESET="\033[0m"
else
  BOLD=""
  GREEN=""
  BLUE=""
  YELLOW=""
  RED=""
  CYAN=""
  RESET=""
fi

log_info() {
  echo -e "${BLUE}[INFO]${RESET} $1"
}

log_ok() {
  echo -e "${GREEN}[OK]${RESET} $1"
}

log_warn() {
  echo -e "${YELLOW}[WARN]${RESET} $1"
}

log_error() {
  echo -e "${RED}[ERROR]${RESET} $1" >&2
}

prompt_read() {
  local prompt_text="$1"
  local __resultvar="$2"
  local input_val=""

  printf "%s" "$prompt_text"
  if [ -t 0 ]; then
    if ! read -r input_val; then
      echo ""
      log_error "Confirmation input closed (EOF). Aborting."
      exit 1
    fi
  elif [ -n "${BASH_SOURCE[0]:-}" ]; then
    if ! read -r input_val; then
      if (: </dev/tty) 2>/dev/null; then
        if ! read -r input_val </dev/tty; then
          echo ""
          log_error "Confirmation input closed (EOF). Aborting."
          exit 1
        fi
      else
        echo ""
        log_error "Confirmation input closed (EOF). Re-run with -y / --yes for non-interactive mode."
        exit 1
      fi
    fi
  elif (: </dev/tty) 2>/dev/null; then
    if ! read -r input_val </dev/tty; then
      echo ""
      log_error "Confirmation input closed (EOF). Aborting."
      exit 1
    fi
  else
    echo ""
    log_error "No interactive terminal (/dev/tty) available for confirmation prompt. Re-run with -y / --yes."
    exit 1
  fi

  printf -v "$__resultvar" '%s' "$input_val"
}

print_banner() {
  echo -e "${CYAN}${BOLD}"
  echo "  ███████╗ ██████╗ ██╗   ██╗███████╗██████╗ ███████╗██╗ ██████╗ ███╗   ██╗"
  echo "  ██╔════╝██╔═══██╗██║   ██║██╔════╝██╔══██╗██╔════╝██║██╔════╝ ████╗  ██║"
  echo "  ███████╗██║   ██║██║   ██║█████╗  ██████╔╝█████╗  ██║██║  ███╗██╔██╗ ██║"
  echo "  ╚════██║██║   ██║╚██╗ ██╔╝██╔══╝  ██╔══██╗██╔══╝  ██║██║   ██║██║╚██╗██║"
  echo "  ███████║╚██████╔╝ ╚████╔╝ ███████╗██║  ██║███████╗██║╚██████╔╝██║ ╚████║"
  echo "  ╚══════╝ ╚═════╝   ╚═══╝  ╚══════╝╚═╝  ╚═╝╚══════╝╚═╝ ╚═════╝ ╚═╝  ╚═══╝"
  echo -e "${RESET}"
  echo -e "${BOLD}  The 100% Private Self-Hosted Home Appliance${RESET}"
  echo -e "  Repository: ${BLUE}https://github.com/j333c/sovereign${RESET}"
  echo "------------------------------------------------------------------------"
}

parse_args() {
  while [[ $# -gt 0 ]]; do
    case "$1" in
      -y|--yes)
        NON_INTERACTIVE=true
        shift
        ;;
      --no-docker)
        SKIP_DOCKER=true
        shift
        ;;
      --uninstall)
        UNINSTALL=true
        shift
        ;;
      --upgrade)
        UPGRADE=true
        shift
        ;;
      --purge-data)
        PURGE_DATA=true
        shift
        ;;
      --dry-run|--check)
        DRY_RUN=true
        shift
        ;;
      --channel)
        if [[ $# -lt 2 ]]; then
          log_error "Option --channel requires an argument (stable|security-only|preview)"
          exit 1
        fi
        CHANNEL="$2"
        shift 2
        ;;
      --channel=*)
        CHANNEL="${1#*=}"
        shift
        ;;
      -h|--help)
        echo "Usage: curl -fsSL https://raw.githubusercontent.com/j333c/sovereign/main/install.sh | sudo bash -s -- [OPTIONS]"
        echo ""
        echo "Options:"
        echo "  -y, --yes          Proceed without interactive confirmation prompts"
        echo "  --channel <name>   Release channel: stable (default), security-only, or preview"
        echo "  --upgrade          Update Sovereign from https://github.com/j333c/sovereign and rebuild"
        echo "  --uninstall        Uninstall Sovereign and disable the systemd service"
        echo "  --purge-data       With --uninstall, delete persistent /data storage as well"
        echo "  --dry-run, --check Run environment pre-flight validation only without system changes"
        echo "  --no-docker        Skip automated Docker CE and Compose plugin installation"
        echo "  -h, --help         Show this help message"
        exit 0
        ;;
      *)
        log_error "Unknown option: $1"
        exit 1
        ;;
    esac
  done

  # Validate or default release channel (including values loaded from disk on --upgrade)
  if [ -z "$CHANNEL" ] && [ "$UPGRADE" = true ] && [ -f "${DATA_DIR}/state/update_channel" ]; then
    CHANNEL="$(tr -d '[:space:]' < "${DATA_DIR}/state/update_channel")"
    if [ -z "$CHANNEL" ]; then
      log_error "Invalid release channel in '${DATA_DIR}/state/update_channel' (file is empty). Must be one of: stable, security-only, preview."
      exit 1
    fi
  fi

  if [ -z "$CHANNEL" ]; then
    CHANNEL="stable"
  fi

  case "$CHANNEL" in
    stable|security-only|preview)
      ;;
    *)
      log_error "Invalid release channel '$CHANNEL'. Must be one of: stable, security-only, preview."
      exit 1
      ;;
  esac
}

check_root() {
  if [ "$(id -u)" -ne 0 ]; then
    if [ "$DRY_RUN" = true ]; then
      log_warn "Dry run executing without root privileges. Note that actual installation requires root or sudo."
      return 0
    fi
    log_error "This script must be run as root or with sudo privileges."
    echo "Please re-run: curl -fsSL https://raw.githubusercontent.com/j333c/sovereign/main/install.sh | sudo bash"
    exit 1
  fi
}

validate_environment() {
  log_info "Validating host environment and hardware profile..."

  # Architecture verification
  local arch
  arch="$(uname -m)"
  case "$arch" in
    x86_64|amd64)
      log_ok "CPU architecture: $arch (x86_64 supported)"
      ;;
    aarch64|arm64)
      log_ok "CPU architecture: $arch (ARM64 supported)"
      ;;
    *)
      log_error "Unsupported architecture: $arch. Sovereign requires x86_64 or ARM64."
      exit 1
      ;;
  esac

  # OS distribution detection
  local os_release="${OS_RELEASE_FILE:-/etc/os-release}"
  if [ -f "$os_release" ]; then
    # shellcheck source=/dev/null
    . "$os_release"
    log_ok "Operating system: ${NAME:-Linux} ${VERSION_ID:-}"
  else
    log_warn "Could not identify distribution via ${os_release}. Proceeding with generic Linux checks."
  fi

  # Systemd verification
  if [ ! -d /run/systemd/system ]; then
    log_warn "Systemd does not appear to be active as PID 1. Automatic service startup requires systemd."
  else
    log_ok "Systemd init system detected."
  fi

  # SELinux detection
  if command -v selinuxenabled >/dev/null 2>&1 && selinuxenabled; then
    local se_mode="active"
    if command -v getenforce >/dev/null 2>&1; then
      se_mode="$(getenforce 2>/dev/null || echo 'active')"
    fi
    log_info "SELinux: ${se_mode} mode detected. Persistent storage (/data) will be labeled with container_file_t."
  fi

  # RAM verification (target >= 4GB, minimum 2GB)
  if [ -f /proc/meminfo ]; then
    local total_ram_kb
    total_ram_kb="$(awk '/MemTotal/ {print $2}' /proc/meminfo)"
    local total_ram_mb=$((total_ram_kb / 1024))
    if [ "$total_ram_mb" -lt 2000 ]; then
      log_warn "Low memory detected: ${total_ram_mb} MB RAM. Minimum recommended is 4 GB (4096 MB)."
    elif [ "$total_ram_mb" -lt 3800 ]; then
      log_ok "Memory: ${total_ram_mb} MB RAM (Light Tier suitable, 4 GB+ recommended for Local AI)"
    else
      log_ok "Memory: ${total_ram_mb} MB RAM (Meets appliance recommended specifications)"
    fi
  fi

  # Disk space check
  local free_disk_mb
  free_disk_mb="$(df -P -m / | awk 'NR==2 {print $4}')"
  if [ "$free_disk_mb" -lt 10000 ]; then
    log_error "Insufficient root disk space: ${free_disk_mb} MB available. Sovereign requires at least 10 GB (10000 MB) free space."
    exit 1
  elif [ "$free_disk_mb" -lt 20000 ]; then
    log_warn "Disk space: ${free_disk_mb} MB available on root filesystem. 20 GB+ recommended for container caching."
  else
    log_ok "Disk space: ${free_disk_mb} MB available on root filesystem."
  fi
}

install_dependencies() {
  log_info "Ensuring core prerequisite tools (git, curl, tar) are installed..."

  if command -v git >/dev/null 2>&1 && command -v curl >/dev/null 2>&1 && command -v tar >/dev/null 2>&1; then
    log_ok "Core prerequisites already installed."
    return 0
  fi

  if command -v apt-get >/dev/null 2>&1; then
    apt-get update -qq
    apt-get install -y -qq git curl tar ca-certificates
  elif command -v dnf >/dev/null 2>&1; then
    dnf install -y -q git curl tar ca-certificates policycoreutils
  elif command -v pacman >/dev/null 2>&1; then
    pacman -Sy --noconfirm git curl tar ca-certificates
  elif command -v apk >/dev/null 2>&1; then
    apk add --no-cache git curl tar ca-certificates bash
  else
    log_warn "Unknown package manager. Please ensure git, curl, and tar are installed manually."
  fi
}

ensure_docker() {
  if [ "$SKIP_DOCKER" = true ]; then
    log_info "Skipping automated Docker check as requested (--no-docker)."
    return 0
  fi

  if command -v docker >/dev/null 2>&1 && docker compose version >/dev/null 2>&1; then
    local d_ver
    d_ver="$(docker --version 2>/dev/null || echo 'installed')"
    local c_ver
    c_ver="$(docker compose version 2>/dev/null || echo 'installed')"
    log_ok "Docker runtime detected: $d_ver · $c_ver"
    return 0
  fi

  log_info "Docker CE or Compose plugin v2 missing. Installing official Docker runtime..."
  curl -fsSL https://get.docker.com | sh

  # Start and enable Docker
  if command -v systemctl >/dev/null 2>&1; then
    systemctl enable docker
    systemctl start docker
  fi

  # Add calling sudo user to docker group if applicable
  if [ -n "${SUDO_USER:-}" ] && [ "${SUDO_USER}" != "root" ]; then
    usermod -aG docker "${SUDO_USER}" 2>/dev/null || true
    log_info "Added user '${SUDO_USER}' to docker group."
  fi

  log_ok "Docker engine and compose plugin successfully configured."
}

resolve_channel_tag() {
  local channel="$1"
  local repo_dir="$2"
  local target_tag=""

  local all_tags
  all_tags="$(git -C "$repo_dir" tag -l 'v*' 2>/dev/null || true)"
  if [ -z "$all_tags" ]; then
    echo "main"
    return 0
  fi

  case "$channel" in
    stable)
      target_tag="$(echo "$all_tags" | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | sort -V | tail -n1 || true)"
      ;;
    security-only)
      # Match current major.minor patch releases, or fallback to newest stable
      local cur_tag
      cur_tag="$(git -C "$repo_dir" describe --tags --exact-match 2>/dev/null || true)"
      if [[ "$cur_tag" =~ ^v([0-9]+)\.([0-9]+) ]]; then
        local major="${BASH_REMATCH[1]}"
        local minor="${BASH_REMATCH[2]}"
        target_tag="$(echo "$all_tags" | grep -E "^v${major}\.${minor}\.[0-9]+$" | sort -V | tail -n1 || true)"
      fi
      if [ -z "$target_tag" ]; then
        target_tag="$(echo "$all_tags" | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | sort -V | tail -n1 || true)"
      fi
      ;;
    preview)
      target_tag="$(echo "$all_tags" | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+(-rc\.[0-9]+)?$' | sed 's/-/~/g' | sort -V | sed 's/~/-/g' | tail -n1 || true)"
      ;;
    *)
      target_tag=""
      ;;
  esac

  if [ -z "$target_tag" ]; then
    target_tag="main"
  fi

  echo "$target_tag"
}

deploy_sovereign() {
  log_info "Deploying Sovereign appliance to ${INSTALL_DIR} from ${REPO_URL} (channel: ${CHANNEL})..."

  mkdir -p "$(dirname "$INSTALL_DIR")"

  if [ -d "${INSTALL_DIR}/.git" ]; then
    log_info "Existing git repository found at ${INSTALL_DIR}. Fetching upstream updates..."
    git -C "${INSTALL_DIR}" fetch --tags --prune origin
  else
    log_info "Cloning Sovereign repository into ${INSTALL_DIR}..."
    git clone "${REPO_URL}" "${INSTALL_DIR}"
  fi

  local target_ref
  target_ref="$(resolve_channel_tag "$CHANNEL" "$INSTALL_DIR")"
  log_info "Checking out release target '${target_ref}' for channel '${CHANNEL}'..."
  if [ "$target_ref" = "main" ]; then
    git -C "${INSTALL_DIR}" fetch origin main
    git -C "${INSTALL_DIR}" checkout -f main
    git -C "${INSTALL_DIR}" reset --hard origin/main
  else
    git -C "${INSTALL_DIR}" checkout -f "$target_ref"
  fi

  # Initialize structured /data partition hierarchy
  log_info "Initializing structured ${DATA_DIR} hierarchy..."
  mkdir -p "${DATA_DIR}/state/compose"
  mkdir -p "${DATA_DIR}/state/backups"
  mkdir -p "${DATA_DIR}/media/movies"
  mkdir -p "${DATA_DIR}/media/tv"
  mkdir -p "${DATA_DIR}/media/music"
  mkdir -p "${DATA_DIR}/media/audiobooks"
  mkdir -p "${DATA_DIR}/documents"
  mkdir -p "${DATA_DIR}/models"
  mkdir -p "${DATA_DIR}/drop/incoming"
  mkdir -p "${DATA_DIR}/caddy/data"
  mkdir -p "${DATA_DIR}/caddy/config"
  mkdir -p "${DATA_DIR}/redis"

  # Seed /data/state/update_channel for daemon bootstrap initialization
  echo "$CHANNEL" > "${DATA_DIR}/state/update_channel"
  chmod 600 "${DATA_DIR}/state/update_channel" || true
  log_ok "Update channel '${CHANNEL}' persisted to ${DATA_DIR}/state/update_channel."

  # Apply directory-only permissions to avoid exposing SQLite DBs, backups, documents, or TLS keys.
  chmod 755 "${DATA_DIR}" "${DATA_DIR}/media" "${DATA_DIR}/media/movies" "${DATA_DIR}/media/tv" "${DATA_DIR}/media/music" "${DATA_DIR}/media/audiobooks" "${DATA_DIR}/models" "${DATA_DIR}/drop" "${DATA_DIR}/drop/incoming" "${DATA_DIR}/caddy" "${DATA_DIR}/caddy/config" || true
  chmod 750 "${DATA_DIR}/state" "${DATA_DIR}/state/backups" "${DATA_DIR}/documents" "${DATA_DIR}/caddy/data" "${DATA_DIR}/redis" || true

  # Configure SELinux contexts for container volume mounts on RHEL/Fedora
  if command -v selinuxenabled >/dev/null 2>&1 && selinuxenabled; then
    log_info "Applying SELinux container_file_t context to ${DATA_DIR} and ${INSTALL_DIR}..."
    if command -v semanage >/dev/null 2>&1 && command -v restorecon >/dev/null 2>&1; then
      semanage fcontext -a -t container_file_t "${DATA_DIR}(/.*)?" 2>/dev/null || true
      semanage fcontext -a -t container_file_t "${INSTALL_DIR}(/.*)?" 2>/dev/null || true
      restorecon -Rv "${DATA_DIR}" "${INSTALL_DIR}" >/dev/null 2>&1 || true
      log_ok "Permanent SELinux fcontext rules registered and applied."
    elif command -v chcon >/dev/null 2>&1; then
      if chcon -Rt container_file_t "${DATA_DIR}" "${INSTALL_DIR}" 2>/dev/null; then
        log_ok "SELinux container_file_t context applied successfully via chcon."
      else
        log_warn "Failed to apply SELinux context with chcon. Please check filesystem permissions."
      fi
    else
      log_warn "Neither semanage nor chcon found. Install policycoreutils to configure SELinux contexts."
    fi
  fi

  log_ok "Persistent storage directory hierarchy initialized."
}

configure_systemd() {
  log_info "Registering sovereign.service systemd unit..."

  local docker_bin host_ip
  docker_bin="$(command -v docker 2>/dev/null || echo "/usr/bin/docker")"
  host_ip="$(get_primary_ip)"

  mkdir -p "$(dirname "${SYSTEMD_UNIT}")"
  cat << EOF > "${SYSTEMD_UNIT}"
[Unit]
Description=Sovereign Home Server Appliance
Documentation=https://github.com/j333c/sovereign
Requires=docker.service
After=docker.service network-online.target
Wants=network-online.target

[Service]
Type=oneshot
RemainAfterExit=yes
WorkingDirectory=${INSTALL_DIR}
Environment="SOVEREIGN_DATA_DIR=${DATA_DIR}"
Environment="SOVEREIGN_HOST_IP=${host_ip}"
ExecStart=${docker_bin} compose -f ${INSTALL_DIR}/docker-compose.yml up -d --remove-orphans
ExecStop=${docker_bin} compose -f ${INSTALL_DIR}/docker-compose.yml down
TimeoutStartSec=600

[Install]
WantedBy=multi-user.target
EOF

  if command -v systemctl >/dev/null 2>&1; then
    systemctl daemon-reload
    systemctl enable sovereign.service
    log_ok "Systemd service 'sovereign.service' enabled on machine boot."
  fi
}

start_services() {
  log_info "Building and launching Sovereign containers via Docker Compose..."
  cd "${INSTALL_DIR}"
  local app_version host_ip
  app_version="$(git -C "${INSTALL_DIR}" describe --tags --always 2>/dev/null || echo 'v1.0.0-rc.40')"
  host_ip="$(get_primary_ip)"
  SOVEREIGN_DATA_DIR="${DATA_DIR}" SOVEREIGN_HOST_IP="${host_ip}" SOVEREIGN_VERSION="${app_version}" docker compose up -d --build --force-recreate
  if command -v systemctl >/dev/null 2>&1; then
    systemctl start sovereign.service || true
  fi

  log_ok "All appliance services launched successfully."
}

configure_avahi_alias() {
  local avahi_hosts="/etc/avahi/hosts"
  local host_ip="$1"
  local mdns_unit="/etc/systemd/system/sovereign-mdns.service"

  # Remove any legacy /etc/avahi/hosts entry (collides with host reverse PTR records).
  if [ -f "$avahi_hosts" ] && grep -q "sovereign\.local" "$avahi_hosts"; then
    local tmp_file
    tmp_file="$(mktemp)"
    grep -v "sovereign\.local" "$avahi_hosts" > "$tmp_file" || true
    mv "$tmp_file" "$avahi_hosts"
    chmod 0644 "$avahi_hosts"
    if command -v systemctl >/dev/null 2>&1 && systemctl is-active --quiet avahi-daemon; then
      systemctl restart avahi-daemon 2>/dev/null || true
    fi
  fi

  if [ -z "$host_ip" ] || [ "$host_ip" = "127.0.0.1" ]; then
    return 0
  fi

  local avahi_pub
  avahi_pub="$(command -v avahi-publish-address 2>/dev/null || true)"
  if [ -z "$avahi_pub" ] || ! command -v systemctl >/dev/null 2>&1; then
    return 0
  fi

  cat << EOF > "${mdns_unit}"
[Unit]
Description=Sovereign mDNS Alias (sovereign.local)
Requires=avahi-daemon.service
After=avahi-daemon.service network-online.target

[Service]
Type=simple
ExecStart=${avahi_pub} -R -f sovereign.local ${host_ip}
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
EOF

  systemctl daemon-reload 2>/dev/null || true
  if systemctl is-active --quiet avahi-daemon; then
    systemctl enable --now sovereign-mdns.service 2>/dev/null || true
    systemctl restart sovereign-mdns.service 2>/dev/null || true
  fi
  log_ok "Configured sovereign-mdns.service advertising sovereign.local -> ${host_ip}."
}

remove_avahi_alias() {
  local avahi_hosts="/etc/avahi/hosts"
  local mdns_unit="/etc/systemd/system/sovereign-mdns.service"

  if [ -f "$mdns_unit" ]; then
    systemctl stop sovereign-mdns.service 2>/dev/null || true
    systemctl disable sovereign-mdns.service 2>/dev/null || true
    rm -f "$mdns_unit"
    systemctl daemon-reload 2>/dev/null || true
  fi

  if [ -f "$avahi_hosts" ] && grep -q "sovereign\.local" "$avahi_hosts"; then
    local tmp_file
    tmp_file="$(mktemp)"
    grep -v "sovereign\.local" "$avahi_hosts" > "$tmp_file" || true
    mv "$tmp_file" "$avahi_hosts"
    chmod 0644 "$avahi_hosts"
    if command -v systemctl >/dev/null 2>&1 && systemctl is-active --quiet avahi-daemon; then
      systemctl restart avahi-daemon 2>/dev/null || true
    fi
  fi
}

configure_firewall() {
  if command -v ufw >/dev/null 2>&1 && ufw status | grep -q "Status: active"; then
    log_info "UFW active. Permitting ports 80/tcp, 443/tcp, and 5353/udp..."
    ufw allow 80/tcp comment 'Sovereign HTTP Gateway' >/dev/null 2>&1 || true
    ufw allow 443/tcp comment 'Sovereign HTTPS Gateway' >/dev/null 2>&1 || true
    ufw allow 5353/udp comment 'Sovereign mDNS Multicast' >/dev/null 2>&1 || true
  elif command -v firewall-cmd >/dev/null 2>&1 && systemctl is-active --quiet firewalld; then
    log_info "Firewalld active. Opening http, https, and mdns services..."
    firewall-cmd --permanent --add-service=http --add-service=https --add-service=mdns >/dev/null 2>&1 || true
    firewall-cmd --reload >/dev/null 2>&1 || true
  fi
}

get_primary_ip() {
  local ip=""
  ip="$(hostname -I 2>/dev/null | awk '{print $1}' || true)"
  if [ -z "$ip" ]; then
    ip="$(ip route get 1.1.1.1 2>/dev/null | awk '{print $7}' || true)"
  fi
  echo "${ip:-127.0.0.1}"
}

display_completion_banner() {
  local ip
  ip="$(get_primary_ip)"

  echo ""
  echo -e "${GREEN}${BOLD}════════════════════════════════════════════════════════════════════════${RESET}"
  echo -e "${GREEN}${BOLD}   🎉 Sovereign Home Appliance Installation Completed Successfully!    ${RESET}"
  echo -e "${GREEN}${BOLD}════════════════════════════════════════════════════════════════════════${RESET}"
  echo ""
  echo -e "Your private server is now running and reachable across your home network:"
  echo ""
  echo -e "  ${BOLD}► Local mDNS Link:${RESET}  ${CYAN}${BOLD}http://sovereign.local${RESET}"
  echo -e "  ${BOLD}► Direct IP Link:${RESET}   ${CYAN}${BOLD}http://${ip}${RESET}"
  echo ""
  echo -e "Next Steps:"
  echo -e "  1. Open ${BOLD}http://sovereign.local${RESET} (or ${BOLD}http://${ip}${RESET}) in any web browser."
  echo -e "  2. Follow the 5-step First-Run Wizard to configure your storage and select spokes."
  echo -e "  3. Service logs can be inspected anytime with: ${BOLD}docker compose -f ${INSTALL_DIR}/docker-compose.yml logs -f${RESET}"
  echo ""
  echo -e "${BLUE}Repository:${RESET} https://github.com/j333c/sovereign"
  echo "------------------------------------------------------------------------"
}

display_upgrade_banner() {
  local ip
  ip="$(get_primary_ip)"

  echo ""
  echo -e "${GREEN}${BOLD}════════════════════════════════════════════════════════════════════════${RESET}"
  echo -e "${GREEN}${BOLD}       🎉 Sovereign Home Appliance Upgraded Successfully!              ${RESET}"
  echo -e "${GREEN}${BOLD}════════════════════════════════════════════════════════════════════════${RESET}"
  echo ""
  echo -e "Your private server has been updated to the latest release."
  echo ""
  echo -e "  ${BOLD}► Local mDNS Link:${RESET}  ${CYAN}${BOLD}http://sovereign.local${RESET}"
  echo -e "  ${BOLD}► Direct IP Link:${RESET}   ${CYAN}${BOLD}http://${ip}${RESET}"
  echo ""
  echo -e "${BLUE}Repository:${RESET} https://github.com/j333c/sovereign"
  echo "------------------------------------------------------------------------"
}

uninstall_sovereign() {
  log_warn "Initiating uninstallation of Sovereign Appliance..."

  if [ "$DRY_RUN" = true ]; then
    log_info "[DRY-RUN] Would stop and remove systemd unit: ${SYSTEMD_UNIT}"
    log_info "[DRY-RUN] Would stop and remove containers at: ${INSTALL_DIR}"
    if [ "$PURGE_DATA" = true ]; then
      log_warn "[DRY-RUN] Would purge persistent storage at: ${DATA_DIR}"
    else
      log_info "[DRY-RUN] Would preserve persistent storage at: ${DATA_DIR}"
    fi
    log_ok "[DRY-RUN] Sovereign uninstallation dry-run completed."
    exit 0
  fi

  if [ "$NON_INTERACTIVE" = false ]; then
    local confirm=""
    prompt_read "Are you sure you want to uninstall Sovereign from this machine? [y/N]: " confirm
    if [[ ! "$confirm" =~ ^[yY]([eE][sS])?$ ]]; then
      log_info "Uninstallation cancelled by user."
      exit 0
    fi
  fi

  # Stop and disable systemd
  remove_avahi_alias
  if [ -f "${SYSTEMD_UNIT}" ]; then
    log_info "Stopping and disabling sovereign.service..."
    systemctl stop sovereign.service 2>/dev/null || true
    systemctl disable sovereign.service 2>/dev/null || true
    rm -f "${SYSTEMD_UNIT}"
    systemctl daemon-reload 2>/dev/null || true
  fi

  # Stop and remove containers
  if [ -d "${INSTALL_DIR}" ]; then
    log_info "Stopping and removing Sovereign containers..."
    docker compose -f "${INSTALL_DIR}/docker-compose.yml" down 2>/dev/null || true
    log_info "Removing ${INSTALL_DIR}..."
    rm -rf "${INSTALL_DIR}"
  fi

  # Prompt or purge data
  if [ "$PURGE_DATA" = true ]; then
    log_warn "Purging persistent storage at ${DATA_DIR}..."
    rm -rf "${DATA_DIR}"
  else
    log_info "Persistent data at ${DATA_DIR} preserved."
  fi

  log_ok "Sovereign has been cleanly uninstalled."
  exit 0
}

upgrade_sovereign() {
  log_info "Upgrading Sovereign from ${REPO_URL} (channel: ${CHANNEL})..."

  if [ "$DRY_RUN" = true ]; then
    log_info "[DRY-RUN] Would fetch tags from ${REPO_URL}"
    log_info "[DRY-RUN] Would checkout qualifying tag for channel: ${CHANNEL}"
    log_info "[DRY-RUN] Would persist channel ${CHANNEL} to ${DATA_DIR}/state/update_channel"
    log_info "[DRY-RUN] Would rebuild and restart Docker Compose services at ${INSTALL_DIR}"
    log_ok "[DRY-RUN] Sovereign upgrade dry-run completed."
    exit 0
  fi

  if [ ! -d "${INSTALL_DIR}/.git" ]; then
    log_error "No existing git installation found at ${INSTALL_DIR}. Run standard install instead."
    exit 1
  fi

  log_info "Fetching latest git tags from origin..."
  git -C "${INSTALL_DIR}" fetch --tags --prune origin

  local target_ref
  target_ref="$(resolve_channel_tag "$CHANNEL" "$INSTALL_DIR")"
  log_info "Checking out release target '${target_ref}' for channel '${CHANNEL}'..."
  if [ "$target_ref" = "main" ]; then
    git -C "${INSTALL_DIR}" fetch origin main
    git -C "${INSTALL_DIR}" checkout -f main
    git -C "${INSTALL_DIR}" reset --hard origin/main
  else
    git -C "${INSTALL_DIR}" checkout -f "$target_ref"
  fi

  # Persist channel to /data/state/update_channel
  mkdir -p "${DATA_DIR}/state"
  echo "$CHANNEL" > "${DATA_DIR}/state/update_channel"
  log_ok "Update channel '${CHANNEL}' persisted to ${DATA_DIR}/state/update_channel."

  # Re-apply SELinux context if SELinux is active
  if command -v selinuxenabled >/dev/null 2>&1 && selinuxenabled; then
    if command -v chcon >/dev/null 2>&1; then
      chcon -Rt container_file_t "${INSTALL_DIR}" 2>/dev/null || true
    fi
  fi

  log_info "Rebuilding and restarting updated containers..."
  local app_version host_ip
  app_version="$(git -C "${INSTALL_DIR}" describe --tags --always 2>/dev/null || echo "$target_ref")"
  host_ip="$(get_primary_ip)"
  configure_systemd
  configure_avahi_alias "$host_ip"
  SOVEREIGN_DATA_DIR="${DATA_DIR}" SOVEREIGN_HOST_IP="${host_ip}" SOVEREIGN_VERSION="${app_version}" docker compose -f "${INSTALL_DIR}/docker-compose.yml" up -d --build --force-recreate
  if command -v systemctl >/dev/null 2>&1; then
    systemctl start sovereign.service || true
  fi

  log_ok "Sovereign successfully upgraded to '${target_ref}' on channel '${CHANNEL}'."
  display_upgrade_banner
  exit 0
}

main() {
  parse_args "$@"
  print_banner
  check_root

  if [ "$UNINSTALL" = true ]; then
    uninstall_sovereign
  fi

  if [ "$UPGRADE" = true ]; then
    upgrade_sovereign
  fi

  if [ "$DRY_RUN" = true ]; then
    validate_environment
    log_ok "Pre-flight dry run completed: host environment validation succeeded."
    exit 0
  fi

  if [ "$NON_INTERACTIVE" = false ]; then
    echo -e "This script will install Sovereign and its prerequisites to ${BOLD}${INSTALL_DIR}${RESET}."
    echo -e "Data will be safely stored under ${BOLD}${DATA_DIR}${RESET}."
    echo ""
    local proceed=""
    prompt_read "Do you wish to proceed? [Y/n]: " proceed
    if [[ "$proceed" =~ ^[nN] ]]; then
      log_info "Installation aborted by user."
      exit 0
    fi
  fi

  validate_environment
  install_dependencies
  ensure_docker
  deploy_sovereign
  configure_systemd
  configure_avahi_alias "$(get_primary_ip)"
  start_services
  configure_firewall
  display_completion_banner
}

main "$@"
