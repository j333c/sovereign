---
type: epic-result
epic: epic-hardening-and-release-readiness
status: built
interactive: false
review: medium
baseline_revision: d3ef8197ff7249da7add1ba1226010ffa9e7e89e
integration_branch: feat/epic-11-hardening
---

# Epic 11 Result — Hardening & v1.0.0 Release Readiness

## Execution Settings

- **Integration branch:** `feat/epic-11-hardening` (branched from `main` at `d3ef8197ff7249da7add1ba1226010ffa9e7e89e`)
- **Review level:** `medium` (3-group independent two-pass integration review: Go/Security/OpenAPI, Web/i18n, CI/Release/Installer)
- **Commit mode:** `local` (no pushes performed to `origin` or `github`)
- **Worktrees:** Temporary `wt-11-2` merged at `c7e37f1` and removed cleanly; `git worktree list` shows only the primary repo.

## Story Status

| Story | Title | Risk | HITL | Status | Result File | Commit(s) | Notes |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 11.1 | Web client UX fixes, modal token forwarding, and localized RESET parity | medium | false | built | [story-11.1-result.md](./tickets/story-web-client-ux-fixes-modal-token-forwarding-and-localized-res-result.md) | `88ecb46`, `1de26f0`, fix `86fad12` | Review fixed HTTP 507 byte counts, remaining hardcoded English fallbacks, stale `?tab=`, `preset` casts |
| 11.2 | Release, installer, remote-verify, and tag-audit pipeline hardening | high | false | built | [story-11.2-result.md](./tickets/story-release-installer-remote-verify-and-tag-audit-pipeline-harde-result.md) | `63ba396`, `b3570b2`, merge `c7e37f1`, fix `86fad12` | Extra bare-remote publish/verify test passed; review fixed `extract-changelog.py` caller-repo default & `[ \t]*` regex |
| 11.3 | OpenAPI 3.1 contract alignment and TypeScript client codegen | medium | false | built | [story-11.3-result.md](./tickets/story-openapi-3-1-contract-alignment-and-typescript-client-codegen-result.md) | `8492809`, `ceff9aa` | 45/45 protected routes, 42/42 `503`s, double-run codegen idempotent |
| 11.4 | Pinning, fsutil consolidation, opt-in privacy, and runtime security hygiene | high | false | built | [story-11.4-result.md](./tickets/story-pinning-fsutil-consolidation-opt-in-privacy-and-runtime-secu-result.md) | `0951a4b`, `cd2c775`, fix `86fad12` | Removed Story 11.2 temp audit exceptions; review fixed 16 `%v` leaks, `0.0.0.0/8` + `Proxy=nil` + multi-addr SSRF, fail-fast `ErrSSRFBlocked` |
| 11.5 | Docs, AGENTS.md refresh, CI static analysis, and real-machine smoke checklist | low | true | built | [story-11.5-result.md](./tickets/story-docs-agents-md-refresh-ci-static-analysis-and-real-machine-s-result.md) | Story 11.5 commit | User approved without PGP key; docs/versions/CI gates/checklist complete (physical hardware smoke run remains a human step before cutting `v1.0.0`) |

## Review

- **Requested / Executed:** `medium` — 3 fresh read-only `research` reviewers ran two-pass review (Pass 1 spec-blind, Pass 2 against Epic 11 + story tickets) across:
  - **Reviewer A (Go, Security, OpenAPI & cross-group contracts):** 0 critical, 2 high, 3 medium, 1 low.
  - **Reviewer B (Web Client & i18n):** 0 critical, 1 high, 2 medium, 4 low.
  - **Reviewer C (CI, Release, Installer & Scripts):** 0 critical, 0 high, 1 medium, 1 low.
