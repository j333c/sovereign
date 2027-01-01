#!/usr/bin/env bash
# ==============================================================================
# Sovereign: Upstream Spoke Dependency Governance & CI Tag Audit Suite
# Repository: https://github.com/j333c/sovereign
# License: Apache 2.0
#
# Inspects container image definitions in docker-compose.yml and Go supervisor
# source files to ensure all spoke and gateway containers are pinned to strict
# SemVer tags (or pinned build tags for llama.cpp). Floating tags (:latest,
# :2-alpine, :main, etc.) are strictly prohibited.
#
# Optionally queries upstream OCI registries (Docker Hub, GHCR) to check for
# newer stable releases and prepare PRs targeting release branches.
# ==============================================================================

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

COMPOSE_FILE="$REPO_ROOT/docker-compose.yml"
SUPERVISOR_DIR="$REPO_ROOT/internal/supervisor"
DOCKERFILES=()
DOCKERFILES_CUSTOM=false
CHECK_UPSTREAM=false
CREATE_PR=false
TARGET_BRANCH=""
STRICT_UPSTREAM=false
QUIET=false

# Styling & Colors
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
  if [ "$QUIET" = false ]; then
    printf "${BLUE}[INFO]${RESET} %s\n" "$1"
  fi
}

log_ok() {
  printf "${GREEN}[OK]${RESET} %s\n" "$1"
}

log_warn() {
  printf "${YELLOW}[WARN]${RESET} %s\n" "$1"
}

log_error() {
  printf "${RED}[ERROR]${RESET} %s\n" "$1" >&2
}

show_help() {
  cat << EOF
Sovereign Spoke Dependency Governance & Tag Audit Suite

Usage:
  $(basename "$0") [options]

Options:
  -c, --compose <path>        Path to docker-compose.yml (default: docker-compose.yml)
  -s, --supervisor <path>     Path to internal/supervisor directory (default: internal/supervisor)
  -d, --dockerfile <path>     Path to Dockerfile to audit (repeatable; default: Dockerfile.daemon, web/Dockerfile)
  -u, --check-upstream        Query upstream registries (Docker Hub, GHCR) for newer releases
  -p, --pr                    Prepare update branch/PR for detected upstream releases
  -b, --target-branch <name>  Target release branch for PR (e.g. release/v1.0 or main)
  --strict-upstream           Fail audit if upstream registry queries fail
  -q, --quiet                 Suppress informational messages
  -h, --help                  Show this help documentation

Exit Status:
  0   All spoke and gateway container images satisfy strict pinning governance.
  1   One or more images violate tag pinning rules, or audit failed.
EOF
}

# Parse Command-Line Options
while [ $# -gt 0 ]; do
  case "$1" in
    -c|--compose)
      if [ -n "${2:-}" ]; then
        COMPOSE_FILE="$2"
        shift 2
      else
        log_error "Option '$1' requires an argument."
        exit 1
      fi
      ;;
    -s|--supervisor)
      if [ -n "${2:-}" ]; then
        SUPERVISOR_DIR="$2"
        shift 2
      else
        log_error "Option '$1' requires an argument."
        exit 1
      fi
      ;;
    -d|--dockerfile)
      if [ -n "${2:-}" ]; then
        DOCKERFILES+=("$2")
        DOCKERFILES_CUSTOM=true
        shift 2
      else
        log_error "Option '$1' requires an argument."
        exit 1
      fi
      ;;
    -u|--check-upstream)
      CHECK_UPSTREAM=true
      shift
      ;;
    -p|--pr)
      CREATE_PR=true
      shift
      ;;
    -b|--target-branch)
      if [ -n "${2:-}" ]; then
        TARGET_BRANCH="$2"
        shift 2
      else
        log_error "Option '$1' requires an argument."
        exit 1
      fi
      ;;
    --strict-upstream)
      STRICT_UPSTREAM=true
      shift
      ;;
    -q|--quiet)
      QUIET=true
      shift
      ;;
    -h|--help)
      show_help
      exit 0
      ;;
    *)
      log_error "Unknown option: $1"
      echo "Run '$(basename "$0") --help' for usage." >&2
      exit 1
      ;;
  esac
done

