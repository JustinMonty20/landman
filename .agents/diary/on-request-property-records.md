# Private property-record boundaries

- **Out-of-scope decision:** Spatialest and DevNet website observations are private PostgreSQL records. Keep parsed observations, bounded evidence, and per-favorite settings separate from the four county tax-file imports and their artifact store.
- **Out-of-scope decision:** Manual checks and optional intervals share the private request queue. Intervals are off until enabled, and neither checks nor saved observations send messages; these capabilities now have application code, so they are not missing feature requests.
- **Scope tangent:** Source permission, retention rights, sustainable request rates, browser memory, and target-runtime Chromium compatibility still need deployment and source review. Synthetic fixtures and a prior single-parcel observation cannot establish those limits.
- **Out-of-scope decision:** Personal follow-up tasks and Clear all remain separate from website checks. Retain the UI placement correction and its current limits in [Research placement](property-record-research-placement.md).
- **Historical verification:** Fixture-only Go, database, Chromium, and UI checks were recorded under `artifacts/verify/property-record-checks/` and `artifacts/verify/ui-evidence/property-record-checks/`. They did not include live website calls or deployed browser capacity checks; this cleanup does not renew those results.

See `docs/private-property-records.md` for the source and deployment limits.
