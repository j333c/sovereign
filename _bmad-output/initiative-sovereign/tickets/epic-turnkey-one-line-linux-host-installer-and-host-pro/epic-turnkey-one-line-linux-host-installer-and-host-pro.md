---
type: epic
title: "Turnkey One-Line Linux Host Installer & Host Provisioning Engine"
parent: initiative-sovereign
covers: ["FR22"]
status: done
risk: medium
---

# Turnkey One-Line Linux Host Installer & Host Provisioning Engine

## Description

The user can convert any compatible x86_64 or ARM64 Linux machine into a fully functional Sovereign appliance via a single console command (`curl -fsSL https://raw.githubusercontent.com/j333c/sovereign/main/install.sh | sudo bash`), featuring automated OS detection, Docker/Compose provisioning, repository deployment from `https://github.com/j333c/sovereign.git` into `/opt/sovereign`, systemd integration, and instant setup wizard handoff.

## Outcome

All stories for Epic 9 (Turnkey One-Line Linux Host Installer & Host Provisioning Engine) are completed and verified in the Sovereign appliance repository.

## Requirements

- **FR22 (parent FR22):** Epic 9 - Turnkey One-Line Linux Host Installer (One-line shell installer, OS pre-flight checks, automated Docker substrate setup, systemd service integration, setup wizard handoff, uninstaller/upgrade routines)

## Done when

- All entries in `tickets/tickets.toml` have status `done` and verified tests.

## References

- parent — _bmad-output/initiative-sovereign/initiative-sovereign.md, section Requirements
- archive — _bmad-output/initiative-sovereign/archive-v6/epics.md

## Notes

- Decision: Migrated from BMad v6 Epic 9 (status: `done`).
- Retrospective: `_bmad-output/initiative-sovereign/tickets/epic-turnkey-one-line-linux-host-installer-and-host-pro/epic-turnkey-one-line-linux-host-installer-and-host-pro-retrospective.md`
