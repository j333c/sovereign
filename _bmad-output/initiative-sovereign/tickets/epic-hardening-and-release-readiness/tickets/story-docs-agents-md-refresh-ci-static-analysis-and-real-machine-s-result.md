---
title: "Docs, AGENTS.md refresh, CI static analysis, and real-machine smoke checklist"
ticket: 5
status: built
baseline_revision: "d3ef8197ff7249da7add1ba1226010ffa9e7e89e"
branch: "feat/epic-11-hardening"
---

# Story 11.5 Result — Docs, AGENTS.md refresh, CI static analysis, and real-machine smoke checklist

## Summary

Executed after user approved proceeding without a PGP key (2027-01-01). Refreshed `AGENTS.md`, reconciled `deferred-work.md`, aligned `README.md` installer/tier thresholds, cleaned `SECURITY.md` (removed placeholder PGP fingerprint, updated SemVer/`release/v*`/`hotfix/v*` support policy, pointed to `security@crins.de` and GitHub private security advisories), added Redis + complete MIT notices in `LICENSES.md` / `docs/licenses/README.md` / `README.md`, aligned version metadata to `v1.0.0-rc.3` (plus regenerated `web/src/lib/api/schema.d.ts`), added CI static-analysis gates in `.github/workflows/ci.yml` with verified commit SHAs, and authored [docs/real-machine-smoke-checklist.md](file:///home/jens/Projekte/sovereign/docs/real-machine-smoke-checklist.md).

Did NOT modify published git tags (`v1.0.0-rc.1`, `v1.0.0-rc.2`), did NOT run `scripts/publish-release.sh`, and did NOT invent a PGP key/fingerprint.

## Changed Files

- `AGENTS.md`
- `_bmad-output/initiative-sovereign/deferred-work.md`
- `README.md`
- `SECURITY.md`
- `LICENSES.md`
- `docs/licenses/README.md`
- `docs/real-machine-smoke-checklist.md`
- `CHANGELOG.md`
- `web/package.json`
- `api/openapi.yaml`
- `web/src/lib/api/schema.d.ts` (regenerated via `npm --prefix web run codegen`)
- `docker-compose.yml`
- `internal/supervisor/discovery.go`
- `internal/enrichment/client.go`
- `web/src/app/settings/page.tsx`
- `.github/workflows/ci.yml`

## Verification & AC Proof

| ID | Status | Evidence |
| --- | --- | --- |
| `E11-REQ-06a` / `E11-REQ-06` (`AGENTS.md` refresh) | PASS | Updated verification stamp (`2027-01-01` against `71b0632`), replaced v6 `planning-artifacts`/`implementation-artifacts` paths with `_bmad-output/initiative-sovereign/`, added `go test -race -count=1 ./...` and post-Phase 1/Epic 11 rules |
| `E11-REQ-06b` (`deferred-work.md` reconciliation) | PASS | Marked Stories `8.2`, `8.3`, and `8.4` completed and closed in Epic 8 |
| `E11-REQ-06c` (`README.md` thresholds) | PASS | RAM (`< 2 GB` warns, `4 GB+` recommended), disk (`< 10 GB` fails, `10–20 GB` warns, `20 GB+` recommended), and Light tier storage (`64 GB SSD (OS) + 250 GB–1 TB`) match `install.sh` and `docs/hardware/TIERS.md` |
| `E11-REQ-06d` (`SECURITY.md` hygiene) | PASS | Removed `SOVEREIGN-SECURITY-PGP-KEY-4096-CRINS`; directs reporters to `security@crins.de` / GitHub private security advisories; updated SemVer / `release/v*` / `hotfix/v*` support table; `internal/compliance` and `web` compliance tests pass |
| `E11-REQ-06e` (License attribution) | PASS | Added Redis (`redis:7.4.2-alpine`, BSD-3-Clause with upstream 7.4.2 license note) and replaced truncated `...` MIT terms for Open WebUI and `llama.cpp` with complete MIT notices in `LICENSES.md`, `docs/licenses/README.md`, and `README.md` |
| `E11-REQ-06f` (`v1.0.0-rc.3` version alignment) | PASS | Added `## [v1.0.0-rc.3] - 2027-01-01` in `CHANGELOG.md` (`python3 scripts/extract-changelog.py v1.0.0-rc.3 --subject-only` -> `v1.0.0-rc.3 - 2027-01-01`); aligned `web/package.json`, `api/openapi.yaml`, `schema.d.ts`, `docker-compose.yml`, `discovery.go`, `client.go`, `settings/page.tsx` |
| `E11-REQ-06g` (CI static-analysis gates) | PASS (CI-only tools noted) | Added `go test -race -count=1 ./...`, `golang/govulncheck-action@032d45514ae346b1db93c04b0c90b841c370344f # v1.1.0`, `shellcheck install.sh scripts/*.sh tests/*.sh`, `hadolint/hadolint-action@06be81baf89a55ffd0e24b8f04a4185738dd3387 # v3.5.0` (both Dockerfiles), and `docker compose config -q`. `govulncheck`, `shellcheck`, and `hadolint` are not installed locally (`NOT VERIFIED` locally; verified in CI on push) |
| `E11-REQ-06h` (Real-machine smoke checklist) | PASS (authored; hardware run pending human) | Created `docs/real-machine-smoke-checklist.md` covering clean install, Caddy local TLS, spoke activate/upgrade/rollback, offline/power-loss recovery, destructive safeguards, and clean uninstall |
| `INV-1`, `INV-2`, `INV-3`, `INV-4` | PASS | `audit-spoke-tags.sh` (13/13 strict), `docker compose config -q`, `go vet ./...`, `go test -race -count=1 ./...` (17/17 packages), `npm --prefix web test` (209/209), `make test-scripts` (64/64) |

## Verification Output

- `npm --prefix web run codegen` — regenerated `@example 1.0.0-rc.3` cleanly in `web/src/lib/api/schema.d.ts`
- `python3 scripts/extract-changelog.py v1.0.0-rc.3 --subject-only` — `v1.0.0-rc.3 - 2027-01-01`
- `docker compose config -q` — PASS
- `./scripts/audit-spoke-tags.sh` — PASS (13/13 pinned, strict mode)
- `go vet ./... && go test -race -count=1 ./...` — PASS (17/17 packages)
- `npm --prefix web test` — PASS (`tsc --noEmit`, 209/209 tests, 21/21 suites)
- `make test-scripts` — PASS (64/64: `verify_remotes` 20, `installer` 19, `audit_spoke_tags` 12, `publish_release` 13)

## Remaining Human Step

- Execute `docs/real-machine-smoke-checklist.md` on physical Linux hardware and run `scripts/publish-release.sh v1.0.0-rc.3` (or `make publish-release TAG=v1.0.0-rc.3`) when ready.
