---
id: 4
type: story
title: "Pinning, fsutil consolidation, opt-in privacy, and runtime security hygiene"
parent: epic-hardening-and-release-readiness
covers: [E11-REQ-05]
okrs: []
invariants: [INV-1, INV-2, INV-3, INV-4]
context:
  - _bmad-output/initiative-sovereign/architecture-sovereign-2026-10-15/architecture-sovereign-2026-10-15.md
  - _bmad-output/initiative-sovereign/ux-sovereign-2026-10-15/DESIGN.md
  - _bmad-output/initiative-sovereign/ux-sovereign-2026-10-15/EXPERIENCE.md
  - _bmad-output/initiative-sovereign/tickets/epic-hardening-and-release-readiness/tickets/story-release-installer-remote-verify-and-tag-audit-pipeline-harde.md
after: [2, 3]
refined: true
hitl: false
risk: high
---

# Pinning, fsutil consolidation, opt-in privacy, and runtime security hygiene

## Description

This story closes every remaining supply-chain pinning, container hardening, privacy opt-in, SSRF, `fsutil` consolidation, mock leakage, and calm-error hygiene gap across the Sovereign daemon, web client, workflows, and test fixtures.

- **Strict pinning (`INV-1`):** Pin Dockerfile base images (`golang`, `alpine`, `node`) to exact `MAJOR.MINOR.PATCH` tags (removing Story `11.2`'s temporary `MAJOR.MINOR` audit exception), align Node versions across Dockerfile/CI/`@types/node` and Go to `1.27.2`, pin all 17 GitHub Actions `uses:` references to commit SHAs, and replace `fedora:latest` and `debian:12-slim` in `tests/installer_test.sh`.
- **Runtime hardening & `fsutil` consolidation (`INV-2`):** Add `no-new-privileges:true` `SecurityOpt` to daemon-spawned spoke containers, route remaining `syscall.Statfs` and atomic file writes through `internal/fsutil`, and preserve `sovereign-ai` (`internal: true`) and zero spoke `/var/run/docker.sock` mounts.
- **Privacy opt-in & SSRF guards (`INV-3`):** Gate MusicBrainz/CoverArtArchive (and `DownloadArtwork`) behind explicit user opt-in, default Jellyfin UPnP and RemoteAccess to `false`, and add dial-time SSRF guards to model downloads, webhooks, and metadata enrichment clients.
- **Real telemetry, mock isolation & calm copy (`INV-4`):** Building on Story `11.3`'s settled OpenAPI contract and types, remove fabricated RAM/TPS/CPU/temperature metrics and synthetic log entries, eliminate active production `mock.go` fallback and hardcoded credential test hooks in production structs, replace raw `err.Error()` HTTP response leaks with calm consumer-grade copy, and localize remaining hardcoded English UI/aria strings. (Handoff to Story `11.5`: Story `11.5`'s CI gates and docs build on `11.4`'s pinned images/Actions, strict `audit-spoke-tags.sh`, and green `-race` suite.)

## Requirements

- **E11-REQ-05a — Dockerfile base pinning:** WHEN `Dockerfile.daemon` and `web/Dockerfile` declare `FROM` base images, every tag shall specify an explicit `MAJOR.MINOR.PATCH` SemVer version (`golang:1.27.2-alpine*`, `alpine:3.20.*`, `node:24.*-alpine*`) and pass strict `scripts/audit-spoke-tags.sh` validation without any `MAJOR.MINOR` exception.
- **E11-REQ-05b — Runtime toolchain alignment:** WHEN CI workflows, release workflows, `go.mod`, `Dockerfile.daemon`, `web/Dockerfile`, and `web/package.json` declare Go or Node versions, Go shall resolve to `1.27.2` and Node shall align on a single major version across all files (default `24`).
- **E11-REQ-05c — GitHub Actions SHA pinning:** WHEN any workflow in `.github/workflows/*.yml` declares a `uses:` step, the reference shall pin a full 40-character commit SHA (with the human tag preserved in a trailing comment).
- **E11-REQ-05d — Test fixture pinning:** WHEN `tests/installer_test.sh` lists test container images, the fixture shall use explicit pinned tags with zero `:latest` or floating tags (replacing `fedora:latest` and `debian:12-slim`).
- **E11-REQ-05e — Spawned spoke `no-new-privileges`:** WHEN the supervisor daemon spawns any spoke container, its Docker `HostConfig.SecurityOpt` shall include `"no-new-privileges:true"`.
- **E11-REQ-05f — `fsutil` disk & write consolidation:** WHEN non-test Go packages query disk free space or perform simple atomic config/file writes (outside SQLite restore staging and streaming temp files), they shall call `internal/fsutil` rather than calling `syscall.Statfs` directly or re-implementing temp-file rename helpers.
- **E11-REQ-05g — Enrichment opt-in guard:** IF the user has not explicitly opted in to external music metadata lookups, THEN `FetchMusicMetadata` and `DownloadArtwork` shall skip all outbound requests to MusicBrainz, CoverArtArchive, or external artwork URLs.
- **E11-REQ-05h — Jellyfin safe network defaults:** WHEN the supervisor writes default Jellyfin network configuration, `<EnableUPnP>` and `<EnableRemoteAccess>` shall both default to `false`.
- **E11-REQ-05i — External downloader & enrichment SSRF guard:** IF `model_downloader.go` or `enrichment/client.go` dials a URL resolving to loopback, link-local, RFC1918 private, multicast, or cloud metadata addresses (including after HTTP redirects), THEN the dialer shall abort the connection before sending HTTP traffic.
- **E11-REQ-05j — Webhook SSRF guard:** IF `notify/webhook.go` dials a URL resolving to loopback, link-local, or cloud metadata (`169.254.169.254`) addresses (including after HTTP redirects), THEN the dialer shall abort the connection while continuing to allow configured home-LAN RFC1918 targets.
- **E11-REQ-05k — Real metrics only:** WHEN hardware or AI telemetry/estimate endpoints run without real measurements available, the daemon shall report explicit unavailable/zero-state values instead of fabricated constants (`42.0°C`, `5.0%` CPU, `42.5`/`14.8` TPS, `1288490188` bytes, or synthetic startup log rows).
- **E11-REQ-05l — Zero production mock leakage:** WHEN the daemon runs in production without a test engine injected, `server.go` and `supervisor.go` shall fail cleanly or report Docker unavailable instead of silently falling back to `NewMockRuntimeEngine()`, and `internal/storage/nas.go` / `disks.go` shall remove hardcoded test triggers (`"unreachable"`, `"baduser"`, `"badpass"`) from production code paths.
- **E11-REQ-05m — Calm HTTP error copy:** WHEN any handler in `cmd/sovereign-daemon/` returns an HTTP error response, the response body shall contain calm, sanitized, consumer-grade copy with zero raw `err.Error()` leaks (logging technical detail server-side only).
- **E11-REQ-05n — Localized UI & aria strings:** WHEN `web/src/` renders visible text or `aria-label` attributes across `hardware`, `landing`, `settings`, `drop`, `guides`, `setup`, `boot`, and header components, all strings shall come from `web/src/lib/i18n/` with full key parity across `en`, `de`, `es`, and `fr`.

## Invariants & Boundaries

- Binding invariants: `INV-1` (Strict Image Pinning), `INV-2` (Air-Gapped AI & Zero Socket Spoke Exposure), `INV-3` (Zero External Telemetry & Opt-In External Calls), `INV-4` (Contract & Localization Parity)
- Must preserve (already verified clean at `HEAD`): `sovereign-ai` remains `internal: true`, only `sovereign-daemon` mounts `/var/run/docker.sock`, Open WebUI rejects `docker.sock` mounts, and i18n keys remain at 100% parity (`en`/`de`/`es`/`fr`).
- Must not change: Existing published git tags or `setup.ts` parity.

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E11-REQ-05a / 05b / 05c / 05d | Run `scripts/audit-spoke-tags.sh`, inspect Dockerfiles, workflows, and `tests/installer_test.sh` | Zero floating tags; all 17 `uses:` pinned to 40-char SHAs; Node/Go versions aligned; `audit-spoke-tags.sh` strict mode passes | Script audit + grep check |
| E11-REQ-05e | Inspect generated Docker `HostConfig` in `internal/supervisor/docker_test.go` | `SecurityOpt` contains `"no-new-privileges:true"` | Go unit test |
| E11-REQ-05f | Search non-test Go files outside `internal/fsutil/` | Zero direct `syscall.Statfs` calls; config writes use `fsutil.AtomicWriteFile` | Code search + `go test -race` |
| E11-REQ-05g / 05h | Run music enrichment with opt-in disabled; generate default Jellyfin XML | Zero outbound MusicBrainz/CoverArtArchive/artwork calls; `EnableUPnP=false` & `EnableRemoteAccess=false` | Go unit tests |
| E11-REQ-05i / 05j | Attempt fetch/redirect to `127.0.0.1`, `169.254.169.254`, and `192.168.1.50` across downloader, enrichment, and webhook clients | Downloader/enrichment block all 3; webhook blocks loopback/metadata and allows `192.168.1.50` | Negative Go SSRF unit tests |
| E11-REQ-05k / 05l | Boot server without Docker socket; test hardware/AI metrics without hardware sensors | Fails cleanly (no silent mock fallback); no fabricated `42.0`/`5.0`/`42.5` values; no `"baduser"` prod hooks | Go unit tests |
| E11-REQ-05m / 05n | Trigger handler errors; run `web` i18n parity & compliance tests | No raw `err.Error()` in HTTP JSON responses; 4-locale key parity passes with zero hardcoded English UI/aria strings | Go handler tests + `npm --prefix web test` |

Verify: Run `go vet ./... && go test -race -count=1 ./... && npm --prefix web test && scripts/audit-spoke-tags.sh` and confirm zero direct `syscall.Statfs` outside `internal/fsutil/`, zero floating tags in Dockerfiles/tests, and zero unpinned `uses:` in `.github/workflows/`.

## References

- parent — `_bmad-output/initiative-sovereign/tickets/epic-hardening-and-release-readiness/epic-hardening-and-release-readiness.md`, section Requirements
- architecture — `_bmad-output/initiative-sovereign/architecture-sovereign-2026-10-15/architecture-sovereign-2026-10-15.md`, section `Invariants & Rules` (`AD-4`, `AD-5`)
- design — `_bmad-output/initiative-sovereign/ux-sovereign-2026-10-15/DESIGN.md`, `_bmad-output/initiative-sovereign/ux-sovereign-2026-10-15/EXPERIENCE.md`, section `Voice and Tone (Microcopy)`

## Notes

- Risk rationale: `high` — touches Docker runtime security options, SSRF dial guards, production mock removal, external-call opt-ins, and 55 error paths across 8 daemon handler files; regressions could break legitimate LAN webhooks, spoke startup, or existing unit tests relying on mock defaults.
- **Extra high-risk check (beyond criteria):** Run a targeted regression pass covering `internal/supervisor`, `internal/ai`, `internal/notify`, `internal/enrichment`, and `internal/storage` with `-race` plus verify that a real Home Assistant LAN webhook fixture (`192.168.x.x`) still succeeds while a redirect from a public URL to `169.254.169.254` is blocked at dial time.
- Decision (2027-01-01): Node version aligns on **Node 24** (`web/Dockerfile`, local dev, CI, release workflow, and `@types/node`), since `web/Dockerfile` and local dev already run Node 24.
- Decision (2027-01-01): `notify/webhook.go` allows RFC1918 LAN targets (for local Home Assistant instances) while blocking loopback, link-local, and cloud metadata (`169.254.169.254`), while `model_downloader.go` and `enrichment/client.go` block RFC1918 as well.
- Decision (2027-01-01): `mock.go` files inside non-test packages (`internal/{enrichment,transcode,hardware,supervisor,optical}/mock.go`) are gated behind `//go:build test` or moved into `*_test.go` / test-helper subpackages (updating callers in tests only), removing active prod fallback from `server.go` and `supervisor.go`.
- Decision (2027-01-01): Story 11.4 tightens `scripts/audit-spoke-tags.sh` to remove Story 11.2's temporary `MAJOR.MINOR` exception on Dockerfile base images once `Dockerfile.daemon` and `web/Dockerfile` are bumped to `MAJOR.MINOR.PATCH`.
- Code audit anchors (`HEAD`): `Dockerfile.daemon`, `web/Dockerfile`, `web/package.json`, `go.mod`, `.github/workflows/{ci,release,audit-spoke-tags}.yml`, `tests/installer_test.sh`, `internal/supervisor/{docker,jellyfin,revision,supervisor,mock}.go`, `internal/storage/{disks,nas}.go`, `internal/optical/{keys,mock}.go`, `internal/enrichment/{client,mock}.go`, `internal/ai/{models,ai_settings,model_downloader,log_recorder}.go`, `internal/notify/webhook.go`, `internal/hardware/{hardware,mock}.go`, `internal/transcode/{transcoder,mock}.go`, `internal/documents/ingest.go`, `cmd/sovereign-daemon/{server,handlers_*}.go`, `web/src/app/{hardware,landing,settings,drop,guides,setup,boot,page}.tsx`, `web/src/components/{AppHeader,settings/AISettingsTab}.tsx`.
