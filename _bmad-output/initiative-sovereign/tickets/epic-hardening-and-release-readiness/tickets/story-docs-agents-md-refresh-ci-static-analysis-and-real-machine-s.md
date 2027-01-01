---
id: 5
type: story
title: "Docs, AGENTS.md refresh, CI static analysis, and real-machine smoke checklist"
parent: epic-hardening-and-release-readiness
covers: [E11-REQ-06]
okrs: []
invariants: [INV-1, INV-2, INV-3, INV-4]
context:
  - AGENTS.md
  - README.md
  - SECURITY.md
  - LICENSES.md
  - CHANGELOG.md
  - api/openapi.yaml
  - docker-compose.yml
  - web/package.json
  - docs/licenses/README.md
  - docs/hardware/TIERS.md
  - install.sh
  - .github/workflows/ci.yml
  - _bmad-output/initiative-sovereign/deferred-work.md
after: [4]
refined: true
hitl: true
risk: low
---

# Docs, AGENTS.md refresh, CI static analysis, and real-machine smoke checklist

## Description

This story refreshes project documentation and agent context for the BMad v7 `initiative-sovereign` layout, adds missing static-analysis gates to CI, prepares version metadata for `v1.0.0-rc.3`, and publishes a real-machine smoke verification checklist. **Human-in-the-loop step:** After automated checks pass, a human operator executes the smoke checklist on physical Linux hardware before cutting `v1.0.0` stable (and supplies a real PGP fingerprint if `SECURITY.md` should publish one).

- **Agent context & governance docs:** Refresh `AGENTS.md` via `bmad-project-context` (updating date/commit stamp, v7 `initiative-sovereign` paths, and `-race` verification command), reconcile completed Story 8.2/8.3/8.4 entries in `deferred-work.md`, align `README.md` RAM/disk thresholds with `install.sh`, fix the `SECURITY.md` PGP placeholder, and add missing `redis` (and complete MIT notices) in `LICENSES.md` / `docs/licenses/README.md` / `README.md`.
- **Version metadata for `v1.0.0-rc.3`:** Unify stale `0.1.0` / `1.0.0` metadata across `CHANGELOG.md`, `web/package.json`, `api/openapi.yaml`, `docker-compose.yml`, `internal/supervisor/discovery.go`, `internal/enrichment/client.go`, and `web/src/app/settings/page.tsx` (and affected test assertions).
- **CI static analysis & real-machine checklist:** Building on Story `11.4`'s pinned Dockerfiles/Actions, strict `audit-spoke-tags.sh`, and green `-race` suite, add `go test -race`, `govulncheck`, `shellcheck`, `hadolint`, and `docker compose config` to `.github/workflows/ci.yml`, and author a concise real-machine smoke checklist under `docs/`.

## Requirements

- **E11-REQ-06a — `AGENTS.md` refresh:** WHEN `AGENTS.md` is refreshed via `bmad-project-context`, the managed context block shall reference `HEAD`, the BMad v7 `_bmad-output/initiative-sovereign/` layout (removing stale v6 `planning-artifacts`/`implementation-artifacts` references), and `go test -race -count=1 ./...`.
- **E11-REQ-06b — Deferred work reconciliation:** WHEN `_bmad-output/initiative-sovereign/deferred-work.md` is updated, the file shall mark or clear completed Stories `8.2`, `8.3`, and `8.4` so it reflects current repo state.
- **E11-REQ-06c — Accurate installer thresholds:** WHEN `README.md` describes host installer validation thresholds, the wording shall match `install.sh` (`< 2 GB` RAM warns with `4 GB+` recommended; `< 10 GB` disk hard-fails; `10–20 GB` disk warns with `20 GB+` recommended) and align Light tier storage text with `docs/hardware/TIERS.md`.
- **E11-REQ-06d — `SECURITY.md` hygiene:** WHEN `SECURITY.md` is updated, the file shall remove the placeholder PGP fingerprint `SOVEREIGN-SECURITY-PGP-KEY-4096-CRINS` (replacing it only with a real owner-supplied fingerprint or plain encrypted-contact instructions) and list the actual SemVer / `release/v*` / `hotfix/v*` support policy.
- **E11-REQ-06e — License attribution completeness:** WHEN `LICENSES.md`, `docs/licenses/README.md`, and `README.md` list bundled workloads, they shall include Redis (`redis:7.4.2-alpine`, BSD-3-Clause) and replace truncated `...` MIT license notices for Open WebUI and `llama.cpp` with complete notices.
- **E11-REQ-06f — `v1.0.0-rc.3` version alignment:** WHEN version metadata is prepared for `v1.0.0-rc.3`, `CHANGELOG.md` shall include a `## [v1.0.0-rc.3] - YYYY-MM-DD` entry summarizing Epic 11 changes, and stale default/package/compose versions (`web/package.json`, `api/openapi.yaml`, `docker-compose.yml`, `internal/supervisor/discovery.go`, `internal/enrichment/client.go`, `web/src/app/settings/page.tsx`) shall align to `1.0.0-rc.3` / `v1.0.0-rc.3` (without modifying already-published git tags).
- **E11-REQ-06g — CI static-analysis gates:** WHEN `.github/workflows/ci.yml` runs on pull requests and pushes, the workflow shall execute `go test -race -count=1 ./...`, `govulncheck`, `shellcheck`, `hadolint`, and `docker compose config -q`.
- **E11-REQ-06h — Real-machine smoke checklist:** WHEN a human operator prepares to validate `v1.0.0-rc.3` on physical Linux hardware, `docs/` shall contain a concise smoke verification checklist covering clean install, Caddy local TLS, spoke activate/upgrade/rollback, offline/power-loss recovery, and clean uninstall.

