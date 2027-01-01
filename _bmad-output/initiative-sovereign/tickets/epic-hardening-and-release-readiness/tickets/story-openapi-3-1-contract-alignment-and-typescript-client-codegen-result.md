---
title: "OpenAPI 3.1 contract alignment and TypeScript client codegen"
ticket: 3
status: built
baseline_revision: "d3ef8197ff7249da7add1ba1226010ffa9e7e89e"
commit_sha: "84928093c808a7fe43fc4c2a57baeffbd0361218"
branch: "feat/epic-11-hardening"
---

# Story 11.3 Result — OpenAPI 3.1 contract alignment and TypeScript client codegen

## Summary

Aligned `api/openapi.yaml` with the actual Go daemon routes and runtime handlers in `cmd/sovereign-daemon/` (including Story 11.1's `preset` field and localized `factory-reset` confirmation tokens/fallbacks) and regenerated `web/src/lib/api/schema.d.ts` via `npm --prefix web run codegen` with zero hand-edits. No route URLs, HTTP verbs, or runtime auth behaviors in `cmd/sovereign-daemon/` were modified.

- **Implementation commit:** `84928093c808a7fe43fc4c2a57baeffbd0361218` on `feat/epic-11-hardening`
- **Baseline revision:** `d3ef8197ff7249da7add1ba1226010ffa9e7e89e`

## Changed Files

- `api/openapi.yaml` — Added `components.securitySchemes` (`SessionCookie` + `BearerAuth`); attached `security` and missing `401`/`403` responses to all 45 protected routes registered in `cmd/sovereign-daemon/routes.go` (3 `RequireAdmin` + 42 `requireSetupOrAdmin`) and `503` fail-closed responses to all 42 `requireSetupOrAdmin` routes (enriched existing `503` descriptions on `/api/v1/services/{id}/refresh`, `/api/v1/ai/rag/search`, and `/api/v1/ai/rag/query`); added `GET /api/v1/events`; added `"documents"` to `DropHistoryItem.category` and `DropUploadResponse.category`; reconciled `POST /api/v1/services/{id}/activate` (sync `200`, removed `202`, added `400`), `POST /api/v1/drop/upload` (`?category=`, `X-Media-Category`, `499`; remains unprotected per decision), `POST /api/v1/system/reboot` (`403`, `503`, removed unused `500`), `POST /api/v1/system/factory-reset` (`403`, `500`, `503`, optional JSON body + `X-Confirmation-Token` header + `?confirmation=` query fallback + Story 11.1 localized token set), `GET`/`POST`/`PUT /api/v1/settings` (added `SettingsUpdateRequest` strict allowlist with `additionalProperties: false`, `X-Confirmation-Token` and `?confirmation=` fallbacks, preview token note under `400`, and `500` responses on all three verbs), and `AISettingsResponse`/`AISettingsUpdateRequest` (`preset` enum `[precise, balanced, creative]`, `has_gpu` required on `AISettingsResponse`). Kept `GET /v1/models` and `POST /v1/chat/completions` explicitly documented.
- `web/src/lib/api/schema.d.ts` — Regenerated cleanly via `npm --prefix web run codegen` (zero hand-edits; idempotent across consecutive runs).
- `web/src/app/settings/ai-settings.test.tsx` — Added `has_gpu: true` to the `defaultSettings` test fixture (matching its `gpu_layers: 33` and `vram_usage_bytes: 4800000000` values) to satisfy the newly required `AISettingsResponse.has_gpu` field under `tsc --noEmit`.

## Acceptance Criteria Proof Table

| Req ID | Verified Behavior | Test / Check | Result |
| --- | --- | --- | --- |
| E11-REQ-04a | `components.securitySchemes` declares `SessionCookie` (`in: cookie`, `name: sovereign_session`) and `BearerAuth` (`type: http`, `scheme: bearer`) | Programmatic `js-yaml` check against `api/openapi.yaml` | PASS |
| E11-REQ-04b | All 45 protected routes registered in `cmd/sovereign-daemon/routes.go` reference `security` (`SessionCookie` or `BearerAuth`) and document `401` and `403` | Programmatic spec-vs-routes check (`45 protected routes (42 requireSetupOrAdmin), 0 missing`) | PASS |
| E11-REQ-04c | All 42 `requireSetupOrAdmin` routes document fail-closed `503` | Programmatic spec-vs-routes check (`42 requireSetupOrAdmin, 0 missing`) | PASS |
| E11-REQ-04d | `GET /api/v1/events` documented matching `s.handleEvents` | Programmatic check + `schema.d.ts` regeneration | PASS |
| E11-REQ-04e | `DropHistoryItem.category` and `DropUploadResponse.category` enums include `documents` alongside `movies`, `tv`, `music`, `audiobooks` | Programmatic check + `schema.d.ts` regeneration | PASS |
| E11-REQ-04f | `POST /api/v1/services/{id}/activate` documents synchronous `200`, `400`, `401`, `403`, `503` (removed `202`) | Programmatic check vs `handlers_services.go` | PASS |
| E11-REQ-04g | `POST /api/v1/drop/upload` documents `?category=` query fallback, `X-Media-Category` header fallback, `499` aborted response; remains unprotected | Programmatic check vs `handlers_storage.go` | PASS |
| E11-REQ-04h | `POST /api/v1/system/reboot` documents `403` and `503` and removes unused `500` | Programmatic check vs `handlers_system.go` | PASS |
| E11-REQ-04i | `POST /api/v1/system/factory-reset` documents `403`, `500`, `503`, JSON body token (optional), `X-Confirmation-Token` header fallback, `?confirmation=` query fallback, and all 11 localized tokens from Story 11.1 | Programmatic check vs `handlers_system.go` | PASS |
| E11-REQ-04j | `POST`/`PUT /api/v1/settings` use `SettingsUpdateRequest` (`language`, `admin_email`, `hostname`, `features`, `update_channel`, `confirmation`, `additionalProperties: false`), `X-Confirmation-Token` and `?confirmation=` fallbacks, and note missing/invalid preview confirmation token under `400` on both methods | Programmatic check vs `handlers_auth_settings.go` | PASS |
| E11-REQ-04k | `GET`, `POST`, and `PUT /api/v1/settings` each document `500` | Programmatic check vs `handlers_auth_settings.go` | PASS |
| E11-REQ-04l | `AISettingsResponse` and `AISettingsUpdateRequest` include `preset` (`[precise, balanced, creative]`); `has_gpu` is required on `AISettingsResponse` | Programmatic check vs `internal/ai/ai_settings.go` and `internal/ai/presets.go` | PASS |
| E11-REQ-04m | `npm --prefix web run codegen` regenerates `web/src/lib/api/schema.d.ts` idempotently with zero hand-edits; `npm --prefix web test` and `npm --prefix web run build` pass | Double `codegen` + `git diff --exit-code -- web/src/lib/api/schema.d.ts` + `web test` + `web build` | PASS |
| INV-4 | Contract parity strictly aligned with Go runtime handlers; `GET /v1/models` and `POST /v1/chat/completions` remain explicitly documented; zero daemon route/auth changes | Spec-vs-routes check + `go test -race -count=1 ./cmd/sovereign-daemon` | PASS |

## Verification Output

- `npm --prefix web run codegen && git add web/src/lib/api/schema.d.ts && npm --prefix web run codegen && git diff --exit-code -- web/src/lib/api/schema.d.ts`:
  - **exit 0** — `openapi-typescript 7.13.0`, run 1: `223.4ms`, run 2: `188ms`, `CODEGEN_IDEMPOTENT=OK`
- Programmatic spec-vs-routes audit (`NODE_PATH=web/node_modules node` using `js-yaml`):
  - **exit 0** — `ALL CHECKS PASSED: 45 protected routes (42 requireSetupOrAdmin), 0 missing.`
- `npm --prefix web test`:
  - **exit 0** — `tsc --noEmit` clean (after adding `has_gpu: true` to `defaultSettings` in `web/src/app/settings/ai-settings.test.tsx`); `tests 209, suites 21, pass 209, fail 0, duration_ms 5996.204875`
- `npm --prefix web run build`:
  - First run exited `1` with Next.js 16.4.1 `SecurityFatalError` upgrade nudge after compiling and prerendering 10/10 routes.
  - Retry **exit 0** — `Compiled successfully in 148ms`, `Finished TypeScript in 1629ms`, `Generating static pages using 3 workers (10/10) in 279ms`, all 10 routes prerendered as static content.
- `go test -race -count=1 ./cmd/sovereign-daemon`:
  - **exit 0** — `ok sovereign/cmd/sovereign-daemon 24.293s`

## Concerns & Incidental Findings

- **Concerns:** None for Story 11.3 scope.
- **Incidental finding (confirmed from Story 11.1):** Neither `GET /api/v1/settings` (`cmd/sovereign-daemon/handlers_auth_settings.go`) nor `GET /api/v1/system/boot-status` (`internal/store/db.go` `BootStatusInfo`) emits `update_window` or `rollback_protection_active`. Per contract-alignment rules, `api/openapi.yaml` remains strictly aligned to actual runtime handlers and omits those fields.
- **Incidental finding (already flagged in Story 11.1):** `npm --prefix web run build` on `next@16.4.1` emitted a security advisory nudge (`SecurityFatalError` on first run, warning on retry) recommending a Next.js security upgrade (`https://registry.npmjs.org/-/npm/v1/security/advisories/bulk`). Not upgraded in Story 11.3 to keep scope minimal.
