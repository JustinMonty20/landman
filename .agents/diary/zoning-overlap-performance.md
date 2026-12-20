# Zoning measurement results and proposals

- **Resolved performance finding:** Step 10 once reduced jurisdiction polygon precision for every parcel match. A 100-match sample took about 2.4 seconds with repeated preparation and 0.02 seconds with one preparation; source geometry is now prepared once.
- **Rejected change:** Extra retry indexes did not save time after index construction. Preserve this negative measurement before proposing the same indexes again.
- **Rejected change:** A separate `ST_Covers` check before each clip saved only 0.2 seconds on a 600-parcel sample. Do not add another geometry operation without a larger measured benefit.
- **Scope tangent:** Overlap tables still copy full polygons for matches. Measure temporary table size and step time before replacing copies with polygon IDs.
- **Verification limit:** Small disposable fixtures did not measure stored county assessment runtime. Preserve that limit before claiming throughput or county readiness.
- **Resolved diagnostics finding:** The shared precision check now reports parcel, layer, source, and area evidence for both zone and jurisdiction failures. The old jurisdiction-only diagnostic gap is not a remaining feature request.

Consolidates `zoning-conflict-performance.md`, `zoning-coverage-performance.md`, and `qualification-precision-retry.md`. These historical samples are not current benchmark results.
