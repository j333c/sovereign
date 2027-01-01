# Sovereign Verification & HITL Checklist (`v1.0.0-rc.19`)

Tailored for the active test host (`debjens`, Debian `forky/sid`, `x86_64`, 13 GiB RAM, 98 GB free, LAN IP `192.168.0.50`, mDNS `sovereign.local`, NAS `storage.crins` share `Daten`).

Items are split so **no human time is spent on checks an agent or script can verify automatically**.

## Environment
- **Host / Arch / RAM / Disk:** `debjens` (`x86_64`), 13 GiB RAM, 98 GB free
- **OS:** Debian `forky/sid` (AppArmor enabled)
- **Target Ref:** `v1.0.0-rc.19`
- **Access URLs:** `http://sovereign.local/` and `http://192.168.0.50/` (Jellyfin: `/media/web/`)

---

## Part A — Automated / Agent-Verified Checks (No Human Needed)

Run by CI and/or agent after each upgrade (zero manual clicks required):

### CI & Release Integrity
- [x] `go vet ./...`, `go test -race -count=1 ./...`, `govulncheck` pass on GitHub Actions.
- [x] `npm --prefix web test` (209/209, 4-locale i18n parity) and `npm --prefix web run build` (10/10) pass.
- [x] `scripts/audit-spoke-tags.sh` (13/13 pinned tags), `shellcheck -S warning`, `hadolint`, `docker compose config -q`, `tests/installer_test.sh` (19/19), and `verify-remotes` tests (20/20) pass.
- [x] Dual-remote parity (`origin` + `github`) and Release Pipeline publish `SHA256SUMS.txt`, `sovereign-daemon-linux-amd64`, and `sovereign-daemon-linux-arm64`.
- [x] Registry check confirmed HTTP 200 multi-arch manifests for all 6 spoke images, `caddy:2.8.4-alpine`, and `redis:7.4.2-alpine` (`jellyfin/jellyfin:12.2.20261005-225228`, `ghcr.io/ggml-org/llama.cpp:server-b13880`).

### Live Host Verification (verified on `v1.0.0-rc.15`)
- [x] `systemctl is-active sovereign.service sovereign-mdns.service` reports `active` for both units.
- [x] `docker compose -f /opt/sovereign/docker-compose.yml ps` shows `caddy`, `sovereign-daemon`, `sovereign-web`, and `sovereign-redis` up.
- [x] `GET http://127.0.0.1:8080/api/v1/health` reports `"version":"v1.0.0-rc.15"` and `"database":"connected"`.
- [x] `docker inspect sovereign-daemon --format '{{range .Mounts}}{{.Destination}}={{.Propagation}} {{end}}'` shows `/data=rshared`, and `docker network inspect sovereign-ai` shows `"Internal": true`.
- [x] Security boundaries: only `sovereign-daemon` mounts `/var/run/docker.sock`; spawned spokes have `no-new-privileges:true`.
- [x] `avahi-resolve -4 -n sovereign.local` resolves to `192.168.0.50`, and `/etc/avahi/hosts` contains no conflicting `sovereign.local` line.
- [x] `GET /api/v1/system/ingress` returns `"caddy_connected": true`, `"ips": ["192.168.0.50"]`, and `"fallback_url": "http://192.168.0.50"`.
- [x] HTTP routes: `GET /` → `200`, `GET /media` and `GET /media/` → `301 Location: /media/web/`, `GET /media/web/` → `200`, `GET /api/v1/system/boot-status` → `"mode":"operational"`.
- [x] Jellyfin provisioned files exist under `/data/state/services/jellyfin/config/config/{system.xml,encoding.xml,network.xml}` with `EnableUPnP=false`, `EnableRemoteAccess=false`, RFC1918 `LocalNetworkSubnets`, and Docker-bridge `KnownProxies`.
- [x] Stale-mount boot safety: when `/data/media` is a stale CIFS mount in `/proc/mounts`, `sovereign-daemon` starts cleanly in `< 5s` without blocking on `os.MkdirAll` or returning `502` on `/boot`.
- [x] Stale-mount spoke activation safety: `ActivateService` and spoke provisioners skip `os.MkdirAll` on active/stale network mounts (`fsutil.MkdirAllSafe`).
- [x] Browser subagent smoke pass: `http://sovereign.local/`, `http://sovereign.local/media/web/`, and `http://sovereign.local/drop` render cleanly with zero console errors, visible buttons, `/media/web/` link, fallback IP shown on `/drop`, and zero external requests from Sovereign pages (note: Jellyfin Web itself requests `gstatic.com/.../cast_sender.js`).
- [ ] API/Browser automated checks for `/drop` (valid upload + reason-specific HTTP `422` rejections + duplicate filename queue IDs), `DestructiveModal` (wrong `PREVIEW`/`RESET` token returns HTTP `400` and stale error clears on reopen), and AI settings (slider keyboard nav, preset persistence, HTTP `507` size details if AI enabled).
- [ ] Optional: `sovereign-daemon` restart restores persisted NAS mount automatically (`RestoreNASMount`) and reports healthy in `/api/v1/storage/status`.

