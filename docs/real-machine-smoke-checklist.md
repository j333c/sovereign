# Sovereign Real-Machine Smoke Verification Checklist (`v1.0.0-rc.3`)

Run this checklist on physical Linux hardware (`x86_64` or `ARM64`, clean OS install) before promoting `v1.0.0-rc.3` to `v1.0.0` stable. Record the hardware model, distro/kernel, date, and operator initials next to each result.

## Environment
- **Host / CPU / RAM / Disk:** _______________________
- **OS / Kernel / Arch:** _______________________
- **Date / Operator:** _______________________
- **Target Ref:** `v1.0.0-rc.3` (or branch SHA `________`)

## 1. Clean Install & Host Provisioning
- [ ] Run the one-line installer on a clean host (`curl -fsSL https://raw.githubusercontent.com/j333c/sovereign/v1.0.0-rc.3/install.sh | sudo bash -s -- --channel preview`).
- [ ] Confirm pre-flight checks log actual RAM/disk values, install Docker Engine + Compose v2, initialize `/data`, enable `sovereign.service`, and print the reachable LAN URL.
- [ ] Confirm `systemctl status sovereign.service` is `active (running)` and `docker compose -f /opt/sovereign/docker-compose.yml ps` shows all core containers healthy.
- [ ] Confirm `sovereign-daemon` reports `v1.0.0-rc.3` on `GET /api/v1/health` (not `0.1.0`).
- [ ] Confirm `docker network inspect sovereign-ai` shows `"Internal": true` and only `sovereign-daemon` mounts `/var/run/docker.sock`.
- [ ] Confirm spawned spoke containers show `no-new-privileges:true` in `docker inspect --format '{{.HostConfig.SecurityOpt}}' <container>`.

## 2. Caddy Local TLS & First-Run Setup
- [ ] Reach `https://sovereign.local` (or LAN IP) through Caddy with no redirect loops or port conflicts.
- [ ] Complete the 5-step Setup Wizard (`/setup`): language selection, network/hostname, storage pool or NAS (`smb`/`nfs`), feature checklist, and admin password.
- [ ] Confirm `/settings` does not flash protected content before auth resolves, and reloading after login restores settings, hostname, update channel, and AI state.
- [ ] Switch language across `en`, `de`, `es`, `fr` and confirm zero React hydration warnings in browser DevTools and zero external network requests.

## 3. Spoke Lifecycle: Activate, Upgrade & Rollback
- [ ] Activate one media spoke (e.g., Jellyfin) and confirm it starts cleanly with `<EnableUPnP>false</EnableUPnP>` and `<EnableRemoteAccess>false</EnableRemoteAccess>`.
- [ ] Confirm `ServicesSettingsTab` shows live status badges and dashboard SSE transitions cards accurately (`healthy -> stopped`) when a spoke is stopped.
- [ ] Trigger a simulated/available upgrade with pre-upgrade revision snapshot, verify 180s health check completes, then trigger a manual rollback (`RollbackModal`) and confirm data and service health are intact.
- [ ] If testing AI (`llama` + Open WebUI): verify Tab/Shift on GPU layers & idle timeout sliders does not trigger `POST /api/v1/ai/settings`, generation preset persists across reload, AI rollback matches `llama` revisions, and an oversized model download shows real available/required GB sizes on HTTP `507`.
- [ ] If testing Home Assistant alerts: confirm a LAN webhook (`192.168.x.x`) delivers while a blocked/metadata URL (`169.254.169.254`, `127.0.0.1`) is rejected with a calm HTTP error.

## 4. Offline & Power-Loss Recovery
- [ ] Disconnect WAN/internet access on the host; confirm the dashboard, local spokes, and `/drop` uploads continue working with zero external calls or hangs.
- [ ] Cut power abruptly (or simulate with hard reset) while Sovereign is running; power back on.
- [ ] Confirm `sovereign.service` auto-starts, `/boot` diagnostics complete cleanly, SQLite WAL recovers without corruption, and all previously active spokes return healthy.
- [ ] Confirm `/drop` accepts valid uploads, rejects empty/mismatched files with reason-specific localized HTTP `422` copy, and handles same-name same-ms queued files distinctly.

## 5. Destructive Safeguards & Clean Uninstall
- [ ] Attempt `PREVIEW` switch and factory reset with a wrong token; verify HTTP `400` and calm error copy; reopen `DestructiveModal` and confirm the stale error clears.
- [ ] Execute factory reset with the localized token (`RESET` / `LÖSCHEN` / `ELIMINAR` / `SUPPRIMER`) and verify redirect to `/setup`.
- [ ] Run `sudo /opt/sovereign/install.sh --uninstall` (verify `/data` preserved), then `--uninstall --purge` (verify `sovereign.service`, `/opt/sovereign`, and `/data` cleanly removed).

## Sign-Off
- [ ] All checks above passed (or non-applicable items marked `N/A` with reason).
- Ready to promote `v1.0.0-rc.3` -> `v1.0.0`: **YES / NO** — Notes: _______________________