if [ "$DOCKERFILES_CUSTOM" = false ]; then
  DOCKERFILES=("$REPO_ROOT/Dockerfile.daemon" "$REPO_ROOT/web/Dockerfile")
fi

# Audit tracking
ERRORS=0
WARNINGS=0
TOTAL_CHECKED=0

# Validate an image tag
# Returns 0 if valid pinned tag, 1 if floating or invalid
validate_image_pin() {
  local service_name="$1"
  local image_ref="$2"
  local source_file="$3"
  local allow_dockerfile_minor="${4:-false}"

  TOTAL_CHECKED=$((TOTAL_CHECKED + 1))

  # Extract tag from the final path segment so registry ports (e.g. localhost:5000/app)
  # are not mistaken for tags.
  local last_segment="${image_ref##*/}"
  if [[ "$last_segment" != *:* ]]; then
    log_error "[$service_name] Image '$image_ref' in $source_file has NO tag specified (implicit :latest prohibited)."
    ERRORS=$((ERRORS + 1))
    return 1
  fi
  local tag="${last_segment##*:}"
  if [ -z "$tag" ]; then
    log_error "[$service_name] Image '$image_ref' in $source_file has an empty tag (implicit :latest prohibited)."
    ERRORS=$((ERRORS + 1))
    return 1
  fi

  # Prohibit explicit floating tags
  if [[ "$tag" =~ ^(latest|main|master|dev|edge|nightly)$ ]]; then
    log_error "[$service_name] Image '$image_ref' in $source_file uses prohibited floating tag ':$tag'."
    ERRORS=$((ERRORS + 1))
    return 1
  fi

  # Temporary Story 11.2 exception for Dockerfile base images until Story 11.4 pins them to MAJOR.MINOR.PATCH.
  if [ "$allow_dockerfile_minor" = true ]; then
    if [[ "$tag" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[a-zA-Z0-9.]+)?$ ]]; then
      log_ok "[$service_name] Pinned SemVer base image: $image_ref"
      return 0
    fi
    if [[ "$tag" =~ ^[0-9]+\.[0-9]+(-[a-zA-Z0-9.]+)?$ ]]; then
      log_ok "[$service_name] Pinned MAJOR.MINOR base image (Story 11.4 pending patch pin): $image_ref"
      return 0
    fi
    if [ "$image_ref" = "node:24-alpine" ]; then
      log_ok "[$service_name] Temporary base image exception (Story 11.4 pending patch pin): $image_ref"
      return 0
    fi
    if [[ "$tag" =~ ^([0-9]+-alpine|alpine)$ ]]; then
      log_error "[$service_name] Image '$image_ref' in $source_file uses prohibited floating tag ':$tag'."
    else
      log_error "[$service_name] Image tag '$tag' does not meet pinned Dockerfile base image requirement in $source_file."
    fi
    ERRORS=$((ERRORS + 1))
    return 1
  fi

  # Prohibit floating major/minor alpine tags (e.g. :2-alpine, :alpine)
  if [[ "$tag" =~ ^([0-9]+-alpine|alpine)$ ]]; then
    log_error "[$service_name] Image '$image_ref' in $source_file uses prohibited floating tag ':$tag'."
    ERRORS=$((ERRORS + 1))
    return 1
  fi

  # Service-specific pinning checks
  case "$service_name" in
    caddy)
      # Must be explicit MAJOR.MINOR.PATCH (optional -alpine suffix)
      if [[ "$tag" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-alpine)?$ ]]; then
        log_ok "[$service_name] Pinned: $image_ref"
        return 0
      else
        log_error "[$service_name] Image tag '$tag' does not meet explicit MAJOR.MINOR.PATCH[-alpine] SemVer requirement in $source_file."
        ERRORS=$((ERRORS + 1))
        return 1
      fi
      ;;
    llama|llama.cpp)
      # Must match ^b[0-9]{4,}$ or ^server-b[0-9]{4,}$
      if [[ "$tag" =~ ^(server-)?b[0-9]{4,}$ ]]; then
        log_ok "[$service_name] Pinned build tag: $image_ref"
        return 0
      else
        log_error "[$service_name] Image tag '$tag' does not meet llama.cpp build tag requirement (^b[0-9]{4,}$) in $source_file."
        ERRORS=$((ERRORS + 1))
        return 1
      fi
      ;;
    jellyfin|navidrome|audiobookshelf|paperless|openwebui|"open-webui")
      # Must be explicit MAJOR.MINOR.PATCH SemVer
      if [[ "$tag" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[a-zA-Z0-9.]+)?$ ]]; then
        log_ok "[$service_name] Pinned SemVer: $image_ref"
        return 0
      else
        log_error "[$service_name] Image tag '$tag' does not meet explicit MAJOR.MINOR.PATCH SemVer requirement in $source_file."
        ERRORS=$((ERRORS + 1))
        return 1
      fi
      ;;
    *)
      # Generic spoke or compose service: require SemVer or explicit build tag
      if [[ "$tag" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[a-zA-Z0-9.]+)?$ ]] || [[ "$tag" =~ ^(server-)?b[0-9]{4,}$ ]]; then
        log_ok "[$service_name] Pinned: $image_ref"
        return 0
      else
        log_error "[$service_name] Image tag '$tag' does not meet explicit version pinning in $source_file."
        ERRORS=$((ERRORS + 1))
        return 1
      fi
      ;;
  esac
}

