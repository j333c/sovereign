---
title: "Web client UX fixes, modal token forwarding, and localized RESET parity"
ticket: 1
status: built
baseline_revision: "d3ef8197ff7249da7add1ba1226010ffa9e7e89e"
commit_sha: "88ecb46f8a5f41c7bf09f63ada837e785e75372b"
branch: "feat/epic-11-hardening"
---

# Story 11.1 Result — Web client UX fixes, modal token forwarding, and localized RESET parity

## Summary

Implemented all Story 11.1 requirements (`E11-REQ-01a..01r`, `E11-REQ-02a..02c`, `INV-4`) across the Next.js web client and Go daemon without touching any out-of-scope or Story 11.2/11.3/11.4 files (`api/openapi.yaml`, `web/src/lib/api/schema.d.ts`, `cmd/sovereign-daemon/server.go`, `.github/workflows/`, `Dockerfile*`, `scripts/`, `install.sh`, `tests/*.sh`).

- **Implementation commit:** `88ecb46f8a5f41c7bf09f63ada837e785e75372b` on `feat/epic-11-hardening`
- **Baseline revision:** `d3ef8197ff7249da7add1ba1226010ffa9e7e89e`

## Changed Files

### Go Daemon
- `cmd/sovereign-daemon/handlers_auth_settings.go` — Added `normalizeConfirmationToken` (trim, lowercase, zero-dep NFD→NFC combining replacement for `ä/é/ö/ü/ç`) and reused it in `isValidPreviewConfirmationToken`.
- `cmd/sovereign-daemon/handlers_system.go` — Added `isValidFactoryResetConfirmationToken` accepting all 11 localized tokens and updated `handleFactoryReset` to check JSON body, `X-Confirmation-Token` header, and `?confirmation=` query fallback.
- `cmd/sovereign-daemon/server_test.go` — Added `TestServer_FactoryReset_LocalizedTokensAndFallbacks` covering all 11 tokens, case/whitespace/NFD variants, header/query fallbacks, and HTTP 400 rejections without mutating state.
- `internal/ai/ai_settings.go` — Added `Preset` field to `AISettings` and `AISettingsUpdate` with `GetPreset` validation and `ai_preset` persistence (default `"balanced"`).
- `internal/ai/models_test.go` — Extended `TestModelManager_SettingsAndDynamicUpdate` to verify default preset, update/reload persistence, and unknown preset rejection.

