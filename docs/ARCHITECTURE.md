# Landman application architecture

Landman helps a buyer evaluate parcels in Union County, North Carolina. It keeps county evidence separate from the buyer's private research and lead history. This document describes the application in this repository. See [AWS deployment](aws-deployment.md) for the proposed `dev` environment, costs, and acceptance checks.

## Processes and data

```mermaid
flowchart LR
    Buyer[Buyer] --> UI[SvelteKit UI]
    UI -->|Same origin| API[Go API]
    API --> Auth[Google sign-in]
    API --> DB[(PostgreSQL with PostGIS)]
    County[Public sources and operator files] --> Jobs[Union ingestion jobs]
    Jobs --> Evidence[Retained source evidence]
    Jobs --> DB
    DB -->|Queued work| Worker[Property record worker]
    Worker -->|Private observations| DB
```

| Entry point | Responsibility |
| --- | --- |
| [`ui/`](../ui/) | Build the static parcel map, research panels, saved leads, and tasks. |
| [`cmd/api/`](../cmd/api/) | Authenticate users, serve parcel evidence, and enforce ownership of private records. Starting the API does not import county data. |
| [`cmd/landman/`](../cmd/landman/) | Run manual imports, independent schedules, repairs, replay, and derived jobs. |
| [`cmd/property-records/`](../cmd/property-records/) | Claim private research requests and refresh due records independently of the API. |

PostGIS adds spatial queries to PostgreSQL. The database also stores job attempts, publication state, sessions, and private records. Apply [schema migrations](../db/migrations/) before starting the processes. An empty schema contains no county parcels. Follow the [local setup instructions](../README.md) to start the application.

## County evidence

`cmd/landman` constructs source clients and job definitions explicitly. Each Union ingestion entry point uses `jobs.Runner.Run` with a stable job ID. Register a new job in the command that owns its execution. Keep source parsing, validation, and publication in the county job. See [Union jobs](union-jobs.md) for commands, limits, and schedules.

A job attempt and a published dataset are different records. Check the publication result before using the data. Use [parcel evidence](parcel-evidence.md) to trace captures, quarantined records, and repairs. Replay requires retained inputs and the metadata that the source job expects. It does not replace a backup of private records.

- **Spatial changes.** A parcel boundary can change without a change to the owner or value. Refresh dependent soil evidence when parcel or soil geometry changes. Use the stored soil set instead of requesting another county soil import.
- **Qualification.** Zoning and roads have independent imports. Qualification uses stored data. Check [vacancy admission](vacancy-admission.md) before interpreting assessment coverage. Missing evidence does not prove vacancy.
- **Tax.** The manual job accepts four operator files and publishes each file separately. See [tax reconciliation](tax-unmatched-review.md). The proposed S3 trigger is not a local input mode.

## Browser and private work

The UI and API have separate builds but share one browser origin. The origin includes scheme, host, and port. Follow the [login contract](application-login.md) for cookies, callbacks, and write protection. See the [parcel API](parcel-api.md) for map and detail responses.

The [property-record worker](private-property-records.md) stores private observations in PostgreSQL. These observations are not county tax files. Keep [owner contact research](owner-contacts.md) separate from personal notes and lead state. The buyer writes notes to owners outside Landman.

The [reminder simulation](parcel-follow-up-stubs.md) records a result without sending a message. The [V1 release requirements](../plans/v1.md) still require verified buyer reminders and end-to-end checks. A working development environment does not establish V1 readiness.
