# Parcel publication and performance follow-ups

- **Out-of-scope decision:** Keep whole-scan parcel publication. Parts of one parcel can occur on different pages; page commits can publish incomplete geometry, so persistent staging and restart support need a separate design.
- **Scope tangent:** A historical failed-import retry spent 41 seconds on 59 statistics updates. Changing the 2,000-part update interval needs cold-import and failed-import retry measurements, not only a warm run.
- **Historical verification:** Runs on 2026-11-14 and 2026-11-15 hit the then-current ten-minute deadline during parcel import or derived screening. Later runs fetched parcels quickly but still timed out in screening; these results do not establish current source speed or present command limits.
- **Historical evidence:** The saved runs used `artifacts/verify/20261114T230615-21306`, `artifacts/verify/20261115T040419Z-8693`, and `artifacts/verify/20261115T111044-10364`. They are ignored local evidence; a path in this note does not prove the receipt still exists.
- **Out-of-scope decision:** Keep verification containers and databases isolated between tasks. Do not expand another task's permitted container names or treat a later screening retry as proof that the original full import completed.

Consolidates the measured import and screening history from `maintain-verify-landman.md`. The old CLI recipe and seed-version notes are not current operator instructions.
