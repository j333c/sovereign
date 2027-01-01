# Hardware Tiers

Sovereign adapts to your hardware automatically — from silent low-power mini PCs to hybrid GPU workstations.

| Tier | Recommended Use | CPU | RAM | Storage | Idle Power |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **Light** | Documents (Paperless-ngx), Audio (Navidrome / Audiobookshelf) | 2–4 cores | 4–8 GB | 256 GB+ SSD | ~6–10 W |
| **Media** | Video Streaming (Jellyfin), Media Dropzone, Optional Disc Ripper | 4+ cores w/ iGPU (Intel QSV / AMD VAAPI) | 8–16 GB | 512 GB+ SSD + NAS/HDD | ~10–18 W |
| **AI** | Local AI (`llama.cpp` + Open WebUI), Overnight Batch Transcoding | 6+ cores + dedicated GPU (NVIDIA / Intel Arc / AMD RX) | 16–32 GB+ | 512 GB+ NVMe | ~18–35 W |

## Hybrid GPU Pinning (Automatic)
On systems with **both** an integrated GPU (iGPU) and a dedicated GPU (dGPU):
- Sovereign inspects `/sys/class/drm/renderD*` PCI topology (`boot_vga`, PCIe hop depth, VRAM) and NVIDIA device presence regardless of `renderD` numbering order.
- **Jellyfin** daytime streaming is pinned to the **iGPU** (`QSV` / `VAAPI`).
- **Local AI (`llama.cpp`)** and **overnight batch transcoding** use the **dGPU** (with automatic idle VRAM surrender via `GPUArbitrator`).

## Optical Drive (Optional)
Attach any USB or SATA optical drive (`/dev/sr*`, `/dev/sg*`). Sovereign's optional `sovereign-ripper` add-on detects it automatically via sysfs and keeps core `sovereign-daemon` isolated from block devices and media parsers.
