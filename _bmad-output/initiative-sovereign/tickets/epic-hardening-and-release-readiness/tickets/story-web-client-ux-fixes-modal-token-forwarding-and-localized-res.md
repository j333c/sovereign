---
id: 1
type: story
title: "Web client UX fixes, modal token forwarding, and localized RESET parity"
parent: epic-hardening-and-release-readiness
covers: [E11-REQ-01, E11-REQ-02]
okrs: []
invariants: [INV-4]
context:
  - _bmad-output/initiative-sovereign/ux-sovereign-2026-10-15/DESIGN.md
  - _bmad-output/initiative-sovereign/ux-sovereign-2026-10-15/EXPERIENCE.md
  - _bmad-output/initiative-sovereign/ux-sovereign-2026-10-15/mockups/dashboard.html
  - _bmad-output/initiative-sovereign/ux-sovereign-2026-10-15/mockups/dropzone.html
  - _bmad-output/initiative-sovereign/ux-sovereign-2026-10-15/mockups/settings.html
  - api/openapi.yaml
after: []
refined: true
hitl: false
risk: medium
---

# Web client UX fixes, modal token forwarding, and localized RESET parity

## Description

This story fixes the remaining user-facing defects in the Sovereign web client and brings factory-reset confirmation tokens into parity with preview-channel confirmation across all four locales (`en`, `de`, `es`, `fr`).

- **Navigation, auth, and live updates:** Deep links into `/guides#<topic>` and `/settings?tab=services` open the requested target, `/settings` avoids flashing protected content before session check resolves and reloads live state after sign-in, and the dashboard applies `healthy -> stopped` service transitions from SSE events without dropping them.
- **AI backend controls and rollback:** AI rollback matches the daemon's canonical `llama` revision ID, keyboard navigation onto AI sliders no longer triggers unintended reloads, generation presets stay wired to backend state, and HTTP 507 storage warnings format actual byte counts instead of hardcoded sizes.
- **Settings tabs, hydration, and dropzone:** Storage NAS forms offer both SMB and NFS, Services settings show live statuses, System settings display real hostname/window/rollback data, SSR renders avoid hydration mismatches, and `/drop` prevents upload ID collisions while showing accurate 422 error copy.
- **Destructive modals and localized `RESET`:** `DestructiveModal` clears stale errors on reopen/close, forwards the user's actual typed token, redirects to `/setup` after factory reset, shows confirmation feedback after switching to preview, and the daemon accepts localized `RESET` tokens (`RESET`, `LÖSCHEN`, `ELIMINAR`, `SUPPRIMER`) matching `PREVIEW` handling. (Handoff to Story `11.3`: OpenAPI updates for `preset` and `factory-reset` confirmation fallbacks land in `11.3`.)

## Requirements

