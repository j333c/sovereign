#!/usr/bin/env bash
# ==============================================================================
# Sovereign: Release Publishing Pipeline Test Suite
# Tests scripts/publish-release.sh under controlled mock environments.
# ==============================================================================

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PUBLISH_SCRIPT="$REPO_ROOT/scripts/publish-release.sh"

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

TEST_TMP="$(mktemp -d /tmp/sovereign-publish-test.XXXXXX)"
trap 'rm -rf "$TEST_TMP"' EXIT

test_help_flag() {
  local output
  output="$("$PUBLISH_SCRIPT" --help 2>&1)"
  echo "$output" | grep -q "Sovereign Release Publishing Pipeline"
}

test_missing_tag_argument() {
  set +e
  local output
  output="$("$PUBLISH_SCRIPT" 2>&1)"
  local status=$?
  set -e

  [ "$status" -eq 1 ] && echo "$output" | grep -q "Missing required release tag argument"
}

test_valid_stable_tag_dry_run() {
  local output
  output="$("$PUBLISH_SCRIPT" --dry-run --skip-tests --allow-dirty v1.0.0 2>&1)"
  echo "$output" | grep -q "Release Channel:.*Stable" && echo "$output" | grep -q "Dry-run validation successful"
}

test_valid_preview_tag_dry_run() {
  local output
  output="$("$PUBLISH_SCRIPT" --dry-run --skip-tests --allow-dirty v1.2.3-rc.1 2>&1)"
  echo "$output" | grep -q "Release Channel:.*Preview" && echo "$output" | grep -q "Dry-run validation successful"
}

test_invalid_tag_formats_rejected() {
  local invalid_tags=("1.0.0" "v1.0" "v1.0.0-beta" "latest" "v1.0.0.0" "v1.0.0-preview" "v1.0.0-rc")
  for tag in "${invalid_tags[@]}"; do
    set +e
    local output
    output="$("$PUBLISH_SCRIPT" --dry-run --skip-tests --allow-dirty "$tag" 2>&1)"
    local status=$?
    set -e

    if [ "$status" -ne 1 ] || ! echo "$output" | grep -q "is invalid"; then
      echo "Failed to reject invalid tag: $tag"
      return 1
    fi
  done
  return 0
}

test_dirty_working_tree_rejected() {
  local repo="$TEST_TMP/dirty_repo"
  mkdir -p "$repo"
  cd "$repo"
  git init -q -b main
  git config user.name "Test User"
  git config user.email "test@example.com"
  echo "c1" > file.txt
  git add file.txt
  git commit -q -m "commit 1"

  # Dirty working tree
  echo "dirty modification" >> file.txt

  set +e
  local output
  output="$(SOVEREIGN_DIR="$repo" "$PUBLISH_SCRIPT" --dry-run --skip-tests v1.0.0 2>&1)"
  local status=$?
  set -e

  [ "$status" -eq 1 ] && echo "$output" | grep -q "Working tree has uncommitted modifications"
}

test_github_actions_planned_in_dry_run() {
  local output
  output="$("$PUBLISH_SCRIPT" --dry-run --skip-tests --allow-dirty v1.0.0 2>&1)"
  echo "$output" | grep -q "GitHub Actions" && echo "$output" | grep -q "release.yml"
}

test_changelog_extraction_known_tag() {
  local output
  output="$(python3 "$REPO_ROOT/scripts/extract-changelog.py" v1.0.0-rc.2 2>&1)"
  echo "$output" | grep -q "Official GitHub Actions release pipeline"
}

test_changelog_fallback_git_unknown_tag() {
  local output
  output="$(python3 "$REPO_ROOT/scripts/extract-changelog.py" --fallback-git v99.0.0 2>&1)"
  echo "$output" | grep -q "## \[v99.0.0\]"
}

test_publish_release_loads_changelog_notes() {
  local repo="$TEST_TMP/changelog_repo"
  mkdir -p "$repo/scripts"
  cd "$repo"
  git init -q -b main
  git config user.name "Test User"
  git config user.email "test@example.com"
  cat << 'EOF' > "$repo/CHANGELOG.md"
# Changelog

## [v98.76.54] - 2027-02-01

### Added
- Fixture-only changelog entry for isolated release lookup test
EOF
  cp "$REPO_ROOT/scripts/extract-changelog.py" "$repo/scripts/"
  git add CHANGELOG.md scripts/extract-changelog.py
  git commit -q -m "init"

  local output
  output="$(SOVEREIGN_DIR="$repo" "$PUBLISH_SCRIPT" --dry-run --skip-tests --allow-dirty v98.76.54 2>&1)"
  echo "$output" | grep -q "Loaded release notes for 'v98.76.54' from CHANGELOG.md" &&
    echo "$output" | grep -q "Fixture-only changelog entry for isolated release lookup test"
}

