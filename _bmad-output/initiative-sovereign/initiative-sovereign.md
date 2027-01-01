---
type: initiative
title: "Sovereign Self-Hosted Home Appliance"
sources:
  - _bmad-output/initiative-sovereign/prd-sovereign-2026-10-15/prd-sovereign-2026-10-15.md
companions:
  - _bmad-output/initiative-sovereign/architecture-sovereign-2026-10-15/architecture-sovereign-2026-10-15.md
  - _bmad-output/initiative-sovereign/ux-sovereign-2026-10-15/DESIGN.md
  - _bmad-output/initiative-sovereign/ux-sovereign-2026-10-15/EXPERIENCE.md
status: in-progress
risk: medium
---

# Sovereign Self-Hosted Home Appliance

## Description

Sovereign transforms standard consumer Linux hardware into a private, self-hosted, appliance-grade home server with zero external telemetry, an air-gapped AI network, atomic crash resilience, and turnkey setup/updates. Epics 1–10 were delivered in BMad v6 and migrated here intact; Epic 11 tracks post-review hardening toward `v1.0.0`.

## Outcome

Household administrators deploy and operate local media, document archival, and air-gapped AI services safely from a single browser dashboard without cloud lock-in or manual Docker administration.

## Requirements

- **FR1:** Epic 1 - First-Run Setup Wizard (mDNS discovery, storage setup/NAS mount, admin email, feature checkboxes)
- **FR2:** Epic 2 - Feature Activation & Container Lifecycle (On-demand container downloads strictly from official upstream repos, memory limits, volume preservation)
- **FR3:** Epic 6 - Automated Maintenance & Rollback Engine (Scheduled 3:00 AM updates, pre-update SQLite/compose snapshots, 180s healthcheck verification, one-click manual rollback)
- **FR4:** Epic 1 - Power-Loss Resilience & Boot Diagnostics (SQLite WAL mode, <15s kernel-to-dashboard boot, post-crash `/boot` diagnostics)
- **FR5:** Epic 1 - Storage Mount Management (Internal SATA/NVMe pool formatting/mounting, external NFS/SMB NAS shares with graceful disconnection status)
- **FR6:** Epic 2 - Media Landing Zone Drop (SMB network share `\\sovereign\drop` + web drag-and-drop, category subfolders, staged atomic ingestion, library refresh trigger)
- **FR7:** Epic 3 - Optical Disc Automated Ingestion (10s optical drive polling, automated disc rip staging, `KEYDB.cfg` Blu-ray decryption support, TMDb/IMDb/MusicBrainz metadata query, auto-eject)
- **FR8:** Epic 3 - Scheduled Transcoding Queue (Off-peak 01:00–07:00 batch queue, standardized H.264/H.265 MP4 direct-play pre-encoding, 720p/1080p iPad mobile offline profiles)
- **FR9:** Epic 2 - In-House Video Streaming (Pre-configured Jellyfin container, direct play primary path, hardware acceleration fallback QuickSync/NVENC/VAAPI, DLNA discovery)
- **FR10:** Epic 2 - Audio Streaming, Party Playlists & Audiobooks (Dual container architecture: Navidrome for music/party playlists with Subsonic API, Audiobookshelf for audiobooks/podcasts with multi-device sync)
- **FR11:** Epic 4 - Centralized Document Management (Integrated Paperless-ngx container, concurrency-capped OCR workers `max(1, physical_cores/2)` at `nice -n 10`, full-text search indexing, standard filesystem storage)
- **FR12:** Epic 4 - Multi-Channel Document Ingestion (Paperless mobile app compatibility, automated IMAP/SSL email polling with credentials to archive PDF attachments)
- **FR13:** Epic 4 - Smart Home & Notification Event Bridge (Deterministic regex date/amount parser + nightly LLM extraction, Home Assistant webhook/MQTT alerts, email digest notifications for impending deadlines)
- **FR14:** Epic 5 - Browser-Based Local AI Chat Interface (Pre-integrated Open WebUI interface, 100% offline chat, persona selection, chat history, localized system prompt)
- **FR15:** Epic 5 - Managed LLM Inference Backend & Turnkey Default Setup (Managed `llama.cpp` container backend, on-demand container and GGUF model download from official upstream sources with SHA-256 validation, FlashAttention enabled, `-np 2` parallel slots, air-gapped, decoupled `/data/models`, GGUF magic check, safe HTTP 503 stub mode, 5 GB storage reservation guard, intent presets, two-lane request governor, GPU layer offloading slider, context size presets, CPU thread cap on CPU-only hosts, reload/logs controls)
- **FR16:** Epic 5 - Single-Source-of-Truth RAG (Direct Paperless-ngx SQLite FTS5 queries without duplicate vector DB, Context Window Headroom Truncator with 512-token response buffer, document title and page citations)
- **FR17:** Epic 5 - Standardized Shared AI Platform API (Internal OpenAI-compatible `/v1` endpoint from managed LLM backend, automatic endpoint injection into features)
- **FR18:** Epic 5 - Active GPU & VRAM Arbitration & Day/Night Scheduling (Daytime 07:00–01:00 AI priority, nighttime 01:00–07:00 batch transcoding/OCR, admin UI schedule configuration, dynamic idle surrender <= 5 min releasing VRAM, daytime warm-up telemetry `status: warming_up`, split iGPU/dGPU routing)
- **FR19:** Epic 6 - Multi-Language UI & Documentation (English, German, Spanish, French language selector, browser language autodetection, translated guides)
- **FR20:** Epic 7 - Project Marketing Site & GitHub Presence (Marketing landing page, GitHub README with BMad attribution, transparent AI-assistance notice, and open-source license compliance)
- **FR21:** Epic 7 - Minimum Hardware Specification Guidance & Future Hardware Roadmap (Three-tier hardware profiles: Light, Media, AI & Power tiers; architectural hooks for future hardware sales)
- **FR22:** Epic 9 - Turnkey One-Line Linux Host Installer (One-line shell installer, OS pre-flight checks, automated Docker substrate setup, systemd service integration, setup wizard handoff, uninstaller/upgrade routines)
- **FR23:** Epic 10 - Multi-Channel Release Distribution & Update Selection (`Stable`, `Security-only`, and `Preview` streams in Settings UI and `install.sh --channel`, `/data/state/update_channel` bootstrap seeding, monotonic "Graduating to Stable" hold guard, persistent overnight update banner state)
- **FR24:** Epic 10 - Git-Native Update Discovery & Polling Engine (Hourly `git ls-remote --tags --refs origin` polling over Smart HTTP in `/opt/sovereign`, SemVer 2.0.0 numeric `-rc.<N>` precedence, shallow tag fetch for annotated changelog summaries)
- **FR25:** Epic 10 - Preview Forward-Migration Safeguard & Destructive Warning Modal (Amber `DestructiveModal` with localized `"PREVIEW"` confirmation tokens validated on client and backend, secondary amber `"Preview Channel Active"` header pill)
- **FR26:** Epic 10 - Upstream Spoke Dependency Governance & CI Tag Auditing (Pinned SemVer tags for spokes/Caddy and `^b[0-9]{4,}$` build tags for `llama.cpp`, automated daily CI registry audit PRs targeting `release/v<MAJOR>.<MINOR>`, `scripts/publish-release.sh`, dual-remote tag parity verification)

