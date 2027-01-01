---
type: epic
title: "Local AI Knowledge & Turnkey Inference Platform"
parent: initiative-sovereign
covers: ["FR14", "FR15", "FR16", "FR17", "FR18"]
status: done
risk: medium
---

# Local AI Knowledge & Turnkey Inference Platform

## Description

The user can chat privately with a turnkey local AI (Open WebUI) to query household records (direct RAG from Paperless-ngx with page citations) without cloud leaks, manage GGUF models and sampling intent presets in the Admin settings, and rely on dynamic GPU arbitration to surrender VRAM automatically when media tasks run.

## Outcome

All stories for Epic 5 (Local AI Knowledge & Turnkey Inference Platform) are completed and verified in the Sovereign appliance repository.

## Requirements

- **FR14 (parent FR14):** Epic 5 - Browser-Based Local AI Chat Interface (Pre-integrated Open WebUI interface, 100% offline chat, persona selection, chat history, localized system prompt)
- **FR15 (parent FR15):** Epic 5 - Managed LLM Inference Backend & Turnkey Default Setup (Managed `llama.cpp` container backend, on-demand container and GGUF model download from official upstream sources with SHA-256 validation, FlashAttention enabled, `-np 2` parallel slots, air-gapped, decoupled `/data/models`, GGUF magic check, safe HTTP 503 stub mode, 5 GB storage reservation guard, intent presets, two-lane request governor, GPU layer offloading slider, context size presets, CPU thread cap on CPU-only hosts, reload/logs controls)
- **FR16 (parent FR16):** Epic 5 - Single-Source-of-Truth RAG (Direct Paperless-ngx SQLite FTS5 queries without duplicate vector DB, Context Window Headroom Truncator with 512-token response buffer, document title and page citations)
- **FR17 (parent FR17):** Epic 5 - Standardized Shared AI Platform API (Internal OpenAI-compatible `/v1` endpoint from managed LLM backend, automatic endpoint injection into features)
- **FR18 (parent FR18):** Epic 5 - Active GPU & VRAM Arbitration & Day/Night Scheduling (Daytime 07:00–01:00 AI priority, nighttime 01:00–07:00 batch transcoding/OCR, admin UI schedule configuration, dynamic idle surrender <= 5 min releasing VRAM, daytime warm-up telemetry `status: warming_up`, split iGPU/dGPU routing)

## Done when

- All entries in `tickets/tickets.toml` have status `done` and verified tests.

## References

- parent — _bmad-output/initiative-sovereign/initiative-sovereign.md, section Requirements
- archive — _bmad-output/initiative-sovereign/archive-v6/epics.md

## Notes

- Decision: Migrated from BMad v6 Epic 5 (status: `done`).
- Retrospective: `_bmad-output/initiative-sovereign/tickets/epic-local-ai-knowledge-and-turnkey-inference-platform/epic-local-ai-knowledge-and-turnkey-inference-platform-retrospective.md`
