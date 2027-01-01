---
type: epic
title: "Private Document Archiving & Smart Home Alert Bridge"
parent: initiative-sovereign
covers: ["FR11", "FR12", "FR13"]
status: done
risk: medium
---

# Private Document Archiving & Smart Home Alert Bridge

## Description

The user can ingest paper mail and invoices via smartphone scanner apps or email forwarding into a centralized Paperless-ngx archive with automated OCR, and receive urgent reminders on our home wall tablet or email when contractual deadlines or bills are approaching.

## Outcome

All stories for Epic 4 (Private Document Archiving & Smart Home Alert Bridge) are completed and verified in the Sovereign appliance repository.

## Requirements

- **FR11 (parent FR11):** Epic 4 - Centralized Document Management (Integrated Paperless-ngx container, concurrency-capped OCR workers `max(1, physical_cores/2)` at `nice -n 10`, full-text search indexing, standard filesystem storage)
- **FR12 (parent FR12):** Epic 4 - Multi-Channel Document Ingestion (Paperless mobile app compatibility, automated IMAP/SSL email polling with credentials to archive PDF attachments)
- **FR13 (parent FR13):** Epic 4 - Smart Home & Notification Event Bridge (Deterministic regex date/amount parser + nightly LLM extraction, Home Assistant webhook/MQTT alerts, email digest notifications for impending deadlines)

## Done when

- All entries in `tickets/tickets.toml` have status `done` and verified tests.

## References

- parent — _bmad-output/initiative-sovereign/initiative-sovereign.md, section Requirements
- archive — _bmad-output/initiative-sovereign/archive-v6/epics.md

## Notes

- Decision: Migrated from BMad v6 Epic 4 (status: `done`).
- Retrospective: `_bmad-output/initiative-sovereign/tickets/epic-private-document-archiving-and-smart-home-alert-br/epic-private-document-archiving-and-smart-home-alert-br-retrospective.md`