## Invariants & Boundaries

- Binding invariants: `INV-1` (Strict Image Pinning), `INV-2` (Air-Gapped AI & Zero Socket Spoke Exposure), `INV-3` (Zero External Telemetry & Opt-In External Calls), `INV-4` (Contract & Localization Parity)
- Must not change: Existing published git tags (`v1.0.0-rc.1`, `v1.0.0-rc.2`). Do not run `scripts/publish-release.sh` or tag `v1.0.0-rc.3` automatically — human reviews and triggers release publishing after smoke verification. Do not invent a PGP key or fingerprint.

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E11-REQ-06a / 06b | Inspect `AGENTS.md` and `deferred-work.md` | `AGENTS.md` references `initiative-sovereign`, `-race`, and current HEAD; Stories 8.2–8.4 reconciled | Manual inspection |
| E11-REQ-06c / 06d / 06e | Inspect `README.md`, `SECURITY.md`, `LICENSES.md`, `docs/licenses/README.md` | Thresholds match `install.sh`; no placeholder PGP fingerprint; Redis + complete MIT notices present | Manual inspection + compliance test |
| E11-REQ-06f | Inspect `CHANGELOG.md` and version refs across repo | `[v1.0.0-rc.3]` entry extracts cleanly with `scripts/extract-changelog.py`; versions consistent | `python3 scripts/extract-changelog.py` + `npm --prefix web run codegen` check |
| E11-REQ-06g | Inspect and run `.github/workflows/ci.yml` checks locally / in CI | `go test -race`, `govulncheck`, `shellcheck`, `hadolint`, and `docker compose config -q` pass | CI run / local CLI checks |
| E11-REQ-06h | Review new checklist file under `docs/` | Covers clean install, TLS, activate/upgrade/rollback, offline/power-loss recovery, uninstall (human executes on hardware) | Checklist review + HITL run |

Verify: Run `go test -race -count=1 ./... && npm --prefix web test && make test-scripts && scripts/audit-spoke-tags.sh && docker compose config -q && python3 scripts/extract-changelog.py v1.0.0-rc.3`; confirm `AGENTS.md` matches `initiative-sovereign` and the `docs/` real-machine smoke checklist is ready for human execution.

## References

- parent — `_bmad-output/initiative-sovereign/tickets/epic-hardening-and-release-readiness/epic-hardening-and-release-readiness.md`, section Requirements
- doc — `AGENTS.md`
- doc — `README.md`
- doc — `SECURITY.md`
- doc — `LICENSES.md`
- doc — `CHANGELOG.md`
- contract — `api/openapi.yaml`
- config — `docker-compose.yml`, `web/package.json`
- doc — `docs/licenses/README.md`, `docs/hardware/TIERS.md`
- script — `install.sh`
- ci — `.github/workflows/ci.yml`
- companion — `_bmad-output/initiative-sovereign/deferred-work.md`

## Notes

- Risk rationale: `low` — documentation, metadata, checklist authoring, and additive CI gates carry low runtime blast radius; CI failures are caught pre-merge.
- Human-in-the-loop steps: (1) Optionally supply a real 40-hex-char PGP fingerprint if `SECURITY.md` should list one, and (2) execute the new `docs/` real-machine smoke checklist on physical Linux hardware before cutting `v1.0.0` stable.
- Decision (2027-01-01): Unless a real 40-hex-char PGP fingerprint is supplied during Story 11.5 execution, `SECURITY.md` removes the placeholder fingerprint line and directs reporters to `security@crins.de` / GitHub private security advisories instead of keeping a fake key ID.
- Decision (2027-01-01): `docker-compose.yml` image tags for `sovereign-daemon` and `sovereign-web` align with the target release (`1.0.0-rc.3`, updating to `1.0.0` at final stable cut).
- Code audit anchors (`HEAD`): `AGENTS.md`, `_bmad-output/initiative-sovereign/deferred-work.md`, `README.md`, `SECURITY.md`, `LICENSES.md`, `docs/licenses/README.md`, `docs/hardware/TIERS.md`, `CHANGELOG.md`, `web/package.json`, `api/openapi.yaml`, `docker-compose.yml`, `internal/supervisor/discovery.go`, `internal/enrichment/client.go`, `web/src/app/settings/page.tsx`, `.github/workflows/ci.yml`.