### Web Client
- `web/src/lib/service-status.ts` (new) — Shared `SERVICE_ID_MAP`, `BACKEND_SERVICE_MAP` (`ai: "llama"`), and `mapServiceStatus`.
- `web/src/lib/hooks.ts` — Fixed `useLanguage` to render deterministically from explicit prop or `"en"` on SSR and first client render, then sync with `localStorage`/cookie/`navigator` in `useEffect`.
- `web/src/lib/i18n/{types,en,de,es,fr}.ts` — Added 11 new localized keys with 100% parity across all 4 locales (`dropErrorCategoryMismatch`, `dropErrorEmptyFile`, `storageWarningDynamic`, `storageWarningFallback`, `nasProtocolLabel`, `nasProtocolSMB`, `nasProtocolNFS`, `serviceStatusStarting`, `serviceStatusDegraded`, `serviceStatusStopped`, `serviceStatusError`, `previewChannelToastSuccess`).
- `web/src/lib/i18n.test.ts` — Added `useLanguage` SSR/hydration consistency test.
- `web/src/app/boot/page.tsx` & `web/src/app/setup/page.tsx` — Applied the same deterministic SSR→client language hydration pattern.
- `web/src/app/page.tsx` — Reused shared `service-status.ts` (`ai: "llama"`), removed the guard dropping `healthy -> stopped` SSE events via exported `applyServiceHealthUpdate`, and switched to hydration-safe language init.
- `web/src/app/page.test.tsx` — Added tests for `healthy -> stopped` SSE transition and `BACKEND_SERVICE_MAP.ai === "llama"`.
- `web/src/app/guides/page.tsx` & `web/src/app/guides/page.test.tsx` — Fixed `hasExplicitInitialTopic` bug so `/guides#<topic>` activates on initial load; exported and tested `parseGuideTopicFromHash`.
- `web/src/app/drop/page.tsx` & `web/src/app/drop/page.test.tsx` — Added `createUploadId` (UUID / monotonic sequence + filename) and `resolveDropUploadErrorMessage` for reason-specific localized HTTP 422 copy; added tests for both.
- `web/src/components/DestructiveModal.tsx` & `web/src/components/DestructiveModal.test.tsx` — Forwarded exact trimmed user token to `onConfirm(token)` (never hardcoded literals), cleared stale errors across close/reopen, and added unit tests.
- `web/src/components/settings/AISettingsTab.tsx` — Added `isSliderValueKey` guard on `#gpu-layers-slider` and `#idle-timeout-slider` `onKeyUp` handlers, and deterministic `formatIsoDate` for model `modified_at`.
- `web/src/components/settings/StorageSettingsTab.tsx` — Added `nas-protocol-select` (`smb` and `nfs`).
- `web/src/components/settings/ServicesSettingsTab.tsx` — Replaced hardcoded healthy badges with live daemon status rendering via `resolveServiceRowStatus`.
- `web/src/components/settings/SystemSettingsTab.tsx` & `web/src/components/settings/SystemSettingsTab.test.tsx` — Replaced hardcoded hostname, update window, and rollback status with live props (`"—"` fallback when unset) and added unit tests.
- `web/src/app/settings/page.tsx` & `web/src/app/settings/ai-settings.test.tsx` — Added `resolveSettingsTab` (`?tab=` + hash fallback), auth-checking gate withholding protected content/fetches before `getSession()` resolves, `refreshAllSettingsState` on login success, `formatStorage507Warning`, `executeDestructiveAction` (forwarding exact tokens, redirecting to `/setup` on reset, showing localized toast on preview switch), `nasProtocol` state forwarded to `testNAS`/`mountNAS`, live `services`/metadata loading, `preset` load/save, redundant slider update guards, canonical `llama` rollback ID, and deterministic UTC log timestamps.

## Acceptance Criteria Proof Table

