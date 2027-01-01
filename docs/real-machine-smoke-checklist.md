# Sovereign Real-Machine Smoke Verification Checklist (`v1.0.0-rc.13`)

Run this checklist on physical Linux hardware (`x86_64` or `ARM64`) before promoting `v1.0.0-rc.13` to `v1.0.0` stable. Record the hardware model, distro/kernel, date, and operator initials next to each result.

## Environment
- **Host / CPU / RAM / Disk:** _______________________
- **OS / Kernel / Arch:** _______________________
- **Date / Operator:** _______________________
- **Target Ref:** `v1.0.0-rc.13` (or branch SHA `________`)
- **Primary LAN IP / mDNS:** `http://<LAN_IP>/` and `http://sovereign.local/`

---

## 1. Clean Install, Upgrade & Host Provisioning
- [ ] Run clean install (`curl -fsSL https://raw.githubusercontent.com/j333c/sovereign/v1.0.0-rc.13/install.sh | sudo bash -s -- --channel preview`) OR upgrade (`sudo bash /opt/sovereign/install.sh --upgrade --channel preview`).
- [ ] Confirm pre-flight checks log actual RAM/disk values, install Docker Engine + Compose v2, initialize `${SOVEREIGN_DATA_DIR:-/data}`, enable/start `sovereign.service`, configure `sovereign-mdns.service`, and print **both** `http://sovereign.local` and `http://<LAN_IP>` in the banner.
- [ ] Confirm `systemctl is-active sovereign.service` and `systemctl is-active sovereign-mdns.service` report `active`, and `docker compose -f /opt/sovereign/docker-compose.yml ps` shows `caddy`, `sovereign-daemon`, `sovereign-web`, and `sovereign-redis` running.
- [ ] Confirm `GET http://127.0.0.1:8080/api/v1/health` reports `"version":"v1.0.0-rc.13"` and `"database":"connected"`.
- [ ] Confirm `docker inspect sovereign-daemon --format '{{range .Mounts}}{{.Destination}}={{.Propagation}} {{end}}'` shows `/data=rshared`, and `docker network inspect sovereign-ai` shows `"Internal": true`.
- [ ] Confirm **only** `sovereign-daemon` mounts `/var/run/docker.sock`, and spawned spoke containers show `no-new-privileges:true` in `docker inspect --format '{{.HostConfig.SecurityOpt}}' <container>`.

