# Parcel API reference

The Go API serves stored Union County evidence under `/api/v1`. Send a valid same-origin application session cookie with every GET request. Responses set `Cache-Control: no-store`. Missing or revoked sessions return 401. Database authentication failures return 503. There is no write API. Apply the full [fresh-database baseline](database-migrations.md) before use. It does not upgrade the former migration chain. The application does not apply migrations at startup.

| Route | Response |
| --- | --- |
| `/api/v1/parcels/lookup?q=prefix` | Up to 20 parcel-number or address-prefix suggestions, independent of discovery. |
| `/api/v1/parcels?no_reported_dwelling=true` | Parcel summaries, matching count, optional `next_cursor`, and source stamp. With `discovery=browse`, an unfiltered request returns all parcels in pages. Without this mode or an active filter, `items` is empty and `count` is zero. |
| `/api/v1/parcels/map?bbox=west,south,east,north&zoom=12&no_reported_dwelling=true` | Neutral context and filtered match counts. Zoom below 13 returns 16 by 16 grid cells. Closer zoom returns up to 200 simplified geometries, or 413 instead of incomplete features. |
| `/api/v1/parcels/{id}` | Parcel summary, source identity, sale evidence, and location point. |
| `/api/v1/parcels/{id}/vacancy` | Dwelling report, mapped footprint count and area in square feet, assessed building value and vacancy tier. Missing measurements are unknown, not zero. |
| `/api/v1/parcels/{id}/tax` | Active-file bill amounts, reported delinquent balances by year, pipeline entries, and foreclosure cases. Money is a decimal string. `reported_delinquent_total` is null without active balance evidence, not zero due or a payoff quote. |
| `/api/v1/parcels/{id}/zoning` | Stored zoning overlap, jurisdiction, unmapped and ambiguous area, and source freshness; `available: false` when unpublished. |
| `/api/v1/parcels/{id}/roads` | Stored nearest-road assessment, bounded search state, county-edge warning and source freshness; `available: false` when unpublished. Distance is not legal access. |
| `/api/v1/parcels/{id}/soil` | Published soil assessment and its freshness, or `available: false` if no assessment exists. |
| `/api/v1/sources` | Parcel update time, active tax file identities, soil generations, latest job outcomes, and last clean imports. Artifact paths and raw errors stay private. |

Discovery accepts `min_acres`, `max_acres`, `vacancy_tier`, and `delinquent`. Acreage uses `parcels.mapped_acres`. Use `high`, `medium`, `low`, or `unknown` for `vacancy_tier`. These values indicate [vacancy likelihood](vacancy-admission.md), not verified vacancy. `delinquent=false` means no positive active balance row, not proof of no debt. List requests also accept `bbox`, `page_size` from 1 to 100, and `cursor`. Map requests require ordered WGS84 `bbox` within Web Mercator latitude limits and integer `zoom` from 0 to 22. Unknown or duplicate parameters return 400. Bounds apply to full geometry before display simplification.

Use the following boolean filters separately or together. They do not change the vacancy tier.

- `no_reported_dwelling=true` excludes parcels with a county structure type of Site Built Housing or Manufactured Housing. A housing report on any current parcel part counts. Missing or unidentified types remain in the results. A match does not prove that there is no home.
- `no_mapped_structures=true` requires current validated structure evidence with no overlapping footprint and no unresolved footprint data. A footprint is a mapped building outline. The filter excludes missing and uncertain evidence for both true and false. The area measures the union of the footprints inside the parcel, not floor space. A shared edge does not count as an overlap.

An appraisal refresh can make the vacancy tier unavailable while structure evidence remains current. The vacancy detail then returns `tier: unknown` and `available: false`, without stale classification facts. It retains current footprint measurements and their source generation and retrieval time. These measurements agree with `no_mapped_structures` until the structure or parcel evidence changes.

Each list or map response reads one database snapshot. A cursor binds to its filters and source stamp. A different stamp returns 400. The stamp is a refresh hint, not a retained snapshot between requests; separately fetched soil evidence has its own revision and freshness fields. The service caps serialized responses at 1 MiB and request work at eight seconds.

