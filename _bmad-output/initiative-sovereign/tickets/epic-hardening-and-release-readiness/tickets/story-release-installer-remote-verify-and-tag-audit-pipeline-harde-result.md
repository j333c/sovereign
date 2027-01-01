---
title: "Release, installer, remote-verify, and tag-audit pipeline hardening"
ticket: 2
status: built
baseline_revision: "d3ef8197ff7249da7add1ba1226010ffa9e7e89e"
implementation_commit: "63ba396b85abe51335627fc559a8693425983fa2"
branch: "epic-11/s2"
---

# Story 11.2 Result — Release, installer, remote-verify, and tag-audit pipeline hardening

## Summary

All Story 11.2 requirements (`E11-REQ-03a` through `E11-REQ-03o`, `INV-1`) and the extra high-risk bare-remote end-to-end publish/verify check were implemented and verified on branch `epic-11/s2` (implementation commit `63ba396b85abe51335627fc559a8693425983fa2`). No Dockerfile base image versions were bumped (owned by Story 11.4), no published git tags were modified, and no files in `web/src/`, `api/openapi.yaml`, or `cmd/sovereign-daemon/handlers_*.go` were touched.

## Changed Files

- `cmd/sovereign-daemon/server.go` — converted `AppVersion` from `const` to `var` for `-X 'main.AppVersion=...'` link-time injection.
- `Dockerfile.daemon` — added `ARG APP_VERSION=0.1.0` and passed `-X 'main.AppVersion=${APP_VERSION}'` in `go build -ldflags`.
- `.github/workflows/release.yml` — switched ldflag target to `main.AppVersion=${TAG}`; bound all GitHub context expressions via step `env:` (zero `${{ ... }}` in `run:`); narrowed `contents: write` exclusively to `publish-github-release` (top-level, `validate-and-test`, and `build-binaries` set to `contents: read`); added `fetch-depth: 0` and `ref: ${{ github.event.inputs.tag || github.ref }}` to all 3 jobs; added `go vet ./...`, `npm --prefix web run build`, and `./tests/verify_remotes_test.sh` to `validate-and-test`; added newline guard before writing `tag=` to `$GITHUB_OUTPUT`.
- `.github/workflows/audit-spoke-tags.yml` — passed `-u` to `./scripts/audit-spoke-tags.sh`.
- `scripts/verify-remotes.sh` — removed local-ref fallbacks in `-t`/`--tag` and `--tags` modes; failed non-zero when `git ls-remote` fails or `git fetch` fails (with `-f`) or returns empty in `-t` mode; fixed `TAG_COUNT` double-zero bug (`0\n0` → `0`).
- `scripts/extract-changelog.py` — anchored release heading regex to line starts with `re.MULTILINE`; stripped only a single leading `v`/`V` (and rejected multi-`v` mismatch such as `vv1.2.3` against `[v1.2.3]`); removed trailing `---` horizontal rules from full and `--body-only` output; stripped surrounding `[...]` brackets on `--subject-only` titles; ordered `--fallback-git` previous tag by SemVer 2.0.0 rather than creator date; resolved git `cwd` from caller repository via `git rev-parse --show-toplevel`.
- `scripts/audit-spoke-tags.sh` — audited every `image:` entry under `services:` in `docker-compose.yml` (including `caddy`, `sovereign-daemon`, `sovereign-web`, and `redis:7.4.2-alpine`) with proper registry-port-safe tag extraction; added `-d`/`--dockerfile` option defaulting to `Dockerfile.daemon` and `web/Dockerfile` to audit all external `FROM` base images (skipping `scratch` and internal stage aliases), with temporary Story 11.2 exceptions for `MAJOR.MINOR` Dockerfile tags and `node:24-alpine` pending Story 11.4; continued past first violation via `|| true` so all violations are reported.
- `install.sh` (symlinked at `scripts/install.sh`) — allowed `INSTALL_DIR`, `DATA_DIR`, and `SYSTEMD_UNIT` overrides via `:-` defaults; updated `--help` piped curl usage to include `-s -- [OPTIONS]`; validated persisted `${DATA_DIR}/state/update_channel` on `--upgrade` against `stable|security-only|preview` (rejecting invalid and empty values non-zero); interpolated `${INSTALL_DIR}` and resolved `docker` binary path in generated systemd unit (creating parent directory for custom `SYSTEMD_UNIT`); guarded `get_primary_ip` commands with `|| true` so offline failures fall back cleanly to `127.0.0.1`.
- `tests/audit_spoke_tags_test.sh` — verified all repo Compose/Dockerfile/supervisor images, added tests for floating `redis:7-alpine`, untagged compose images, registry-port untagged images, floating/untagged Dockerfile base images, `-u` flag in CI workflow, and custom fixture with `-d` Dockerfiles (12 tests).
- `tests/verify_remotes_test.sh` — added tests for `ls-remote` failure without local-ref fallback (`-t` and `--tags`), empty remote without local-ref fallback (`-t`), single-remote-empty disparity (`--tags`), and zero-tags single `0` formatting without local fallback (`--tags`) (20 tests).
- `tests/publish_release_test.sh` — added tests for anchored heading extraction, single-`v` strip (`vv1.2.3` rejected, `V1.2.3` matched), trailing `---` removal, bracketless `--subject-only`, SemVer-ordered `--fallback-git`, and the end-to-end bare-remote publish/tag-body/parity test (13 tests).
- `tests/installer_test.sh` — updated `--help` assertion for `-s -- [OPTIONS]`, and added tests for offline `get_primary_ip` fallback to `127.0.0.1`, `--upgrade` validation of persisted `update_channel` (invalid, empty, valid), and dynamic systemd unit paths using custom `INSTALL_DIR`, `SYSTEMD_UNIT`, and mock `docker` binary (19 tests).

