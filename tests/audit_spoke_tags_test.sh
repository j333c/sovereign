#!/usr/bin/env bash
# ==============================================================================
# Sovereign: Spoke Dependency Governance Test Suite
# Tests scripts/audit-spoke-tags.sh under controlled mock environments.
# ==============================================================================

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
AUDIT_SCRIPT="$REPO_ROOT/scripts/audit-spoke-tags.sh"

PASSED=0
FAILED=0

run_test() {
  local name="$1"
  shift
  echo -n "Running test: $name ... "
  if ( "$@" ); then
    echo "PASS"
    PASSED=$((PASSED + 1))
  else
    echo "FAIL"
    FAILED=$((FAILED + 1))
  fi
}

TEST_TMP="$(mktemp -d /tmp/sovereign-audit-test.XXXXXX)"
trap 'rm -rf "$TEST_TMP"' EXIT

test_current_repo_passes() {
  local output
  output="$("$AUDIT_SCRIPT" 2>&1)"
  echo "$output" | grep -q "Tag audit passed: all" && \
    echo "$output" | grep -q "\[caddy\] Pinned: caddy:2.8.4-alpine" && \
    echo "$output" | grep -q "\[sovereign-daemon\] Pinned: sovereign-daemon:1.0.0" && \
    echo "$output" | grep -q "\[sovereign-web\] Pinned: sovereign-web:1.0.0" && \
    echo "$output" | grep -q "\[redis\] Pinned: redis:7.4.2-alpine" && \
    echo "$output" | grep -q "golang:1.27.2-alpine3.24" && \
    echo "$output" | grep -q "alpine:3.20.10" && \
    echo "$output" | grep -q "node:24.24.0-alpine3.25"
}

test_help_flag() {
  local output
  output="$("$AUDIT_SCRIPT" --help 2>&1)"
  echo "$output" | grep -q "Sovereign Spoke Dependency Governance & Tag Audit Suite"
}

test_floating_latest_rejected() {
  local dir="$TEST_TMP/floating_latest"
  mkdir -p "$dir/internal/supervisor"
  cat << 'EOF' > "$dir/docker-compose.yml"
services:
  caddy:
    image: caddy:latest
EOF
  cat << 'EOF' > "$dir/internal/supervisor/supervisor.go"
const (
  ImageJellyfin = "jellyfin/jellyfin:12.2.0"
)
EOF

  set +e
  local output
  output="$("$AUDIT_SCRIPT" -c "$dir/docker-compose.yml" -s "$dir/internal/supervisor" 2>&1)"
  local status=$?
  set -e

  [ "$status" -eq 1 ] && echo "$output" | grep -q "prohibited floating tag ':latest'"
}

test_floating_alpine_rejected() {
  local dir="$TEST_TMP/floating_alpine"
  mkdir -p "$dir/internal/supervisor"
  cat << 'EOF' > "$dir/docker-compose.yml"
services:
  caddy:
    image: caddy:2-alpine
EOF

  set +e
  local output
  output="$("$AUDIT_SCRIPT" -c "$dir/docker-compose.yml" -s "$dir/internal/supervisor" 2>&1)"
  local status=$?
  set -e

  [ "$status" -eq 1 ] && echo "$output" | grep -q "prohibited floating tag ':2-alpine'"
}

test_invalid_semver_spoke_rejected() {
  local dir="$TEST_TMP/invalid_semver"
  mkdir -p "$dir/internal/supervisor"
  cat << 'EOF' > "$dir/docker-compose.yml"
services:
  caddy:
    image: caddy:2.8.4-alpine
EOF
  cat << 'EOF' > "$dir/internal/supervisor/supervisor.go"
const (
  ImageJellyfin       = "jellyfin/jellyfin:12.2"
  ImageNavidrome      = "deluan/navidrome:0.54.5"
  ImageAudiobookshelf = "advplyr/audiobookshelf:2.19.5"
  ImagePaperless      = "paperlessngx/paperless-ngx:3.3.1"
)
EOF

  set +e
  local output
  output="$("$AUDIT_SCRIPT" -c "$dir/docker-compose.yml" -s "$dir/internal/supervisor" 2>&1)"
  local status=$?
  set -e

  [ "$status" -eq 1 ] && echo "$output" | grep -q "does not meet explicit MAJOR.MINOR.PATCH SemVer requirement"
}

