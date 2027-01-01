---
type: migration
title: "BMad v6 to v7.3.0 Initiative Migration"
status: done
created: "2027-01-01"
---

# BMad v6 → v7.3.0 Migration Summary

- **Backup location:** `.v6-v7-migration-backup-20270101-1543/` (contains full `_bmad/` and `_bmad-output/` copies; protected by `.gitignore`, safe to delete once satisfied).
- **Active initiative:** `_bmad-output/initiative-sovereign/` (`active_initiative = "initiative-sovereign"` in `_bmad/custom/config.user.toml`).
- **Migrated planning folders (history preserved via `git mv`):**
  - `prd-sovereign-2026-10-15/` (`prd-sovereign-2026-10-15.md`)
  - `architecture-sovereign-2026-10-15/` (`architecture-sovereign-2026-10-15.md`)
  - `ux-sovereign-2026-10-15/` (`ux-sovereign-2026-10-15.md` router + `DESIGN.md`, `EXPERIENCE.md`, mockups)
- **Migrated ticket tree:** 10 epics (`done`), 46 stories (`done`), 10 retrospectives (`epic-*-retrospective.md`), 41 original build plans + 5 minimal `status: done` plans for stories whose v6 spec files were absent (`8.5`, `9.1`–`9.4`).
- **Archived v6 sources (`archive-v6/`):** `epics.md`, `sprint-status.yaml`, 5 `epic-*-context.md` files, and 4 `spec-epic-*-retro-item-*.md` files. `deferred-work.md` moved unchanged to `initiative-sovereign/deferred-work.md`.
- **Left in place:** `_bmad-output/party-mode/`, `_bmad-output/brainstorm-release-distribution-channels/`.
- **External references to refresh in Story 11.5 (`bmad-project-context`):** `AGENTS.md:40` still mentions `_bmad-output/planning-artifacts/` and `_bmad-output/implementation-artifacts/`. `.github/workflows/ci.yml` ignores `_bmad-output/**` (unaffected).
