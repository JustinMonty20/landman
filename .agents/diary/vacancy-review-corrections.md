# Vacancy evidence and performance follow-ups

- **Out-of-scope decision:** Source fixtures do not establish countywide structures coverage, status meanings, assessed-value row selection, year, or source currency. Keep unresolved evidence unknown until source validation establishes the required contract; the old `likely_vacant` authority claim was superseded by the tier cutover.
- **Scope tangent:** Keep back-tax evidence separate from vacancy classification. A dated delinquent publication is not a current payoff, and billed tax is not proof of an unpaid balance.
- **Out-of-scope decision:** County-scoped topology revision conservatively withdraws all Union vacancy tiers after a relevant parcel geometry or identity change. It avoids spatial dependency work on reads but can create a write hotspot during bulk imports.
- **Scope tangent:** The list cursor stamp computes parcel row versions across the county for correctness. Measure representative pagination and import timings before selecting a revision or dependency-index change; small importer fixtures do not measure the read-side cost.
- **Out-of-scope decision:** The schema-56 historical fixture has no persisted OBJECTID identity map. It cannot reconstruct an earlier differently named parcel from a failed fallback-PID capture; current replay-transition tests do not establish that missing historical linkage.
- **Scope tangent:** One-run 500-part timings and separate 10,000-row synthetic trigger timings do not establish county throughput. Preserve alternating samples and stage profiling as engineering work before changing the publication trigger.
- **Unrelated verification limit:** Earlier full parcelstore checks rejected a task's disposable database name in unrelated owner-label and geometry tests. Targeted writer checks passed separately; that result is not a full package-suite pass.

Consolidates `vacancy-building-tax-evidence.md` and `vacancy-tier-classifier.md`. Current source-capture limits are in [assessment capture](assessed-value-count-gate.md).