- **E11-REQ-01a — AI rollback service mapping:** WHEN an operator requests rollback inspection for the AI service from either the dashboard or settings, the web client shall match persisted revisions keyed to `llama`.
- **E11-REQ-01b — AI slider keyboard guard:** WHEN an operator presses a non-value navigation or modifier key (such as `Tab`, `Shift`, or `Escape`) while focused on the GPU layers or idle timeout slider, the web client shall keep the slider value unchanged without submitting an AI settings update.
- **E11-REQ-01c — Deep-link navigation:** WHEN a user navigates directly to `/guides#<topic>`, the web client shall open the matching guide topic on initial load.
- **E11-REQ-01d — Settings query deep link:** WHEN a user navigates directly to `/settings?tab=services` (or any supported tab query parameter), the web client shall activate the corresponding settings tab on initial load.
- **E11-REQ-01e — Settings auth gate:** WHEN `/settings` loads before session status resolves, the web client shall withhold protected settings content and protected API fetches until authentication is confirmed.
- **E11-REQ-01f — Post-login state refresh:** WHEN an administrator signs in through the login modal on `/settings`, the web client shall reload settings, update-channel, version, AI, and storage state.
- **E11-REQ-01g — Destructive modal error reset:** WHEN a user closes or reopens `DestructiveModal`, the web client shall clear any prior error message.
- **E11-REQ-01h — Post-reset navigation:** WHEN `POST /api/v1/system/factory-reset` succeeds, the web client shall redirect the browser to `/setup`.
- **E11-REQ-01i — Preview switch feedback:** WHEN switching to the `preview` update channel succeeds through `DestructiveModal`, the web client shall display a localized confirmation toast.
- **E11-REQ-01j — SSE stopped transition:** WHEN an SSE service health event reports `stopped` for a service currently shown as `healthy`, the dashboard shall transition that service card to `stopped`.
- **E11-REQ-01k — Hydration consistency:** WHEN any page renders on the server and hydrates in the browser, the web client shall produce identical initial HTML with zero hydration mismatch warnings regardless of browser locale, cookies, `localStorage`, or timezone.
- **E11-REQ-01l — Dropzone upload identity:** WHEN multiple files with identical filenames are queued in `/drop` within the same millisecond, the web client shall assign each queued upload a distinct client identifier.
- **E11-REQ-01m — Dropzone 422 copy:** IF `POST /api/v1/drop/upload` returns HTTP `422`, THEN the web client shall display localized error copy reflecting the failure reason (invalid media format, category mismatch, or empty file) rather than a single generic message.
- **E11-REQ-01n — Dynamic AI storage warning:** IF downloading an AI model returns HTTP `507`, THEN the web client shall display the required and available sizes parsed from the daemon response instead of hardcoded `4.7 GB` / `9.7 GB` values.
- **E11-REQ-01o — Generation preset persistence:** WHEN an operator selects an AI generation preset in settings, the web client shall submit the selection through the AI settings API.
- **E11-REQ-01o2 — Generation preset reload:** WHEN settings reload after a generation preset is saved, the web client shall display the daemon-persisted preset as active.
- **E11-REQ-01p — Storage NAS protocol selector:** WHEN configuring a network NAS mount in `StorageSettingsTab`, the web client shall offer both `smb` and `nfs` protocol options.
- **E11-REQ-01p2 — Storage NAS protocol submission:** WHEN an operator saves a network NAS mount, the web client shall submit the selected protocol (`smb` or `nfs`) instead of a hardcoded `smb` value.
- **E11-REQ-01q — Services tab live statuses:** WHEN `ServicesSettingsTab` renders, the web client shall display each service's live status from the daemon instead of hardcoded healthy badges.
- **E11-REQ-01r — System tab live metadata:** WHEN `SystemSettingsTab` renders, the web client shall display the daemon-reported hostname, update window, and rollback protection status instead of hardcoded values.
- **E11-REQ-02a — Modal token forwarding:** WHEN a user confirms a destructive action in `DestructiveModal`, the web client shall forward the exact token entered by the user to the caller instead of a hardcoded English literal.
- **E11-REQ-02b — Localized factory-reset validation:** WHEN `POST /api/v1/system/factory-reset` receives a confirmation token (in the JSON body, `X-Confirmation-Token` header, or `?confirmation=` query parameter) matching any token allowed by `DestructiveModal` (`reset`, `delete`, `löschen`, `loeschen`, `zurücksetzen`, `zuruecksetzen`, `eliminar`, `restablecer`, `supprimer`, `réinitialiser`, `reinitialiser`, case-insensitive, Unicode NFC-normalized, trimmed), the daemon shall accept the request.
- **E11-REQ-02c — Invalid factory-reset rejection:** IF `POST /api/v1/system/factory-reset` receives a missing or unrecognized confirmation token, THEN the daemon shall return HTTP `400` without resetting appliance state.

## Invariants & Boundaries

- Binding invariants: `INV-4` (Contract & Localization Parity)
- Must not change: Existing non-destructive rollback modal flows (`RollbackModal`), `PREVIEW` channel downgrade semantics, zero external telemetry/font constraints, or OpenAPI schema alignment owned by Story 11.3. (Handoff: Story 11.3 documents the new `preset` field on `AISettings`/`AISettingsUpdate` and the `factory-reset` header/query confirmation fallbacks in `api/openapi.yaml`.)

## Verification

| Case / ID | Input / Condition | Expected Observable Output | Check Method |
| --- | --- | --- | --- |
| E11-REQ-01a | AI service has persisted revision with `service_id: "llama"` | Rollback dialog finds and displays the `llama` revision | Web unit test (`settings`/dashboard rollback lookup) |
| E11-REQ-01b | Focus GPU layers or idle timeout slider, press `Tab` / `Shift` / `Escape` | No `POST /api/v1/ai/settings` call is issued | Web unit test (`ai-settings.test.tsx`) |
| E11-REQ-01c / 01d | Initial load of `/guides#<topic>` and `/settings?tab=services` | Target guide topic / Services tab is active immediately | Web unit test (`guides/page.test.tsx` + settings test) |
| E11-REQ-01e / 01f | Load `/settings` unauthenticated, then sign in | Protected content/fetches wait for auth; state reloads after login | Web unit test |
| E11-REQ-01g / 01h / 01i | Trigger modal error, close & reopen; confirm factory reset; confirm preview switch | Prior error cleared; reset navigates to `/setup`; preview shows localized toast | Web unit test (`DestructiveModal.test.tsx` + settings test) |
| E11-REQ-01j | Service card is `healthy`, SSE emits `stopped` | Card transitions to `stopped` | Web unit test (`page.test.tsx`) |
| E11-REQ-01k | Render pages with non-default browser locale and timestamps | Zero hydration mismatch between SSR output and first client render | Web unit test / Next.js build + render check |
| E11-REQ-01l / 01m | Queue two same-name files in same ms; return 422 for category mismatch and empty file | Distinct upload IDs; localized reason-specific error messages | Web unit test (`drop/page.test.tsx`) |
| E11-REQ-01n / 01o | Return 507 with byte counts; select a generation preset and reload | Formatted sizes match response; preset persists via API | Web unit test + Go AI settings test |
| E11-REQ-01p / 01q / 01r | Select `nfs` NAS; pass degraded/stopped service status; pass custom hostname/window/rollback state | Submit sends `nfs`; tabs display live props instead of hardcoded strings | Web unit test (`SystemSettingsTab.test.tsx` + storage/services tests) |
| E11-REQ-02a | Enter `LÖSCHEN` in `DestructiveModal` and confirm | `handleFactoryReset` receives `"LÖSCHEN"` (not hardcoded `"RESET"`) | Web unit test (`DestructiveModal.test.tsx`) |
| E11-REQ-02b / 02c | `POST /api/v1/system/factory-reset` with all 11 localized tokens (`reset`, `delete`, `löschen`/`loeschen`, `zurücksetzen`/`zuruecksetzen`, `eliminar`, `restablecer`, `supprimer`, `réinitialiser`/`reinitialiser`), header/query fallbacks, and `"WRONG"` | Valid tokens return `200`; `"WRONG"` and empty return `400` | Go test (`cmd/sovereign-daemon/server_test.go`) |