## AC Proof Table

| Requirement | Status | Verification Evidence |
| --- | --- | --- |
| E11-REQ-03a | PASS | `cmd/sovereign-daemon/server.go` changed `const AppVersion` to `var AppVersion = "0.1.0"`. Built temp binary with `-ldflags "-X 'main.AppVersion=v9.9.9-test'"` and verified both startup log (`"version":"v9.9.9-test"`) and `GET /api/v1/health` (`{"status":"ok","version":"v9.9.9-test","database":"connected"}`). |
| E11-REQ-03b | PASS | `.github/workflows/release.yml:143` passes `-X 'main.AppVersion=${TAG}'`; `Dockerfile.daemon:9-10` declares `ARG APP_VERSION=0.1.0` and passes `-X 'main.AppVersion=${APP_VERSION}'`. No remaining `main.Version` references. |
| E11-REQ-03c | PASS | Python indentation-aware block scan of `.github/workflows/release.yml` confirmed `OK: Zero ${{ ... }} inside any run: block (single- or multi-line)`. |
| E11-REQ-03d | PASS | `.github/workflows/release.yml` sets `contents: read` at top-level (L15), on `validate-and-test` (L22), and on `build-binaries` (L124); `contents: write` only on `publish-github-release` (L168). |
| E11-REQ-03e | PASS | `.github/workflows/release.yml` sets `fetch-depth: 0` and `ref: ${{ github.event.inputs.tag || github.ref }}` on all three jobs (L31-32, L129-130, L173-174). |
| E11-REQ-03e2 | PASS | `.github/workflows/release.yml` runs `go vet ./...` (L101), `npm --prefix web run build` (L110), and `./tests/verify_remotes_test.sh` (L114) inside `validate-and-test`. |
| E11-REQ-03f | PASS | `tests/verify_remotes_test.sh`: `Tag ls-remote failure does not fall back to local ref`, `Tag empty remote does not fall back to local ref`, `All tags ls-remote failure does not fall back to local refs`, and `All tags disparity when one remote is empty` all PASS. |
| E11-REQ-03g | PASS | `tests/verify_remotes_test.sh`: `All tags zero count prints single 0 without local fallback` asserts exact line `[OK] Dual-remote tag parity verified: all 0 tag(s) identical across remotes.` — PASS. |
| E11-REQ-03h | PASS | `tests/publish_release_test.sh`: `Changelog anchored heading, single-v strip, rule trim, bracketless subject` confirms inline `## [v9.9.9]` does not match — PASS. |
| E11-REQ-03h2 | PASS | Same test confirms `vv1.2.3` does not match `[v1.2.3]`, `V1.2.3` matches, trailing `---` is stripped from full and `--body-only` output, and `--subject-only` prints `v1.2.3 - 2026-12-01` without brackets — PASS. |
| E11-REQ-03i | PASS | `tests/publish_release_test.sh`: `Changelog fallback git orders previous tag by SemVer` creates `v1.0.0` (2025-01-01) and `v0.9.9` (2026-06-01) and confirms `--fallback-git v1.0.1` emits `Changes since v1.0.0:` — PASS. |
| E11-REQ-03j | PASS | `./scripts/audit-spoke-tags.sh` passes reporting all 13 images (`caddy:2.8.4-alpine`, `sovereign-daemon:1.0.0`, `sovereign-web:1.0.0`, `redis:7.4.2-alpine`, `golang:1.27-alpine`, `alpine:3.20`, `node:24-alpine`, plus 6 supervisor constants). `tests/audit_spoke_tags_test.sh` (12/12 PASS) rejects floating `redis:7-alpine`, untagged compose images, registry-port untagged images, and floating/untagged Dockerfile base images. |
| E11-REQ-03k | PASS | `.github/workflows/audit-spoke-tags.yml:18` runs `./scripts/audit-spoke-tags.sh -u`; verified by `Audit CI workflow passes -u flag` in `tests/audit_spoke_tags_test.sh`. |
| E11-REQ-03l | PASS | `tests/installer_test.sh`: `Offline get_primary_ip falls back to 127.0.0.1` mocks failing `hostname` and `ip` under `set -euo pipefail` and asserts `127.0.0.1` — PASS. |
| E11-REQ-03m | PASS | `tests/installer_test.sh`: `Help documentation flag` asserts `Usage: curl -fsSL https://raw.githubusercontent.com/j333c/sovereign/main/install.sh | sudo bash -s -- [OPTIONS]` — PASS. |
| E11-REQ-03n | PASS | `tests/installer_test.sh`: `Upgrade validates persisted update_channel file` rejects `canary` and empty file (exit 1, `Invalid release channel`) and accepts `preview` — PASS. |
| E11-REQ-03o | PASS | `tests/installer_test.sh`: `Dynamic systemd unit uses custom INSTALL_DIR and docker path` verifies `WorkingDirectory`, `ExecStart`, and `ExecStop` interpolate `${INSTALL_DIR}` and resolved `docker` binary path — PASS. |
| Extra high-risk check | PASS | `tests/publish_release_test.sh`: `End-to-end bare-remote publish, tag body, and verify-remotes parity` publishes `v1.0.0` to two bare remotes via `scripts/publish-release.sh --skip-tests v1.0.0`, checks annotated tag body in `origin.git` contains changelog notes with no trailing `---`, confirms `verify-remotes.sh -t v1.0.0` and `--tags` pass (`all 1 tag(s) identical`), and confirms local unpushed `v1.0.1` fails `verify-remotes.sh -t v1.0.1` with zero local-ref false positives — PASS. |