- **Confirmed & Fixed in `86fad12`:**
  - **[HIGH, A+B deduplicated]** `handlers_ai.go` now unwraps `*ai.StorageSpaceError` and preserves `available %d bytes, required %d bytes (including %d bytes safety buffer)` in HTTP 507 `detail`, verified by regex assertions in `TestModelDownload_InsufficientStorage`.
  - **[HIGH, A]** Removed all 16 remaining `fmt.Sprintf("...%v", err)` leaks in `handlers_ai.go`, `handlers_services.go`, and `handlers_documents.go` with server-side logging; leak scan reported 0 hits.
  - **[MEDIUM, A]** Hardened `internal/netutil/ssrf.go` (`0.0.0.0/8` blocked, `transport.Proxy = nil`, multi-addr dial fallback) and added unit tests.
  - **[MEDIUM, A]** Made `StartDownload` fail fast on `netutil.ErrSSRFBlocked` (calm HTTP `400` without spawning a job) and guarded `m.getHTTPClient()` with `RLock`.
  - **[MEDIUM, B]** Localized remaining hardcoded English UI strings and error fallbacks in `AISettingsTab.tsx`, `ServicesSettingsTab.tsx`, `settings/page.tsx`, `page.tsx`, and `setup/page.tsx` across `en`/`de`/`es`/`fr` (including `setup.ts`).
  - **[MEDIUM+LOW, C]** `extract-changelog.py` now defaults `CHANGELOG.md` via `resolve_git_cwd(repo_root)` and uses single-line `[ \t]*` matching; `publish-release.sh` passes `-f "$TARGET_REPO/CHANGELOG.md"`; `tests/publish_release_test.sh` uses a fixture-only tag plus multiline heading non-match test.
  - **[LOW, A+B]** `ErrExternalMetadataDisabled` logged at `Debug`; `strings.TrimSpace` on preview confirmation fallback; `fsutil.DiskUsage` reuses `statfsExistingParent`; `selectTab` clears stale `?tab=` via `replaceState`; removed stale `preset` casts; documented `DestructiveModal.errorMessage` contract; cleaned up `SystemSettingsTab` toast timer on unmount.
- **Ruled / Deferred (not blocking `11.1`–`11.4`):**
  - `SystemSettingsTab` `update_window` has no daemon API field (`GET /api/v1/settings` and `boot-status` omit it) — keeps honest `"—"` display rather than fabricating `"03:00 AM"`.
  - `DownloadArtwork` strict opt-in disables TMDb posters when `TMDB_API_KEY` is set without an explicit settings toggle — preserved `E11-REQ-05g` privacy default; noisy `Warn` downgraded to `Debug`.
  - Post-login benign duplicate loader call on `/settings` — left unchanged to keep diff minimal.
  - Pre-existing `scripts/audit-spoke-tags.sh` unbound variable when Go files are missing under `-u -s <dir>` — out of scope for Epic 11 diff.
- **Cannot Verify From Diff / Unverified Risks:**
  - `next@16.4.1` triggers a security advisory nudge during `next build` (first run exited with `SecurityFatalError`, retry succeeded cleanly with warning). Upgrade left for a separate decision.
  - Live GitHub Actions runner execution, `actionlint`, `shellcheck`, `hadolint`, `govulncheck`, and live registry `--check-upstream` checks (`-u`).
  - Real-machine Linux hardware verification (Docker `no-new-privileges`, sysfs/procfs telemetry, live Home Assistant LAN webhook delivery, clean install/upgrade/rollback/uninstall) — covered by Story `11.5`.

## Verification & AC Proof

