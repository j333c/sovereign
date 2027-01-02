# Changelog

All notable changes to the Sovereign home server appliance monorepo will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

---

## [Unreleased]

---

## [v1.0.0] - 2027-01-02

First stable general-availability release of **Sovereign** — a private, self-hosted, zero-telemetry home server appliance uniting video streaming (Jellyfin), music & audiobooks (Navidrome / Audiobookshelf), document management (Paperless-ngx v3), local AI inference & chat (`llama.cpp` + Open WebUI), optional optical disc ripping, and turnkey host provisioning behind Caddy.

### Highlights
- **Turnkey appliance & supervisor daemon (`cmd/sovereign-daemon/`, `internal/`):** Go `1.27.5` static control daemon mediating all Docker container lifecycles with `no-new-privileges:true`, zero Docker socket mounts in spokes, crash-safe SQLite WAL storage, SSRF-guarded outbound HTTP clients, automatic rollback protection, and `HEALTHCHECK`-aware startup status transitions.
- **Unified consumer dashboard & multilingual UI (`web/`):** Next.js 16 / React / TypeScript client with full key and placeholder parity across English, German, Spanish, and French; live SSE telemetry; Services-first Settings with partial-bundle awareness and per-component status chips; storage/NAS management; GPU assignment overrides; and release channel controls.
- **Hardware-aware local AI & private RAG:** Automatic GPU-accelerated `llama.cpp` selection (CUDA / Vulkan / CPU fallback), per-slot context sizing, idle VRAM surrender with automatic wake on request, live RAM / multi-GPU VRAM / tok/s metrics, offline Open WebUI startup on `:3001`, and pre-wired Paperless-ngx v3 local LLM defaults synced with Sovereign's active model and configured language.
- **Security & release hygiene:** Strict SemVer/build-tag pinning across all 18 gateway, base, and spoke images, SHA-pinned GitHub Actions, Go `1.27.5` stdlib security baseline (`govulncheck` clean), and clean dual-repository publishing to GitHub.

### Changed
- Promoted release candidate `v1.0.0-rc.41` to stable `v1.0.0` (`sovereign-ripper` remains pinned at `1.0.0-rc.20`).

---

## [v1.0.0-rc.41] - 2027-01-02

Syncs Sovereign's configured language to Paperless-ngx's OCR and AI suggestion output language, and updates the spoke tag audit test suite for Go `1.27.5`.

### Fixed
- **Paperless OCR & AI output language (`internal/supervisor/paperless.go`, `internal/supervisor/supervisor.go`, `internal/supervisor/docker.go`, `cmd/sovereign-daemon/handlers_auth_settings.go`):** Wired `SettingGetter` into `PaperlessProvisioner`, mapped Sovereign's `language` setting (`de`/`es`/`fr`/`en`) to `PAPERLESS_OCR_LANGUAGE`, `PAPERLESS_OCR_LANGUAGES`, and `PAPERLESS_AI_LLM_OUTPUT_LANGUAGE` (`German`/`Spanish`/`French`/`English`), added them to `requiredEnvKeys`, and auto-synced running Paperless when `language` changes in Settings.
- **Spoke audit test fixture (`tests/audit_spoke_tags_test.sh`):** Updated the expected Go builder image assertion from `golang:1.27.2-alpine3.24` to `golang:1.27.5-alpine3.24`.

### Changed
- Aligned appliance version metadata to `v1.0.0-rc.41` (`sovereign-ripper` remains pinned at `1.0.0-rc.20`).

---

## [v1.0.0-rc.40] - 2027-01-02

Respects Docker `HEALTHCHECK` startup states on the dashboard so slow-booting services like Paperless-ngx show **Starting** until actually healthy, and upgrades Go to `1.27.5` to resolve 8 stdlib CVEs reported by `govulncheck` in CI.

### Fixed
- **Startup health state tracking (`internal/supervisor/docker.go`, `internal/supervisor/supervisor.go`, `internal/supervisor/watchdog.go`, `cmd/sovereign-daemon/handlers_system.go`):** Parsed Docker's `State.Health.Status` into `ContainerInfo.HealthStatus`, kept services in `StatusStarting` during `ReconcileServices`, `ActivateService`, and `RestartService` while Docker reports `starting`, transitioned them to `running`/`healthy` via SSE as soon as Docker reports `healthy` without tripping failure debouncing, and included `StatusStarting`/`StatusDegraded` services in Caddy route sync so `/docs/` is ready immediately on boot.
- **Go `1.27.5` security upgrade (`go.mod`, `Dockerfile.daemon`, `.github/workflows/ci.yml`):** Upgraded from `go1.27.2` to `go1.27.5` (`golang:1.27.5-alpine3.24`) to resolve `GO-2026-7052`, `GO-2026-7051`, `GO-2026-7049`, `GO-2026-7039`, `GO-2026-7038`, `GO-2026-7037`, `GO-2026-6859`, and `GO-2026-6809`.

### Changed
- Aligned appliance version metadata to `v1.0.0-rc.40` (`sovereign-ripper` remains pinned at `1.0.0-rc.20`).

---

## [v1.0.0-rc.39] - 2027-01-02

Pre-configures Paperless-ngx v3.3.1's native AI backend to use Sovereign's local AI gateway and active GGUF model (keeping embeddings disabled to stay offline and within memory limits).

### Added
- **Default Paperless local LLM integration (`internal/supervisor/llama.go`, `internal/supervisor/paperless.go`, `internal/supervisor/docker.go`, `cmd/sovereign-daemon/handlers_ai.go`):** Extracted `ResolveActiveGGUFModel` to share active model discovery between `llama.cpp` and Paperless; configured `PAPERLESS_AI_LLM_BACKEND=openai-like`, `PAPERLESS_AI_LLM_ENDPOINT=http://sovereign-daemon:8080/v1`, `PAPERLESS_AI_LLM_API_KEY=sk-sovereign-local`, and `PAPERLESS_AI_LLM_ALLOW_INTERNAL_ENDPOINTS=true`; enabled `PAPERLESS_AI_ENABLED=true` with `PAPERLESS_AI_LLM_MODEL=/models/<filename>` automatically when a valid local GGUF model is installed (leaving embeddings unconfigured); added the AI env keys to `requiredEnvKeys` and synced running Paperless containers on active model switch.

### Changed
- Aligned appliance version metadata to `v1.0.0-rc.39` (`sovereign-ripper` remains pinned at `1.0.0-rc.20`).

---

## [v1.0.0-rc.38] - 2027-01-02

Fixes Paperless-ngx v3.3.1 Django system check failure (`corsheaders.E014`) caused by the `/docs` path suffix in `PAPERLESS_URL`.

### Fixed
- **Pathless `PAPERLESS_URL` origin (`internal/supervisor/paperless.go`, `internal/supervisor/docker.go`):** Normalized `PAPERLESS_URL` to `scheme://host[:port]` with no `/docs` path (subpath routing stays handled by `PAPERLESS_FORCE_SCRIPT_NAME=/docs`, `GRANIAN_URL_PATH_PREFIX=/docs`, and `PAPERLESS_STATIC_URL=/docs/static/`) and added `PAPERLESS_URL` to `requiredEnvKeys` so existing containers recreate automatically.

### Changed
- Aligned appliance version metadata to `v1.0.0-rc.38` (`sovereign-ripper` remains pinned at `1.0.0-rc.20`).

---

## [v1.0.0-rc.37] - 2027-01-02

Fixes Paperless-ngx v3.3.1 crashing on startup (`502 Bad Gateway` / connection refused) due to the missing mandatory `PAPERLESS_SECRET_KEY`.

### Fixed
- **Paperless-ngx v3 startup secret key & DB engine (`internal/supervisor/paperless.go`, `internal/supervisor/docker.go`, `internal/supervisor/supervisor.go`):** Generated and atomically persisted a 64-character CSPRNG `PAPERLESS_SECRET_KEY` at `<dataDir>/state/services/paperless/secret_key` (`0600`), set `PAPERLESS_DBENGINE=sqlite` and `PAPERLESS_WEBSERVER_WORKERS=1`, added `PAPERLESS_SECRET_KEY` and `PAPERLESS_DBENGINE` to `requiredEnvKeys`, logged provisioning errors during `ReconcileServices`, and re-provisioned/recreated `sovereign-paperless` on `RestartService`.

### Changed
- Aligned appliance version metadata to `v1.0.0-rc.37` (`sovereign-ripper` remains pinned at `1.0.0-rc.20`).

---

## [v1.0.0-rc.36] - 2027-01-02

