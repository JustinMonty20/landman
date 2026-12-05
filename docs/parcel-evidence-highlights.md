# Parcel evidence geometry

## Buyer controls

Select **Show on map** beside a mapped zoning district, jurisdiction, flood result, or nearest-road result. A nearest-road selection includes all tied features. A flood result can include multiple contributing source features.

The selected evidence uses a separate map source. Violet shows source geometry. Green shows polygon overlap with the parcel. Amber shows the selected parcel boundary. The normal overlay can remain hidden. The selection does not change layer switches, filters, the map position, matching parcels, or private records. Use the map zoom controls to inspect geometry outside the current view.

Use **Clear evidence highlight** to remove the selection. A new parcel selection also removes it. Late responses cannot restore a cleared or replaced selection. A source-version mismatch removes the geometry and shows an explanation. Missing geometry, stale evidence, request failures, and display limits also have text explanations.

## Stored read

Use `GET /api/v1/parcels/{id}/evidence` with an authenticated application session. The endpoint reads stored data only. It does not contact county or FEMA services. It does not change discovery filters, assessments, or private records.

Supply these query parameters:

| Parameter | Value |
| --- | --- |
| `kind` | `zoning`, `jurisdiction`, `roads`, or `flood` |
| `version` | The assessment `generation_id`, or the flood `release.id` |
| `geometry` | The detail result's `geometry_fingerprint`, which identifies the stored parcel shape |
| `feature` | A contributing source ID. Repeat this parameter to select multiple contributors. |
| `layer` | The source layer ID. Required for zoning and jurisdiction only. |

Zoning and jurisdiction IDs come from the stored assessment hits. Road IDs come from the stored nearest-road ties. Each grouped flood result returns its contributing IDs in `source_ids`. Do not obtain IDs through a point search.

The response is a GeoJSON feature collection. GeoJSON is the JSON format for geographic features. Each feature has `role`, `kind`, and `version` properties. Source and overlap features also have `source_id`. Zoning and jurisdiction features have `layer_id`.

| Role | Geometry |
| --- | --- |
| `source` | The complete contributing source feature |
| `overlap` | The polygon intersection with the parcel. Roads have no overlap polygon. |
| `parcel` | The selected parcel boundary polygon |

The response also returns `parcel_id`, `version`, and `geometry_fingerprint`. The read uses one database snapshot: all reads see the same committed data. Polygon intersection occurs in the stored source coordinate reference system. Only completed geometries are transformed to longitude and latitude. Display geometry does not replace stored assessment measurements.

## Rejection and limits

The endpoint rejects a changed parcel shape, a changed source version, or stale county assessments. County freshness includes method changes, source age, failed refreshes, and road boundary-source changes. A selected county feature must belong to the parcel assessment. A selected flood feature must have positive polygon overlap with the parcel in the requested active release.

Limits apply to each request:

- At most 64 source features. Duplicate IDs are rejected.
- At most 128 bytes per source ID.
- At most 100,000 input vertices across the source features and parcel.
- At most 1 MiB of encoded response data.
- At most eight seconds for the API request, including database reads.

No partial geometry is returned when a limit is exceeded. The endpoint does not simplify geometry to satisfy a limit.

| Status | Meaning |
| --- | --- |
| `400` | Invalid selection or parameters |
| `401` | No valid application session |
| `404` | Invalid parcel route or parcel not found |
| `409` | Parcel, source, or assessment version is no longer valid |
| `413` | Geometry exceeds a display limit |
| `422` | Parcel or contributing geometry is unavailable |
| `503` | Stored-data read failed |