| Requirement / Invariant / Done-when | Status | Evidence |
| --- | --- | --- |
| `E11-REQ-01` — Web client bugs & cross-layer parity | PASS | [story-11.1-result.md](./tickets/story-web-client-ux-fixes-modal-token-forwarding-and-localized-res-result.md) + fix `86fad12` (`npm --prefix web test` 209/209, `build` 10/10, `TestModelDownload_InsufficientStorage` byte-count regex PASS) |
| `E11-REQ-02` — Localized destructive token & reset parity | PASS | [story-11.1-result.md](./tickets/story-web-client-ux-fixes-modal-token-forwarding-and-localized-res-result.md) + live daemon smoke check (`POST /api/v1/system/factory-reset` with `"WRONG"` -> calm HTTP `400`) |
| `E11-REQ-03` — Release, installer & CI pipeline integrity | PASS | [story-11.2-result.md](./tickets/story-release-installer-remote-verify-and-tag-audit-pipeline-harde-result.md) + fix `86fad12` (`make test-scripts` 64/64 incl. bare-remote publish/verify test, live ldflags `v9.9.9-smoke` verified on `/api/v1/health`) |
| `E11-REQ-04` — OpenAPI 3.1 contract alignment & codegen | PASS | [story-11.3-result.md](./tickets/story-openapi-3-1-contract-alignment-and-typescript-client-codegen-result.md) (45/45 protected routes, 42/42 `503`s, double-run `codegen` idempotent PASS) |
| `E11-REQ-05` — Pinning, invariants & runtime security hygiene | PASS | [story-11.4-result.md](./tickets/story-pinning-fsutil-consolidation-opt-in-privacy-and-runtime-secu-result.md) + fix `86fad12` (`go vet ./...`, `go test -race -count=1 ./...` 16/16, `audit-spoke-tags.sh` 13/13 strict, 0 `writeProblem` leaks, SSRF `0.0.0.0/8` + `Proxy=nil` + multi-addr tests) |
| `E11-REQ-06` — Docs, governance, CI static analysis & real-machine checklist | PASS | [story-11.5-result.md](./tickets/story-docs-agents-md-refresh-ci-static-analysis-and-real-machine-s-result.md) (`AGENTS.md`, `deferred-work.md`, `README.md`, `SECURITY.md`, `LICENSES.md`, `CHANGELOG.md`, `v1.0.0-rc.3` alignment, `ci.yml` static-analysis gates, `docs/real-machine-smoke-checklist.md`; hardware run pending human before `v1.0.0`) |
| `INV-1` — Strict Image Pinning | PASS | `audit-spoke-tags.sh` 13/13 strict (zero temporary exceptions); Dockerfiles, Compose, `tests/installer_test.sh`, and all 17 GitHub Actions `uses:` pinned |
| `INV-2` — Air-Gapped AI & Zero Socket Spoke Exposure | PASS | `sovereign-ai` remains `internal: true`, only `sovereign-daemon` mounts `docker.sock`, `SecurityOpt: ["no-new-privileges:true"]` verified in unit tests |
| `INV-3` — Zero External Telemetry & Opt-In External Calls | PASS | Web client zero external telemetry verified by Reviewer B; MusicBrainz/CoverArtArchive/artwork gated behind opt-in; Jellyfin UPnP/RemoteAccess default `false`; SSRF guards verified |
| `INV-4` — Contract & Localization Parity | PASS | `api/openapi.yaml`, `schema.d.ts`, daemon handlers, and 4 locales (`en`/`de`/`es`/`fr`) aligned with 100% key/placeholder parity and calm copy |
| Done when: `go vet`, `go test -race`, `web test`, `web build`, `test-scripts`, `audit-spoke-tags.sh`, `docker compose config -q` | PASS | All 7 suites exited `0` at `86fad12` |
| Done when: All 5 stories reach `done` + `AGENTS.md` refreshed + smoke checklist ready | PASS | `11.1`–`11.5` are `built` & verified; `AGENTS.md` refreshed for `initiative-sovereign`; `docs/real-machine-smoke-checklist.md` ready for human execution |

## Integrated Verification Output (`86fad12`)

- `go vet ./...` — PASS
- `go test -race -count=1 ./...` — PASS (16/16 packages)
- `npm --prefix web test` — PASS (`tsc --noEmit`, 209/209 tests, 21/21 suites)
- `npm --prefix web run build` — PASS (10/10 static routes; Next.js 16.4.1 advisory warning on retry)
- `make test-scripts` — PASS (`verify_remotes` 20/20, `installer` 19/19 incl. live container matrix, `audit_spoke_tags` 12/12, `publish_release` 13/13)
- `./scripts/audit-spoke-tags.sh` — PASS (13/13 pinned, strict mode)
- `docker compose config -q` — PASS
- `npm --prefix web run codegen` double-run — PASS (idempotent, 0 diff)
- Live daemon boundary smoke check (`-ldflags "-X 'main.AppVersion=v9.9.9-smoke'"`) — PASS (`/api/v1/health` returned `v9.9.9-smoke`, `factory-reset` `"WRONG"` returned calm HTTP `400`, zero mock fallback in startup logs)
- `writeProblem` leak scan — PASS (0 raw `err.Error()` or `fmt.Sprintf("...%v", err)` hits)

## Rulings & Notes

- **Ruling (2027-01-01):** Integration branch `feat/epic-11-hardening` created from `main` (`d3ef819`) so multi-story changes do not land directly on `main` without review.
- **Ruling (2027-01-01):** Story `11.5` (`hitl: true`) marked `blocked` prior to dispatch per orchestrated build rules; Stories `11.1`–`11.4` proceeded independently.
- **Ruling (2027-01-01):** Left `SystemSettingsTab` `update_window` as `"—"` until update-window scheduling is exposed server-side, and left `DownloadArtwork` privacy opt-in strict pending user decision on TMDb posters.
- **Note (`tickets.py trace`):** `tickets.py trace` flags parent-level umbrella IDs (`E11-REQ-01`..`05`, `INV-2`, `INV-3`) as missing literal strings in child result files because children cite granular sub-IDs (`E11-REQ-01a`..`05n`); all umbrella IDs are rolled up above.
- **Toolchain observed:** `go1.27.2`, `node v24.24.0`, `npm 12.2.3`, `python3 3.14.11`, `docker`, `jq`. Not installed locally: `shellcheck`, `hadolint`, `govulncheck`, `actionlint`.