Verify: Run `npm --prefix web test && npm --prefix web run build && go test -race -count=1 ./cmd/sovereign-daemon`; confirm Tab onto AI sliders triggers zero `POST /api/v1/ai/settings` requests, AI rollback matches `llama` revisions, and localized `RESET` tokens succeed with HTTP `200`.

## References

- parent — `_bmad-output/initiative-sovereign/tickets/epic-hardening-and-release-readiness/epic-hardening-and-release-readiness.md`, section Requirements
- design — `_bmad-output/initiative-sovereign/ux-sovereign-2026-10-15/DESIGN.md`, sections `DropzoneCard`, `SettingsNavigation`, `AIBackendCard`, `RollbackModal`
- design — `_bmad-output/initiative-sovereign/ux-sovereign-2026-10-15/EXPERIENCE.md`, sections `DropzoneCard`, `SettingsNavigation`, `AIBackendSettings`, `RollbackModal`, `State Patterns`
- design — `_bmad-output/initiative-sovereign/ux-sovereign-2026-10-15/mockups/dashboard.html`, `_bmad-output/initiative-sovereign/ux-sovereign-2026-10-15/mockups/dropzone.html`, `_bmad-output/initiative-sovereign/ux-sovereign-2026-10-15/mockups/settings.html`
- contract — `api/openapi.yaml`, paths `/api/v1/ai/settings`, `/api/v1/drop/upload`, `/api/v1/system/factory-reset`, `/api/v1/settings`

## Notes

- Risk rationale: `medium` — user-facing UX, auth gating, and factory-reset confirmation flows affect operator trust and data-loss safeguards, but are contained and covered by automated web/Go tests.
- Decision (2027-01-01): Backend `factory-reset` validation reuses the normalization pattern of `isValidPreviewConfirmationToken` (`cmd/sovereign-daemon/handlers_auth_settings.go`), adds Unicode NFC normalization, accepts the full localized set already allowed by `DestructiveModal.tsx` (`reset`, `delete`, `löschen`, `loeschen`, `zurücksetzen`, `zuruecksetzen`, `eliminar`, `restablecer`, `supprimer`, `réinitialiser`, `reinitialiser`), and supports `X-Confirmation-Token` header / `?confirmation=` query fallback for parity with `PREVIEW`.
- Decision (2027-01-01): For `E11-REQ-01o` (`generationPreset`), persist the selected preset identifier through `AISettings`/`AISettingsUpdate` (`POST /api/v1/ai/settings`) alongside its `GET /api/v1/ai/presets` parameters so the active preset survives page reloads.
- Decision (2027-01-01): For `E11-REQ-01n` (HTTP 507 download warning), Story 11.1 parses raw byte counts from the daemon's `detail` text (with fallback copy if unparseable) so Story 11.3 remains the single owner of OpenAPI schema changes.
- Verification note: `web/package.json` explicitly enumerates test files in `scripts.test`; add any new `*.test.ts(x)` file there.
- Code audit anchors (`HEAD`): `web/src/app/settings/page.tsx`, `web/src/app/page.tsx`, `web/src/app/guides/page.tsx`, `web/src/app/drop/page.tsx`, `web/src/components/DestructiveModal.tsx`, `web/src/components/settings/{AISettingsTab,StorageSettingsTab,ServicesSettingsTab,SystemSettingsTab}.tsx`, `web/src/lib/i18n.ts`, `cmd/sovereign-daemon/handlers_system.go`, `cmd/sovereign-daemon/handlers_auth_settings.go`, `cmd/sovereign-daemon/handlers_storage.go`, `cmd/sovereign-daemon/handlers_ai.go`.
