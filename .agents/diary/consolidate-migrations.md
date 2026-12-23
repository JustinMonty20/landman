# Migration consolidation

- **Skipped refactor:** Did not add multi-port support to the collector network relay. Collector-bearing PostgreSQL test packages use the existing loopback-only relay; the stored-only parcel API suite keeps its two-disposable-database setup.

- **Out-of-scope decision:** Kept the approved starting commit `862f3f7` instead of rebasing onto a moving `origin/main`. Comparison checks use that starting commit; upstream integration is outside this task.

- **Out-of-scope decision correction:** Upstream integration is now explicitly in scope. Merge `3a9004b` without rewriting the initial consolidation commit; use its full 80-file chain as the fixed comparison reference and fold shape invalidation into the same 16 fresh-only domains.
