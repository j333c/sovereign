#!/usr/bin/env bash
# ==============================================================================
# Sovereign: Clean Public GitHub Export Script Test Suite
# Tests scripts/export-public.sh under isolated bare-remote git fixtures.
# ==============================================================================

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
EXPORT_SCRIPT="$REPO_ROOT/scripts/export-public.sh"
EXTRACTOR_SCRIPT="$REPO_ROOT/scripts/extract-changelog.py"

PASSED=0
FAILED=0

run_test() {
  local name="$1"
  shift
  printf "Running test: %s ... " "$name"
  if ( "$@" ); then
    echo "PASS"
    PASSED=$((PASSED + 1))
  else
    echo "FAIL"
    FAILED=$((FAILED + 1))
  fi
}

TEST_TMP="$(mktemp -d /tmp/sovereign-export-test.XXXXXX)"
trap 'rm -rf "$TEST_TMP"' EXIT

setup_fixture() {
  local dir="$1"
  mkdir -p "$dir/origin.git" "$dir/github.git" "$dir/work/scripts" \
    "$dir/work/.agents/skills/demo" "$dir/work/_bmad/core" \
    "$dir/work/_bmad-output/init" "$dir/work/docs" \
    "$dir/work/.v6-v7-migration-backup-2027"

  git init --bare -b main "$dir/origin.git" >/dev/null 2>&1
  git init --bare -b main "$dir/github.git" >/dev/null 2>&1

  git -C "$dir/work" init -b main >/dev/null 2>&1
  git -C "$dir/work" config user.name "Test User"
  git -C "$dir/work" config user.email "test@sovereign.local"

  cp "$EXPORT_SCRIPT" "$dir/work/scripts/export-public.sh"
  cp "$EXTRACTOR_SCRIPT" "$dir/work/scripts/extract-changelog.py"
  chmod +x "$dir/work/scripts/export-public.sh" "$dir/work/scripts/extract-changelog.py"

  cat > "$dir/work/CHANGELOG.md" <<'EOF'
# Changelog

## [v1.2.3] - 2027-01-02

### Added
- Clean public export fixture item.
EOF

  echo "# Sovereign" > "$dir/work/README.md"
  echo "internal agent rule" > "$dir/work/AGENTS.md"
  echo "skill" > "$dir/work/.agents/skills/demo/SKILL.md"
  echo "bmad" > "$dir/work/_bmad/core/config.toml"
  echo "output" > "$dir/work/_bmad-output/init/spec.md"
  echo "lock" > "$dir/work/skills-lock.json"
  echo "checklist" > "$dir/work/docs/real-machine-smoke-checklist.md"
  echo "backup" > "$dir/work/.v6-v7-migration-backup-2027/old.md"
  echo "public doc" > "$dir/work/docs/guide.md"

  git -C "$dir/work" add -A
  git -C "$dir/work" commit -m "chore: initial internal commit" >/dev/null 2>&1

  git -C "$dir/work" remote add origin "$dir/origin.git"
  git -C "$dir/work" remote add github "$dir/github.git"
  git -C "$dir/work" push origin main >/dev/null 2>&1

  # Seed github/main with an initial public commit containing only README.md.
  local seed_dir="$dir/seed"
  mkdir -p "$seed_dir"
  git -C "$seed_dir" init -b main >/dev/null 2>&1
  git -C "$seed_dir" config user.name "Test User"
  git -C "$seed_dir" config user.email "test@sovereign.local"
  echo "# Sovereign" > "$seed_dir/README.md"
  git -C "$seed_dir" add README.md
  git -C "$seed_dir" commit -m "chore: initial public commit" >/dev/null 2>&1
  git -C "$seed_dir" remote add github "$dir/github.git"
  git -C "$seed_dir" push github main >/dev/null 2>&1
  git -C "$dir/work" fetch --quiet github main
}

test_help_flag() {
  local output
  output="$("$EXPORT_SCRIPT" --help 2>&1)"
  echo "$output" | grep -q "Usage: export-public.sh"
}

test_unknown_argument() {
  set +e
  local output
  output="$("$EXPORT_SCRIPT" --bogus 2>&1)"
  local status=$?
  set -e
  [ "$status" -eq 1 ] && echo "$output" | grep -q "Unknown argument"
}

test_dirty_tree_rejected() {
  local fx="$TEST_TMP/dirty"
  setup_fixture "$fx"
  echo "uncommitted" >> "$fx/work/README.md"

  set +e
  local output
  output="$("$fx/work/scripts/export-public.sh" --dry-run 2>&1)"
  local status=$?
  set -e
  [ "$status" -eq 1 ] && echo "$output" | grep -q "Working tree must be clean"
}

test_dry_run_leaves_github_untouched() {
  local fx="$TEST_TMP/dryrun"
  setup_fixture "$fx"
  local before after output
  before="$(git -C "$fx/github.git" rev-parse refs/heads/main)"

  output="$("$fx/work/scripts/export-public.sh" --dry-run --tag v1.2.3 2>&1)"
  after="$(git -C "$fx/github.git" rev-parse refs/heads/main)"

  [ "$before" = "$after" ] \
    && echo "$output" | grep -q "Zero internal dev files present in public tree." \
    && echo "$output" | grep -q "\[DRY-RUN\] Would push"
}

test_export_strips_internal_paths_and_tags_both_remotes() {
  local fx="$TEST_TMP/full"
  setup_fixture "$fx"
  local origin_sha public_sha origin_tag_target public_tag_target files tag_body

  origin_sha="$(git -C "$fx/origin.git" rev-parse refs/heads/main)"
  "$fx/work/scripts/export-public.sh" --tag v1.2.3 >/dev/null 2>&1

  public_sha="$(git -C "$fx/github.git" rev-parse refs/heads/main)"
  [ "$origin_sha" != "$public_sha" ]

  files="$(git -C "$fx/github.git" ls-tree -r --name-only refs/heads/main)"
  echo "$files" | grep -qx "README.md"
  echo "$files" | grep -qx "docs/guide.md"
  ! echo "$files" | grep -qE '^(\.agents/|_bmad/|_bmad-output/|AGENTS\.md$|skills-lock\.json$|docs/real-machine-smoke-checklist\.md$|\.v6-v7-migration-backup-)'

  origin_tag_target="$(git -C "$fx/origin.git" rev-parse 'refs/tags/v1.2.3^{commit}')"
  public_tag_target="$(git -C "$fx/github.git" rev-parse 'refs/tags/v1.2.3^{commit}')"
  [ "$origin_tag_target" = "$origin_sha" ]
  [ "$public_tag_target" = "$public_sha" ]

  tag_body="$(git -C "$fx/github.git" tag -l --format='%(contents)' v1.2.3)"
  echo "$tag_body" | grep -q "Clean public export fixture item."

  # Idempotent second run produces no new commit on github/main.
  "$fx/work/scripts/export-public.sh" >/dev/null 2>&1
  [ "$(git -C "$fx/github.git" rev-parse refs/heads/main)" = "$public_sha" ]
}

run_test "Help flag prints usage" test_help_flag
run_test "Unknown argument exits non-zero" test_unknown_argument
run_test "Dirty working tree is rejected" test_dirty_tree_rejected
run_test "Dry run verifies clean tree without pushing" test_dry_run_leaves_github_untouched
run_test "Full export strips internal paths, tags both remotes, and is idempotent" test_export_strips_internal_paths_and_tags_both_remotes

echo ""
echo "Tests passed: $PASSED, failed: $FAILED"
[ "$FAILED" -eq 0 ]
