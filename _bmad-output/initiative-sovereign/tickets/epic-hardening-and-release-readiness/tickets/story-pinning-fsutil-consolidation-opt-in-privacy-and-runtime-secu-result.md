---
title: "Pinning, fsutil consolidation, opt-in privacy, and runtime security hygiene"
ticket: 4
status: built
baseline_revision: "d3ef8197ff7249da7add1ba1226010ffa9e7e89e"
commit_sha: "0951a4bdad268158d04c1aa6b0335c8b032eaa39"
branch: "feat/epic-11-hardening"
---

# Story 11.4 Result — Pinning, fsutil consolidation, opt-in privacy, and runtime security hygiene

## Summary

Completed all Story 11.4 hardening requirements (`E11-REQ-05a`–`E11-REQ-05n`, `INV-1`–`INV-4`): pinned Dockerfile base images to verified `MAJOR.MINOR.PATCH` tags and removed Story 11.2's temporary audit exceptions, aligned Go (`1.27.2`) and Node (`24`) across CI/release/Dockerfiles/`web/package.json`, pinned all 17 GitHub Actions `uses:` references to verified 40-char commit SHAs (annotated tags peeled), replaced floating tags in `tests/installer_test.sh`, added `"no-new-privileges:true"` to spawned spoke `HostConfig.SecurityOpt`, consolidated remaining `syscall.Statfs` and simple atomic config writes into `internal/fsutil`, gated music metadata and artwork downloads behind explicit user opt-in, defaulted Jellyfin `EnableUPnP`/`EnableRemoteAccess` to `false`, added shared dial-time SSRF protection (`internal/netutil/ssrf.go`) with RFC1918 allowed only for Home Assistant LAN webhooks, removed fabricated telemetry/AI metrics/synthetic startup logs, eliminated production mock fallback and hardcoded NAS triggers, moved all 5 `mock.go` files to `*_test.go` with daemon test stubs in `cmd/sovereign-daemon/mocks_test.go`, replaced raw `err.Error()` HTTP JSON leaks with calm consumer-grade copy, and localized remaining hardcoded `aria-label` and UI strings across all 4 locales.

- **Implementation commit:** `0951a4bdad268158d04c1aa6b0335c8b032eaa39` on `feat/epic-11-hardening`
- **Baseline revision:** `d3ef8197ff7249da7add1ba1226010ffa9e7e89e`

## Changed Files

- **Pinning & toolchains (`05a`–`05d`):**
  - `Dockerfile.daemon` (`golang:1.27.2-alpine3.24`, `alpine:3.20.10`)
  - `web/Dockerfile` (`node:24.24.0-alpine3.25`)
  - `web/package.json`, `web/package-lock.json` (`@types/node@^24.0.0`)
  - `.github/workflows/ci.yml`, `.github/workflows/release.yml`, `.github/workflows/audit-spoke-tags.yml` (all 17 `uses:` pinned to verified 40-char commit SHAs with tag comments; `node-version: '24'`)
  - `scripts/audit-spoke-tags.sh` (removed Story 11.2 temporary `MAJOR.MINOR` and `node:24-alpine` exceptions)
  - `tests/audit_spoke_tags_test.sh` (updated fixtures and asserted `golang:1.27-alpine`, `alpine:3.20`, and `node:24-alpine` are rejected)
  - `tests/installer_test.sh` (`ubuntu:22.04`, `debian:12.15-slim`, `fedora:45`)
- **Runtime hardening & `fsutil` consolidation (`05e`, `05f`, `05h`):**
  - `internal/supervisor/docker.go`, `internal/supervisor/docker_test.go` (`SecurityOpt: ["no-new-privileges:true"]` + unit test + nil-engine unavailable test)
  - `internal/fsutil/fsutil.go` (added `DiskUsage`)
  - `internal/storage/disks.go` (routed `GetDiskUsage` through `fsutil.DiskUsage`)
  - `internal/supervisor/jellyfin.go`, `internal/supervisor/jellyfin_test.go` (default `<EnableUPnP>false</EnableUPnP>` & `<EnableRemoteAccess>false</EnableRemoteAccess>`; `writeAtomicXML` calls `fsutil.AtomicWriteFile`)
  - `internal/supervisor/revision.go` (`fsutil.AtomicWriteFile`)
  - `internal/optical/keys.go` (`fsutil.AtomicWriteFile`)
- **Privacy opt-in & SSRF guards (`05g`, `05i`, `05j`):**
  - `internal/netutil/ssrf.go`, `internal/netutil/ssrf_test.go` (shared dial-time SSRF guard resolving IPs, blocking loopback/link-local/multicast/metadata/unspecified/broadcast and optional RFC1918/CGNAT, dialing validated literal IP to prevent DNS rebinding)
  - `internal/enrichment/client.go`, `internal/enrichment/client_test.go`, `internal/enrichment/security_test.go` (`ExternalMusicMetadataEnabled` opt-in guard on `FetchMusicMetadata`/`DownloadArtwork`; strict SSRF client; no retry on `ErrSSRFBlocked`)
  - `internal/ai/models.go`, `internal/ai/ssrf_test.go` (default strict SSRF client on `ModelManager` + `SetHTTPClient` test helper)
  - `internal/notify/webhook.go`, `internal/notify/dispatcher.go`, `internal/notify/notify_test.go`, `internal/notify/ssrf_test.go` (RFC1918-allowing SSRF client blocking loopback/link-local/metadata including redirects; `SetHTTPClient`/`SetWebhookHTTPClient` test helpers)
  - `cmd/sovereign-daemon/alerts_test.go`, `cmd/sovereign-daemon/handlers_ai_test.go` (test clients injected for local `httptest.NewServer` cases)
