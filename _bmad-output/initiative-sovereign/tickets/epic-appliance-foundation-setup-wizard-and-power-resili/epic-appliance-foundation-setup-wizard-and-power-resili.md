---
type: epic
title: "Appliance Foundation, Setup Wizard & Power Resilience"
parent: initiative-sovereign
covers: ["FR1", "FR4", "FR5"]
status: done
risk: medium
---

# Appliance Foundation, Setup Wizard & Power Resilience

## Description

The user can power on the Sovereign server, discover `sovereign.local` via mDNS on the local network, complete the 5-step First-Run Setup Wizard (storage pool / NAS mount, network, admin credentials, initial feature checklist), access the responsive central dashboard with live SSE telemetry, and rely on clean boot recovery with automated post-power-outage diagnostics.

## Outcome

All stories for Epic 1 (Appliance Foundation, Setup Wizard & Power Resilience) are completed and verified in the Sovereign appliance repository.

## Requirements

- **FR1 (parent FR1):** Epic 1 - First-Run Setup Wizard (mDNS discovery, storage setup/NAS mount, admin email, feature checkboxes)
- **FR4 (parent FR4):** Epic 1 - Power-Loss Resilience & Boot Diagnostics (SQLite WAL mode, <15s kernel-to-dashboard boot, post-crash `/boot` diagnostics)
- **FR5 (parent FR5):** Epic 1 - Storage Mount Management (Internal SATA/NVMe pool formatting/mounting, external NFS/SMB NAS shares with graceful disconnection status)

## Done when

- All entries in `tickets/tickets.toml` have status `done` and verified tests.

## References

- parent — _bmad-output/initiative-sovereign/initiative-sovereign.md, section Requirements
- archive — _bmad-output/initiative-sovereign/archive-v6/epics.md

## Notes

- Decision: Migrated from BMad v6 Epic 1 (status: `done`).
- Retrospective: `_bmad-output/initiative-sovereign/tickets/epic-appliance-foundation-setup-wizard-and-power-resili/epic-appliance-foundation-setup-wizard-and-power-resili-retrospective.md`