test_changelog_anchored_heading_and_cleanup() {
  local fixture="$TEST_TMP/CHANGELOG_fixture.md"
  cat << 'EOF' > "$fixture"
# Changelog

See notes inline about ## [v9.9.9] and ### [v1.2.3].

##
[v8.8.8] - 2026-12-05

## [v1.2.3] - 2026-12-01

### Added
- Anchored match content

---

## [v1.0.0] - 2026-11-01

### Added
- Initial release

---
EOF

  # Inline mention must NOT match
  if python3 "$REPO_ROOT/scripts/extract-changelog.py" -f "$fixture" v9.9.9 >/dev/null 2>&1; then
    echo "Inline mention v9.9.9 matched unexpectedly" >&2
    return 1
  fi

  # Multiline heading split across lines must NOT match
  if python3 "$REPO_ROOT/scripts/extract-changelog.py" -f "$fixture" v8.8.8 >/dev/null 2>&1; then
    printf 'Multiline heading ##\\n[v8.8.8] matched unexpectedly\n' >&2
    return 1
  fi

  # Double leading v must NOT match (strip only a single leading v/V)
  if python3 "$REPO_ROOT/scripts/extract-changelog.py" -f "$fixture" vv1.2.3 >/dev/null 2>&1; then
    echo "Double-v prefix vv1.2.3 matched unexpectedly" >&2
    return 1
  fi

  # Single uppercase V prefix matches
  local full_out
  full_out="$(python3 "$REPO_ROOT/scripts/extract-changelog.py" -f "$fixture" V1.2.3)"
  echo "$full_out" | grep -q "Anchored match content"
  if echo "$full_out" | grep -q "^---$"; then
    echo "Trailing horizontal rule was not stripped from full section" >&2
    return 1
  fi

  # Body-only omits header and trailing ---
  local body_out
  body_out="$(python3 "$REPO_ROOT/scripts/extract-changelog.py" -f "$fixture" --body-only v1.2.3)"
  echo "$body_out" | grep -q "Anchored match content"
  if echo "$body_out" | grep -q "^---$"; then
    echo "Trailing horizontal rule was not stripped from body-only output" >&2
    return 1
  fi

  # Subject-only omits surrounding [...] brackets
  local subject_out
  subject_out="$(python3 "$REPO_ROOT/scripts/extract-changelog.py" -f "$fixture" --subject-only v1.2.3)"
  [ "$subject_out" = "v1.2.3 - 2026-12-01" ]
}

test_changelog_fallback_git_semver_ordering() {
  local repo="$TEST_TMP/semver_fallback_repo"
  mkdir -p "$repo"
  cd "$repo"
  git init -q -b main
  git config user.name "Test User"
  git config user.email "test@example.com"

  # Create v1.0.0 with an OLDER date
  echo "c1" > app.txt
  git add app.txt
  GIT_COMMITTER_DATE="2025-01-01T00:00:00Z" GIT_AUTHOR_DATE="2025-01-01T00:00:00Z" git commit -q -m "commit for v1.0.0"
  GIT_COMMITTER_DATE="2025-01-01T00:00:00Z" git tag -a "v1.0.0" -m "Release v1.0.0"

  # Create v0.9.9 (lower SemVer) with a NEWER date
  echo "c2" >> app.txt
  git add app.txt
  GIT_COMMITTER_DATE="2026-06-01T00:00:00Z" GIT_AUTHOR_DATE="2026-06-01T00:00:00Z" git commit -q -m "backport commit for v0.9.9"
  GIT_COMMITTER_DATE="2026-06-01T00:00:00Z" git tag -a "v0.9.9" -m "Backport v0.9.9"

  # Create v1.0.1-rc.1 (lower SemVer than v1.0.1) or keep v1.0.0 as highest < v1.0.1
  echo "c3" >> app.txt
  git add app.txt
  GIT_COMMITTER_DATE="2026-07-01T00:00:00Z" GIT_AUTHOR_DATE="2026-07-01T00:00:00Z" git commit -q -m "commit for v1.0.1"

  local output
  output="$(python3 "$REPO_ROOT/scripts/extract-changelog.py" --fallback-git v1.0.1)"
  echo "$output" | grep -q "Changes since v1.0.0:"
}

