---
type: epic-result
epic: epic-hardening-and-release-readiness
status: in-progress
interactive: false
review: medium
baseline_revision: d3ef8197ff7249da7add1ba1226010ffa9e7e89e
integration_branch: feat/epic-11-hardening
blocked_reason: "Story 11.5 is hitl: true and requires human approval before execution."
---

# Epic 11 Result — Hardening & v1.0.0 Release Readiness

## Execution Settings

- **Integration branch:** `feat/epic-11-hardening` (branched from `main` at `d3ef8197ff7249da7add1ba1226010ffa9e7e89e`)
- **Review level:** `medium` (integration review; user did not override)
- **Commit mode:** `local` (no push without user approval)

## Story Status

| Story | Title | Risk | HITL | Status | Result File | Commit(s) | Notes |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 11.1 | Web client UX fixes, modal token forwarding, and localized RESET parity | medium | false | built | [story-11.1-result.md](./tickets/story-web-client-ux-fixes-modal-token-forwarding-and-localized-res-result.md) | `88ecb46`, `1de26f0` | Merged on `feat/epic-11-hardening` (209/209 web, build OK, daemon+ai `-race` OK) |
| 11.2 | Release, installer, remote-verify, and tag-audit pipeline hardening | high | false | built | [story-11.2-result.md](./tickets/story-release-installer-remote-verify-and-tag-audit-pipeline-harde-result.md) | `63ba396`, `b3570b2`, merge `c7e37f1` | Merged cleanly (64/64 scripts, 13/13 images, ldflags OK, daemon `-race` OK) |
| 11.3 | OpenAPI 3.1 contract alignment and TypeScript client codegen | medium | false | built | [story-11.3-result.md](./tickets/story-openapi-3-1-contract-alignment-and-typescript-client-codegen-result.md) | `8492809`, `ceff9aa` | 45/45 protected routes, 42/42 503s, codegen idempotent, 209/209 web, daemon `-race` OK |
| 11.4 | Pinning, fsutil consolidation, opt-in privacy, and runtime security hygiene | high | false | in-progress | [story-11.4-result.md](./tickets/story-pinning-fsutil-consolidation-opt-in-privacy-and-runtime-secu-result.md) | — | After 11.2 & 11.3 (removes 11.2 Dockerfile audit exceptions) |
| 11.5 | Docs, AGENTS.md refresh, CI static analysis, and real-machine smoke checklist | low | true | blocked | — | — | Blocked before dispatch: `hitl: true` requires human approval |

## Rulings & Notes

- **Ruling (2027-01-01):** Integration branch is `feat/epic-11-hardening` branched from `main` (`d3ef8197ff7249da7add1ba1226010ffa9e7e89e`) so multi-story changes do not land directly on `main` without user review.
- **Ruling (2027-01-01):** Story `11.5` (`hitl: true`) is marked `blocked` before dispatch per orchestrated build rules; Stories `11.1`–`11.4` proceed autonomously because none depend on `11.5`.
- **Toolchain observed:** `go1.27.2 linux/amd64`, `node v24.24.0`, `npm 12.2.3`, `python3 3.14.11`, `docker`, `jq`. Not installed locally: `shellcheck`, `hadolint`, `govulncheck`, `actionlint`.

## Review

Pending integration review after Stories `11.1`–`11.4` land.

## Verification & AC Proof

Pending.
