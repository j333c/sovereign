---
id: 2
type: story
title: "Release, installer, remote-verify, and tag-audit pipeline hardening"
parent: epic-hardening-and-release-readiness
covers: [E11-REQ-03]
okrs: []
invariants: [INV-1]
context:
  - _bmad-output/initiative-sovereign/architecture-sovereign-2026-10-15/architecture-sovereign-2026-10-15.md
after: []
refined: true
hitl: false
risk: high
---

# Release, installer, remote-verify, and tag-audit pipeline hardening

## Description

This story hardens the build, release, verification, tag-audit, and host-installer pipelines so published binaries report the exact release version, CI workflows cannot execute untrusted expressions or silently skip checks, remote verification cannot report false parity offline, and tag audits cover every Compose and Dockerfile image.

- **Version injection:** Convert daemon `AppVersion` to a link-time-overridable variable and pass `-X 'main.AppVersion=${TAG}'` in release builds and `Dockerfile.daemon`.
- **Release workflow security & completeness:** Eliminate shell script injection in `.github/workflows/release.yml`, narrow `contents: write` strictly to the publish job, ensure full git history where tags/changelogs are read, and run `go vet`, `npm --prefix web run build`, and `verify_remotes_test.sh`.
- **Verification & changelog scripts:** Remove offline local-tag fallbacks and the double-zero `TAG_COUNT` bug in `scripts/verify-remotes.sh`, and fix `scripts/extract-changelog.py` trailing separators, heading regex anchoring, `removeprefix`, and SemVer fallback sorting.
- **Tag audit & installer reliability:** Expand `scripts/audit-spoke-tags.sh` to audit every `docker-compose.yml` image (including `redis:7.4.2-alpine`) and Dockerfile base images (temporarily permitting pinned `MAJOR.MINOR` Dockerfile tags until Story `11.4` upgrades them to `MAJOR.MINOR.PATCH` and removes the exception), pass `-u` in `.github/workflows/audit-spoke-tags.yml`, and fix `install.sh` offline IP detection, `-s --` usage text, `--upgrade` channel validation, and dynamic systemd paths.

## Requirements

