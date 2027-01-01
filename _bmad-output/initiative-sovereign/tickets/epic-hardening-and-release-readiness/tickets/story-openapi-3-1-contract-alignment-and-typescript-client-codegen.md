---
id: 3
type: story
title: "OpenAPI 3.1 contract alignment and TypeScript client codegen"
parent: epic-hardening-and-release-readiness
covers: [E11-REQ-04]
okrs: []
invariants: [INV-4]
context:
  - api/openapi.yaml
  - _bmad-output/initiative-sovereign/architecture-sovereign-2026-10-15/architecture-sovereign-2026-10-15.md
  - _bmad-output/initiative-sovereign/tickets/epic-hardening-and-release-readiness/tickets/story-web-client-ux-fixes-modal-token-forwarding-and-localized-res.md
after: [1]
refined: true
hitl: false
risk: medium
---

# OpenAPI 3.1 contract alignment and TypeScript client codegen

## Description

This story brings `api/openapi.yaml` into alignment with the actual Go daemon routes and runtime handlers (including Story 11.1's `preset` and `factory-reset` updates) and regenerates the TypeScript API schema with zero hand-edits.

- **Security definitions & auth responses:** Add `components.securitySchemes` matching cookie and bearer authentication, and attach security plus `401` and `403` responses (and `503` where `requireSetupOrAdmin` can fail closed) across every protected route registered in `cmd/sovereign-daemon/routes.go`.
- **Missing routes & enums:** Document `GET /api/v1/events`, and add `"documents"` to both `DropHistoryItem.category` and `DropUploadResponse.category`.
- **Endpoint & allowlist reconciliation:** Reconcile `POST /api/v1/services/{id}/activate`, `POST /api/v1/drop/upload`, `POST /api/v1/system/reboot`, `POST /api/v1/system/factory-reset`, `POST`/`PUT /api/v1/settings` (replacing wildcard `additionalProperties` with the handler's strict allowlist), and Story 11.1's `AISettingsResponse`/`AISettingsUpdateRequest` `preset` field (`has_gpu` required).
- **Clean codegen:** Regenerate `web/src/lib/api/schema.d.ts` via `npm --prefix web run codegen`. (Handoff to Story `11.4`: settled OpenAPI schema and generated client types precede `11.4`'s error-sanitization and UI-string hygiene pass.)

## Requirements

- **E11-REQ-04a — Security schemes:** WHEN `api/openapi.yaml` defines authentication, the specification shall declare `components.securitySchemes` covering both the `sovereign_session` cookie and `Authorization: Bearer` token accepted by the daemon.
- **E11-REQ-04b — Protected route auth responses:** WHEN `api/openapi.yaml` describes any protected route registered in `cmd/sovereign-daemon/routes.go` (45 protected routes as of `HEAD`: 38 currently missing `403`, 33 missing both `401` and `403`), the operation shall reference the security scheme and document `401` and `403` responses.
- **E11-REQ-04c — Setup-guard 503 response:** WHEN `api/openapi.yaml` describes a route guarded by `requireSetupOrAdmin`, the operation shall document the `503` response returned when auth initialization or database checking fails.
- **E11-REQ-04d — Events stream route:** WHEN `api/openapi.yaml` lists SSE endpoints, the specification shall document `GET /api/v1/events` matching the registered daemon handler.
- **E11-REQ-04e — Documents drop category:** WHEN `api/openapi.yaml` defines `DropHistoryItem.category` and `DropUploadResponse.category`, each enum shall include `"documents"` alongside `movies`, `tv`, `music`, and `audiobooks`.
- **E11-REQ-04f — Activate endpoint alignment:** WHEN `api/openapi.yaml` describes `POST /api/v1/services/{id}/activate`, the specification shall match the handler's synchronous `200` response and document `400`, `401`, and `403`.
- **E11-REQ-04g — Drop upload alignment:** WHEN `api/openapi.yaml` describes `POST /api/v1/drop/upload`, the specification shall document the `?category=` query fallback, the `X-Media-Category` header fallback, and the `499` canceled-upload response.
- **E11-REQ-04h — Reboot endpoint alignment:** WHEN `api/openapi.yaml` describes `POST /api/v1/system/reboot`, the specification shall document `403` and `503` and remove the unused `500` response.
- **E11-REQ-04i — Factory-reset alignment:** WHEN `api/openapi.yaml` describes `POST /api/v1/system/factory-reset`, the specification shall document `403`, `500`, `503`, the JSON body token, the `X-Confirmation-Token` header fallback, and the `?confirmation=` query fallback delivered by Story 11.1.
- **E11-REQ-04j — Settings allowlist schema:** WHEN `api/openapi.yaml` describes `POST /api/v1/settings` and `PUT /api/v1/settings`, the request schemas shall enumerate the exact allowlisted fields (`language`, `admin_email`, `hostname`, `features`, `update_channel`, `confirmation`) with `additionalProperties: false`, document `X-Confirmation-Token` and `?confirmation=` fallbacks, and note missing preview confirmation token under `400` for both methods.
- **E11-REQ-04k — Settings 500 responses:** WHEN `api/openapi.yaml` describes `GET`, `POST`, and `PUT /api/v1/settings`, each operation shall document its `500` response.
- **E11-REQ-04l — AI settings handoff alignment:** WHEN `api/openapi.yaml` defines `AISettingsResponse` and `AISettingsUpdateRequest`, the schemas shall include the `preset` field introduced by Story 11.1 and mark `has_gpu` as required in `AISettingsResponse`.
- **E11-REQ-04m — Regenerated TypeScript schema:** WHEN `npm --prefix web run codegen` runs against the updated `api/openapi.yaml`, the command shall regenerate `web/src/lib/api/schema.d.ts` with zero hand-edits and pass `npm --prefix web test` and `npm --prefix web run build`.

## Invariants & Boundaries

- Binding invariants: `INV-4` (Contract & Localization Parity)
- Must not change: Existing route URLs, HTTP verbs, or runtime auth behavior in `cmd/sovereign-daemon/` (Story 11.3 aligns documentation and generated types to runtime, including Story 11.1's `preset` and `factory-reset` changes). Do not hand-edit `web/src/lib/api/schema.d.ts`.

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E11-REQ-04a / 04b / 04c | Parse `api/openapi.yaml` and compare against `cmd/sovereign-daemon/routes.go` | `components.securitySchemes` defines cookie + bearer; all 45 protected routes include `security`, `401`, `403` (and `503` for `requireSetupOrAdmin`) | Automated spec-vs-routes check |
| E11-REQ-04d / 04e | Inspect `GET /api/v1/events`, `DropHistoryItem.category`, `DropUploadResponse.category` | `/api/v1/events` present; both enums contain `"documents"` | OpenAPI inspection + generated `schema.d.ts` |
| E11-REQ-04f / 04g / 04h / 04i | Compare handler responses/params for `activate`, `drop/upload`, `reboot`, `factory-reset` | Exact status codes (`200`, `400`, `403`, `499`, `500`, `503`) and header/query fallbacks match Go handlers | Spec-vs-handler review |
| E11-REQ-04j / 04k / 04l | Inspect `/api/v1/settings` and `AISettings*` schemas | Strict allowlist (`additionalProperties: false`), `confirmation` fallbacks, `500`s, `preset` field, `has_gpu` required | OpenAPI inspection |
| E11-REQ-04m | Run `npm --prefix web run codegen && git diff --stat` then `npm --prefix web test && npm --prefix web run build` | Re-running `codegen` produces zero further diff; web tests and build pass | CLI verification |

Verify: Run `npm --prefix web run codegen` twice (confirming the second run yields `git diff --exit-code` against the regenerated `web/src/lib/api/schema.d.ts`), then run `npm --prefix web test && npm --prefix web run build && go test -race -count=1 ./cmd/sovereign-daemon`.

## References

- parent — `_bmad-output/initiative-sovereign/tickets/epic-hardening-and-release-readiness/epic-hardening-and-release-readiness.md`, section Requirements
- architecture — `_bmad-output/initiative-sovereign/architecture-sovereign-2026-10-15/architecture-sovereign-2026-10-15.md`, section `AD-8 — API Contract & Real-Time Telemetry via OpenAPI and SSE`
- contract — `api/openapi.yaml`
- handoff — `_bmad-output/initiative-sovereign/tickets/epic-hardening-and-release-readiness/tickets/story-web-client-ux-fixes-modal-token-forwarding-and-localized-res.md`, section `Notes`

## Notes

- Risk rationale: `medium` — contract drift breaks generated client types and caller expectations, but changes are non-destructive and verified directly by `codegen`, build, and test suites.
- Decision (2027-01-01): Story 11.3 updates `api/openapi.yaml` to cover all 45 protected routes found in `cmd/sovereign-daemon/routes.go` at `HEAD` (the epic note said 32, which is stale after subsequent endpoints were added).
- Decision (2027-01-01): `GET /v1/models` and `POST /v1/chat/completions` remain explicitly documented rather than replacing them with the catch-all `/v1/{path...}` mux pattern in `routes.go`.
- Decision (2027-01-01): `POST /api/v1/drop/upload` stays unprotected in Story 11.3 (matching the household dropzone design in `EXPERIENCE.md`); auth changes are out of scope.
- Code audit anchors (`HEAD`): `api/openapi.yaml`, `cmd/sovereign-daemon/routes.go`, `cmd/sovereign-daemon/server.go`, `cmd/sovereign-daemon/handlers_{auth_settings,services,storage,system,ai}.go`, `internal/auth/auth.go`, `internal/ai/ai_settings.go`, `internal/storage/dropzone.go`, `web/package.json`, `web/src/lib/api/{schema.d.ts,client.ts}`.
