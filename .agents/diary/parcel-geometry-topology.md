# Geometry evidence and repair boundaries

- **Unrelated source finding:** A historical isolated import stored 28 parcels with self-touching source rings for which `ST_IsValid` was false. Replay preserved their EWKB and topology results without quarantine; this is distinct from the free-hole defect, and the count was not remeasured during cleanup.
- **Out-of-scope decision:** Source self-intersection repair and broader persistence rejection need a separate geometry decision. Do not silently omit, repair, or reclassify retained source shapes to make verification pass.
- **Scope tangent:** Complete intersections and topology in the stored coordinate system before transforming measured geometry. The current soil join follows that order; the older architecture note does not prove another measurement path is correct or still defective.
- **Out-of-scope decision:** Soil repair audits ran as SQL in disposable databases and did not select a production repair policy. The approved screening repair boundary does not authorize changes to county soil capture or raw geometry publication.
- **Out-of-scope decision:** Read-only agreement between geometry tools does not authorize source repair or an operator database reset. Earlier audits deferred test database isolation; retain the separate [operator-database incident](parcel-geometry-decisions.md) until cleanup is verified.

Consolidates `ingestion-gaps-live.md`, `parcel-geometry-architecture.md`, `soil-overlay-verification.md`, `soil-stored-overlay.md`, and `zoning-soil-triage.md`. The [topology plan](../../plans/parcel-geometry-topology.md) defines the broader work.