test_invalid_llama_build_tag_rejected() {
  local dir="$TEST_TMP/invalid_llama"
  mkdir -p "$dir/internal/supervisor"
  cat << 'EOF' > "$dir/docker-compose.yml"
services:
  caddy:
    image: caddy:2.8.4-alpine
EOF
  cat << 'EOF' > "$dir/internal/supervisor/llama.go"
const (
  ImageLlama = "ghcr.io/ggml-org/llama.cpp:b12"
)
EOF

  set +e
  local output
  output="$("$AUDIT_SCRIPT" -c "$dir/docker-compose.yml" -s "$dir/internal/supervisor" 2>&1)"
  local status=$?
  set -e

  [ "$status" -eq 1 ] && echo "$output" | grep -q "does not meet llama.cpp build tag requirement"
}

test_floating_redis_rejected() {
  local dir="$TEST_TMP/floating_redis"
  mkdir -p "$dir/internal/supervisor"
  cat << 'EOF' > "$dir/docker-compose.yml"
services:
  caddy:
    image: caddy:2.8.4-alpine
  redis:
    image: redis:7-alpine
EOF

  set +e
  local output
  output="$("$AUDIT_SCRIPT" -c "$dir/docker-compose.yml" -s "$dir/internal/supervisor" 2>&1)"
  local status=$?
  set -e

  [ "$status" -eq 1 ] && echo "$output" | grep -q "\[redis\].*prohibited floating tag ':7-alpine'"
}

test_untagged_compose_image_rejected() {
  local dir="$TEST_TMP/untagged_compose"
  mkdir -p "$dir/internal/supervisor"
  cat << 'EOF' > "$dir/docker-compose.yml"
services:
  caddy:
    image: caddy:2.8.4-alpine
  redis:
    image: redis
EOF

  set +e
  local output
  output="$("$AUDIT_SCRIPT" -c "$dir/docker-compose.yml" -s "$dir/internal/supervisor" 2>&1)"
  local status=$?
  set -e

  [ "$status" -eq 1 ] && echo "$output" | grep -q "\[redis\].*NO tag specified"
}

test_registry_port_untagged_rejected() {
  local dir="$TEST_TMP/registry_port_untagged"
  mkdir -p "$dir/internal/supervisor"
  cat << 'EOF' > "$dir/docker-compose.yml"
services:
  custom:
    image: localhost:5000/myapp
EOF

  set +e
  local output
  output="$("$AUDIT_SCRIPT" -c "$dir/docker-compose.yml" -s "$dir/internal/supervisor" 2>&1)"
  local status=$?
  set -e

  [ "$status" -eq 1 ] && echo "$output" | grep -q "\[custom\].*NO tag specified"
}

test_floating_dockerfile_rejected() {
  local dir="$TEST_TMP/floating_dockerfile"
  mkdir -p "$dir/internal/supervisor"
  cat << 'EOF' > "$dir/docker-compose.yml"
services:
  caddy:
    image: caddy:2.8.4-alpine
EOF
  cat << 'EOF' > "$dir/Dockerfile.bad1"
FROM alpine:alpine
EOF
  cat << 'EOF' > "$dir/Dockerfile.bad2"
FROM golang:latest AS builder
FROM builder AS final
EOF
  cat << 'EOF' > "$dir/Dockerfile.bad3"
FROM node:20-alpine
EOF
  cat << 'EOF' > "$dir/Dockerfile.bad4"
FROM alpine
EOF
  cat << 'EOF' > "$dir/Dockerfile.bad5"
FROM golang:1.27-alpine
EOF
  cat << 'EOF' > "$dir/Dockerfile.bad6"
FROM alpine:3.20
EOF
  cat << 'EOF' > "$dir/Dockerfile.bad7"
FROM node:24-alpine
EOF

  local df
  for df in Dockerfile.bad1 Dockerfile.bad2 Dockerfile.bad3 Dockerfile.bad4 Dockerfile.bad5 Dockerfile.bad6 Dockerfile.bad7; do
    set +e
    local output
    output="$("$AUDIT_SCRIPT" -c "$dir/docker-compose.yml" -s "$dir/internal/supervisor" -d "$dir/$df" 2>&1)"
    local status=$?
    set -e
    if [ "$status" -ne 1 ]; then
      echo "Expected failure for $df, got status=$status output=$output" >&2
      return 1
    fi
  done
  return 0
}

