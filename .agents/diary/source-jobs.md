# Source job contracts and engineering proposals

- **Out-of-scope decision:** The runner owns exclusion and attempt history; each source owns capture, quarantine, and publication boundaries. Multipart parcels need whole-scan staging and dissolve; do not move their transaction into the scheduler or publish incomplete pages.
- **Out-of-scope decision:** A failed full scan restarts from the beginning. Persistent page cursors and mid-scan resume remain deferred engineering options, not required runner methods or approved product features.
- **Scope tangent:** Keyset paging and absent-parcel detection remain separate proposals. Ordered offset paging and stable counts do not prove a remote snapshot, and upserts alone do not establish completeness or retire absent records.
- **Scope tangent:** A persistent dispatch queue or crash-time backfill could improve derived-work recovery. The current contract uses manual derived retry or the next clean source success; preserve that limit rather than imply a durable queue exists.
- **Scope tangent:** Move county command composition out of `main.go` when a second county needs the same command surface. This conditional refactor is not approval to add a county.
- **Out-of-scope decision:** Keep parcel and soil calendars independent and refresh derived soil evidence from stored inputs. The tax job owns four ordered manual file reads, matching and per-file evidence; it does not need four schedules or a second source download.
- **Historical performance context:** The GIS default page size was set to 500 after a measured choice. The command later configured 2,000; an old default or importer argument is not the effective limit for every source.
- **Out-of-scope decision:** Cloud deployment, process supervision, and monitoring need their own runtime decision. Development commands and container packaging do not establish unattended operation.

Consolidates `default-all-sources.md`, `gis-page-size.md`, `ingestion-gaps.md`, and the queue proposal from `union-independent-schedules.md`. Preserve source-specific identities and publication rules in the [runner plan](../../plans/source-jobs-runner-scheduler.md).