## Verification Command Outputs

### `bash -n install.sh scripts/*.sh tests/*.sh && python3 -m py_compile scripts/extract-changelog.py`
Exited `0` (no syntax errors).

### `make test-scripts`
```text
./tests/verify_remotes_test.sh
Tests passed: 20, failed: 0
./tests/installer_test.sh
Tests passed: 19, skipped: 0, failed: 0
./tests/audit_spoke_tags_test.sh
Tests passed: 12, failed: 0
./tests/publish_release_test.sh
Tests passed: 13, failed: 0
```
Exited `0` (64/64 tests passed).

### `./scripts/audit-spoke-tags.sh`
```text
[OK] [caddy] Pinned: caddy:2.8.4-alpine
[OK] [sovereign-daemon] Pinned: sovereign-daemon:1.0.0
[OK] [sovereign-web] Pinned: sovereign-web:1.0.0
[OK] [redis] Pinned: redis:7.4.2-alpine
[OK] [Dockerfile.daemon] Pinned MAJOR.MINOR base image (Story 11.4 pending patch pin): golang:1.27-alpine
[OK] [Dockerfile.daemon] Pinned MAJOR.MINOR base image (Story 11.4 pending patch pin): alpine:3.20
[OK] [web/Dockerfile] Temporary base image exception (Story 11.4 pending patch pin): node:24-alpine
[OK] [jellyfin] Pinned SemVer: jellyfin/jellyfin:12.2.0
[OK] [navidrome] Pinned SemVer: deluan/navidrome:0.54.5
[OK] [audiobookshelf] Pinned SemVer: advplyr/audiobookshelf:2.19.5
[OK] [paperless] Pinned SemVer: paperlessngx/paperless-ngx:3.3.1
[OK] [openwebui] Pinned SemVer: ghcr.io/open-webui/open-webui:0.12.0
[OK] [llama] Pinned build tag: ghcr.io/ggml-org/llama.cpp:b11647
[OK] Tag audit passed: all 13 spoke and gateway image tags satisfy strict version pinning.
```
Exited `0`.