- **E11-REQ-03a — Overridable daemon version:** WHEN the daemon is built with `-ldflags "-X 'main.AppVersion=<tag>'"`, the compiled binary shall report `<tag>` in startup logs and API version responses instead of `0.1.0`.
- **E11-REQ-03b — Release workflow ldflag target:** WHEN `.github/workflows/release.yml` or `Dockerfile.daemon` compiles `sovereign-daemon`, the build shall pass `-X 'main.AppVersion=${TAG}'` (using a Docker `ARG` defaulting to `0.1.0` for local container builds) rather than `main.Version`.
- **E11-REQ-03c — Release workflow injection guard:** WHEN `.github/workflows/release.yml` passes GitHub context expressions into shell steps, the workflow shall bind them through step `env:` variables rather than interpolating `${{ ... }}` inside `run:`.
- **E11-REQ-03d — Minimal release permissions:** WHEN `.github/workflows/release.yml` runs, only the GitHub Release publishing job shall hold `contents: write` permission; validation and build jobs shall run with read-only permissions.
- **E11-REQ-03e — Release checkout depth & ref:** WHEN `.github/workflows/release.yml` runs `build-binaries` or `publish-github-release`, each job shall check out with `fetch-depth: 0` (matching `validate-and-test`) and honor the requested `workflow_dispatch` tag ref.
- **E11-REQ-03e2 — Release validation parity:** WHEN `.github/workflows/release.yml` runs `validate-and-test`, the job shall execute `go vet ./...`, `npm --prefix web run build`, and `./tests/verify_remotes_test.sh` alongside the existing test steps.
- **E11-REQ-03f — Remote verification strictness:** IF `git ls-remote` fails or returns empty for a remote during `scripts/verify-remotes.sh` (`-t`/`--tag` or `--tags`), THEN the script shall fail with a non-zero exit code without falling back to local refs.
- **E11-REQ-03g — Tag count formatting:** WHEN `scripts/verify-remotes.sh --tags` reports zero tags, the script shall output a single `0` rather than `0\n0`.
- **E11-REQ-03h — Changelog heading anchoring:** WHEN `scripts/extract-changelog.py` matches a release heading in `CHANGELOG.md`, the script shall anchor the regex to line starts with multiline matching so inline mentions never match.
- **E11-REQ-03h2 — Changelog formatting cleanup:** WHEN `scripts/extract-changelog.py` outputs a section body or `--subject-only` title, the script shall strip only a single leading `v`/`V` prefix cleanly, remove trailing `---` horizontal rules, and omit surrounding `[...]` brackets on titles.
- **E11-REQ-03i — SemVer fallback ordering:** WHEN `scripts/extract-changelog.py` runs with `--fallback-git`, the script shall determine the previous tag using SemVer ordering rather than creator date.
- **E11-REQ-03j — Complete image tag auditing:** WHEN `scripts/audit-spoke-tags.sh` runs, the script shall enforce pinned tag validation on every image in `docker-compose.yml` (including `caddy`, `sovereign-daemon`, `sovereign-web`, and `redis:7.4.2-alpine`) and every `FROM` base image in `Dockerfile.daemon` and `web/Dockerfile` (temporarily permitting pinned `MAJOR.MINOR` Dockerfile tags until Story 11.4 upgrades them to `MAJOR.MINOR.PATCH`), failing on any floating or untagged image.
- **E11-REQ-03k — Upstream audit CI flag:** WHEN `.github/workflows/audit-spoke-tags.yml` invokes `scripts/audit-spoke-tags.sh`, the workflow shall pass `-u` (`--check-upstream`).
- **E11-REQ-03l — Offline installer IP lookup:** IF `hostname -I` or `ip route get 1.1.1.1` fails while `install.sh` runs offline, THEN `get_primary_ip` shall return `127.0.0.1` instead of aborting under `set -euo pipefail`.
- **E11-REQ-03m — Installer usage text:** WHEN `install.sh --help` prints the piped curl invocation, the text shall include `-s --` before `[OPTIONS]`.
- **E11-REQ-03n — Upgrade channel validation:** WHEN `install.sh --upgrade` reads `${DATA_DIR}/state/update_channel`, the script shall validate the loaded value against `stable|security-only|preview` and exit non-zero with a clear error message if the value is invalid.
- **E11-REQ-03o — Dynamic systemd unit paths:** WHEN `install.sh` generates the systemd unit file, the script shall interpolate `${INSTALL_DIR}` and the resolved `docker` binary path rather than hardcoding `/opt/sovereign` and `/usr/bin/docker`.

## Invariants & Boundaries