test_end_to_end_bare_remote_publish_and_verify() {
  local repo="$TEST_TMP/e2e_repo"
  local bare_origin="$TEST_TMP/e2e_origin.git"
  local bare_github="$TEST_TMP/e2e_github.git"
  git init -q --bare "$bare_origin"
  git init -q --bare "$bare_github"

  mkdir -p "$repo/scripts"
  cd "$repo"
  git init -q -b main
  git config user.name "Test User"
  git config user.email "test@example.com"
  cp "$REPO_ROOT/scripts/publish-release.sh" "$REPO_ROOT/scripts/verify-remotes.sh" "$REPO_ROOT/scripts/extract-changelog.py" "$repo/scripts/"
  chmod +x "$repo/scripts/publish-release.sh" "$repo/scripts/verify-remotes.sh" "$repo/scripts/extract-changelog.py"
  cat << 'EOF' > "$repo/CHANGELOG.md"
# Changelog

## [v1.0.0] - 2027-01-01

### Added
- E2E bare-remote release test note

---

## [v0.9.0] - 2026-12-01

### Added
- Earlier release
EOF
  git add .
  git commit -q -m "initial release commit"
  git remote add origin "$bare_origin"
  git remote add github "$bare_github"
  git push -q origin main
  git push -q github main

  local out
  out="$(SOVEREIGN_DIR="$repo" "$repo/scripts/publish-release.sh" --skip-tests v1.0.0 2>&1)"
  echo "$out" | grep -q "successfully published and verified across both remotes"

  # Annotated tag body must contain extracted changelog and no trailing ---
  local tag_msg
  tag_msg="$(git -C "$bare_origin" for-each-ref --format='%(contents)' refs/tags/v1.0.0)"
  echo "$tag_msg" | grep -q "E2E bare-remote release test note"
  if echo "$tag_msg" | grep -q "^---$"; then
    echo "Annotated tag message retained trailing ---" >&2
    return 1
  fi

  # Parity check passes for pushed tag and --tags
  "$repo/scripts/verify-remotes.sh" -t v1.0.0 >/dev/null
  local all_out
  all_out="$("$repo/scripts/verify-remotes.sh" --tags 2>&1)"
  echo "$all_out" | grep -q "all 1 tag(s) identical across remotes"

  # Local unpushed tag must NOT cause a false positive
  git tag -a "v1.0.1" -m "local only"
  if "$repo/scripts/verify-remotes.sh" -t v1.0.1 >/dev/null 2>&1; then
    echo "verify-remotes.sh reported false positive for local-only tag v1.0.1" >&2
    return 1
  fi
  return 0
}

# Run tests
run_test "Help output flag" test_help_flag
run_test "Missing tag argument rejection" test_missing_tag_argument
run_test "Valid stable tag accepted (dry-run)" test_valid_stable_tag_dry_run
run_test "Valid preview tag accepted (dry-run)" test_valid_preview_tag_dry_run
run_test "Invalid tag formats rejected" test_invalid_tag_formats_rejected
run_test "Dirty working tree rejected" test_dirty_working_tree_rejected
run_test "GitHub Actions workflow planned in dry-run" test_github_actions_planned_in_dry_run
run_test "Changelog extraction for documented tag" test_changelog_extraction_known_tag
run_test "Changelog fallback to git log for undocumented tag" test_changelog_fallback_git_unknown_tag
run_test "Publish release loads release notes from CHANGELOG.md" test_publish_release_loads_changelog_notes
run_test "Changelog anchored heading, single-v strip, rule trim, bracketless subject" test_changelog_anchored_heading_and_cleanup
run_test "Changelog fallback git orders previous tag by SemVer" test_changelog_fallback_git_semver_ordering
run_test "End-to-end bare-remote publish, tag body, and verify-remotes parity" test_end_to_end_bare_remote_publish_and_verify

echo "---"
echo "Tests passed: $PASSED, failed: $FAILED"

if [ "$FAILED" -ne 0 ]; then
  exit 1
fi


