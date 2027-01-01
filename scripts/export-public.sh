#!/usr/bin/env bash
# ==============================================================================
# Sovereign: Clean Public GitHub Export Script
#
# Keeps internal development files (_bmad/, _bmad-output/, .agents/, AGENTS.md,
# skills-lock.json, docs/real-machine-smoke-checklist.md, migration backups)
# intact on internal 'origin' (git.crins), while publishing a spotless,
# user-facing tree to 'github' (https://github.com/j333c/sovereign) without
# force-pushing or modifying existing published tags.
#
# Usage:
#   ./scripts/export-public.sh [--tag vX.Y.Z[-rc.N]] [--dry-run]
# ==============================================================================

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
cd "$REPO_ROOT"

TAG=""
DRY_RUN=false

while [ $# -gt 0 ]; do
  case "$1" in
    --tag)
      TAG="${2:-}"
      shift 2
      ;;
    --dry-run)
      DRY_RUN=true
      shift
      ;;
    -h|--help)
      echo "Usage: $(basename "$0") [--tag vX.Y.Z[-rc.N]] [--dry-run]"
      exit 0
      ;;
    *)
      echo "[ERROR] Unknown argument: $1" >&2
      exit 1
      ;;
  esac
done

INTERNAL_PATHS=(
  ".agents"
  "_bmad"
  "_bmad-output"
  "AGENTS.md"
  "skills-lock.json"
  "docs/real-machine-smoke-checklist.md"
)

if [ -n "$(git status --porcelain)" ]; then
  echo "[ERROR] Working tree must be clean before exporting to GitHub." >&2
  exit 1
fi

SOURCE_COMMIT="$(git rev-parse HEAD)"
SOURCE_SHORT="$(git rev-parse --short HEAD)"
SOURCE_SUBJECT="$(git log -1 --format=%s "$SOURCE_COMMIT")"

echo "[INFO] Fetching current github/main ref..."
git fetch --quiet github main
GITHUB_PARENT="$(git rev-parse github/main)"

# Build a clean index in a temporary file without touching the real working tree.
TMP_INDEX="$(mktemp)"
cleanup() {
  rm -f "$TMP_INDEX"
}
trap cleanup EXIT

GIT_INDEX_FILE="$TMP_INDEX" git read-tree "$SOURCE_COMMIT"

for p in "${INTERNAL_PATHS[@]}"; do
  GIT_INDEX_FILE="$TMP_INDEX" git rm -r -f --cached --ignore-unmatch -- "$p" >/dev/null
done

# Remove any .v6-v7-migration-backup-* directories if ever tracked.
while IFS= read -r backup_path; do
  [ -z "$backup_path" ] && continue
  GIT_INDEX_FILE="$TMP_INDEX" git rm -r -f --cached --ignore-unmatch -- "$backup_path" >/dev/null
done < <(GIT_INDEX_FILE="$TMP_INDEX" git ls-files | grep -E '^\.v6-v7-migration-backup-' || true)

PUBLIC_TREE="$(GIT_INDEX_FILE="$TMP_INDEX" git write-tree)"
EXISTING_PUBLIC_TREE="$(git rev-parse "${GITHUB_PARENT}^{tree}")"

if [ "$PUBLIC_TREE" = "$EXISTING_PUBLIC_TREE" ]; then
  echo "[OK] Public github/main tree is already up to date with $SOURCE_SHORT."
  PUBLIC_COMMIT="$GITHUB_PARENT"
else
  COMMIT_MSG="release: ${SOURCE_SUBJECT} (public export of ${SOURCE_SHORT})"
  if [ -n "$TAG" ]; then
    COMMIT_MSG="release: ${TAG} (public export)"
  fi
  PUBLIC_COMMIT="$(git commit-tree "$PUBLIC_TREE" -p "$GITHUB_PARENT" -m "$COMMIT_MSG")"
  echo "[OK] Created clean public commit ${PUBLIC_COMMIT:0:7} (parent ${GITHUB_PARENT:0:7})"
fi

echo "[INFO] Verifying internal files are absent from public tree..."
LEAKS="$(git ls-tree -r --name-only "$PUBLIC_TREE" | grep -E '^(\.agents/|_bmad/|_bmad-output/|AGENTS\.md$|skills-lock\.json$|docs/real-machine-smoke-checklist\.md$|\.v6-v7-migration-backup-)' || true)"
if [ -n "$LEAKS" ]; then
  echo "[ERROR] Internal files leaked into public tree:" >&2
  echo "$LEAKS" >&2
  exit 1
fi
echo "[OK] Zero internal dev files present in public tree."

if [ "$DRY_RUN" = true ]; then
  echo "[DRY-RUN] Would push ${PUBLIC_COMMIT:0:7} -> github:refs/heads/main"
  if [ -n "$TAG" ]; then
    echo "[DRY-RUN] Would create and push annotated tag ${TAG} on github"
  fi
  exit 0
fi

if [ "$PUBLIC_COMMIT" != "$GITHUB_PARENT" ]; then
  echo "[INFO] Pushing clean public commit to github/main..."
  git push github "${PUBLIC_COMMIT}:refs/heads/main"
  echo "[OK] Updated github/main -> ${PUBLIC_COMMIT:0:7}"
fi

if [ -n "$TAG" ]; then
  TMP_MSG="$(mktemp)"
  python3 "$REPO_ROOT/scripts/extract-changelog.py" -f "$REPO_ROOT/CHANGELOG.md" "$TAG" > "$TMP_MSG"

  # Create local annotated tag for internal origin pointing to SOURCE_COMMIT if missing
  if ! git rev-parse -q --verify "refs/tags/${TAG}" >/dev/null; then
    git tag -a "$TAG" "$SOURCE_COMMIT" -F "$TMP_MSG"
    echo "[OK] Created internal tag ${TAG} -> ${SOURCE_SHORT}"
  fi
  git push origin "refs/tags/${TAG}"

  # Create clean public annotated tag object pointing to PUBLIC_COMMIT and push directly to github
  PUBLIC_TAG_OBJ="$(git mktag <<EOF
object ${PUBLIC_COMMIT}
type commit
tag ${TAG}
tagger $(git var GIT_COMMITTER_IDENT)

$(cat "$TMP_MSG")
EOF
)"
  rm -f "$TMP_MSG"
  git push github "${PUBLIC_TAG_OBJ}:refs/tags/${TAG}"
  echo "[OK] Pushed public tag ${TAG} -> ${PUBLIC_COMMIT:0:7} (origin stays on ${SOURCE_SHORT})"
fi
