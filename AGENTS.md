<!-- bmad:context -->
<!-- Verified 2027-01-01 against 71b0632. Managed by bmad-project-context; edits inside this block are replaced on refresh. Keep anything you want preserved outside the markers. -->

## sovereign

Sovereign is a private, self-hosted home server appliance monorepo. Go supervisor daemon (`go1.27.2`), Next.js / TypeScript web client (Node `24`), Caddy ingress gateway, and Docker Compose services. Planning and implementation artifacts live in `_bmad-output/initiative-sovereign/`, core documentation in `docs/`.

## Policy

- Commit and push (`git push origin main` for internal dev, `git push github main` for public distribution) with clear, descriptive commit messages after every important step or completed milestone.
- Dual-remote architecture:
  - Internal development repo: `origin` (`https://git.crins/jens/sovereign.git`) — authoritative internal development remote.
  - Public anonymous user repo: `github` (`https://github.com/j333c/sovereign`) — holds everything for installing, updating, and using Sovereign (on installed appliances inside `/opt/sovereign`, `origin` points to `https://github.com/j333c/sovereign.git`).
- Release branching and tagging workflow:
  - `main` is production-stable and reflects the current release.
  - Milestone development occurs on planned `release/v<MAJOR>.<MINOR>` branches.
  - Hotfixes and security patches occur on `hotfix/v<MAJOR>.<MINOR>.<PATCH>`.
  - Tags must follow SemVer: `v<MAJOR>.<MINOR>.<PATCH>` for stable, `v<MAJOR>.<MINOR>.<PATCH>-rc.<N>` for preview. Never move or delete published tags.
  - To publish a release, run `scripts/publish-release.sh <tag>` (or `make publish-release TAG=<tag>`). This validates a clean working tree, executes verification and spoke audit suites, creates the annotated tag, pushes to dual remotes (`origin` and `github`), and verifies tag ref parity via `scripts/verify-remotes.sh`.
  - Every release must have an entry in `CHANGELOG.md` under `## [v<MAJOR>.<MINOR>.<PATCH>[-rc.<N>]] - YYYY-MM-DD` detailing Added, Changed, Fixed, and Security items. `scripts/publish-release.sh` and `.github/workflows/release.yml` extract this entry for the annotated git tag body and GitHub Release notes.
  - Pushing the tag to `github` triggers `.github/workflows/release.yml`, which compiles static daemon binaries (`linux/amd64` and `linux/arm64` with `-X 'main.AppVersion=${TAG}'`), generates SHA256SUMS, and publishes the GitHub Release.
- Update channel rules:
  - `install.sh` supports `--channel stable|security-only|preview` (default: `stable`) and seeds `/data/state/update_channel` for first-boot SQLite initialization.
  - Appliance update discovery must run `git ls-remote --tags --refs origin` over Smart HTTP inside `/opt/sovereign` (where `origin` points to `github`) at most once per hour, using a shallow tag fetch (`git fetch --depth=1 origin tag <tag>`) for annotated changelog summaries.
  - Preview channel updates perform forward schema/state migrations; downgrades require a snapshot restore (`store.DB.RestoreSnapshot` guarded by `sync.RWMutex`), while switching back to `Stable`/`Security-only` enters a monotonic "Graduating to Stable" hold until a newer stable release ships. Both the UI (`DestructiveModal`) and backend (`POST`/`PUT /api/v1/settings`) must enforce localized `"PREVIEW"` confirmation tokens; `POST /api/v1/system/factory-reset` enforces localized `"RESET"` tokens.
- Do not commit personal configs (`*.user.toml`).
- Never hand-edit `web/src/lib/api/schema.d.ts` — run `npm --prefix web run codegen` from `api/openapi.yaml`.
- Never mount `/var/run/docker.sock` in spoke application containers; all container lifecycle operations must be mediated by the Go daemon with `"no-new-privileges:true"`.
- The `sovereign-ai` Docker bridge must remain air-gapped (`internal: true`) without external internet routing.
- Spoke, gateway, and Dockerfile base images must use pinned `MAJOR.MINOR.PATCH` SemVer tags (or pinned `^b[0-9]{4,}$` upstream build tags for `llama.cpp`), never floating tags. Pin all GitHub Actions `uses:` steps to 40-char commit SHAs.

## Where things are

