# Sovereign Code Review Guide

Read this during code review passes to catch recurring defects that automated linters miss. Core always-on rules remain in `AGENTS.md`.

## Go Daemon & Security Boundaries

- **No raw error leaks in HTTP responses:** Check `writeProblem` / JSON error payloads for raw `err.Error()` or `fmt.Sprintf("...%v", err)`. Return calm, reassuring copy to clients and log technical details server-side.
- **Dial-time SSRF hygiene (`internal/netutil`):** Outbound HTTP clients must use `internal/netutil` guards (`transport.Proxy = nil`, `0.0.0.0/8` blocked, multi-address dial fallback). External clients block RFC1918; LAN webhooks allow RFC1918 while blocking loopback, link-local, `0.0.0.0/8`, and metadata IPs. Check redirect targets and fail fast on `netutil.ErrSSRFBlocked`.
- **Stale-mount safety (`internal/fsutil`):** Startup and spoke activation paths touching `/data/media` or NAS mounts must use `fsutil.MkdirAllSafe` (never blocking `os.MkdirAll` on stale network mounts) and reuse `fsutil` capacity/atomic helpers instead of raw `syscall.Statfs` or ad-hoc temp-file renames.
- **Mock isolation & Docker boundary:** Production packages must not import `net/http/httptest` or fall back to mock runtime engines; spawned spoke containers must keep `SecurityOpt: ["no-new-privileges:true"]` and never mount `/var/run/docker.sock`.
- **Opt-in privacy defaults:** External metadata/artwork calls (MusicBrainz/CoverArtArchive/TMDb) must stay gated behind explicit opt-in; Jellyfin `EnableUPnP` and `EnableRemoteAccess` default to `false`.

## Web Client, Localization & API Contract

- **Localized destructive confirmation tokens:** `DestructiveModal` must forward the exact trimmed token entered by the user (never hardcoded literals), clear stale errors on close/reopen, and match localized backend checks (`PREVIEW` on `POST`/`PUT /api/v1/settings`, `RESET` on `POST /api/v1/system/factory-reset`).
- **Four-locale parity & zero hardcoded chrome:** Check new UI labels, `aria-label`s, toasts, and error fallbacks for hardcoded English strings; every key and placeholder must match across `web/src/lib/i18n/{en,de,es,fr}.ts` (and `setup.ts`/`types.ts`).
- **OpenAPI parity:** Routes, HTTP status codes, request allowlists, and auth requirements in `cmd/sovereign-daemon/` must match `api/openapi.yaml`, with `web/src/lib/api/schema.d.ts` regenerated via `npm --prefix web run codegen` (never hand-edited).
- **Hydration & SSE safety:** Verify client locale/time rendering is deterministic between SSR and first client render, and SSE transitions (such as `healthy -> stopped`) are not dropped.
- **No fabricated metrics:** Absent hardware/AI/settings values must show honest unavailable/placeholder states (`"—"` or `0`) rather than hardcoded defaults.

## Release, Dual-Repo & Pinning Hygiene

- **Clean public export:** Internal files (`.agents/`, `_bmad/`, `_bmad-output/`, `AGENTS.md`, `skills-lock.json`, `docs/real-machine-smoke-checklist.md`, `.v6-v7-migration-backup-*`) must never be pushed to `github`; use `./scripts/export-public.sh`.
- **Shell & Dockerfile checks:** Keep `install.sh`, `scripts/*.sh`, and `tests/*.sh` clean under `shellcheck -S warning` (remembering `scripts/extract-changelog.py` requires `-f "$TARGET_REPO/CHANGELOG.md"` from wrappers), and ensure every Dockerfile/Compose/supervisor image and GitHub Actions `uses:` step is strictly pinned (check with `hadolint` and `./scripts/audit-spoke-tags.sh`).
