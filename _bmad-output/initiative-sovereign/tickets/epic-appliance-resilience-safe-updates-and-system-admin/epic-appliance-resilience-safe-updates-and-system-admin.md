---
type: epic
title: "Appliance Resilience, Safe Updates & System Administration"
parent: initiative-sovereign
covers: ["FR3", "FR19"]
status: done
risk: medium
---

# Appliance Resilience, Safe Updates & System Administration

## Description

The user can rely on unattended scheduled container updates with automatic 180s health verification and atomic rollbacks, trigger manual one-click rollbacks for any service, manage system settings with confirmation protections, and operate the entire appliance in English, German, Spanish, or French.

## Outcome

All stories for Epic 6 (Appliance Resilience, Safe Updates & System Administration) are completed and verified in the Sovereign appliance repository.

## Requirements

- **FR3 (parent FR3):** Epic 6 - Automated Maintenance & Rollback Engine (Scheduled 3:00 AM updates, pre-update SQLite/compose snapshots, 180s healthcheck verification, one-click manual rollback)
- **FR19 (parent FR19):** Epic 6 - Multi-Language UI & Documentation (English, German, Spanish, French language selector, browser language autodetection, translated guides)

## Done when

- All entries in `tickets/tickets.toml` have status `done` and verified tests.

## References

- parent — _bmad-output/initiative-sovereign/initiative-sovereign.md, section Requirements
- archive — _bmad-output/initiative-sovereign/archive-v6/epics.md

## Notes

- Decision: Migrated from BMad v6 Epic 6 (status: `done`).
- Retrospective: `_bmad-output/initiative-sovereign/tickets/epic-appliance-resilience-safe-updates-and-system-admin/epic-appliance-resilience-safe-updates-and-system-admin-retrospective.md`
