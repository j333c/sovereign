---
type: epic
title: "Hardening & v1.0.0 Release Readiness"
parent: initiative-sovereign
covers: [FR3, FR15, FR19, FR22, FR23, FR24, FR25, FR26]
okrs: []
invariants: [INV-1, INV-2, INV-3, INV-4]
sources:
  - _bmad-output/initiative-sovereign/initiative-sovereign.md
companions: []
after: []
refined: true
risk: high
---

# Hardening & v1.0.0 Release Readiness

## Description

Following the full code review at `07e89f9` and the completed Phase 0 (`670b6fd`) and Phase 1 (`f259f01`) security and core-runtime fixes, Epic 11 closes every remaining web UX bug, release/CI defect, OpenAPI contract drift, architectural invariant gap, and documentation staleness item before cutting `v1.0.0-rc.3` and `v1.0.0` stable.

## Outcome

Sovereign ships as a verifiable, fully localized, strictly pinned, and contract-aligned `v1.0.0` appliance release whose web UI, CLI installer, release pipeline, and automated audits match actual runtime behavior.

## Invariants

- **INV-1 — Strict Image Pinning:** Every container image in `docker-compose.yml`, Dockerfiles, Go supervisor constants, and test fixtures shall use explicit `MAJOR.MINOR.PATCH` SemVer tags (or `^b[0-9]{4,}$` for `llama.cpp`), never floating tags.
- **INV-2 — Air-Gapped AI & Zero Socket Spoke Exposure:** `sovereign-ai` shall remain `internal: true` with no internet routing, Open WebUI shall route strictly via `sovereign-daemon:8080/v1`, and no spoke container shall mount `/var/run/docker.sock`.
- **INV-3 — Zero External Telemetry & Opt-In External Calls:** The web client shall emit zero external network requests, and optional external metadata lookups (MusicBrainz/CoverArtArchive) and UPnP/RemoteAccess shall require explicit user opt-in.
- **INV-4 — Contract & Localization Parity:** OpenAPI (`api/openapi.yaml`), generated types (`web/src/lib/api/schema.d.ts`), backend handlers, and all 4 locales (`en`, `de`, `es`, `fr`) shall stay aligned, including localized destructive confirmation tokens and calm consumer-grade error copy.

## Requirements

- **E11-REQ-01 — Web Client Bugs & Cross-Layer Parity:** Resolve AI rollback service ID mismatch (`"llama-server"` -> `"llama"`), AI slider `onKeyUp` unintended reload on non-value keys, broken `/guides#<topic>` and `/settings?tab=services` deep links, `/settings` initial auth flash and post-login reload, stale `DestructiveModal` error and missing post-reset redirect / preview toast, dropped `healthy -> stopped` SSE transitions, SSR hydration mismatches, `/drop` upload ID collisions and 422 mapping, and `StorageSettingsTab`/`ServicesSettingsTab`/`SystemSettingsTab` live data gaps.
- **E11-REQ-02 — Localized Destructive Token & Reset Parity:** Forward the user's entered confirmation token from `DestructiveModal` and support localized `RESET` tokens (`RESET`, `LÖSCHEN`, `ELIMINAR`, `SUPPRIMER`) on `POST /api/v1/system/factory-reset` matching `PREVIEW` behavior.
- **E11-REQ-03 — Release, Installer & CI Pipeline Integrity:** Fix `AppVersion` ldflags (`var AppVersion` + `-X 'main.AppVersion=${TAG}'`), `release.yml` script injection (`env:`), `contents: write` scoping, `fetch-depth: 0`, and missing test steps; fix `verify-remotes.sh` offline local-tag fallback and `TAG_COUNT` double-zero bug; fix `extract-changelog.py` trailing `---`/regex/sort bugs; expand `audit-spoke-tags.sh` to audit ALL Compose images (including `redis:7.4.2-alpine`) and Dockerfiles and pass `-u` in `audit-spoke-tags.yml`; fix `install.sh` offline `get_primary_ip`, `-s --` usage text, `--upgrade` channel validation, and dynamic systemd paths.
- **E11-REQ-04 — OpenAPI 3.1 Contract Alignment & Codegen:** Add `components.securitySchemes` and `401`/`403` responses on all protected routes, add `GET /api/v1/events`, include `"documents"` in `DropHistoryItem.category`, reconcile `activate`, `drop/upload`, `reboot`, and `factory-reset` contracts, replace wildcard `/api/v1/settings` schema with allowlisted fields, and regenerate `web/src/lib/api/schema.d.ts` via `npm --prefix web run codegen`.
- **E11-REQ-05 — Pinning, Invariants & Runtime Security Hygiene:** Pin Dockerfile base images (`golang`, `alpine`, `node`), align Node (22 vs 24) and Go (`1.27.2`), pin GitHub Actions to commit SHAs, replace `fedora:latest` in `tests/installer_test.sh`, add `no-new-privileges` to spawned spoke containers, route remaining `syscall.Statfs`/atomic writes through `internal/fsutil`, add opt-in guards for MusicBrainz/CoverArtArchive and disable Jellyfin UPnP/RemoteAccess by default, add SSRF dial guards in `model_downloader.go`, `webhook.go`, and `enrichment/client.go`, eliminate fabricated metrics and production `mock.go` leakage, and replace raw `err.Error()` leaks / hardcoded English UI strings with calm localized copy.
- **E11-REQ-06 — Docs, Governance, CI Static Analysis & Real-Machine Readiness:** Refresh `AGENTS.md` via `bmad-project-context` (noting the v7 `initiative-sovereign` layout), reconcile `deferred-work.md`, `README.md` RAM/disk thresholds, `SECURITY.md` PGP placeholder, `LICENSES.md`, and unify versions for `v1.0.0-rc.3`; add `go test -race`, `govulncheck`, `shellcheck`, `hadolint`, and `docker compose config` to CI; add a real-machine smoke checklist in `docs/`.

