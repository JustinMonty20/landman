# Migration consolidation

- **Skipped refactor:** Did not add multi-port support to the collector network relay. Collector-bearing PostgreSQL test packages use the existing loopback-only relay; the stored-only parcel API suite keeps its two-disposable-database setup.

- **Out-of-scope decision:** Kept the approved starting commit `862f3f7` instead of rebasing onto a moving `origin/main`. Comparison checks use that starting commit; upstream integration is outside this task.