- **Real telemetry & mock isolation (`05k`, `05l`):**
  - `internal/hardware/hardware.go`, `internal/hardware/hardware_test.go` (removed `42.0°C`, `5.0%` CPU, and 8 GB floor fallbacks; added `/sys/class/thermal` reader returning `0` when unavailable)
  - `internal/ai/models.go`, `internal/ai/ai_settings.go`, `internal/ai/log_recorder.go`, `internal/ai/models_test.go` (removed `1288490188`, `42.5`, `14.8`, and synthetic startup log rows)
  - `internal/storage/nas.go` (removed hardcoded `"unreachable"`, `"baduser"`, `"badpass"` triggers)
  - `internal/supervisor/supervisor.go`, `cmd/sovereign-daemon/server.go` (replaced silent `NewMockRuntimeEngine()` fallback with `unavailableRuntimeEngine` returning `ErrDockerUnavailable`)
  - Moved `internal/{enrichment,transcode,hardware,supervisor,optical}/mock.go` → `mock_test.go`
  - Added `cmd/sovereign-daemon/mocks_test.go` and updated `cmd/sovereign-daemon/{handlers_services,handlers_media,handlers_ai,server,sse_endurance}_test.go`
- **Calm HTTP errors & UI localization (`05m`, `05n`):**
  - `cmd/sovereign-daemon/handlers_{documents,ai,storage,media,auth_settings,alerts,services,system}.go` (removed all raw `err.Error()` and `%v` error leaks from HTTP JSON responses; logged details server-side)
  - `cmd/sovereign-daemon/handlers_{services,storage}_test.go` (updated assertions to calm copy)
  - `web/src/lib/i18n/{types,en,de,es,fr}.ts` (added 17 localized keys across all 4 locales)
  - `web/src/app/{hardware,landing,settings,drop,guides,setup,boot,page}.tsx`, `web/src/components/{AppHeader,settings/AISettingsTab}.tsx` (replaced hardcoded `aria-label` and UI strings)

## Acceptance Criteria Proof Table

| Req ID | Verified Behavior | Test / Check | Result |
| --- | --- | --- | --- |
| E11-REQ-05a | Dockerfiles pinned (`golang:1.27.2-alpine3.24`, `alpine:3.20.10`, `node:24.24.0-alpine3.25`); Story 11.2 temporary exceptions removed | `./scripts/audit-spoke-tags.sh` (13/13) + `./tests/audit_spoke_tags_test.sh` (12/12) | PASS |
| E11-REQ-05b | Go `1.27.2` and Node `24` aligned across workflows, `go.mod`, Dockerfiles, `web/package.json` (`@types/node@^24.0.0`) | Verified local `go1.27.2` / `v24.24.0`; `npm --prefix web test && npm --prefix web run build` | PASS |
| E11-REQ-05c | All 17 `uses:` in `.github/workflows/*.yml` pinned to verified 40-char commit SHAs (peeled `softprops/action-gh-release@v3` → `4b16ca36ffa01f3b44351ceb81325d21f48602d5`) | `git ls-remote` verification + grep check (`NONE` unpinned) | PASS |
| E11-REQ-05d | `tests/installer_test.sh` uses `ubuntu:22.04`, `debian:12.15-slim`, `fedora:45` (zero `:latest` / `debian:12-slim`) | `./tests/installer_test.sh` (19/19 passed, 0 skipped — live Docker matrix succeeded) | PASS |
| E11-REQ-05e | Spawned spoke `HostConfig.SecurityOpt` includes `"no-new-privileges:true"` | `TestDockerEngine_StartContainerSetsNoNewPrivileges` (`-race`) | PASS |
| E11-REQ-05f | Zero direct `syscall.Statfs` outside `internal/fsutil/`; `jellyfin.go`, `revision.go`, `keys.go` use `fsutil.AtomicWriteFile` | Grep check (`NONE`) + `go test -race ./...` | PASS |
| E11-REQ-05g | `FetchMusicMetadata` and `DownloadArtwork` skip all outbound requests when `ExternalMusicMetadataEnabled` is `false` | `TestHTTPMetadataClient_OptInDisabledSkipsExternalRequests` (`-race`) | PASS |
| E11-REQ-05h | Jellyfin default `system.xml` sets `<EnableUPnP>false</EnableUPnP>` and `<EnableRemoteAccess>false</EnableRemoteAccess>` | `internal/supervisor/jellyfin_test.go` (`-race`) | PASS |
| E11-REQ-05i | `model_downloader.go` and `enrichment/client.go` block `127.0.0.1`, `169.254.169.254`, `192.168.1.50`, and redirects to `169.254.169.254` at dial time | `TestModelDownloader_BlocksSSRFAndRedirect`, `TestHTTPMetadataClient_BlocksSSRFAndRedirect` (`-race`) | PASS |
| E11-REQ-05j | `notify/webhook.go` blocks `127.0.0.1`, `169.254.169.254`, and redirects to `169.254.169.254` while allowing RFC1918 LAN targets (`192.168.1.50:8123`) | `TestWebhookClient_BlocksLoopbackAndMetadata_AllowsRFC1918` + `internal/netutil` tests (`-race`) | PASS |
| E11-REQ-05k | Zero fabricated `42.0°C`, `5.0%` CPU, `42.5`/`14.8` TPS, `1288490188` bytes, or synthetic startup log rows | `TestModelManager_NoFabricatedMetricsOrLogs` + `internal/hardware` tests + grep check (`NONE`) | PASS |
| E11-REQ-05l | Nil/missing Docker engine returns `ErrDockerUnavailable` (no mock fallback); NAS triggers removed; all 5 `mock.go` files moved to `mock_test.go` | `TestServiceManager_NilEngineReturnsUnavailable` + `find` (`NONE`) + `CGO_ENABLED=0 go build` | PASS |
| E11-REQ-05m | Zero raw `err.Error()` leaks in daemon HTTP JSON responses | Grep check (`NONE`) + `go test -race ./cmd/sovereign-daemon` | PASS |
| E11-REQ-05n | Hardcoded `aria-label` and UI strings localized across `en`, `de`, `es`, `fr` | Grep check (`ZERO hardcoded aria-label strings!`) + `npm --prefix web test` (209/209 incl. 4-locale parity) | PASS |
| Extra High-Risk | Targeted `-race` regression across `supervisor`, `ai`, `notify`, `enrichment`, `storage`; LAN HA webhook fixture succeeds while redirect to `169.254.169.254` is blocked | `go test -race -count=1 ./...` (16/16 ok) + `TestWebhookClient_BlocksLoopbackAndMetadata_AllowsRFC1918` | PASS |