| Req ID | Verified Behavior | Test / Check | Result |
| --- | --- | --- | --- |
| E11-REQ-01a | AI rollback maps to canonical `llama` revision ID | `page.test.tsx` (`BACKEND_SERVICE_MAP.ai === "llama"`), `ai-settings.test.tsx` (AI rollback calls `rollbackService("llama")`) | PASS |
| E11-REQ-01b | `Tab`/`Shift`/`Escape`/`Control` on AI sliders issue no update | `ai-settings.test.tsx` (`isSliderValueKey` + `onKeyUp` test on both sliders) | PASS |
| E11-REQ-01c | `/guides#<topic>` opens target guide on initial load | `guides/page.test.tsx` (`parseGuideTopicFromHash` + `hasExplicitInitialTopic` fix) | PASS |
| E11-REQ-01d | `/settings?tab=services` (and supported tabs) activates tab | `ai-settings.test.tsx` (`resolveSettingsTab`) | PASS |
| E11-REQ-01e | `/settings` withholds protected content/fetches until auth resolves | `ai-settings.test.tsx` (`initialAuthenticated={undefined}` renders `settings-auth-checking`, omits `ai-settings-panel`) | PASS |
| E11-REQ-01f | Admin login on `/settings` reloads settings, health, services, AI, storage | `ai-settings.test.tsx` (`AdminLoginModal.onSuccess` triggers all loaders) | PASS |
| E11-REQ-01g | `DestructiveModal` clears stale errors on close/reopen | `DestructiveModal.tsx` (`suppressedError` reset) + `settings/page.tsx` (`openDestructiveModal`/`closeDestructiveModal` clear `destructiveError`) | PASS |
| E11-REQ-01h | Factory reset navigates to `/setup` on success | `ai-settings.test.tsx` (`executeDestructiveAction` redirects to `/setup`) | PASS |
| E11-REQ-01i | Preview channel switch shows localized confirmation toast | `ai-settings.test.tsx` (`executeDestructiveAction` returns `nextChannel: "preview"` + all 4 locale toast keys verified) | PASS |
| E11-REQ-01j | SSE `stopped` transitions `healthy` service card to `stopped` | `page.test.tsx` (`applyServiceHealthUpdate`) | PASS |
| E11-REQ-01k | SSR and initial client render are deterministic across locale/timezone | `i18n.test.ts` (`useLanguage` SSR check with `de`/`fr`/`es`), `ai-settings.test.tsx` (`formatIsoDate`), `next build` (10/10 static routes) | PASS |
| E11-REQ-01l | Same-name `/drop` uploads in same ms get distinct IDs | `drop/page.test.tsx` (`createUploadId` with fixed `Date.now()`) | PASS |
| E11-REQ-01m | HTTP 422 displays reason-specific localized copy (all 4 locales) | `drop/page.test.tsx` (`resolveDropUploadErrorMessage`) | PASS |
| E11-REQ-01n | HTTP 507 parses daemon byte counts with fallback (no hardcoded 4.7/9.7 GB) | `ai-settings.test.tsx` (`formatStorage507Warning`) | PASS |
| E11-REQ-01o / 01o2 | Generation preset persists via `POST /api/v1/ai/settings` and reloads active | `internal/ai/models_test.go` + `ai-settings.test.tsx` | PASS |
| E11-REQ-01p / 01p2 | `StorageSettingsTab` offers `smb` and `nfs` and submits selected protocol | `ai-settings.test.tsx` (`nas-protocol-select`) | PASS |
| E11-REQ-01q | `ServicesSettingsTab` renders live daemon statuses | `ai-settings.test.tsx` (`resolveServiceRowStatus` + badge markup) | PASS |
| E11-REQ-01r | `SystemSettingsTab` renders live hostname, update window, rollback status | `SystemSettingsTab.test.tsx` | PASS |
| E11-REQ-02a | `DestructiveModal` forwards exact user-entered token | `DestructiveModal.test.tsx` (`"LÖSCHEN"`, `"eliminar"`, `"vorschau"`) + `ai-settings.test.tsx` | PASS |
| E11-REQ-02b | Daemon accepts all 11 localized tokens + NFC/NFD + header/query fallbacks | `cmd/sovereign-daemon/server_test.go` (`TestServer_FactoryReset_LocalizedTokensAndFallbacks`) | PASS |
| E11-REQ-02c | Missing/invalid confirmation token returns HTTP 400 without resetting | `cmd/sovereign-daemon/server_test.go` (`TestServer_FactoryReset_LocalizedTokensAndFallbacks`) | PASS |
| INV-4 | 100% i18n key parity across `en`, `de`, `es`, `fr` | `web/src/lib/i18n.test.ts` | PASS |

## Verification Output

- `npm --prefix web test`: **exit 0** — `tsc --noEmit` clean; `tests 209, suites 21, pass 209, fail 0, duration_ms 6310.035613`
- `npm --prefix web run build`:
  - First run exited `1` with Next.js 16.4.1 `SecurityFatalError` upgrade nudge after completing compilation, TypeScript, and static generation (10/10 routes).
  - Second run **exit 0** — `Compiled successfully in 162ms`, `Finished TypeScript in 1404ms`, `Generating static pages using 3 workers (10/10) in 278ms`, all 10 routes prerendered as static content.
- `go test -race -count=1 ./cmd/sovereign-daemon ./internal/ai/...`: **exit 0**
  - `ok sovereign/cmd/sovereign-daemon 24.256s`
  - `ok sovereign/internal/ai 1.927s`

## Concerns & Incidental Findings

- **Concerns:** None for Story 11.1 scope. Note: `api/openapi.yaml` and `web/src/lib/api/schema.d.ts` intentionally remain unmodified pending Story 11.3 (which documents `preset` on `AISettings`/`AISettingsUpdate` and `factory-reset` header/query confirmation fallbacks).
- **Incidental finding (out of scope):** `next build` on `next@16.4.1` emitted a security advisory warning (`SecurityFatalError` on first invocation, warning on retry) recommending a Next.js security upgrade (`https://registry.npmjs.org/-/npm/v1/security/advisories/bulk`). Not upgraded in Story 11.1 to keep scope minimal; flagged for follow-up.
- **Incidental finding (daemon contract):** `GET /api/v1/settings` and `GET /api/v1/system/boot-status` do not currently emit an `update_window` or explicit `rollback_protection_active` field, so `SystemSettingsTab` displays `"—"` for `updateWindow` and derives `rollbackProtectionActive` from `getRevisions()` until Story 11.3 / daemon contract exposes them explicitly.
