# Property-record placement and link evidence

- **Out-of-scope decision:** The operator corrected placement: source fetch controls and saved observations belong in parcel Research beside external links. Tasks should list enabled schedules, not every favorite or the observation viewer; this supersedes the first Tasks-viewer decision.
- **Unrelated UI mismatch:** Current code puts `ParcelRecords` in Research but still puts `ParcelRecordSchedule` in the parcel Tasks tab. Preserve this as an unresolved difference from the recorded correction; do not claim that the whole placement change is delivered.
- **Out-of-scope decision:** Keep the private collector, worker, schema, and county ingestion separate from UI placement. Filter enabled schedules before pagination, and keep personal follow-ups independent.
- **Historical source limit:** Direct Spatialest and DevNet parcel links, plus the satellite link, now exist in the browser. The earlier missing-link proposal is superseded; real county navigation and supported tax-year evidence must still support the link contract.
- **Historical verification:** Parcel-evidence fixtures and migration checks used `artifacts/verify/ui-evidence/` and disposable databases. A shell expansion mistake also migrated the maintenance `postgres` database in that disposable container; no operator database was involved, and that database must not be reused as a test database.

Consolidates placement history from `on-request-property-records.md` and repeated deep-link notes from `parcel-evidence-value.md`. Preview-port issues are in [verification follow-ups](verification-skill-maintenance.md).