- Contributing, branching, and release guidance: `CONTRIBUTING.md` and `GOVERNANCE.md`.
- Security policy and vulnerability reporting: `SECURITY.md`.
- Real-machine pre-release smoke checklist: `docs/real-machine-smoke-checklist.md`.
- Host supervisor daemon: `cmd/sovereign-daemon/` and `internal/` (SSRF dial guards in `internal/netutil/`, crash-safe filesystem/capacity utilities in `internal/fsutil/`).
- Presentation web app: `web/` (settings tab panels in `web/src/components/settings/`, shared utilities and i18n in `web/src/lib/`).
- Ingress gateway configuration: `caddy/Caddyfile`
- API specification: `api/openapi.yaml`
- Turnkey host installer & maintenance scripts: `install.sh` (symlinked at `scripts/install.sh`), `scripts/verify-remotes.sh`, `scripts/audit-spoke-tags.sh`, `scripts/extract-changelog.py`, `scripts/publish-release.sh`, and shell test suites in `tests/`.
- BMad configuration & v7 ticket tree: `_bmad/` and `_bmad-output/initiative-sovereign/` (tickets in `_bmad-output/initiative-sovereign/tickets/`, deferred ledger in `_bmad-output/initiative-sovereign/deferred-work.md`, architecture/UX companions inside `_bmad-output/initiative-sovereign/`).
- Canonical skill definitions: `.agents/skills/`

## Running and verifying

- Python commands should use `python3` (e.g. for `_bmad/scripts/...` and `scripts/extract-changelog.py`).
- Run backend verification with `go vet ./... && go test -race -count=1 ./...` (or `make test-daemon` for non-race runs).
- Run frontend verification with `make test-web` or `npm --prefix web test`; `web/package.json` enumerates test files explicitly in `scripts.test`, so add any new `*.test.ts(x)` file there.
- Run shell & installer verification with `make test-scripts`, `make test-installer`, and `make verify-remotes`.
- Run strict spoke, compose, and Dockerfile image tagging audit with `make audit-spoke-tags` or `./scripts/audit-spoke-tags.sh`, plus `docker compose config -q`.
- Real-machine hardware testing has not yet taken place; all verification currently relies on automated CI/dev test suites and virtual fixtures. Use `docs/real-machine-smoke-checklist.md` for physical validation.
- Network operations against `git.crins` may require running outside the sandbox (`BypassSandbox: true`).

## Conventions that differ from defaults

- Zero external telemetry: never import remote fonts, scripts, or analytics; all client assets must be local. Optional external metadata lookups (MusicBrainz/CoverArtArchive/artwork) require explicit opt-in, and Jellyfin UPnP/RemoteAccess default to `false`.
- SQLite must compile without CGO using `modernc.org/sqlite` with WAL mode enabled.
- Use `internal/fsutil` (`DiskFree`, `DiskFreeRatio`, `DiskFreePercent`, `DiskUsage`, `AtomicWriteFile`, `AtomicMoveOrCopy`) for disk space checks and atomic file mutations instead of re-implementing `syscall.Statfs` or temp-file rename helpers.
- Use `internal/netutil` dial-time SSRF guards for outbound HTTP clients (external clients block loopback, link-local, RFC1918, `0.0.0.0/8`, multicast, and metadata IPs; LAN webhooks allow RFC1918 while blocking loopback/link-local/`0.0.0.0/8`/metadata).
- Use shared frontend helpers in `web/src/lib/format.ts`, `web/src/lib/hooks.ts`, and `web/src/lib/hardware-calculator.ts` instead of duplicating logic in components.
- All user-facing strings in `web/src/lib/i18n/` (`en.ts`, `de.ts`, `es.ts`, `fr.ts`, `setup.ts`, `types.ts`) must maintain complete key and placeholder parity across all four locales.
- UI microcopy and HTTP `ProblemDetails` errors must provide calm, reassuring copy instead of raw `err.Error()` or `fmt.Sprintf("...%v", err)` leaks (log technical details server-side only).

## Known pitfalls

- Persistent SSE telemetry connections require disabled or extended server write timeouts in `cmd/sovereign-daemon/main.go`.
- Never import `net/http/httptest` in production Go packages or fall back to `NewMockRuntimeEngine()` in production; keep test utilities and mocks in `*_test.go` files.
- `scripts/extract-changelog.py` strips a single leading `v`/`V`, requires single-line headings, and defaults `CHANGELOG.md` from caller git root when `-f` is omitted; always pass `-f "$TARGET_REPO/CHANGELOG.md"` from wrapper scripts.

<!-- /bmad:context -->