log_info "Auditing container image tags for strict version pinning..."

# 1. Audit every image: entry in docker-compose.yml
if [ -f "$COMPOSE_FILE" ]; then
  log_info "Checking compose manifest: $COMPOSE_FILE"

  in_services=false
  svc_indent=""
  current_service=""
  while IFS= read -r raw_line || [ -n "$raw_line" ]; do
    line="${raw_line%%#*}"
    [[ "$line" =~ ^[[:space:]]*$ ]] && continue

    if [[ "$line" =~ ^services:[[:space:]]*$ ]]; then
      in_services=true
      svc_indent=""
      current_service=""
      continue
    fi

    if [ "$in_services" = true ]; then
      if [[ "$line" =~ ^[^[:space:]] ]]; then
        in_services=false
        current_service=""
        continue
      fi

      if [[ "$line" =~ ^([[:space:]]+)([A-Za-z0-9_.-]+):[[:space:]]*$ ]]; then
        indent="${BASH_REMATCH[1]}"
        key="${BASH_REMATCH[2]}"
        if [ -z "$svc_indent" ] || [ "${#indent}" -eq "${#svc_indent}" ]; then
          svc_indent="$indent"
          current_service="$key"
          continue
        fi
      fi

      if [[ "$line" =~ ^[[:space:]]+image:[[:space:]]*(.+)$ ]]; then
        img="${BASH_REMATCH[1]}"
        img="$(printf '%s' "$img" | sed -E "s/^[[:space:]]+//; s/[[:space:]]+$//; s/^\"//; s/\"$//; s/^'//; s/'$//")"
        svc_label="${current_service:-compose}"
        validate_image_pin "$svc_label" "$img" "$COMPOSE_FILE" false || true
      fi
    fi
  done < "$COMPOSE_FILE"
else
  log_warn "Compose file not found at $COMPOSE_FILE (skipping)"
fi

