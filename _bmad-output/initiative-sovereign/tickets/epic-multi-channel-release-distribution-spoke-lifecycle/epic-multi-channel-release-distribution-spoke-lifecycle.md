---
type: epic
title: "Multi-Channel Release Distribution, Spoke Lifecycle & Governance Pipeline"
parent: initiative-sovereign
covers: ["FR23", "FR24", "FR25", "FR26"]
status: done
risk: medium
---

# Multi-Channel Release Distribution, Spoke Lifecycle & Governance Pipeline

## Description

The user and appliance administrator can select and receive targeted update streams (Stable, Security-only, Preview) with git-native rate-limit-free discovery, rely on unattended 3:00 AM updates with pre-upgrade snapshots and 180s health verification, receive explicit warnings when switching to experimental preview channels, and benefit from pinned, automated spoke container dependency governance across planned release branches.

## Outcome

All stories for Epic 10 (Multi-Channel Release Distribution, Spoke Lifecycle & Governance Pipeline) are completed and verified in the Sovereign appliance repository.

## Requirements

- **FR23 (parent FR23):** Epic 10 - Multi-Channel Release Distribution & Update Selection (`Stable`, `Security-only`, and `Preview` streams in Settings UI and `install.sh --channel`, `/data/state/update_channel` bootstrap seeding, monotonic "Graduating to Stable" hold guard, persistent overnight update banner state)
- **FR24 (parent FR24):** Epic 10 - Git-Native Update Discovery & Polling Engine (Hourly `git ls-remote --tags --refs origin` polling over Smart HTTP in `/opt/sovereign`, SemVer 2.0.0 numeric `-rc.<N>` precedence, shallow tag fetch for annotated changelog summaries)
- **FR25 (parent FR25):** Epic 10 - Preview Forward-Migration Safeguard & Destructive Warning Modal (Amber `DestructiveModal` with localized `"PREVIEW"` confirmation tokens validated on client and backend, secondary amber `"Preview Channel Active"` header pill)
- **FR26 (parent FR26):** Epic 10 - Upstream Spoke Dependency Governance & CI Tag Auditing (Pinned SemVer tags for spokes/Caddy and `^b[0-9]{4,}$` build tags for `llama.cpp`, automated daily CI registry audit PRs targeting `release/v<MAJOR>.<MINOR>`, `scripts/publish-release.sh`, dual-remote tag parity verification)

## Done when

- All entries in `tickets/tickets.toml` have status `done` and verified tests.

## References

- parent — _bmad-output/initiative-sovereign/initiative-sovereign.md, section Requirements
- archive — _bmad-output/initiative-sovereign/archive-v6/epics.md

## Notes

- Decision: Migrated from BMad v6 Epic 10 (status: `done`).
- Retrospective: `_bmad-output/initiative-sovereign/tickets/epic-multi-channel-release-distribution-spoke-lifecycle/epic-multi-channel-release-distribution-spoke-lifecycle-retrospective.md`