## Story Coverage Matrix

| Story | Chunky Vertical Slice | Requirements Covered | Binding Invariants |
| --- | --- | --- | --- |
| **S1** | Web client UX fixes, modal token forwarding & localized `RESET` parity | E11-REQ-01, E11-REQ-02 | INV-4 |
| **S2** | Release, installer, remote-verify & tag-audit pipeline hardening | E11-REQ-03 | INV-1 |
| **S3** | OpenAPI 3.1 contract alignment & regenerated TypeScript client | E11-REQ-04 | INV-4 |
| **S4** | Dockerfile/Actions pinning, `fsutil` consolidation, opt-in & security hygiene | E11-REQ-05 | INV-1, INV-2, INV-3, INV-4 |
| **S5** | Docs/AGENTS.md refresh, CI static analysis & real-machine smoke checklist | E11-REQ-06 | INV-1, INV-2, INV-3, INV-4 |

## Done when

- All 5 stories (`11.1`–`11.5`) reach `done` in `tickets/tickets.toml` with passing `go vet ./...`, `go test -race -count=1 ./...`, `npm --prefix web test`, `npm --prefix web run build`, `make test-scripts`, `scripts/audit-spoke-tags.sh`, and `docker compose config -q`.
- `audit-spoke-tags.sh` explicitly audits every image in `docker-compose.yml` (including `redis:7.4.2-alpine`) and Dockerfiles with zero floating tags.
- `AGENTS.md` reflects the BMad v7 `initiative-sovereign` layout and post-Phase 1 baseline.
- Real-machine smoke checklist is documented and ready for `v1.0.0-rc.3` validation.

## Boundaries

- Non-goal: Do not modify or move published git tags (`v1.0.0-rc.1`, `v1.0.0-rc.2`).
- Non-goal: Do not re-do Phase 0 (`670b6fd`) or Phase 1 (`f259f01`) fixes already merged on `main`.
- Non-goal: Do not introduce external fonts, analytics, or SaaS dependencies.

## References

- parent — _bmad-output/initiative-sovereign/initiative-sovereign.md, section Requirements
- companion — _bmad-output/initiative-sovereign/deferred-work.md
- architecture — _bmad-output/initiative-sovereign/architecture-sovereign-2026-10-15/architecture-sovereign-2026-10-15.md
- design — _bmad-output/initiative-sovereign/ux-sovereign-2026-10-15/DESIGN.md
- design — _bmad-output/initiative-sovereign/ux-sovereign-2026-10-15/EXPERIENCE.md

## Notes

- Decision: Created in BMad v7.3.0 `bmad-agent-po` ticket tree on 2027-01-01 after completing Phase 0 (`670b6fd`) and Phase 1 (`f259f01`).
- Decision: Target release tag after Epic 11 completion is `v1.0.0-rc.3`.
- Decision (2027-01-01): Sequencing — Story `11.3` follows `11.1` because it documents `11.1`'s new `preset` field and `factory-reset` confirmation fallbacks in `api/openapi.yaml`; Story `11.4` follows `11.2` (removing `11.2`'s temporary `MAJOR.MINOR` Dockerfile audit allowance) and `11.3` (ensuring OpenAPI/generated client types settle before sanitizing daemon error responses and UI copy); Story `11.5` follows `11.4` so CI static-analysis gates and docs reflect the final pinned, race-clean runtime state.