## Verification Output

- `go vet ./... && go test -race -count=1 ./...`: exit `0` — all 16 Go packages passed (`cmd/sovereign-daemon` 23.581s, `internal/ai` 1.903s, `internal/auth` 1.362s, `internal/compliance` 1.013s, `internal/documents` 1.610s, `internal/enrichment` 1.562s, `internal/fsutil` 1.014s, `internal/hardware` 1.013s, `internal/ingress` 1.030s, `internal/netutil` 1.011s, `internal/notify` 1.512s, `internal/optical` 1.128s, `internal/storage` 2.270s, `internal/store` 2.425s, `internal/supervisor` 3.129s, `internal/transcode` 1.409s).
- `CGO_ENABLED=0 go build -o /dev/null ./cmd/sovereign-daemon`: exit `0`.
- `npm --prefix web test`: exit `0` — 209/209 tests passed across 21 suites (`tsc --noEmit` clean, 4-locale i18n parity green).
- `npm --prefix web run build`: exit `0` (after one retry past Next.js 16.4.1's security advisory nudge; all 10 routes prerendered).
- `make test-scripts`: exit `0` (`verify_remotes_test.sh` 20/20, `installer_test.sh` 19/19 with 0 skipped, `audit_spoke_tags_test.sh` 12/12, `publish_release_test.sh` 13/13).
- `./scripts/audit-spoke-tags.sh`: exit `0` (strict mode: all 13 spoke/gateway/Dockerfile image tags passed).
- Grep invariants audit: `NONE` for direct `syscall.Statfs` outside `internal/fsutil/`, `NONE` for floating tags in Dockerfiles/`tests/installer_test.sh`, `NONE` for unpinned `uses:` in `.github/workflows/`, `NONE` for `writeProblem.*err.Error()` in `cmd/sovereign-daemon/`, zero `mock.go` files in non-test packages, `NONE` for hardcoded NAS triggers, `NONE` for fabricated metrics, zero hardcoded `aria-label="..."` literals in `web/src/app/` and `web/src/components/`.

## Concerns & Incidental Findings

- **Next.js 16.4.1 security advisory nudge (incidental):** `npm --prefix web run build` emitted a `SecurityFatalError` reminder recommending upgrading Next.js (`next upgrade --agent=security --internal-nudge-id=bebfa38a-22c6-4470-bea5-a2e6e509d825`). Retrying succeeded cleanly. Not upgraded here as Next.js major/minor dependency bumping is outside Story 11.4 scope; recommend triaging in Story 11.5 or a dedicated patch.
- **Additional hardcoded copy in `landing/page.tsx` and `hardware/page.tsx` (minor incidental):** Technical mock preview cards inside `landing/page.tsx` and static product tier names (`Sovereign Mini`, `Sovereign Home`, `Sovereign Pro Studio`) still contain a few English technical/marketing literals; all `aria-label` attributes and interactive/navigation chrome are 100% localized across `en`/`de`/`es`/`fr`.