- Binding invariants: `INV-1` (Strict Image Pinning)
- Must not change: Existing published git tags (`v1.0.0-rc.1`, `v1.0.0-rc.2`), dual-remote push target definitions (`origin` and `github`), or the actual Dockerfile base image version bumps owned by Story 11.4 (Story 11.2 adds the audit check without blocking Story 11.4's pinning work — see Notes).

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E11-REQ-03a / 03b | Build daemon with `-ldflags "-X 'main.AppVersion=v1.0.0-rc.3'"` | Binary reports `v1.0.0-rc.3` via startup log / version endpoint (not `0.1.0`) | `go build` + CLI/unit check |
| E11-REQ-03c / 03d / 03e | Inspect `.github/workflows/release.yml` | Zero `${{ ... }}` inside `run:`; `contents: write` only on publish job; `fetch-depth: 0` on all 3 jobs; `go vet`, `npm run build`, and `verify_remotes_test.sh` present | Workflow inspection / `actionlint` if installed |
| E11-REQ-03f / 03g | Run `scripts/verify-remotes.sh` with failing/empty remote and zero tags | Non-zero exit code (no local-ref fallback); `TAG_COUNT` prints single `0` | `tests/verify_remotes_test.sh` |
| E11-REQ-03h / 03i | Run `scripts/extract-changelog.py` on fixture with `---`, inline `[v1.0.0]`, `--subject-only`, and out-of-order git tag dates | Clean body without trailing `---`, anchored match only, no brackets, SemVer-ordered previous tag | Python fixture test / `tests/publish_release_test.sh` |
| E11-REQ-03j / 03k | Run `scripts/audit-spoke-tags.sh` against valid repo and fixtures with floating `redis:7-alpine` / Dockerfile `:alpine` | Valid repo passes; floating `redis` or Dockerfile base image fails; workflow passes `-u` | `tests/audit_spoke_tags_test.sh` + `scripts/audit-spoke-tags.sh` |
| E11-REQ-03l / 03m / 03n / 03o | Run `install.sh` tests with offline IP lookup, `--help`, corrupt `--upgrade` channel file, and custom `INSTALL_DIR` | Clean fallback IP; `-s --` in usage; invalid channel rejected; unit file uses dynamic paths | `tests/installer_test.sh` |

Verify: Run `bash -n install.sh scripts/*.sh tests/*.sh && make test-scripts && scripts/audit-spoke-tags.sh`; confirm every Compose image (including `redis:7.4.2-alpine`) and Dockerfile base image is reported in audit output, and a daemon built with `-X 'main.AppVersion=v9.9.9-test'` reports `v9.9.9-test`.

## References

- parent — `_bmad-output/initiative-sovereign/tickets/epic-hardening-and-release-readiness/epic-hardening-and-release-readiness.md`, section Requirements
- architecture — `_bmad-output/initiative-sovereign/architecture-sovereign-2026-10-15/architecture-sovereign-2026-10-15.md`, section `Invariants & Rules` (`AD-2`)

## Notes

- Risk rationale: `high` — defects in the release workflow, remote parity verifier, tag auditor, or host installer can ship broken/misversioned binaries, mask missing remote tags, or break fresh/upgrade appliance installs.
- **Extra high-risk check (beyond criteria):** Execute a dry-run of `scripts/publish-release.sh` (or simulated bare-remote push test inside `tests/publish_release_test.sh`) verifying end-to-end tag creation, changelog extraction into the annotated tag body, and `verify-remotes.sh` parity check with zero local-ref false positives before merging.
- Decision (2027-01-01): `audit-spoke-tags.sh` allows pinned non-floating `MAJOR.MINOR` tags on Dockerfile base images (`golang:1.27-alpine`, `alpine:3.20`, `node:24-alpine`) during Story 11.2 so Story 11.4 owns bumping them to full `MAJOR.MINOR.PATCH` pins.
- Decision (2027-01-01): `install.sh` allows `INSTALL_DIR`, `DATA_DIR`, and `SYSTEMD_UNIT` overrides via `:-` defaults so `tests/installer_test.sh` and non-default hosts can verify dynamic systemd unit generation safely.
- Code audit note: `validate-and-test` in `.github/workflows/release.yml` already sets `fetch-depth: 0` (line 29); `build-binaries` (line 106) and `publish-github-release` (line 144) still need it plus explicit `ref:` handling for `workflow_dispatch`.
- Code audit anchors (`HEAD`): `cmd/sovereign-daemon/server.go`, `.github/workflows/release.yml`, `.github/workflows/audit-spoke-tags.yml`, `Dockerfile.daemon`, `web/Dockerfile`, `scripts/verify-remotes.sh`, `scripts/extract-changelog.py`, `scripts/audit-spoke-tags.sh`, `install.sh` (symlinked at `scripts/install.sh`), `tests/{audit_spoke_tags,installer,publish_release,verify_remotes}_test.sh`.
