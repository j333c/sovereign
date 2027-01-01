---
type: epic
title: "Physical Disc Automation & Off-Peak Transcoding Queue"
parent: initiative-sovereign
covers: ["FR7", "FR8"]
status: done
risk: medium
---

# Physical Disc Automation & Off-Peak Transcoding Queue

## Description

The user can slide Blu-ray, DVD, or Audio CD discs into the server's optical drive to have them automatically ripped, tagged with cover art and metadata, and auto-ejected, while a scheduled background transcoding queue converts raw imports into standardized direct-play files and space-efficient iPad mobile profiles during off-peak hours.

## Outcome

All stories for Epic 3 (Physical Disc Automation & Off-Peak Transcoding Queue) are completed and verified in the Sovereign appliance repository.

## Requirements

- **FR7 (parent FR7):** Epic 3 - Optical Disc Automated Ingestion (10s optical drive polling, automated disc rip staging, `KEYDB.cfg` Blu-ray decryption support, TMDb/IMDb/MusicBrainz metadata query, auto-eject)
- **FR8 (parent FR8):** Epic 3 - Scheduled Transcoding Queue (Off-peak 01:00–07:00 batch queue, standardized H.264/H.265 MP4 direct-play pre-encoding, 720p/1080p iPad mobile offline profiles)

## Done when

- All entries in `tickets/tickets.toml` have status `done` and verified tests.

## References

- parent — _bmad-output/initiative-sovereign/initiative-sovereign.md, section Requirements
- archive — _bmad-output/initiative-sovereign/archive-v6/epics.md

## Notes

- Decision: Migrated from BMad v6 Epic 3 (status: `done`).
- Retrospective: `_bmad-output/initiative-sovereign/tickets/epic-physical-disc-automation-and-off-peak-transcoding/epic-physical-disc-automation-and-off-peak-transcoding-retrospective.md`