---

## Part B — Human-in-the-Loop (HITL) Checks (Require You)

Only actions that require `sudo` password, real credentials, physical access, or human judgment:

1. **Privileged Upgrade / Unmount**
   - [x] Run `sudo bash /opt/sovereign/install.sh --upgrade --channel preview` (and if a stale CIFS mount is still attached: `sudo umount -l /data/media`).
   - [x] Confirm both `http://sovereign.local` and `http://192.168.0.50` print in the upgrade banner.

2. **Real LAN Device Check (Optional)**
   - [x] From a **second device** on the LAN (phone/laptop), open `http://sovereign.local/` and `http://192.168.0.50/` and confirm both load cleanly.

3. **NAS Credentials & Subfolder UX**
   - [x] Confirm **Browse Shares** lists your real `storage.crins` shares, a wrong password is rejected, and valid credentials mount cleanly with your chosen subfolder / mount-target preset (e.g., `/data/media` or `/data/media/movies`).
   - [x] Visually confirm buttons, layout, and German/English wording feel clear and calm.

4. **Jellyfin Setup Wizard & Real Media Playback**
   - [x] Click **Video Streaming** on the dashboard (should land directly on `/media/web/`).
   - [x] Complete Jellyfin's setup wizard (admin user creation succeeds without HTTP `403`, add `/data/media/movies` or `/data/media/tv`).
   - [x] Confirm real files from `storage.crins/Daten` appear inside Jellyfin and play smoothly. *(Verified on `v1.0.0-rc.17`.)*

5. **Image Pull UX & Service Controls Check**
   - [x] Activate one spoke that isn't cached yet (Navidrome `/music/`) and confirm the `"may take a few minutes"` banner, live progress bar, **Auto-start** toggle, and Jellyfin restart persistence work cleanly. *(Follow-up: Navidrome redirected to `/app` due to missing `ND_BASEURL=/music`.)*

6. **Physical / Destructive Final Gate (Deferred Before `v1.0.0`)**
   - [ ] Temporarily disconnect internet/WAN and confirm dashboard + Jellyfin playback continue uninterrupted. *(Deferred)*
   - [ ] Perform one hard reboot / power-cycle of `debjens` and confirm Sovereign + `sovereign-mdns.service` + Jellyfin auto-recover cleanly. *(Deferred)*
   - [ ] Execute factory reset (`LÖSCHEN`/`RESET`) and verify redirect to `/setup`, then run `sudo /opt/sovereign/install.sh --uninstall` (check `/data` preserved) and `--uninstall --purge` (clean removal) if testing fresh-install teardown. *(Deferred)*

---

## Sign-Off
- [ ] Part A (Automated/Agent) passed on `v1.0.0-rc.19`.
- [ ] Part B (HITL) passed (non-applicable items marked `N/A` with reason).
- Ready to promote `v1.0.0-rc.19` → `v1.0.0`: **YES / NO** — Notes: _______________________
