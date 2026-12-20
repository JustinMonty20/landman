# Soil evidence limits and deferred changes

- **Out-of-scope decision:** Keep raw values and typed unavailability when SDA metadata does not verify ancillary domains. Null or unverified values do not imply favorable soil conditions; type component observations only when source units are verified.
- **Historical source finding:** Web Soil Survey showed Union tabular version 27 while Soil Data Access showed 28. The operator accepted a three-key, nine-rating comparison with a visible version warning; it did not establish matched revisions or full-dataset equivalence.
- **Scope tangent:** Preserve source/rule-revision-specific canonical upserts as a separate engineering proposal. Component facts and measured observations were later normalized; the old JSON-only checkpoint is not pending work.
- **Scope tangent:** County soil canonical geometry, USDA survey-date provenance, and soil correction replay remained findings from the earlier ingestion review. Retain these as unverified follow-ups; changes need focused publication and integration checks.
- **Out-of-scope decision:** Screening uses an approved table lock to protect publication from concurrent parcel insertion. Its delay to parcel writers remains a tradeoff, not a request to remove the lock.
- **Historical verification:** Full-county timings are recorded in the [soil performance report](../../plans/soil-5-perf.md). They do not prove present runtime or an unchanged source revision; failed reviewer-tool setup is not a review verdict.

Consolidates the soil findings from `astra-review-repairs.md`. Reviewer configuration issues are in [verification follow-ups](verification-skill-maintenance.md).