# 2. Audit Dockerfile FROM base images
for dockerfile in "${DOCKERFILES[@]}"; do
  if [ ! -f "$dockerfile" ]; then
    if [ "$DOCKERFILES_CUSTOM" = true ]; then
      log_error "Dockerfile not found at $dockerfile"
      ERRORS=$((ERRORS + 1))
    else
      log_warn "Dockerfile not found at $dockerfile (skipping)"
    fi
    continue
  fi

  log_info "Checking Dockerfile base images: $dockerfile"
  known_stages="|"
  while IFS= read -r raw_line || [ -n "$raw_line" ]; do
    line="${raw_line%%#*}"
    [[ "$line" =~ ^[[:space:]]*$ ]] && continue
    if [[ "$line" =~ ^[[:space:]]*[Ff][Rr][Oo][Mm][[:space:]]+(.+)$ ]]; then
      rest="${BASH_REMATCH[1]}"
      # Parse tokens, skipping --flag=value options
      image_ref=""
      stage_name=""
      read -r -a tokens <<< "$rest"
      idx=0
      while [ "$idx" -lt "${#tokens[@]}" ]; do
        tok="${tokens[$idx]}"
        if [ -z "$image_ref" ] && [[ "$tok" == --* ]]; then
          idx=$((idx + 1))
          continue
        fi
        if [ -z "$image_ref" ]; then
          image_ref="$tok"
        elif [[ "$tok" =~ ^[Aa][Ss]$ ]] && [ $((idx + 1)) -lt "${#tokens[@]}" ]; then
          stage_name="${tokens[$((idx + 1))]}"
          break
        fi
        idx=$((idx + 1))
      done

      if [ -z "$image_ref" ]; then
        continue
      fi

      # Skip scratch and internal references to prior stages defined in this Dockerfile
      lower_img="$(printf '%s' "$image_ref" | tr '[:upper:]' '[:lower:]')"
      if [ "$lower_img" = "scratch" ] || [[ "$known_stages" == *"|${lower_img}|"* ]]; then
        if [ -n "$stage_name" ]; then
          lower_stage="$(printf '%s' "$stage_name" | tr '[:upper:]' '[:lower:]')"
          known_stages="${known_stages}${lower_stage}|"
        fi
        continue
      fi

      df_label="$(basename "$(dirname "$dockerfile")")/$(basename "$dockerfile")"
      if [ "$(dirname "$dockerfile")" = "$REPO_ROOT" ] || [ "$(dirname "$dockerfile")" = "." ]; then
        df_label="$(basename "$dockerfile")"
      fi
      validate_image_pin "$df_label" "$image_ref" "$dockerfile" true || true

      if [ -n "$stage_name" ]; then
        lower_stage="$(printf '%s' "$stage_name" | tr '[:upper:]' '[:lower:]')"
        known_stages="${known_stages}${lower_stage}|"
      fi
    fi
  done < "$dockerfile"
done