## Constraints

### Non-Functional Requirements
- **NFR1:** Reliability & Power Resilience — Persistent container data and configuration state must survive simulated abrupt power loss with zero database corruption (WAL journaling enforced across all SQLite and PostgreSQL databases); boot routines must automatically perform filesystem checks and clean remounts without manual intervention.
- **NFR2:** Performance & Responsiveness — Admin Interface web dashboard Time-to-Interactive (TTI) must be under 2.0 seconds on local gigabit LAN; cold boot to operational Admin Interface under 60 seconds; Local AI first-token latency for RAG queries under 3.5 seconds on recommended GPU hardware.
- **NFR3:** Security, Sandboxing & Zero Telemetry — All features execute in isolated OCI containers with restricted privileges (read-only root where supported, non-root execution); zero telemetry transmitted externally; inter-container communication routed over dedicated internal bridge networks with minimal external ports exposed to LAN.
- **NFR4:** Observability & Self-Healing — Continuous internal health checks per feature (process status, database responsiveness, API endpoints); automated recovery up to 3 restarts with watchdog dampening before flagging Yellow/Red and dispatching alert emails.

### Architecture Rules
- **AR1:** Greenfield Monorepo Substrate (Epic 1 Story 1) — Scaffold initial monorepo structure separating Go supervisor daemon (`/cmd/sovereign-daemon`, `/internal/...`) and Next.js frontend (`/web` App Router, React 19, Tailwind CSS v4, shadcn/ui) with shared development tooling and Compose v2 execution substrate.
- **AR2:** Decoupled Control Plane Boundary (AD-1) — `sovereign-web` must never mount `/var/run/docker.sock` or invoke host shell processes. All system mutations, telemetry reads, and container operations execute strictly via HTTP REST and SSE to `sovereign-daemon`.
- **AR3:** Declarative Compose v2 & Atomic Rollback Engine (AD-2) — Managed services declared in versioned compose specifications (`/data/state/compose/rev-:rev.yaml`). Pre-upgrade atomic SQLite snapshot (`/data/state/backups/pre-upgrade-:rev.db`). 180s healthcheck verification window with watchdog debouncing (3 consecutive failures over 60s) triggering automatic rollback to previous revision and database restore.
- **AR4:** Dedicated Caddy Gateway Dual-Path Ingress (AD-3) — Dedicated Caddy container handling ingress via dedicated ports (`:8096`, `:8000`, `:3001`, `:4533`, `:13378`) and standard subpaths (`/media`, `/docs`, `/chat`, `/music`, `/audiobooks`) using Caddy `handle_path` and `X-Forwarded-Prefix`. Daemon manages routes and SSL certificates via Caddy Admin API (`http://caddy:2019`).
- **AR5:** Docker Network Segregation & Mediated AI Gateway (AD-4) — Three isolated bridge networks: `sovereign-ingress`, `sovereign-control`, and `sovereign-ai`. Raw `llama-server` never publishes host ports. All `/v1` AI traffic routes through `sovereign-daemon:8080/v1` AI Gateway with request prioritization, 300s dynamic idle surrender, safe HTTP 503 stub, and GGUF header validation.
- **AR6:** Structured `/data` Hierarchy & SQLite WAL Durability (AD-5) — Partitioned storage under single `/data` mount (`/data/media`, `/data/documents`, `/data/models`, `/data/state`, `/data/drop`). SQLite enforces `PRAGMA journal_mode = WAL;` and `PRAGMA synchronous = NORMAL;`.
- **AR7:** Tiered Boot Lifecycle & Post-Crash Diagnostics (AD-6) — Clean shutdown marker in `/data/state/boot_state.json`. If missing, system enters `DiagnosticsMode`, locks UI to `/boot` via `/api/system/boot-status`, runs `PRAGMA integrity_check` on SQLite stores, and only starts Tier 2 app containers after verification passes.
- **AR8:** Staged Dropzone Ingestion Pipeline (AD-7) — Dropzone uploads stream to `/data/drop/incoming/:category/.uploading-:uuid-:filename`. Upon `fsync()`, atomic rename to `:filename`, media signature magic bytes validation, atomic `os.Rename` to `/data/media/:category`, and immediate library refresh webhooks to Jellyfin, Navidrome, or Audiobookshelf.
- **AR9:** OpenAPI 3.1 Contract & SSE Telemetry (AD-8) — All daemon REST endpoints defined in single OpenAPI 3.1 specification. Frontend TypeScript client strictly code-generated. System telemetry (CPU, GPU, thermal, disk, service states) streams via Server-Sent Events (`/api/events`).
- **AR10:** Role-Based Access Control & Session Authentication (AD-9) — Argon2id password hash stored in `sovereign.db`. Public LAN endpoints strictly limited to `/` (dashboard), `/drop` (media upload), and `/boot` (diagnostics). All configuration and mutations require authenticated `HttpOnly`, `SameSite=Strict` session cookie.

## Done when

- All planned epics (Epics 1–11) reach `done` with passing daemon (`go test -race -count=1 ./...`), web (`npm --prefix web test`), script (`make test-scripts`), and tag-audit checks.
- Real-machine verification checklist passes before tagging `v1.0.0` stable.

## References

- prd — _bmad-output/initiative-sovereign/prd-sovereign-2026-10-15/prd-sovereign-2026-10-15.md
- architecture — _bmad-output/initiative-sovereign/architecture-sovereign-2026-10-15/architecture-sovereign-2026-10-15.md
- design — _bmad-output/initiative-sovereign/ux-sovereign-2026-10-15/DESIGN.md
- design — _bmad-output/initiative-sovereign/ux-sovereign-2026-10-15/EXPERIENCE.md
- archive — _bmad-output/initiative-sovereign/archive-v6/epics.md
- archive — _bmad-output/initiative-sovereign/archive-v6/sprint-status.yaml

## Notes

- Decision: Migrated from BMad v6 layout to v7.3.0 initiative layout on 2027-01-01 using `migration-1.toml`.