## 2. mDNS (`sovereign.local`), Fallback IP & Ingress
- [ ] Confirm `avahi-resolve -4 -n sovereign.local` resolves cleanly to `<LAN_IP>` (no conflict with the host's own `<hostname>.local` PTR record, and no leftover `sovereign.local` line in `/etc/avahi/hosts`).
- [ ] Confirm `http://sovereign.local/` and `http://<LAN_IP>/` both load the dashboard cleanly over HTTP (note: `https://sovereign.local/` uses Caddy's internal CA; raw IP is HTTP-only).
- [ ] Confirm `GET /api/v1/system/ingress` returns `"caddy_connected": true`, `"ips": ["<LAN_IP>"]`, and `"fallback_url": "http://<LAN_IP>"`.
- [ ] Confirm the fallback IP URL is visible in `/setup`, Settings → System, and `/drop` alongside `sovereign.local`.

## 3. First-Run Setup, Auth & Localization
- [ ] Complete the 5-step Setup Wizard (`/setup`): language selection, network/hostname, storage pool or NAS (`smb`/`nfs`), feature checklist, and admin password.
- [ ] Confirm buttons on `/setup` are clearly visible without hovering (no missing CSS variables).
- [ ] Confirm `/setup` automatically starts activating ticked feature services in the background and does not crash or stall.
- [ ] Confirm `/settings` does not flash protected content before auth resolves, and reloading after login restores settings, hostname, update channel, and AI state.
- [ ] Switch language across `en`, `de`, `es`, `fr` and confirm zero React hydration warnings in browser DevTools and zero external network requests.

## 4. Network Storage (SMB/NFS), Subfolder Presets & Stale-Mount Resilience
- [ ] In `/setup` Step 3 or Settings → Storage, verify **Browse Shares** lists real shares on the NAS (e.g., SMB `smbclient` / NFS `showmount`).
- [ ] Enter an **invalid** password and click **Test Connection** — confirm it fails with a calm, localized auth error (never green).
- [ ] Enter **valid** credentials, optionally pick a remote **subfolder** (confirm `..` traversal is rejected) and an appliance **mount target** preset (`/data/media`, `/data/media/movies`, `/data/media/tv`, `/data/media/music`, `/data/media/audiobooks`, `/data/documents`, `/data/media/staging/discs`).
- [ ] Mount the share and confirm it succeeds on AppArmor hosts and appears on the **host** (`findmnt <mount_target>`) and inside media spokes (`:rslave` propagation).
- [ ] Restart `sovereign-daemon` (`docker restart sovereign-daemon`) and confirm `RestoreNASMount` automatically re-mounts the persisted share on boot.
- [ ] Simulate an unreachable/stale NAS mount on `/data/media` and restart `sovereign-daemon`: confirm startup does **not** hang or crash-loop with `mkdir /data/media: file exists`, the dashboard loads (not stuck on `/boot`), and Storage shows degraded status.

## 5. Spoke Lifecycle, Pull Progress UI & Jellyfin Wizard
- [ ] Activate **Video Streaming (Jellyfin)** from the dashboard (or confirm auto-activation) and verify the **blue `"may take a few minutes"` banner + live progress bar** (`service.pull_progress`) appears while pulling `jellyfin/jellyfin:12.2.20261005-225228`.
- [ ] Confirm any pull failure (if tested) shows calm consumer copy with zero raw Docker JSON leaked to the UI.
- [ ] Confirm Jellyfin generates `/data/state/services/jellyfin/config/config/{system.xml,encoding.xml,network.xml}` with `<EnableUPnP>false</EnableUPnP>`, `<EnableRemoteAccess>false</EnableRemoteAccess>`, RFC1918 `<LocalNetworkSubnets>`, and Docker-bridge `<KnownProxies>`.
- [ ] Click **Streaming-UI öffnen** on the dashboard and confirm it opens `/media/web/` directly (and that visiting `/media` or `/media/` redirects with HTTP `301` to `/media/web/`, never `/web/` or blank `302`).
- [ ] Complete Jellyfin's setup wizard end-to-end (language, **admin user creation** without HTTP 403, media library under `/data/media/movies` or `/data/media/tv`) and confirm NAS media files are visible inside Jellyfin.
- [ ] Confirm `ServicesSettingsTab` shows live status badges and dashboard SSE transitions cards accurately (`healthy -> stopped -> starting -> healthy`) when a spoke is stopped/restarted.
- [ ] Trigger an upgrade with pre-upgrade revision snapshot, verify health check completes, then trigger a manual rollback (`RollbackModal`) and confirm data and service health remain intact.
- [ ] Optionally test **Navidrome** (`/music/`), **Audiobookshelf** (`/audiobooks/`), **Paperless-ngx** (`/docs/`), and **AI** (`ghcr.io/ggml-org/llama.cpp:server-b13880` + Open WebUI `/chat/`):
  - Confirm trailing-slash redirects work for each subpath.
  - For AI: verify Tab/Shift on GPU layers & idle timeout sliders does not trigger `POST /api/v1/ai/settings`, generation preset persists across reload, AI rollback matches `llama` revisions, and an oversized model download shows real available/required GB sizes on HTTP `507`.
- [ ] Optionally test Home Assistant alerts: LAN webhook (`192.168.x.x`) delivers, while loopback/metadata URLs (`169.254.169.254`, `127.0.0.1`) are rejected with a calm HTTP error.

## 6. Offline & Power-Loss Recovery
- [ ] Disconnect WAN/internet access on the host; confirm the dashboard, local spokes, and `/drop` uploads continue working with zero external calls or hangs.
- [ ] Cut power abruptly (or simulate with hard reset) while Sovereign is running; power back on.
- [ ] Confirm `sovereign.service` and `sovereign-mdns.service` auto-start, `/boot` diagnostics complete cleanly, SQLite WAL recovers without corruption, and active spokes return healthy.
- [ ] Confirm `/drop` accepts valid uploads, rejects empty/mismatched files with reason-specific localized HTTP `422` copy, and handles same-name same-ms queued files distinctly.

## 7. Destructive Safeguards & Clean Uninstall
- [ ] Attempt `PREVIEW` channel switch and factory reset with a wrong token; verify HTTP `400` and calm error copy; reopen `DestructiveModal` and confirm the stale error clears.
- [ ] Execute factory reset with the localized token (`RESET` / `LÖSCHEN` / `ELIMINAR` / `SUPPRIMER`) and verify redirect to `/setup`.
- [ ] Run `sudo /opt/sovereign/install.sh --uninstall` (verify `/data` preserved, `sovereign.service` and `sovereign-mdns.service` removed), then `--uninstall --purge` (verify `/opt/sovereign` and `/data` cleanly removed).

## Sign-Off
- [ ] All applicable checks above passed (non-applicable items marked `N/A` with reason).
- Ready to promote `v1.0.0-rc.13` -> `v1.0.0`: **YES / NO** — Notes: _______________________