### Daemon `-ldflags "-X 'main.AppVersion=v9.9.9-test'"` check
```text
=== API ===
{"status":"ok","version":"v9.9.9-test","database":"connected"}

=== LOG ===
{"time":"2027-01-01T16:02:25.570131331+01:00","level":"INFO","msg":"starting sovereign-daemon supervisor","version":"v9.9.9-test","addr":"127.0.0.1:18992","data_dir":"/tmp/sov-ver.5GK9nE/data"}
OK: both startup log and /api/v1/health report v9.9.9-test
```
Temp binary and data directory removed via `trap`. Exited `0`.

### `go test -race -count=1 ./cmd/sovereign-daemon`
```text
ok  	sovereign/cmd/sovereign-daemon	47.522s
```
Exited `0`.

### Workflow static check (`.github/workflows/release.yml`)
```text
OK: Zero ${{ ... }} inside any run: block (single- or multi-line)
L15:   contents: read
L22:       contents: read
L31:           fetch-depth: 0
L32:           ref: ${{ github.event.inputs.tag || github.ref }}
L124:       contents: read
L129:           fetch-depth: 0
L130:           ref: ${{ github.event.inputs.tag || github.ref }}
L168:       contents: write
L173:           fetch-depth: 0
L174:           ref: ${{ github.event.inputs.tag || github.ref }}
```
Exited `0`.

## Concerns

1. **Story 11.4 follow-up (`scripts/audit-spoke-tags.sh`):** `web/Dockerfile` uses `node:24-alpine` (`MAJOR-alpine`), while `Dockerfile.daemon` uses `golang:1.27-alpine` and `alpine:3.20` (`MAJOR.MINOR`). Story 11.2 temporarily permits `MAJOR.MINOR` Dockerfile tags and an exact-match exception for `node:24-alpine` only (other `MAJOR-alpine` tags like `redis:7-alpine` and `node:20-alpine` are rejected). Story 11.4 must bump all three to `MAJOR.MINOR.PATCH` and remove both temporary exceptions.
2. **`verify-remotes.sh` `--tags` empty-remote semantics:** In `E11-REQ-03f`/`03g`, non-zero `git ls-remote` exits always fail without local-ref fallback in both `-t` and `--tags` modes, empty `ls-remote` results fail in `-t` mode, and single-remote empty results fail in `--tags` mode (disparity); when both remotes succeed and genuinely contain zero tags, `--tags` exits `0` and prints a single `0` (`all 0 tag(s) identical`).

## Incidental Findings

- Neither `actionlint` nor `PyYAML` is installed in this environment; workflow validation used an indentation-aware Python block checker plus line-level checks.
- `scripts/publish-release.sh:226` invokes `extract-changelog.py` without `-f "$TARGET_REPO/CHANGELOG.md"`; left unchanged to keep the diff scoped to Story 11.2 (note for future hardening if `SOVEREIGN_DIR` is used without copying scripts).
- `scripts/extract-changelog.py` now resolves git `cwd` via `git rev-parse --show-toplevel` from the caller's working directory (falling back to the script's parent repo) so `--fallback-git` works correctly on fixture repos.
