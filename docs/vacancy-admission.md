# Vacancy likelihood

Vacancy likelihood ranks parcels for research. It does not establish occupancy, legal use, or the absence of a building.

## Calculate likelihood

Apply the [database migrations](database-migrations.md) through version 17. Set `DATABASE_URL` for the migrated database. After the source imports, run this command:

```sh
./landman run union.gis.vacancy_assessments
```

This job uses stored data. It does not contact the county. The aggregate import does not run this job. Run it again after a source changes. No external policy file, approval record, or manual database change is necessary.

## Interpret the result

Each category gives at most one signal. A signal supports vacancy, opposes vacancy, or is unused. A missing value is not zero.

| Category | Supports vacancy | Opposes vacancy | Examples of unused evidence |
| --- | --- | --- | --- |
| Parcel | Year built and square footage are both zero | Either value is positive | Incomplete zero values or an ambiguous parcel record |
| Appraisal | The reported building value is zero | The reported building value is positive | No matching appraisal, missing value, or conflicting amounts |
| Mapped structures | No footprint overlaps the parcel and the source covers the parcel | A current footprint overlaps the parcel | Missing layer, uncertain status, or ambiguous geometry |

A footprint is the mapped outline of a structure. Union captures do not establish coverage for each parcel. The map can show zero overlaps, but this observation does not increase likelihood without coverage evidence. A shared edge is not an overlap. The spatial check requires a shared area. A missing footprint layer does not qualify a parcel for the **No mapped structures** filter.

| Signals for vacancy | Signals against vacancy | Likelihood |
| --- | --- | --- |
| 2 or 3 | 0 | High |
| 1 | 0 or 1 | Medium |
| 2 | 1 | Medium |
| 0 | 1, 2, or 3 | Low |
| 1 | 2 | Low |
| 0 | 0 | Unknown |

For example, a parcel with zero year built, zero square footage, and zero assessed building value has two supporting signals. If the footprint layer is unavailable, the likelihood is High. If a current footprint overlaps that parcel, the likelihood is Medium. The parcel details show the evidence used for the result.

## Union County source checks

A multipart parcel has more than one retained source feature. Its vacancy facts use the maximum valid reported year and square footage across those features. Any positive value opposes vacancy. Both fields must be zero on every feature to support vacancy. Missing or empty source features cannot establish parcel identity.

The parcel fields are `YEARBLT` and `SQFT`. The appraisal signal uses the newest usable `AV` year in the current capture. It excludes `PY` rows and does not use an older year for an individual parcel. Identical reported amounts count once. Land value and unpaid taxes do not contribute. The reported year is not necessarily the official effective year.

The structures and appraisal checks are independent. Inspect `vacancy_validation_result` for the source, capture, generation, decision, and reason. A rejected source cannot supply a signal. A capture that is not current cannot replace the current observation. A change to a source or parcel can invalidate a result before the next calculation.

The assessed-value importer walks bounded identifier ranges. It retains incomplete responses for diagnosis but excludes their rows from publication. It checks for missing or negative identifiers before and after capture. Changes to counts or bounds are warnings. A complete walk does not establish that every row existed at the same instant. A generation with `temporal_uncertain` cannot supply appraisal evidence.

Live capture and offline replay use the same versioned request sequence. Historical captures retain their original parsers and rejection rules. The existing page, row, receipt, byte, and time limits apply. Invalid responses, unresolved incomplete ranges, and exceeded limits stop publication of that source.

The geometry check accepts Web Mercator identifiers 102100 and 3857. It preserves multiple polygons and holes. An invalid outline is not evidence of absence. Source counts alone do not establish geographic coverage. The retrieval time is not the source date. Local tests do not establish countywide release readiness.
