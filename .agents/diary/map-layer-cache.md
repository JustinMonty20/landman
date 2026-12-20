# Map cache follow-ups

- **Scope tangent:** Countywide map counts still require countywide spatial work. Preserve source-versioned aggregates and vector tiles as engineering proposals if measured UI limits need them; see the [map cache plan](../../plans/map-layer-cache.md).
- **Out-of-scope decision:** A response stamp detects a refresh but does not retain a database snapshot across requests. Keep source stamps, exact filter counts, and failure status distinct from cached display geometry.
- **Out-of-scope decision:** Keep session caching outside map caching. Measure session queries separately because session caching changes how quickly the API detects revocation; access checks must still precede shared geometry reads.

Consolidates `parcel-data-api.md`. This proposal does not add a data service or authorize new layers.