Fixes Paperless-ngx reachability behind Caddy, corrects partial-bundle install status in Settings, overhauls the Services tab layout, and defaults Settings to the Services tab.

### Fixed
- **Paperless-ngx subpath & host routing (`internal/ingress/caddy.go`, `internal/supervisor/paperless.go`, `internal/supervisor/docker.go`, `internal/supervisor/supervisor.go`):** Preserved the `/docs` prefix in Caddy (matching `PAPERLESS_FORCE_SCRIPT_NAME=/docs` and Granian's `GRANIAN_URL_PATH_PREFIX=/docs`), set `PAPERLESS_STATIC_URL=/docs/static/`, `PAPERLESS_ALLOWED_HOSTS=*`, `PAPERLESS_USE_X_FORWARD_HOST=true`, `PAPERLESS_USE_X_FORWARD_PORT=true`, and synthesized `PAPERLESS_CSRF_TRUSTED_ORIGINS` (including `sovereign.local`, `localhost`, `127.0.0.1`, `SOVEREIGN_HOST_IP`, and the configured base URL). Added the routing keys to `requiredEnvKeys` and auto-recreate logic in `ReconcileServices` so existing Paperless containers self-heal on restart.
- **Partial-bundle install status in Settings (`web/src/components/settings/ServicesSettingsTab.tsx`, `web/src/lib/i18n/`):** Replaced the binary `members.every(...)` install check with `"installed" | "partial" | "missing"` states (so e.g. a running Navidrome without Audiobookshelf shows **Partially installed** instead of **Not installed** alongside a green status), added per-component status chips for multi-service bundles, and labeled companion installs explicitly (e.g. **Install Audiobookshelf**). Added `partiallyInstalled` and `installMissing` across `en`, `de`, `es`, and `fr`.
- **Default Settings tab (`web/src/app/settings/page.tsx`):** Defaulted Settings to the first sidebar tab (`services`) instead of `ai`, exported `SETTINGS_TAB_ORDER` / `DEFAULT_SETTINGS_TAB`, and aligned JSX panel order with the sidebar.

### Changed
- **Services Settings tab layout (`web/src/components/settings/ServicesSettingsTab.tsx`):** Upgraded service rows into structured cards with an active count summary pill (`X / 5 Active`), separated auto-start toggle and action toolbar, and disabled **Rollback** / **Deactivate** actions for uninstalled services.
- Aligned appliance version metadata to `v1.0.0-rc.36` (`sovereign-ripper` remains pinned at `1.0.0-rc.20`).

---

## [v1.0.0-rc.35] - 2027-01-02

Replaces placeholder zeroes in the AI settings summary card with live RAM, VRAM (multi-vendor GPU-scoped), and inference speed measurements, and silences redundant `govulncheck-action` CI annotations.

### Added
- **Live AI inference throughput & scrubbed logs (`internal/ai/gateway.go`, `internal/ai/models.go`, `internal/ai/ai_settings.go`, `cmd/sovereign-daemon/server.go`):** Added a zero-latency tail-buffer `metricsCapturingReadCloser` on `DefaultGateway` to parse real `timings.predicted_per_second` (`predicted_n`, `predicted_ms`) from both JSON and SSE `llama-server` responses, feeding `ModelManager.GetSettings`, `ModelManager.ListModels`, and `InferenceLogRecorder`.
- **Live `sovereign-llama` RAM & multi-GPU VRAM metrics (`internal/supervisor/docker.go`, `internal/supervisor/llama_metrics.go`):** Added `DockerEngine.ContainerMemoryUsage` (`/containers/{name}/stats?stream=false`) matching `docker stats` working-set calculation, and `ProbeLlamaRuntimeMetrics` scoped strictly to the GPU selected for `llama` (DRM sysfs `mem_info_vram_used` for AMD/DRM nodes matching the exact `renderD*` device, `nvidia-smi` for NVIDIA CUDA, and container `/proc/1/fdinfo/*` `drm-resident-vram*`/`drm-resident-local*` fallback for Intel Arc `xe`/`i915` — never reading an unrelated `card0`).

### Changed
- **CI workflow cleanup (`.github/workflows/ci.yml`):** Configured `golang/govulncheck-action` with `go-version-input: '1.27.2'`, `cache: false`, and `repo-checkout: false` to eliminate redundant checkout, conflicting Go version warning, and tar cache-restore errors.
- Aligned appliance version metadata to `v1.0.0-rc.35` (`sovereign-ripper` remains pinned at `1.0.0-rc.20`).

---

## [v1.0.0-rc.34] - 2027-01-02

Hardens AI gateway model listing during reloads, detaches settings-triggered engine reloads from request cancellation, and strips duplicate upstream CORS headers.

### Fixed
- **Serve `/models/<filename>` during reload & idle sleep (`cmd/sovereign-daemon/handlers_ai.go`):** Updated `handleAIGateway` to serve verified local GGUF models while `sovereign-llama` is `starting` as well as during idle VRAM surrender, and aligned fallback model IDs to `/models/<filename>` to match `llama-server`.
- **Detach AI settings reload context (`internal/ai/ai_settings.go`):** Updated `ModelManager.UpdateSettings` to run `ReloadService("llama")` with a bounded `context.WithoutCancel(ctx)` (`5m`) and log reload errors instead of silently ignoring them on caller cancellation.
- **Strip duplicate upstream CORS headers (`internal/ai/gateway.go`):** Added `stripUpstreamCORSHeaders` on `DefaultGateway`'s `ReverseProxy.ModifyResponse` so `llama.cpp` responses do not duplicate `Access-Control-Allow-Origin` headers managed by `sovereign-daemon`.

### Changed
- Aligned appliance version metadata to `v1.0.0-rc.34` (`sovereign-ripper` remains pinned at `1.0.0-rc.20`).

---

## [v1.0.0-rc.33] - 2027-01-02

Fixes the idle VRAM surrender deadlock where Open WebUI showed no models and chat requests could not wake `sovereign-llama` after 5 minutes of inactivity.

### Fixed
- **Non-destructive idle VRAM suspend (`internal/supervisor/supervisor.go`, `cmd/sovereign-daemon/server.go`):** Added `SuspendService` to stop `sovereign-llama` during idle surrender without clearing `auto_start`, and switched `GPUArbitrator.UnloadFunc` to use it.
- **Serve model list while sleeping & auto-wake on chat (`cmd/sovereign-daemon/handlers_ai.go`):** When `GPUArbitrator` is `idle_surrendered` or `warming_up`, `GET /v1/models` returns verified local GGUF models from disk without waking the dGPU, and inference requests fall through to `EnsureReady` instead of returning `503 AI Service Inactive`.
- **Wait for `llama-server /health` on wake (`cmd/sovereign-daemon/server.go`, `internal/ai/gateway.go`):** Added `DefaultGateway.LlamaURL()` and updated `WakeFunc` to poll `<llamaURL>/health` until ready (bounded by `wakeTimeout = 90s`) before forwarding the waking request.

### Changed
- Aligned appliance version metadata to `v1.0.0-rc.33` (`sovereign-ripper` remains pinned at `1.0.0-rc.20`).

---

## [v1.0.0-rc.32] - 2027-01-02

Fixes `Invalid request origin.` in Open WebUI `0.14.3` when accessed on `:3001` by preserving the port in Caddy's forwarded `Host` and `X-Forwarded-Host` headers.

### Fixed
- **Preserve `host:port` on dedicated Caddy port listeners (`caddy/Caddyfile`, `internal/ingress/caddy.go`):** Switched `Host` and `X-Forwarded-Host` from `{http.request.host}` (which strips `:3001`) to `{http.request.hostport}` on `:3001` / `srv_*` reverse proxies so browser `Origin` headers match the forwarded `Host` on both mDNS (`sovereign.local:3001`) and direct LAN IPs.

### Changed
- Aligned appliance version metadata to `v1.0.0-rc.32` (`sovereign-ripper` remains pinned at `1.0.0-rc.20`).

---

## [v1.0.0-rc.31] - 2027-01-02

Automatically recreates running `sovereign-llama` containers on daemon startup when required env drifts (applying the new per-slot context size on upgrade) and updates Open WebUI to `0.14.3`.

### Fixed
- **Auto-reconcile `sovereign-llama` config drift (`internal/supervisor/supervisor.go`):** `ReconcileServices` now automatically recreates running `sovereign-llama` containers when `LLAMA_ARG_CTX_SIZE` or `LLAMA_ARG_FLASH_ATTN` differs and the image is already cached locally.
- **Pull & recreate Open WebUI on restart (`internal/supervisor/supervisor.go`):** `RestartService(ServiceOpenWebUI)` now emits `StatusStarting` + `service.pull_progress`, pulls the updated image if missing, and calls `StartContainer` so restarting the AI row upgrades existing `sovereign-openwebui` containers.

### Changed
- Updated `ImageOpenWebUI` from `0.12.0` to `ghcr.io/open-webui/open-webui:0.14.3` (`internal/supervisor/openwebui.go`).
- Aligned appliance version metadata to `v1.0.0-rc.31` (`sovereign-ripper` remains pinned at `1.0.0-rc.20`).

---

## [v1.0.0-rc.30] - 2027-01-02

Fixes `llama.cpp` displaying green while pulling an image during restart and increases per-slot context size so large chat requests (e.g. 6k+ tokens) fit out of the box.

### Fixed
- **Restart status & pull progress (`internal/supervisor/supervisor.go`, `web/src/components/settings/ServicesSettingsTab.tsx`):** `RestartService(ServiceLlama)` now transitions to `StatusStarting`, broadcasts `service.health_changed` and `service.pull_progress` while pulling/recreating, and marks `StatusError` / `HealthUnhealthy` on failure. Settings rows render `◌ Starting` immediately whenever `isBusy` is true.
- **Per-slot `llama-server` context size (`internal/supervisor/llama.go`, `internal/supervisor/docker.go`, `internal/ai/ai_settings.go`, `web/src/components/settings/AISettingsTab.tsx`):** Treats `ai_context_length` as per-slot context (multiplied by `-np 2` for `-c` / `LLAMA_ARG_CTX_SIZE`), raises the default to `8192` per slot (`-c 16384 -np 2`, replacing the old `2048`/slot effective cap), expands the UI selector to `[4096, 8192, 16384, 32768]`, and adds `LLAMA_ARG_CTX_SIZE` to `requiredEnvKeys` so existing containers recreate automatically.

### Changed
- Aligned appliance version metadata to `v1.0.0-rc.30` (`sovereign-ripper` remains pinned at `1.0.0-rc.20`).

---

## [v1.0.0-rc.29] - 2027-01-02

Fixes `llama.cpp` failing to start on `-fa` and automatically selects and pulls the right GPU-accelerated `llama.cpp` image (CUDA for NVIDIA, Vulkan for Intel Arc / AMD) during install, restart, and reconcile.

### Fixed
- **Automatic hardware-aware `llama.cpp` image selection (`internal/supervisor/llama.go`, `internal/supervisor/supervisor.go`):** Added `SelectLlamaImage` using pinned `server-cuda-b13880` (NVIDIA), `server-vulkan-b13880` (Intel Arc / AMD), and `server-b13880` (CPU fallback). `ActivateService`, `RestartService`, and `ReconcileServices` now check/pull the hardware-selected image first (respecting user `gpu_llama_device` overrides) and recreate outdated containers on restart.
- **Discrete GPU render-node isolation & memory headroom (`internal/supervisor/llama.go`):** Passes only the selected `/dev/dri/renderD*` dGPU node (removing the hardcoded `card0` bind) so Vulkan targets the dGPU cleanly on dual-GPU hosts, and uses `12288 MB` container memory limit in GPU mode (`8192 MB` CPU-only).
- **`llama-server` FlashAttention argument & recreate (`internal/supervisor/llama.go`, `internal/supervisor/docker.go`):** Changed bare `"-fa"` → `"-fa", "auto"` and `"LLAMA_ARG_FLASH_ATTN": "1"` → `"auto"`, and added `LLAMA_ARG_FLASH_ATTN` to `requiredEnvKeys` so existing `sovereign-llama` containers recreate automatically.
- **Explicit OpenAI API flag (`internal/supervisor/openwebui.go`):** Explicitly sets `ENABLE_OPENAI_API=True` alongside `OPENAI_API_BASE_URL=http://sovereign-daemon:8080/v1` and `OPENAI_API_KEY=sk-sovereign-local`.

### Changed
- Extended `scripts/audit-spoke-tags.sh` to validate and audit pinned `llama.cpp` GPU variant tags (`server-(cuda-|vulkan-|rocm-|intel-)?b[0-9]{4,}`).
- Aligned appliance version metadata to `v1.0.0-rc.29` (`sovereign-ripper` remains pinned at `1.0.0-rc.20`).

---

## [v1.0.0-rc.28] - 2027-01-02

Prevents Open WebUI from blocking startup (causing `502` on `:3001`) by downloading `sentence-transformers/all-MiniLM-L6-v2` from HuggingFace Hub on first boot.

### Fixed
- **Open WebUI offline startup (`internal/supervisor/openwebui.go`, `internal/supervisor/docker.go`):** Set `BYPASS_EMBEDDING_AND_RETRIEVAL=True`, `OFFLINE_MODE=True`, `HF_HUB_OFFLINE=1`, `TRANSFORMERS_OFFLINE=1`, and `RAG_EMBEDDING_MODEL_AUTO_UPDATE=False` so Open WebUI boots quickly with zero unrequested external downloads and stays well within its 1024 MB memory limit (Sovereign uses its own local Paperless FTS5 RAG). Added `BYPASS_EMBEDDING_AND_RETRIEVAL` and `HF_HUB_OFFLINE` to `requiredEnvKeys` so existing `sovereign-openwebui` containers recreate automatically on upgrade.

### Changed
- Aligned appliance version metadata to `v1.0.0-rc.28` (`sovereign-ripper` remains pinned at `1.0.0-rc.20`).

---

## [v1.0.0-rc.27] - 2027-01-02

Prevents large OCI image pulls (such as `ghcr.io/open-webui/open-webui:0.12.0`) from failing with `context canceled` or hitting the 5-minute `DockerEngine` client timeout during service activation or restart.

### Fixed
- **Detached service activation/restart pulls (`cmd/sovereign-daemon/handlers_services.go`):** Added `detachedServiceCtx` tied to daemon shutdown (`s.bgCtx`, falling back to `context.WithoutCancel(r.Context())`) with a 20-minute ceiling for `handleActivateService` and `handleRestartService` (and 5 s for `syncIngressRoutes`) so browser/proxy disconnects no longer cancel in-flight image pulls mid-stream.
- **Unbounded pull streaming client (`internal/supervisor/docker.go`):** `PullImage` now uses a dedicated `pullClient` with `Timeout: 0` (matching `BuildImage`) instead of the 300-second `DockerEngine.client.Timeout`, and raises the progress `bufio.Scanner` buffer to 1 MB.

### Changed
- Aligned appliance version metadata to `v1.0.0-rc.27` (`sovereign-ripper` remains pinned at `1.0.0-rc.20`).

---

## [v1.0.0-rc.26] - 2027-01-02

Fixes `/chat` returning 404 after installing the AI add-on by activating the full `ai` bundle (`llama` + `openwebui`), auto-activating missing companion spokes on bundle restart, and exposing Open WebUI on Caddy's dedicated `:3001` listener (with `/chat` redirecting to `:3001`).

### Fixed
- **Bundle lifecycle activation (`web/src/lib/service-status.ts`, `web/src/app/settings/page.tsx`, `web/src/app/page.tsx`, `web/src/components/settings/ServicesSettingsTab.tsx`):** Added `LIFECYCLE_SERVICE_MAP` so activating, restarting, or toggling auto-start on **AI** or **Audio** manages the full bundle (`llama` + `openwebui`, `navidrome` + `audiobookshelf`) instead of only the primary spoke, while keeping `BACKEND_SERVICE_MAP` for rollback/revisions. Keeps **Install & Start** visible when any companion spoke is inactive or stopped.
- **Companion spoke recovery & error propagation (`internal/supervisor/supervisor.go`):** `ActivateService("ai")` now surfaces `openwebui` activation errors instead of silently ignoring them, and `RestartService("ai")` / `RestartService("audio")` automatically activate inactive companion spokes.
- **Open WebUI dedicated `:3001` ingress (`docker-compose.yml`, `caddy/Caddyfile`, `internal/ingress/caddy.go`, `internal/supervisor/openwebui.go`, `web/src/app/page.tsx`):** Published port `3001:3001` on `caddy`, removed the conflicting host port bind from `sovereign-openwebui` (proxied over `sovereign-ingress`), redirected `/chat` and `/chat/*` to `http://{http.request.host}:3001/` (`302`), and pointed the dashboard AI card directly to `:3001` after hydration.

### Changed
- Aligned appliance version metadata to `v1.0.0-rc.26` (`sovereign-ripper` remains pinned at `1.0.0-rc.20`).

---

## [v1.0.0-rc.25] - 2027-01-02

Fixes premature timeouts on large multi-GB GGUF model downloads by removing the 30-minute absolute `http.Client.Timeout` wall-clock cap, adding a 2-minute inactivity stall watchdog, and automatically resuming interrupted downloads via HTTP `Range`.

### Fixed
- **Large model download timeout (`internal/ai/models.go`, `internal/ai/model_downloader.go`):** Switched the default `ModelManager` HTTP client to `Timeout: 0` with `ResponseHeaderTimeout: 60s` and a `30s` pre-flight probe timeout while keeping dial-time SSRF protection (`netutil.NewSafeHTTPClient` with `Proxy = nil`).
- **Stall detection & auto-resume (`internal/ai/model_downloader.go`):** Added a 2-minute inactivity watchdog timer that resets as bytes stream in, plus bounded automatic retries (`5` consecutive / `20` total, exponential backoff `2s` → `15s`) resuming from `<filename>.downloading` via HTTP `Range` when servers support partial content.

### Changed
- Aligned appliance version metadata to `v1.0.0-rc.25` (`sovereign-ripper` remains pinned at `1.0.0-rc.20`).

---

## [v1.0.0-rc.24] - 2027-01-02

Prevents stacked kernel `D`-state `du` processes during DVD rips over slow/stalled CIFS shares and adds `init: true` (`tini`) PID 1 signal forwarding/reaping to `sovereign-daemon` and `sovereign-ripper`.

### Fixed
- **Non-overlapping DVD rip progress polling (`internal/optical/container_driver.go`):** Polls every 15 s (was 5 s) wrapped with `flock -n` + `timeout 8` inside the container, stops polling after 2 consecutive timeouts (circuit breaker), and avoids blocking rip completion if a probe hangs on CIFS.
- **Zombie PID 1 prevention (`docker-compose.yml`):** Added `init: true` to `sovereign-daemon` and `sovereign-ripper` so Docker cleanly forwards signals and reaps child processes during upgrades.

### Changed
- Aligned appliance version metadata to `v1.0.0-rc.24` (`sovereign-ripper` remains pinned at `1.0.0-rc.20`).

---

## [v1.0.0-rc.23] - 2027-01-02

Clean public GitHub repository export, removed promotional `/hardware` and `/landing` routes (moved to GitHub Wiki), calm startup/inactive dashboard statuses, honest media/Paperless descriptors, llama.cpp Safe Stub explanation, mounted-volumes storage table, live GPU inventory with update-proof workload overrides, and richer System & Hardware settings.

### Added
- **System & Hardware API (`GET /api/v1/system/hardware`):** Exposes daemon version, OS/arch, CPU cores, total RAM, optical drives, discovered GPUs (vendor, PCI address, VRAM, accel backend, role), and effective workload assignments.
- **Mounted Volumes view (`StorageSettingsTab`):** Lists `/`, `/data`, and active network/local mounts under `/data` from `/proc/mounts` with source/share, filesystem badge, and capacity (skipping `statfs` on degraded network shares).
- **Update-proof GPU workload overrides (`HardwareSharingTab`, `JellyfinProvisioner`, `LlamaProvisioner`):** Allows pinning Jellyfin, `llama.cpp`, and overnight transcoding to specific GPUs via SQLite settings (`gpu_jellyfin_device`, `gpu_llama_device`, `gpu_transcode_device`) without touching upstream images, falling back automatically to PCI-topology detection if a device disappears.
- **Clean public GitHub export (`scripts/export-public.sh`):** Keeps internal development documentation on internal `origin` while publishing a clean, user-facing tree to `github`.

### Fixed
- **Dashboard startup & inactive statuses (`StatusBadge`, `ServiceCard`, `page.tsx`):** Shows calm neutral `■ Inactive` / `Not installed` badges instead of bright red `Stopped / Error (Inactive)`, and holds cards in `starting` until `/api/v1/services` responds.
- **Truthful dashboard descriptors (`page.tsx`, 4-locale i18n):** Removed hardcoded `"124 Movies"` metric and stopped displaying `"Mailbox Connected"` when Paperless-ngx is inactive or not installed.
- **`llama.cpp` Safe Stub explanation (`supervisor.go`, `ServicesSettingsTab`):** Surfaces clear guidance and a direct link to **AI Backend & Models** when no `.gguf` model is installed yet.
- **Installed Version display (`SystemSettingsTab`):** Renders the running Sovereign version alongside OS/arch, CPU, RAM, GPU mode, detected GPUs, and optical drive status.
- **Test isolation (`handlers_storage_test.go`):** Isolated `TestServer_StoragePersistenceRestorationOnRestart` from the host Docker socket.

### Changed
- Removed promotional `/hardware` and `/landing` routes from the appliance web UI (documentation now lives on the [GitHub Wiki](https://github.com/j333c/sovereign/wiki)).
- Aligned appliance version metadata to `v1.0.0-rc.23` (`sovereign-ripper` remains pinned at `1.0.0-rc.20`).

---

## [v1.0.0-rc.22] - 2027-01-02

Generic sysfs iGPU/dGPU PCI-topology classification, smooth live DVD rip progress, empty-tray CD guard, cleaner appliance navigation (moving promotional Hardware/Showcase links out to GitHub Wiki), and Wiki page drafts.

### Added
- **GitHub Wiki page drafts (`docs/wiki/`):** Added `Home.md`, `Hardware-Tiers.md`, and `Showcase.md` ready for publication to `https://github.com/j333c/sovereign/wiki`.

### Fixed
- **Generic dual-GPU detection (`internal/supervisor/jellyfin.go`, `internal/supervisor/llama.go`):** Discovers `/sys/class/drm/renderD*` nodes inside containers and classifies iGPU vs. dGPU generically by PCIe hop depth, VRAM, and `boot_vga` regardless of `renderD128`/`renderD129` numbering order. Pins Jellyfin to the iGPU (`VAAPI`/`QSV`) and Llama/overnight transcoding to the dGPU.
- **Smooth live DVD rip progress (`internal/optical/container_driver.go`):** Polls staged folder size every 5 s against `disc.SizeBytes` during `dvdbackup` (`5%`–`92%`, then `100%` after `ffmpeg` remux).
- **Empty-tray `"Audio CD"` false positive (`internal/optical/container_driver.go`):** Verifies actual disc presence via `blockdev --getsize64` before classifying failed `blkid` probes with placeholder USB sysfs size as `cdda_sr0`.

### Changed
- Removed promotional `/hardware` and `/landing` links from `AppHeader`, `guides`, and `SystemSettingsTab` (now linking hardware sizing docs to the GitHub Wiki).
- Aligned appliance version metadata to `v1.0.0-rc.22` (`sovereign-ripper` remains pinned at `1.0.0-rc.20`).

---

## [v1.0.0-rc.21] - 2027-01-01

Sysfs-based host optical device detection inside `sovereign-daemon` and automatic `sovereign-ripper` container recreation to attach `/dev/sr*` and `/dev/sg*`.

### Fixed
- **Optical device discovery inside container (`internal/supervisor/ripper.go`):** `detectOpticalDevices` now scans `/sys/class/block/sr*` and `/sys/class/scsi_generic/sg*` (in addition to `/dev`) because Docker exposes `/sys` inside `sovereign-daemon` even when host `/dev` is not mounted.
- **Auto-attach missing devices on boot (`internal/supervisor/docker.go`, `internal/supervisor/supervisor.go`):** Decodes `HostConfig.Devices` during container inspection and automatically recreates running `sovereign-ripper` if detected host optical devices are not yet attached (keeps `sovereign-ripper:1.0.0-rc.20` so no image rebuild is needed).

### Changed
- Aligned appliance version metadata to `v1.0.0-rc.21`.

---

## [v1.0.0-rc.20] - 2027-01-01

Detached background local image builds for `sovereign-ripper`, automatic 3-second polling while services start, and inline progress bar in Settings.

### Fixed
- **Async `sovereign-ripper` image build (`cmd/sovereign-daemon/handlers_services.go`):** Runs unbuilt `sovereign-ripper` Docker builds on the server's tracked background context (15 min timeout) and returns HTTP `202 Accepted` (`status: "starting"`), preventing browser refreshes or proxy timeouts from canceling the build with `context canceled`.
- **Settings service progress UX (`web/src/app/settings/page.tsx`, `web/src/components/settings/ServicesSettingsTab.tsx`):** Polls service state every 3 s while any service is `starting` and renders an animated inline progress bar during image builds/pulls.

### Changed
- Aligned version metadata to `v1.0.0-rc.20`.

---

## [v1.0.0-rc.19] - 2027-01-01

One-click local build for the optional `sovereign-ripper` add-on, Debian/glibc base for BYO `libdvdcss` compatibility, end-to-end containerized DVD ripping & lossless MKV remuxing, and a live Disc Ripper dashboard card.

### Added
- **On-demand `sovereign-ripper` local build (`DockerEngine.BuildImage`, `ServiceManager.ActivateService`):** Clicking **Install & Start** on **Disc Ripper** now builds the image directly from `/opt/sovereign/Dockerfile.ripper` via the Docker Engine API with live SSE progress (and surfaces a clear `Add-on Build Failed` message on errors instead of a generic internet/pull error).
- **Containerized optical ripping pipeline (`internal/optical/container_driver.go`, `DockerEngine.ExecInContainer`):** Delegates `/dev/sr0` probing, BYO `libdvdcss` detection, tray eject, `dvdbackup`, and lossless `ffmpeg` MKV remuxing into `/data/media/movies/<label>.mkv` inside the isolated `sovereign-ripper` container.
- **Dashboard Disc Ripper card (`web/src/components/OpticalCard.tsx`, `web/src/app/page.tsx`):** Shows drive readiness, optional local CSS library status (`byo_lib_active`), disc detection, live rip progress bar, and an **Eject** / **Manage Services** button (full EN/DE/ES/FR parity).

### Changed
- **Debian/glibc ripper image (`Dockerfile.ripper`):** Switched from Alpine/musl to pinned `debian:12.12-slim` (glibc) and added `dvdbackup` so a locally supplied Debian `libdvdcss.so.2` in `/data/state/services/ripper/lib/` loads cleanly. Still zero `libdvdcss` bundled in the repository.
- Allowed pinned Debian point-release `-slim` tags (`debian:<MAJOR>.<MINOR>-slim`) in `scripts/audit-spoke-tags.sh`.
- Aligned version metadata to `v1.0.0-rc.19`.

---

## [v1.0.0-rc.18] - 2027-01-01

Navidrome `/music/` subpath routing fix with automatic container env recreation, wider NAS probe timeout, UDF DVD classification/progress fixes, and the optional `sovereign-ripper` add-on spoke (zero `libdvdcss` bundled).

### Added
- **Optional `sovereign-ripper` add-on spoke (`Dockerfile.ripper`, `internal/supervisor/ripper.go`, `docker-compose.yml`):** Profile-gated (`--profile optical`) isolated container with `ffmpeg`, `lsdvd`, `libdvdread`, `blkid`, and `eject`, dynamic host `/dev/sr*` + `/dev/sg*` passthrough only when attached, and a read-only BYO library mount hook (`/data/state/services/ripper/lib:/opt/ripper/lib:ro`). No CSS decryption libraries are bundled in the repository.
- **Disc Ripper row in `Settings → Services` (`ServicesSettingsTab.tsx`, `service-status.ts`, EN/DE/ES/FR i18n):** Manage start, restart, auto-start, and deactivation for the optional add-on.
- **Legal review note in `_bmad-output/initiative-sovereign/deferred-work.md`:** Records deferred jurisdictional review before ever bundling optional CSS decryption libraries.

### Fixed
- **Navidrome `/music/` → `/app` redirect (`internal/supervisor/audio.go`, `internal/ingress/caddy.go`, `internal/supervisor/docker.go`):** Configured `ND_BASEURL=/music`, preserved the `/music` prefix in Caddy, and added automatic container recreation when required routing env keys (`ND_BASEURL`) drift during upgrade reconciliation.
- **UDF DVD classification & progress reporting (`internal/optical/driver.go`):** Plain UDF DVDs now classify as `DiscTypeDVD` instead of `DiscTypeBluray` (explicit BD/AACS markers or >10 GiB discs classify as Blu-ray), and `disc.SizeBytes` is read from sysfs for accurate rip progress percentages.
- **NAS probe flapping (`internal/storage/nas.go`):** Raised `CheckAccessibility` TCP dial and stat wait timeouts from `2s` to `4s` to reduce transient degraded transitions during heavy streaming/pulls.

### Changed
- Recorded verified `v1.0.0-rc.17` playback, auto-start persistence, and pull/service-control checks (and deferred final destructive/physical checks) in `docs/real-machine-smoke-checklist.md`.
- Included `Dockerfile.ripper` and `ImageRipper` in `scripts/audit-spoke-tags.sh`.
- Aligned version metadata to `v1.0.0-rc.18`.

---

## [v1.0.0-rc.17] - 2027-01-01

Automatic stale NAS mount recovery with container refresh, startup service reconciliation with persisted auto-start, and visible install/start controls across the dashboard and Settings.

### Added
- **Service auto-start persistence & API (`PUT /api/v1/services/{id}/autostart`):** Persists per-service `service_autostart:<id>` preferences in SQLite `settings`, exposes `auto_start` in `ServiceStatus` / `api/openapi.yaml`, and supports bundle aliases (`audio`, `ai`).
- **Startup service reconciliation (`ReconcileServices`):** Adopts already-running Docker containers (such as Jellyfin) immediately on daemon startup, refreshes `image_downloaded` flags, auto-starts enabled services, and syncs Caddy routes automatically after boot.
- **Dashboard & Settings install/start controls:** Keeps all 4 service cards visible on the dashboard with a **Manage Services** link, turns inactive/stopped/error card buttons into active **Install & Start** / **Start** buttons, and adds **Installed / Not installed** badges, **Auto-start** toggle switches, **Install & Start** / **Start** / **Restart** buttons, and inline progress notices in `Settings → Services` (full EN/DE/ES/FR parity).

### Fixed
- **Stale NAS mount healing on startup & remount (`internal/storage/storage.go`, `internal/storage/nas.go`):** `RestoreNASMount` now probes existing network mounts via `CheckAccessibility` and cleanly unmounts (including stacked mounts) and remounts when stale. Added `SetOnMountChanged` + `RestartServicesUsingMount` so running containers bind-mounting under the remounted share (e.g., Jellyfin) automatically restart to see the fresh superblock.

### Changed
- Marked NAS credentials & mount verification passed on `v1.0.0-rc.16` in `docs/real-machine-smoke-checklist.md`.
- Aligned version metadata to `v1.0.0-rc.17`.

---

## [v1.0.0-rc.16] - 2027-01-01

NAS stale-session recovery, `CheckAccessibility` OS-thread leak fix, and debounced degraded-mount logging.

### Fixed
- **NAS stale-session thread leak & remount (`internal/storage/nas.go`):** Guarded `CheckAccessibility`'s `os.Stat` probe with `statInFlight` so stale CIFS/NFS shares never spawn unbounded blocked OS threads. Lazy-unmounts existing network mounts before re-mounting cleanly, uses `fsutil.MkdirAllSafe` for target directories, raises `TestConnection`/`ListShares` dial timeouts from `3s` to `5s`, and defaults SMB mounts to `soft,echo_interval=15`.
- **Debounced NAS probe logging (`internal/storage/probe.go`):** Logs degraded transitions once (plus an info log on reconnect) instead of repeating every 5 seconds.

### Changed
- Recorded verified Part B items (upgrade, second LAN device, Jellyfin wizard) in `docs/real-machine-smoke-checklist.md`.
- Aligned version metadata to `v1.0.0-rc.16`.

---

## [v1.0.0-rc.15] - 2027-01-01

Stale-mount-safe spoke activation and updated `v1.0.0-rc.15` verification checklist.

### Fixed
- **Supervisor & spoke provisioner stale-mount safety (`internal/supervisor/{supervisor,jellyfin,audio,paperless,llama}.go`):** Replaced raw `os.MkdirAll` calls during `ActivateService` and spoke provisioning with `fsutil.MkdirAllSafe` so activating Jellyfin, Navidrome, Audiobookshelf, Paperless-ngx, or `llama.cpp` never fails with `mkdir /data/media: file exists` when a CIFS/NFS share is stale.

### Changed
- Updated `docs/real-machine-smoke-checklist.md` to `v1.0.0-rc.15`, marking live host checks verified on `v1.0.0-rc.14` and adding the stale-mount spoke activation check.
- Aligned version metadata to `v1.0.0-rc.15`.

---

## [v1.0.0-rc.14] - 2027-01-01

Centralized stale-mount-safe startup directory initialization across all daemon subsystems and split Automated vs. HITL verification checklist.

### Fixed
- **Centralized stale-mount-safe `MkdirAllSafe` (`internal/fsutil/fsutil.go`, `internal/storage/`, `internal/enrichment/`, `internal/optical/`, `internal/documents/`):** Added shared `IsNetworkMount`, `IsUnderNetworkMount`, and `MkdirAllSafe` helpers inspecting `/proc/mounts` without blocking I/O and updated all 6 startup constructors (`EnsureDataLayout`, `EnsureDropzoneDirectories`, `NewEnrichmentEngine`, `NewOpticalRipper`, `documents.NewPoller`, `documents.NewIngestEngine`) so a stale CIFS/NFS share never blocks daemon boot or leaves the UI stuck on `/boot`.

### Changed
- Rewrote `docs/real-machine-smoke-checklist.md` tailored to the active test host (`debjens`) and separated Automated/Agent-Verified checks from Human-in-the-Loop (HITL) checks.
- Aligned version metadata to `v1.0.0-rc.14`.

---

## [v1.0.0-rc.13] - 2027-01-01

Stale network mount startup resilience and updated `v1.0.0-rc.13` real-machine HITL smoke checklist.

### Fixed
- **Stale NAS mount boot resilience (`internal/storage/storage.go`, `internal/storage/dropzone.go`):** `EnsureDataLayout` and `EnsureDropzoneDirectories` now inspect `/proc/mounts` (`isNetworkMountActive` / `isUnderNetworkMount`) without touching the remote filesystem and skip `os.MkdirAll` on active or stale CIFS/NFS mount points. Prevents `mkdir /data/media: file exists` crash-loops and stuck `/boot` recovery screens when a mounted NAS sleeps or drops offline.

### Changed
- Rewrote `docs/real-machine-smoke-checklist.md` for `v1.0.0-rc.13` covering `sovereign-mdns.service`, fallback IP, NAS subfolder/mount-target presets, `:rshared`/`:rslave` propagation, stale-mount resilience, pull progress UI, Jellyfin `/media/web/` + `network.xml`, and clean uninstall.
- Aligned version metadata to `v1.0.0-rc.13`.

---

## [v1.0.0-rc.12] - 2027-01-01

Conflict-free Avahi mDNS alias service and Jellyfin reverse-proxy `network.xml` provisioning.

### Fixed
- **Avahi mDNS alias (`install.sh`):** Replaced the `/etc/avahi/hosts` entry (which collided with the host's reverse PTR record) with a managed `sovereign-mdns.service` systemd unit running `avahi-publish-address -R -f sovereign.local <host_ip>`. Legacy `/etc/avahi/hosts` entries are cleaned up on upgrade and uninstall.
- **Jellyfin reverse-proxy `network.xml` (`internal/supervisor/jellyfin.go`):** Provisioned `/config/config/network.xml` with RFC1918 `LocalNetworkSubnets`, Docker-bridge `KnownProxies`, `EnableUPnP: false`, and `EnableRemoteAccess: false` so LAN requests through Caddy are recognized as local.

### Changed
- Aligned version metadata to `v1.0.0-rc.12`.

---

## [v1.0.0-rc.11] - 2027-01-01

Direct `/media/web/` Jellyfin redirect, Avahi daemon restart fix, and shared NAS mount propagation with startup auto-remount.

### Fixed
- **Jellyfin `/media/web/` redirect (`internal/ingress/caddy.go`, `web/src/app/page.tsx`):** Redirected `/media` and `/media/` directly to `/media/web/` (HTTP 301) and updated the dashboard Video Streaming link to `/media/web/`, bypassing Jellyfin's relative `302 Location: web/` response that caused aborted browser navigations.
- **Avahi alias restart (`install.sh`):** Changed `systemctl reload avahi-daemon` to `systemctl restart avahi-daemon` in `configure_avahi_alias` and `remove_avahi_alias` so `/etc/avahi/hosts` updates take effect immediately.
- **NAS mount propagation & auto-remount (`docker-compose.yml`, `internal/supervisor/docker.go`, `internal/storage/storage.go`, `cmd/sovereign-daemon/server.go`):** Mounted `${SOVEREIGN_DATA_DIR:-/data}:/data:rshared` on `sovereign-daemon`, added `:rslave` bind propagation on spoke `/media` mounts so mounted shares are visible inside Jellyfin/Navidrome/Audiobookshelf, and added `RestoreNASMount` during daemon startup to automatically remount persisted NAS shares.

### Changed
- Aligned version metadata to `v1.0.0-rc.11`.

---

## [v1.0.0-rc.10] - 2027-01-01

Subpath trailing-slash redirects, Jellyfin config layout fix, image pull progress UI, and Avahi `sovereign.local` host alias.

### Added
- **Image pull progress UI (`web/src/lib/useTelemetry.ts`, `web/src/app/page.tsx`, `web/src/components/ServiceCard.tsx`):** Subscribed to `service.pull_progress` SSE events and added a localized `"may take a few minutes"` notice with an accessible progress bar (`role="progressbar"`) across all 4 locales (`en`, `de`, `es`, `fr`).
- **Avahi host alias (`install.sh`):** Added `configure_avahi_alias` / `remove_avahi_alias` to register `<host_ip> sovereign.local` in `/etc/avahi/hosts` when `avahi-daemon` is installed (cleaned up on `--uninstall`), and added the direct IP fallback link to the upgrade banner.

### Fixed
- **Subpath spoke trailing-slash redirects (`internal/ingress/caddy.go`, `web/src/app/page.tsx`):** Added permanent 301 redirects from `/media`, `/music`, `/audiobooks`, `/docs`, and `/chat` to their trailing-slash paths and updated dashboard action links so relative redirects like Jellyfin's `Location: web/` resolve inside `/media/web/`.
- **Jellyfin XML config path (`internal/supervisor/jellyfin.go`):** Aligned generated `system.xml` and `encoding.xml` to `/config/config/` to match the official Jellyfin 12.2 container layout.

### Changed
- Aligned version metadata to `v1.0.0-rc.10`.

---

## [v1.0.0-rc.9] - 2027-01-01

Real-registry spoke image tag fix for Jellyfin and `llama.cpp`, plus sanitized service pull error events.

### Fixed
- **Spoke image tags (`internal/supervisor/supervisor.go`, `internal/supervisor/llama.go`, `api/openapi.yaml`):** Replaced nonexistent tags `jellyfin/jellyfin:12.2.0` (HTTP 404) with immutable multi-arch `jellyfin/jellyfin:12.2.20261005-225228` and `ghcr.io/ggml-org/llama.cpp:b11647` (HTTP 404) with multi-arch `ghcr.io/ggml-org/llama.cpp:server-b13880`. All remaining spoke, gateway, and Redis image tags verified HTTP 200 against Docker Hub / GHCR.
- **Sanitized pull error events (`internal/supervisor/supervisor.go`):** Replaced raw `fmt.Sprintf` Docker pull JSON and provisioning error details in `service.error` SSE broadcasts with calm user-facing copy (technical details remain logged server-side).

### Changed
- Aligned version metadata to `v1.0.0-rc.9`.

---

## [v1.0.0-rc.8] - 2027-01-01

Daemon background task lifecycle fix resolving the `v1.0.0-rc.7` CI and Release Pipeline failures.

### Fixed
- **Setup auto-activation goroutine lifecycle (`cmd/sovereign-daemon/server.go`, `cmd/sovereign-daemon/handlers_auth_settings.go`, `internal/supervisor/supervisor.go`):** Tracked the post-setup feature auto-activation goroutine under a server-scoped cancellable context and `sync.WaitGroup` (`startBackgroundTask`), cancelled and awaited during `Server.Close()`, and added an early `ctx.Err()` check in `ServiceManager.ActivateService`. Eliminates `TempDir RemoveAll cleanup: directory not empty` races and ensures clean shutdown of in-flight activations.

### Changed
- Aligned version metadata to `v1.0.0-rc.8`.

---

## [v1.0.0-rc.7] - 2027-01-01

NAS subfolder & mount-target selection plus automatic service activation from Setup Wizard.

### Added
- **Remote share subfolder support (`internal/storage/nas.go`, `api/openapi.yaml`):** Added optional `subfolder` field to `NASConfig`, `NASTestRequest`, `NASMountRequest`, and `StorageNASStatus` with traversal rejection (`..`), SMB verification via `smbclient -c "cd <subfolder>; exit"`, and combined CIFS/NFS mount paths (`//host/share/subfolder` and `host:/export/subfolder`).
- **Mount target & subfolder UI (`/setup` Step 3, `StorageSettingsTab`):** Added remote subfolder input and appliance mount-target selector (`/data/media`, `/data/media/movies`, `/data/media/tv`, `/data/media/music`, `/data/media/audiobooks`, `/data/documents`, `/data/media/staging/discs`) with full 4-locale parity (`en`, `de`, `es`, `fr`).

### Fixed
- **Setup Wizard service auto-activation (`cmd/sovereign-daemon/handlers_auth_settings.go`):** `POST /api/v1/auth/setup` now activates ticked feature services in the background (`video` → `jellyfin`, `audio` → `navidrome`+`audiobookshelf`, `dms` → `paperless`, `ai` → `llama`+`openwebui`).
- **Dashboard inactive service action (`web/src/app/page.tsx`):** Service restart action now calls `activateService` for stopped services and falls back to `activateService` if `restartService` reports inactive.

### Changed
- Aligned version metadata to `v1.0.0-rc.7`.

---

## [v1.0.0-rc.6] - 2027-01-01

Real-machine CIFS/NFS mount capability fix verified on Debian `forky/sid` AppArmor host.

### Fixed
- **Container CIFS/NFS mount permissions (`docker-compose.yml`):** Added `apparmor:unconfined` (under `security_opt`, preserving `no-new-privileges:true` and default `seccomp`) and `DAC_READ_SEARCH` (under `cap_add` alongside `SYS_ADMIN`) exclusively on `sovereign-daemon`. Resolves Debian's `docker-default` AppArmor profile denying `mount()` and `mount.cifs` failing with `Unable to set current process capabilities: Operation not permitted`.
- **Direct IP fallback visibility (`/setup`):** Also displayed `fallback_url` next to the hostname in the Setup Wizard header and inside the Step 2 connected status banner.

### Changed
- Aligned version metadata to `v1.0.0-rc.6`.

---

## [v1.0.0-rc.5] - 2027-01-01

Real-machine browser/UX fixes discovered during `v1.0.0-rc.4` testing.

### Added
- **NAS share discovery (`POST /api/v1/storage/nas/shares`):** Added SMB (`smbclient -L -g`) and NFS (`showmount -e`) share/export browsing endpoint, OpenAPI 3.1 contract + regenerated `schema.d.ts`, and a **Browse Shares** button with clickable share picker pills in `/setup` (Step 3) and `StorageSettingsTab` across `en`, `de`, `es`, and `fr`.
- **Direct LAN IP fallback:** Persisted `SOVEREIGN_HOST_IP` in `install.sh` / `sovereign.service` / `docker-compose.yml`, fed it into `MDNSConfig.IPs`, returned `ips` + `fallback_url` from `GET /api/v1/system/ingress`, and surfaced fallback URLs in `/setup`, `/settings` (`SystemSettingsTab`), and `/drop` (`smb://<ip>/drop`).

### Fixed
- **Invisible setup buttons until hover (`web/src/app/globals.css`):** Added missing `--action-primary`, `--action-primary-hover`, `--action-primary-fg`, `--action-secondary`, `--action-secondary-hover`, `--action-secondary-fg`, and `--focus-ring` variables to `:root`, and gave `/drop`'s Copy button an always-visible border and background.
- **Real SMB/NFS mounting (`Dockerfile.daemon`, `docker-compose.yml`, `internal/storage/nas.go`):** Installed `cifs-utils`, `samba-client`, and `nfs-utils`, added `cap_add: [SYS_ADMIN]` to `sovereign-daemon` (retaining `no-new-privileges:true`), replaced TCP-only `TestConnection` checks with real SMB auth/share verification (`smbclient -A` with `0600` temp file) and NFS export checks, normalized SMB share paths, and classified auth/share/unreachable/permission/tool errors into calm actionable HTTP responses.

### Changed
- Aligned version metadata to `v1.0.0-rc.5`.

---

## [v1.0.0-rc.4] - 2027-01-01

Real-machine installation fixes discovered during `v1.0.0-rc.3` smoke testing plus green CI static-analysis gates.

### Fixed
- **Persistent `/data` bind mounts (`docker-compose.yml`):** Replaced `./data` relative mounts with `${SOVEREIGN_DATA_DIR:-/data}` across `caddy`, `sovereign-daemon`, and `redis` so `/data/state/update_channel` and `/data/state/sovereign.db` are shared between `install.sh` and containers.
- **Caddy Unix-socket admin API `403` (`caddy/Caddyfile`, `internal/ingress/caddy.go`):** Added `origins localhost 127.0.0.1` on the `unix//run/caddy/admin.sock` admin listener and preserved it in `BuildCaddyConfig` so route sync succeeds without `host not allowed: localhost` retries.
- **Daemon version injection (`docker-compose.yml`, `install.sh`):** Passed `build.args.APP_VERSION` (`${SOVEREIGN_VERSION:-v1.0.0-rc.4}`) from `git describe --tags --always` during install and upgrade so `/api/v1/health` reports the installed tag instead of `0.1.0`.
- **Systemd service state (`install.sh`):** Added `Environment="SOVEREIGN_DATA_DIR=${DATA_DIR}"` in `configure_systemd()`, refreshed the unit during `--upgrade`, and called `systemctl start sovereign.service` after install and upgrade so the unit reports `active`.
- **CI static analysis:** Resolved `shellcheck` findings (`SC1102`, `SC2034`, `SC2059`, `SC2028`), scoped CI `shellcheck` to `-S warning`, and ignored `hadolint` `DL3018` for Alpine security packages (`ca-certificates`, `tzdata`, `git`).

### Changed
- Aligned version metadata to `v1.0.0-rc.4`.

---

## [v1.0.0-rc.3] - 2027-01-01

Epic 11 hardening and release-readiness candidate ahead of `v1.0.0` stable.

### Added
- OpenAPI 3.1 `components.securitySchemes` (`SessionCookie` and `BearerAuth`), `GET /api/v1/events`, `"documents"` drop category enum, `AISettings` `preset` field, strict `/api/v1/settings` allowlist schema, and `401`/`403`/`503` coverage across all 45 protected routes (`schema.d.ts` regenerated cleanly).
- Real-machine smoke verification checklist in `docs/real-machine-smoke-checklist.md` for `v1.0.0-rc.3` validation.
- Static-analysis CI gates (`go test -race -count=1 ./...`, `govulncheck`, `shellcheck`, `hadolint`, `docker compose config -q`) and strict Dockerfile + Compose base-image tag auditing in `scripts/audit-spoke-tags.sh`.
- `internal/netutil` dial-time SSRF guards across model downloads, enrichment clients (blocking loopback, link-local, RFC1918, `0.0.0.0/8`, multicast, and cloud metadata including redirects), and webhooks (blocking loopback/link-local/`0.0.0.0/8`/metadata while allowing home-LAN RFC1918 targets).

### Changed
- Converted `AppVersion` to link-time overridable `var` injected via `-X 'main.AppVersion=${TAG}'` in `.github/workflows/release.yml` and `Dockerfile.daemon`.
- Pinned `Dockerfile.daemon` (`golang:1.27.2-alpine3.24`, `alpine:3.20.10`), `web/Dockerfile` (`node:24.24.0-alpine3.25`), `tests/installer_test.sh`, and all GitHub Actions `uses:` steps to explicit versions/commit SHAs; aligned Node on `24` and Go on `1.27.2`.
- Consolidated remaining `syscall.Statfs` and atomic file writes into `internal/fsutil`; added `no-new-privileges:true` to spawned spoke containers.
- Refreshed `AGENTS.md` for BMad v7 `initiative-sovereign` paths and `-race` verification; reconciled `deferred-work.md`, `README.md` thresholds, `SECURITY.md` reporting/support policy, and `LICENSES.md` / `docs/licenses/README.md` attributions (including Redis and full MIT notices).
- Aligned default/package/compose/client version metadata to `v1.0.0-rc.3`.

### Fixed
- Web client UX fixes (Story 11.1): AI rollback service ID (`llama`), AI slider `onKeyUp` guard, `/guides#<topic>` and `/settings?tab=` deep links, `/settings` auth gate and post-login refresh, `DestructiveModal` error clearing / exact token forwarding / `/setup` redirect / preview toast, SSE `healthy -> stopped` transition, SSR hydration consistency, `/drop` unique upload IDs and reason-specific HTTP `422` copy, dynamic HTTP `507` storage byte-count warnings, `generationPreset` persistence, `StorageSettingsTab` NFS selector, and live `ServicesSettingsTab`/`SystemSettingsTab` metadata.
- Localized `POST /api/v1/system/factory-reset` confirmation validation accepting all 11 localized tokens (`RESET`, `LÖSCHEN`, `ELIMINAR`, `SUPPRIMER`, etc.) with NFC normalization and header/query fallbacks.
- Release/installer pipeline fixes (Story 11.2): removed `verify-remotes.sh` offline local-ref fallbacks and double-zero `TAG_COUNT`, anchored `extract-changelog.py` heading matching to single-line `[ \t]*` with SemVer `--fallback-git` sorting and caller-repo default lookup, passed `-f "$TARGET_REPO/CHANGELOG.md"` in `publish-release.sh`, passed `-u` in `audit-spoke-tags.yml`, and fixed `install.sh` offline IP fallback, `-s --` usage text, `--upgrade` channel validation, and dynamic systemd paths.
- Eliminated fabricated hardware/AI telemetry constants, production `NewMockRuntimeEngine()` fallback, hardcoded NAS test triggers, raw `err.Error()` / `fmt.Sprintf("...%v", err)` HTTP JSON error leaks, and remaining hardcoded English UI/error fallback strings across `en`, `de`, `es`, and `fr`.

### Security
- Hardened `.github/workflows/release.yml` against script injection (binding `${{ ... }}` via `env:`), scoped `contents: write` strictly to `publish-github-release`, added `fetch-depth: 0` and `ref:` across all 3 jobs, and added `go vet` / `npm --prefix web run build` / `verify_remotes_test.sh`.
- Disabled proxy bypass (`transport.Proxy = nil`) and blocked `0.0.0.0/8` in `internal/netutil/ssrf.go`; failed fast on `ErrSSRFBlocked` in `StartDownload`; gated MusicBrainz/CoverArtArchive/artwork behind explicit opt-in and defaulted Jellyfin UPnP/RemoteAccess to `false`.
- Removed placeholder PGP fingerprint from `SECURITY.md`.

---

## [v1.0.0-rc.2] - 2026-11-10

### Added
- Official GitHub Actions release pipeline (`.github/workflows/release.yml`) cross-compiling static Go supervisor daemon binaries for `linux/amd64` and `linux/arm64`.
- Automated generation and publication of `SHA256SUMS.txt` with release assets on GitHub Releases.
- Continuous Integration workflow (`.github/workflows/ci.yml`) for pull requests and branch builds.
- Upstream Spoke Dependency Governance daily CI audit (`.github/workflows/audit-spoke-tags.yml`).

### Fixed
- Test suite runner isolation in `tests/publish_release_test.sh` to correctly detect dirty repository states in clean cloud CI environments via `SOVEREIGN_DIR`.
- Network independence in `tests/verify_remotes_test.sh` by replacing external remote URLs with local bare git fixtures, eliminating offline/air-gapped CI test failures.

---

## [v1.0.0-rc.1] - 2026-11-10

Initial Preview Release Candidate of the Sovereign Home Server Appliance Monorepo, completing Epics 1 through 10.

### Added
- **Turnkey Linux Host Installer & Host Provisioning Engine (Epic 9)**
  - One-line host provisioner (`install.sh` / `scripts/install.sh`) supporting Debian, Ubuntu, Fedora, and Arch Linux.
  - Multi-channel install flags (`--channel stable|security-only|preview`, defaulting to `stable`).
  - Automated Docker CE substrate installation, `/data` directory tree provisioning, and systemd service registration.
  - Unattended upgrade maintenance pipeline and safe uninstaller (`--uninstall`, `--purge`).
  - Automated SELinux context configuration for Red Hat / Fedora distributions.

- **Multi-Channel Release Distribution & Update Discovery Engine (Epic 10)**
  - Three distinct update channels (`Stable`, `Security-only`, and `Preview`).
  - Git-native update discovery engine polling `origin` over Smart HTTP (`git ls-remote --tags --refs origin`) throttled to at most once per hour.
  - SemVer 2.0.0 comparator enforcing monotonic upgrade floors, with "Graduating to Stable" holding pattern for preview appliances.
  - Amber `DestructiveModal` requiring localized confirmation token entry (`PREVIEW`, `VORSCHAU`, `PRELIMINAR`, `APERÇU`) for preview channel activation.
  - Morning dashboard banner notifying operators of unattended overnight update outcomes.
  - OCI spoke container image tagging governance enforcing explicit SemVer (`MAJOR.MINOR.PATCH`) or build numbers (`^b[0-9]{4,}$` for `llama.cpp`).
  - Dual-remote release publishing script (`scripts/publish-release.sh`) and parity verifier (`scripts/verify-remotes.sh`).

- **Operational Hardening & Resilience Safety Net (Epic 8)**
  - Database write-ahead log (WAL) checkpointing before snapshot restoration and rollback circuit breaker (max 3 restarts).
  - Pre-flight storage capacity guards on dropzone uploads and AI model downloads (+5 GB safety reserve).
  - Peripheral disconnect error recovery for optical disc drives and custom TLS certificate support for IMAP connections.
  - Critical-path fault injection test suite and persistent retry alert queue.

- **Appliance Foundation, Setup Wizard & Power Resilience (Epic 1)**
  - Go supervisor daemon architecture (`cmd/sovereign-daemon` and `internal/`) with SQLite WAL durability and zero CGO dependencies.
  - Dedicated Caddy ingress gateway handling ports `:8096`, `:8000`, `:3001`, `:4533`, `:13378` and subpaths (`/media`, `/docs`, `/chat`, `/music`, `/audiobooks`).
  - Local network discovery via mDNS / Zeroconf (`http://sovereign.local`).
  - 5-step guided first-run setup wizard (`/setup`) with animated transitions and RBAC password creation.
  - Post-power outage boot diagnostics screen (`/boot`) running filesystem integrity checks within 15 seconds.
  - Central administration dashboard (`/`) streaming real-time system telemetry via Server-Sent Events (SSE).

- **In-House Media Streaming & Staged Ingestion Dropzone (Epic 2)**
  - On-demand container lifecycle engine pulling official upstream OCI images strictly when features are enabled.
  - Standalone media dropzone (`/drop` and `\\sovereign\drop`) with atomic staging and category inspection.
  - Pre-configured Jellyfin video streaming with hardware transcoding fallback (Intel QuickSync, Nvidia NVENC, VAAPI).
  - Music and party playlists with Subsonic API via Navidrome, and audiobooks with multi-device sync via Audiobookshelf.

- **Physical Disc Automation & Off-Peak Transcoding Queue (Epic 3)**
  - Optical drive detection with automated CD, DVD, and Blu-ray disc ripping.
  - Automated media metadata and artwork enrichment via TMDb, IMDb, and MusicBrainz.
  - Scheduled off-peak video transcoding queue (01:00–07:00) with mobile offline profile generation.

- **Private Document Archiving & Smart Home Alert Bridge (Epic 4)**
  - Centralized document management and OCR indexing via Paperless-ngx.
  - Multi-channel document ingestion via mobile companion scanner and automated IMAP email attachment polling.
  - Deterministic regex and AI deadline extraction for contracts, warranties, and obligations.
  - Home Assistant (webhook/MQTT) and SMTP email alert dispatcher.

- **Local AI Knowledge & Turnkey Inference Platform (Epic 5)**
  - Managed `llama.cpp` inference engine backend with GGUF model administration in Settings.
  - Single-Source-of-Truth RAG querying Paperless-ngx directly via SQLite FTS5 without external vector database bloat.
  - Context Window Headroom Truncator reserving a 512-token response buffer.
  - Local browser chat interface via Open WebUI operating 100% offline.
  - Smart Hardware Sharing & dynamic GPU arbitration with Day AI Priority (07:00–01:00) and Night Batch Window (01:00–07:00).

- **Appliance Resilience, Safe Updates & System Administration (Epic 6)**
  - Declarative Compose v2 revisioning (`/data/state/compose/rev-:rev.yaml`) with pre-upgrade atomic database snapshots.
  - 180-second automated health verification with watchdog dampening and automatic rollback.
  - One-click manual rollback in Admin UI with version comparison diffs.
  - Full 4-language internationalization (English, German, Spanish, French) across all interfaces, errors, and reassurance dialogs.

- **Ecosystem Governance & Hardware Guidance (Epic 7)**
  - Turnkey hardware specifications across three tiers (Light Tier, Media Tier, AI & Power Tier).
  - Hardware calculator UI baseline fallback.
  - Public marketing site and open-source governance documentation with BMad Method attribution.