The `published_soil.soil_set_id` belongs to the returned screening run. The separate `current_soil_set_id` identifies the current geometry source. `geometry_set_changed` reports a difference. A failed refresh does not replace the run's source identity. A parcel repair does not replace the last clean full-import date.

Tax `fetched_at` values retain the stored file-observation time. The tax job reads operator-supplied files. These timestamps do not establish that the application downloaded a county file or that its balances remain current.

See [the measurement procedure](parcel-api-benchmark.md) and [the measured results](parcel-api-performance.md).

## Browse and filter parcels

Send `discovery=browse` to the list and map routes to include unfiltered parcels. With an active filter in browse mode, the close-zoom map returns only matching outlines. The list pages county matches unless you also send `bbox`. The map always requires `bbox` and `zoom`. In browse mode, unfiltered outlines start at zoom 13. Filtered outlines can start at zoom 12. Browse outlines contain `id`, `geometry`, and `match` only. The API returns 413 if the view exceeds 4,000 outlines or 1 MiB. Request zoom 11 with the same bounds and filters for a count grid.

Use `foreclosure=true` to match a record in either published foreclosure feed. The result does not establish an open case or an upcoming sale. Use `soil_type` with a map-unit key from `GET /api/v1/parcels/soil-types`. That route returns up to 500 named units from the active soil set. Soil type matches positive-area overlap. Edge or point contact does not count.

Send both `soil_use` and `soil_rating` to filter by mapped ratings. The uses are `conventional-septic`, `dwelling-without-basement`, and `dwelling-with-basement`. The ratings are `Not limited`, `Somewhat limited`, and `Very limited`. A match requires positive exclusive acreage in a current published assessment. Missing, stale, unrated, and ambiguous areas do not count. A rating does not establish site suitability.

The routes combine filters with logical AND. Keep the same filters when you send a list cursor. If the source stamp changes, start again without the cursor.

## Union County map overlays

See the [flood parcel API reference](flood-parcel-api.md) for flood category filters and match rules.

- `GET /api/v1/qualification/map?layer=zoning&overview=true` returns larger zoning areas and simplified jurisdiction boundaries from the published zoning generation.
- `GET /api/v1/qualification/map?layer=roads&overview=true` returns simplified centerlines for roads with a source class of Primary, Highway, or Expressway from the published roads generation.
- `GET /api/v1/flood/map?overview=true` returns simplified polygons grouped by zone code, subtype, and special flood hazard designation from the published FEMA release.

The zoning map also returns named point features for municipalities and extraterritorial jurisdictions (ETJs). Use the feature name as returned. Prefix municipality names with `municipality:` and ETJ names with `etj:`. For example, send `jurisdiction=etj%3AMonroe`.

The parcel list and parcel map accept `jurisdiction`. They return parcels with positive-area overlap with the named boundary. Edge and corner contact do not count. If a flood filter is also present, a parcel must meet both filters. The API returns `503` if it cannot find a published shape for the selected boundary.

Send the same `jurisdiction` value to `/api/v1/qualification/map?layer=zoning&overview=true` to get only the selected boundary and its label. The roads map returns up to 30 named point features for main roads. A label point is for display, not measurement.

`GET /api/v1/qualification/zoning?lon=-80.595&lat=34.995` returns the active zoning generation and the distinct stored districts at the selected point. It uses full stored polygons, not map shapes. Each district has a jurisdiction and the stored code, description, case reference, and source record date. Fields the source did not supply are empty strings. More than one district can be present. The result does not establish permitted use.

Overview requests do not accept `bbox` or `zoom`. The response sets `overview: true`. The shapes are for map display only. Blank areas do not establish that zoning or flood data is absent or that a road does not exist. For more detail, omit `overview` and send `bbox` and `zoom`. The existing feature and response limits apply. The UI uses the county overview if a detail request exceeds a display limit.