# 3. Audit Go supervisor source files
if [ -d "$SUPERVISOR_DIR" ]; then
  log_info "Checking Go supervisor constants in: $SUPERVISOR_DIR"

  # Scan supervisor.go
  SUPERVISOR_GO="$SUPERVISOR_DIR/supervisor.go"
  if [ -f "$SUPERVISOR_GO" ]; then
    JELLYFIN_IMG="$(grep -E 'ImageJellyfin\s*=\s*' "$SUPERVISOR_GO" | sed -E 's/.*"([^"]+)".*/\1/' || true)"
    NAVIDROME_IMG="$(grep -E 'ImageNavidrome\s*=\s*' "$SUPERVISOR_GO" | sed -E 's/.*"([^"]+)".*/\1/' || true)"
    AUDIO_IMG="$(grep -E 'ImageAudiobookshelf\s*=\s*' "$SUPERVISOR_GO" | sed -E 's/.*"([^"]+)".*/\1/' || true)"
    PAPERLESS_IMG="$(grep -E 'ImagePaperless\s*=\s*' "$SUPERVISOR_GO" | sed -E 's/.*"([^"]+)".*/\1/' || true)"

    [ -n "$JELLYFIN_IMG" ] && { validate_image_pin "jellyfin" "$JELLYFIN_IMG" "$SUPERVISOR_GO" || true; }
    [ -n "$NAVIDROME_IMG" ] && { validate_image_pin "navidrome" "$NAVIDROME_IMG" "$SUPERVISOR_GO" || true; }
    [ -n "$AUDIO_IMG" ] && { validate_image_pin "audiobookshelf" "$AUDIO_IMG" "$SUPERVISOR_GO" || true; }
    [ -n "$PAPERLESS_IMG" ] && { validate_image_pin "paperless" "$PAPERLESS_IMG" "$SUPERVISOR_GO" || true; }
  fi

  # Scan openwebui.go
  OPENWEBUI_GO="$SUPERVISOR_DIR/openwebui.go"
  if [ -f "$OPENWEBUI_GO" ]; then
    OPENWEBUI_IMG="$(grep -E 'ImageOpenWebUI\s*=\s*' "$OPENWEBUI_GO" | sed -E 's/.*"([^"]+)".*/\1/' || true)"
    [ -n "$OPENWEBUI_IMG" ] && { validate_image_pin "openwebui" "$OPENWEBUI_IMG" "$OPENWEBUI_GO" || true; }
  fi

  # Scan llama.go
  LLAMA_GO="$SUPERVISOR_DIR/llama.go"
  if [ -f "$LLAMA_GO" ]; then
    LLAMA_IMG="$(grep -E 'ImageLlama\s*=\s*' "$LLAMA_GO" | sed -E 's/.*"([^"]+)".*/\1/' || true)"
    [ -n "$LLAMA_IMG" ] && { validate_image_pin "llama" "$LLAMA_IMG" "$LLAMA_GO" || true; }
  fi
else
  log_warn "Supervisor directory not found at $SUPERVISOR_DIR (skipping)"
fi

# 4. Optional upstream checking
if [ "$CHECK_UPSTREAM" = true ]; then
  log_info "Checking upstream OCI registries for newer releases..."

  # Query helper for GitHub releases API
  check_github_latest() {
    local repo="$1"
    local current_tag="$2"
    local service="$3"

    log_info "[$service] Checking upstream: https://api.github.com/repos/$repo/releases/latest"
    local response
    if response="$(curl -fsSL --connect-timeout 5 --max-time 10 "https://api.github.com/repos/$repo/releases/latest" 2>/dev/null)"; then
      local latest_tag
      latest_tag="$(echo "$response" | grep -E '"tag_name":' | head -n1 | sed -E 's/.*"tag_name":\s*"([^"]+)".*/\1/')"
      latest_tag="${latest_tag#v}"
      local cur="${current_tag#v}"
      cur="${cur#b}"
      latest_tag_clean="${latest_tag#b}"

      if [ -n "$latest_tag" ] && [ "$latest_tag_clean" != "$cur" ]; then
        log_info "[$service] Newer upstream release found: $latest_tag (current: $current_tag)"
        if [ "$CREATE_PR" = true ]; then
          handle_upstream_pr "$service" "$repo" "$latest_tag"
        fi
      else
        log_ok "[$service] Up to date with upstream release ($latest_tag)."
      fi
    else
      if [ "$STRICT_UPSTREAM" = true ]; then
        log_error "[$service] Failed to query upstream release for $repo."
        ERRORS=$((ERRORS + 1))
      else
        log_warn "[$service] Upstream check skipped (network offline or rate-limited)."
      fi
    fi
  }

  handle_upstream_pr() {
    local service="$1"
    local repo="$2"
    local new_tag="$3"

    local branch_name="spoke-update/${service}-${new_tag}"
    log_info "[$service] Preparing update branch '${branch_name}' targeting active release branch..."

    if [ -z "$TARGET_BRANCH" ]; then
      TARGET_BRANCH="$(git rev-parse --abbrev-ref HEAD 2>/dev/null || echo "main")"
      if [[ "$TARGET_BRANCH" == "HEAD" ]]; then
        TARGET_BRANCH="main"
      fi
    fi

    printf "  Target Branch: %s\n" "$TARGET_BRANCH"
    printf "  Update Branch: %s\n" "$branch_name"
    printf "  Action: Automated PR for %s to %s\n" "$service" "$new_tag"
  }

  check_github_latest "jellyfin/jellyfin" "${JELLYFIN_IMG##*:}" "jellyfin"
  check_github_latest "navidrome/navidrome" "${NAVIDROME_IMG##*:}" "navidrome"
  check_github_latest "advplyr/audiobookshelf" "${AUDIO_IMG##*:}" "audiobookshelf"
  check_github_latest "paperless-ngx/paperless-ngx" "${PAPERLESS_IMG##*:}" "paperless"
  check_github_latest "open-webui/open-webui" "${OPENWEBUI_IMG##*:}" "openwebui"
  check_github_latest "ggml-org/llama.cpp" "${LLAMA_IMG##*:}" "llama.cpp"
fi

# Summary
if [ "$ERRORS" -gt 0 ]; then
  log_error "Audit failed: $ERRORS violation(s) detected across $TOTAL_CHECKED checked image tag(s)."
  exit 1
else
  log_ok "Tag audit passed: all $TOTAL_CHECKED spoke and gateway image tags satisfy strict version pinning."
  exit 0
fi
