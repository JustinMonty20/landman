# Assessed-value capture limits

- **Out-of-scope decision:** Keep county requests sequential at one request per second. Concurrent requests need a separate source-policy and ordering decision.
- **Out-of-scope decision:** Keep qualification on its independent schedule, outside the default import command. Do not infer equal deadlines for scheduled, standalone, and aggregate jobs.
- **Scope tangent:** Numeric-range capture replaced the old single-page assessment gate. Each leaf still holds at most 2,000 rows; larger pages and broader retry-policy changes need separate validation.
- **Out-of-scope decision:** Count agreement detects observed drift, not a county snapshot. Fixture capture and replay do not establish live query support, source identity, year, coverage, or countywide readiness.
- **Scope tangent:** Keep capture and replay aligned with the retained revision. Current live traversal has no separate count-planning pass, and global count drift is diagnostic rather than a snapshot failure. Better diagnostics still do not identify historical changed parcels.
- **Unrelated test issue:** A combined PostGIS run failed in `TestReplayDerivedHandoffPersistsAcrossPendingScreening` after a vacancy package used the same database. The test passed alone in a fresh migrated database; retain package isolation for future checks.

Consolidates `assessed-value-error-details.md`, `assessed-value-statistics-capture.md`, `union-vacancy-assessment-pagination.md`, and `union-vacancy-ingestion.md`. The satellite link now exists; it is not a remaining feature request.
