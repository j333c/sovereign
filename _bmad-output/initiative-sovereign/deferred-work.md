# Deferred Work Ledger

All items previously deferred during Epic 8 splitting have been implemented and closed:

- ~~**Story 8.2 — Ingestion Pre-Flight Capacity Guards & Peripheral Error Recovery**~~ — Completed in Epic 8 (`status: done` in `tickets/epic-operational-hardening-edge-case-resilience-and-ver/`).
- ~~**Story 8.3 — Critical Path Fault-Injection & Long-Running Stream Verification Suite**~~ — Completed in Epic 8 (`status: done` in `tickets/epic-operational-hardening-edge-case-resilience-and-ver/`).
- ~~**Story 8.4 — Multilingual Modal Token Validation & Hardware Calculator Baseline Fallback**~~ — Completed in Epic 8 (`status: done` in `tickets/epic-operational-hardening-edge-case-resilience-and-ver/`).

## Future Release Considerations

- **Optical DVD Ripping — Legal & Distribution Review (Deferred):** Keep third-party CSS decryption libraries (such as `libdvdcss`) strictly out of the public repository, default Dockerfiles, and published release artifacts until jurisdictional legal review is completed (e.g., DMCA / EU Copyright Directive anti-circumvention rules vary by country). Evaluate shipping optical ripping as an optional, separately activated add-on container (`sovereign-ripper`) using bring-your-own local libraries/keys (matching the existing `KEYDB.cfg` pattern), while keeping core unencrypted disc detection, UDF DVD classification, progress reporting, and remuxing/transcoding clean in the base appliance.

