---
type: epic
title: "In-House Media Streaming & Staged Ingestion Dropzone"
parent: initiative-sovereign
covers: ["FR2", "FR6", "FR9", "FR10"]
status: done
risk: medium
---

# In-House Media Streaming & Staged Ingestion Dropzone

## Description

The user can activate video streaming (Jellyfin) and audio/audiobook streaming (Navidrome & Audiobookshelf) with one click—downloading official upstream container images strictly on-demand—and copy media files into the household dropzone (`\\sovereign\drop` or web UI) with staged atomic ingestion and instant library refresh.

## Outcome

All stories for Epic 2 (In-House Media Streaming & Staged Ingestion Dropzone) are completed and verified in the Sovereign appliance repository.

## Requirements

- **FR2 (parent FR2):** Epic 2 - Feature Activation & Container Lifecycle (On-demand container downloads strictly from official upstream repos, memory limits, volume preservation)
- **FR6 (parent FR6):** Epic 2 - Media Landing Zone Drop (SMB network share `\\sovereign\drop` + web drag-and-drop, category subfolders, staged atomic ingestion, library refresh trigger)
- **FR9 (parent FR9):** Epic 2 - In-House Video Streaming (Pre-configured Jellyfin container, direct play primary path, hardware acceleration fallback QuickSync/NVENC/VAAPI, DLNA discovery)
- **FR10 (parent FR10):** Epic 2 - Audio Streaming, Party Playlists & Audiobooks (Dual container architecture: Navidrome for music/party playlists with Subsonic API, Audiobookshelf for audiobooks/podcasts with multi-device sync)

## Done when

- All entries in `tickets/tickets.toml` have status `done` and verified tests.

## References

- parent — _bmad-output/initiative-sovereign/initiative-sovereign.md, section Requirements
- archive — _bmad-output/initiative-sovereign/archive-v6/epics.md

## Notes

- Decision: Migrated from BMad v6 Epic 2 (status: `done`).
- Retrospective: `_bmad-output/initiative-sovereign/tickets/epic-in-house-media-streaming-and-staged-ingestion-drop/epic-in-house-media-streaming-and-staged-ingestion-drop-retrospective.md`
