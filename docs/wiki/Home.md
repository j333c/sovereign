# Sovereign: The 100% Private Self-Hosted Home Appliance

**Sovereign** transforms standard consumer hardware — from an ultra-low-power Intel N100 mini-PC to dual-GPU workstations — into a private, self-hosted, appliance-grade household server. It replaces fragmented proprietary cloud subscriptions with unified, autonomous local spokes engineered with zero external telemetry, air-gapped AI inference, and crash-safe durability.

## Wiki Pages
- **[[Showcase]]** — Detailed workload overview and privacy/security boundaries.
- **[[Hardware Tiers]]** — Sizing guide for Light, Media, and AI builds (including hybrid iGPU + dGPU pinning).
- **[Releases & Previews](https://github.com/j333c/sovereign/releases)** — Published builds, checksums, and changelogs.
- **[Real-Machine Smoke Checklist](https://github.com/j333c/sovereign/blob/main/docs/real-machine-smoke-checklist.md)** — Hardware validation guide.

---

## Key Highlights & Spoke Capabilities

1. **4K Video Streaming & Transcoding (Jellyfin):** Hardware-accelerated tone mapping with Intel QuickSync / VA-API / NVENC, routed at `/media/web/`, with automatic NAS mount recovery.
2. **Lossless Music & Audiobooks (Navidrome & Audiobookshelf):** Bit-perfect FLAC streaming compatible with the Subsonic API (DSub, Symfonium, Amperfy) at `/music/`, alongside multi-user audiobook progress sync at `/audiobooks/`.
3. **Intelligent Document Archival (Paperless-ngx):** Automated OCR text indexing, encrypted IMAP email ingestion, and household contract cancellation / payment deadline detection at `/docs/`.
4. **Local Private AI & Instant Document RAG (llama.cpp & Open WebUI):** Local 7B/8B GGUF model inference running on an air-gapped internal bridge network with zero cloud leakage at `/chat/`.
5. **Optional Optical Disc Ingestion (`sovereign-ripper`):** Isolated Debian-slim worker built on demand from **Settings → Services & Add-ons** with dynamic `/dev/sr*` + `/dev/sg*` passthrough and lossless MKV remuxing directly into `/data/media/movies/`.

---

## Architectural Invariants & Privacy Guarantees

- **🔒 Air-Gapped AI Network (`sovereign-ai`):** `llama.cpp` runs on an isolated internal Docker bridge with no default internet gateway or external routing. Prompts, embeddings, and documents never leave the appliance.
- **🛡️ Zero Docker Socket Exposure:** Application containers run unprivileged with `no-new-privileges:true` and zero mounts to `/var/run/docker.sock`. Only `sovereign-daemon` mediates container lifecycle actions.
- **💾 CGO-Free WAL Durability:** The supervisor is written in pure Go using `modernc.org/sqlite` with Write-Ahead Logging (WAL) and synchronous disk durability.
- **⏱️ Atomic Health Verification & Rollback:** Service upgrades take pre-upgrade volume snapshots and probe health endpoints for 180 seconds, rolling back automatically on degradation.
- **0% External Telemetry:** No remote fonts, scripts, or analytics — all assets are served locally.

---

## Hardware Specification Tiers

| Tier Profile | Target Workload | Minimum Specs | Storage & Idle Power |
| --- | --- | --- | --- |
| **Light Tier** | DMS Archival + Lossless Music | Dual-core x86 or ARM64 (Intel N100, RPi 5) · 4 GB RAM | 64 GB SSD (OS) + 250 GB–1 TB · **5W–10W idle** |
| **Media Tier** | Video Transcode + Audio + DMS + Disc Rip | Quad-core x86 w/ Intel QuickSync or AMD VAAPI · 8 GB RAM | 128 GB NVMe + 2–8 TB Pool · **10W–25W idle** |
| **AI & Power Tier** | Local 7B/8B LLM RAG + All Media & DMS | 6+ Core CPU · 16–32 GB RAM · Dedicated GPU (NVIDIA / Intel Arc / AMD RX) | 256 GB NVMe + 4–16 TB Pool · **25W–45W idle** |

See **[[Hardware Tiers]]** for automatic hybrid iGPU + dGPU pinning details.

---

## Quickstart & Installation

### Turnkey One-Line Linux Installation (Recommended)

Run on any clean Linux host (Ubuntu, Debian, Fedora, or Arch on `x86_64` or `ARM64`):

```bash
curl -fsSL https://raw.githubusercontent.com/j333c/sovereign/main/install.sh | sudo bash
```

For unattended installation without confirmation prompts:

```bash
curl -fsSL https://raw.githubusercontent.com/j333c/sovereign/main/install.sh | sudo bash -s -- --yes
```

To track preview release candidates:

```bash
curl -fsSL https://raw.githubusercontent.com/j333c/sovereign/main/install.sh | sudo bash -s -- --channel preview
```

**What the installer does:**
1. Validates architecture, OS, RAM (warns below `2 GB`, `4 GB+` recommended), and free disk space (fails below `10 GB`, recommends `20 GB+`).
2. Installs Docker Engine and Docker Compose v2 if missing.
3. Deploys Sovereign to `/opt/sovereign` and persistent storage to `/data`.
4. Enables and starts the `sovereign.service` systemd unit.
5. Opens firewall ports `80/tcp`, `443/tcp`, and `5353/udp`.
6. Prints both `http://sovereign.local` and the direct LAN IP fallback URL.

### First-Run Setup Wizard

Open `http://sovereign.local` (or `http://<lan-ip>` if mDNS is disabled on your router) and complete the 5-step setup wizard:
1. **Language Selection** (English, German, Spanish, French)
2. **Network Verification** (local hostname & mDNS)
3. **Storage Configuration** (local disk pool or SMB/NFS NAS mount)
4. **Feature Activation** (enable streaming, audio, OCR, private AI, disc ingestion)
5. **Master Admin Credentials**

---

## Multilingual Guides

Full user guides are maintained in four languages:
- **English:** [docs/guides/en/GUIDES.md](https://github.com/j333c/sovereign/blob/main/docs/guides/en/GUIDES.md)
- **German (Deutsch):** [docs/guides/de/ANLEITUNGEN.md](https://github.com/j333c/sovereign/blob/main/docs/guides/de/ANLEITUNGEN.md)
- **Spanish (Español):** [docs/guides/es/GUIAS.md](https://github.com/j333c/sovereign/blob/main/docs/guides/es/GUIAS.md)
- **French (Français):** [docs/guides/fr/GUIDES.md](https://github.com/j333c/sovereign/blob/main/docs/guides/fr/GUIDES.md)

---

## Licensing & Community

- Sovereign's daemon, orchestrator, and web UI are licensed under **Apache License 2.0** ([LICENSE](https://github.com/j333c/sovereign/blob/main/LICENSE)).
- Bundled open-source spokes retain their original licenses (see [LICENSES.md](https://github.com/j333c/sovereign/blob/main/LICENSES.md)): Jellyfin (GPLv3), Navidrome (GPLv3), Audiobookshelf (GPLv3), Paperless-ngx (GPLv3), Open WebUI (MIT), llama.cpp (MIT), Caddy (Apache 2.0), Redis (BSD 3-Clause).
- See [CONTRIBUTING.md](https://github.com/j333c/sovereign/blob/main/CONTRIBUTING.md), [GOVERNANCE.md](https://github.com/j333c/sovereign/blob/main/GOVERNANCE.md), and [SECURITY.md](https://github.com/j333c/sovereign/blob/main/SECURITY.md).