test_audit_workflow_uses_upstream_flag() {
  grep -Eq 'audit-spoke-tags\.sh.*(-u|--check-upstream)' "$REPO_ROOT/.github/workflows/audit-spoke-tags.yml"
}

test_valid_custom_fixture_passes() {
  local dir="$TEST_TMP/valid_fixture"
  mkdir -p "$dir/internal/supervisor"
  cat << 'EOF' > "$dir/docker-compose.yml"
services:
  caddy:
    image: caddy:2.8.4-alpine
  redis:
    image: redis:7.4.2-alpine
EOF
  cat << 'EOF' > "$dir/Dockerfile.daemon"
FROM golang:1.27.2-alpine3.24 AS builder
FROM alpine:3.20.10
EOF
  cat << 'EOF' > "$dir/Dockerfile.web"
FROM node:24.24.0-alpine3.25 AS base
FROM base AS runner
EOF
  cat << 'EOF' > "$dir/internal/supervisor/supervisor.go"
const (
  ImageJellyfin       = "jellyfin/jellyfin:10.9.11"
  ImageNavidrome      = "deluan/navidrome:0.54.5"
  ImageAudiobookshelf = "advplyr/audiobookshelf:2.19.5"
  ImagePaperless      = "paperlessngx/paperless-ngx:2.14.7"
)
EOF
  cat << 'EOF' > "$dir/internal/supervisor/openwebui.go"
const (
  ImageOpenWebUI = "ghcr.io/open-webui/open-webui:0.5.20"
)
EOF
  cat << 'EOF' > "$dir/internal/supervisor/llama.go"
const (
  ImageLlama = "ghcr.io/ggml-org/llama.cpp:b4887"
)
EOF

  local output
  output="$("$AUDIT_SCRIPT" -c "$dir/docker-compose.yml" -s "$dir/internal/supervisor" -d "$dir/Dockerfile.daemon" -d "$dir/Dockerfile.web" 2>&1)"
  echo "$output" | grep -q "Tag audit passed: all 11 spoke and gateway image tags satisfy strict version pinning."
}

# Run tests
run_test "Current repo tags pass audit" test_current_repo_passes
run_test "Help output flag" test_help_flag
run_test "Floating :latest tag rejected" test_floating_latest_rejected
run_test "Floating :2-alpine tag rejected" test_floating_alpine_rejected
run_test "Floating redis:7-alpine rejected" test_floating_redis_rejected
run_test "Untagged compose image rejected" test_untagged_compose_image_rejected
run_test "Registry port untagged image rejected" test_registry_port_untagged_rejected
run_test "Floating and untagged Dockerfile base images rejected" test_floating_dockerfile_rejected
run_test "Audit CI workflow passes -u flag" test_audit_workflow_uses_upstream_flag
run_test "Invalid SemVer spoke tag rejected" test_invalid_semver_spoke_rejected
run_test "Invalid llama.cpp build tag rejected" test_invalid_llama_build_tag_rejected
run_test "Valid custom fixture passes" test_valid_custom_fixture_passes

echo "---"
echo "Tests passed: $PASSED, failed: $FAILED"

if [ "$FAILED" -ne 0 ]; then
  exit 1
fi
