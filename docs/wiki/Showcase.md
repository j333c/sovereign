# Sovereign Showcase

Sovereign turns your own hardware into a calm, private home cloud — without subscriptions, accounts, or telemetry.

## Core Workloads
- **Video Streaming (`Jellyfin`):** Direct-play media server routed at `/media/web/`, hardware-accelerated transcoding via iGPU/VAAPI/QSV/NVENC, and automatic NAS mount recovery.
- **Music & Audiobooks (`Navidrome`, `Audiobookshelf`):** Self-hosted music streaming at `/music/` and audiobooks at `/audiobooks/`.
- **Document Archive (`Paperless-ngx`):** Searchable personal document management with OCR and email ingestion at `/docs/`.
- **Private Local AI (`llama.cpp`, `Open WebUI`):** Air-gapped inference on an internal Docker network (`sovereign-ai`, zero internet routing) with chat UI at `/chat/`.
- **Optional Disc Ripper (`sovereign-ripper`):** Isolated Debian-slim worker built on-demand from **Settings → Services** with dynamic `/dev/sr*` + `/dev/sg*` passthrough and lossless MKV remuxing directly into `/data/media/movies/`.

## Privacy & Security Boundaries
- **Zero external telemetry:** No remote fonts, analytics, or tracking scripts.
- **Isolated control plane:** `/var/run/docker.sock` is mounted exclusively in `sovereign-daemon`; all containers run with `no-new-privileges:true`.
- **Safe updates:** Git-native update discovery over Smart HTTP with pinned container image tags and rollback snapshots.
