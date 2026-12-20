# Parcel ingestion preservation and engineering options

- **Out-of-scope decision:** Keep the forward-only shared capture path. Preserve applied evidence migrations 24 through 26, existing data, and saved inputs; no legacy converter, fallback, or operator-file deletion was authorized.
- **Scope tangent:** The configured artifact store still uses `tax/<source>/sha256/<digest>` keys for parcel evidence. A neutral prefix needs compatibility work for stored references and tax contracts; one configured store is not multiple active stores.
- **Skipped refactor:** Parcel preparation retains verified pages and decoded records in memory. Preserve bounded staging and streaming as engineering proposals that need measured memory and publication tests.
- **Out-of-scope decision:** Keep multipart geometry publication atomic across the whole scan. Storage functions must use the caller's transaction; a second pool cannot join the importer transaction.
- **Out-of-scope decision:** Keep applied Goose files immutable and add new migrations for changes. Deferred `CountyID` branding is a separate type-safety option, not a new county feature.
- **Out-of-scope decision:** `SaveSales` permits a single-slot update without deleting omitted rows. `SavePart` handles the complete sale set and deletes omitted sequences; do not add a forwarding-only replacement API.
- **Skipped refactor:** Repeated sale sequences in one input slice use the unique-key update behavior. Rejecting duplicates would change that contract and needs a separate regression test.
- **Out-of-scope decision:** County extras use `json.RawMessage` to avoid a typed Union dependency in shared parcel readers. Preserve the encoding contract when changing the type.

Consolidates parcel decisions from `astra-review-repairs.md`, `county-id-package.md`, `parcel-sales-uuid-ids.md`, `save-sales-ingest.md`, and `spatialist-removal-and-critical-fixes.md`. Old wiring, missing-tool, and missing-features-array reports are not current defects.
