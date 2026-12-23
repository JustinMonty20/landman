# Landman

Landman is a private research application for land acquisition. It helps a buyer find parcels, compare source evidence, and manage properties worth further investigation.

The current data integration focuses on **Union County, North Carolina**. Other county outlines provide regional context; they do not imply that parcel ingestion is configured for those counties.

**Stack:** Go, SvelteKit, TypeScript, Skeleton, MapLibre GL, and PostgreSQL/PostGIS. PostGIS adds geographic queries to PostgreSQL.

## The problem

Parcel research spans county maps, tax files, property websites, owner-contact services, and personal notes. These sources use different identifiers, formats, and update schedules. A missing record can look like a negative result. A mailing address can be mistaken for a property address. A web search result can be mistaken for an owner.

Landman brings this evidence into one workflow. It keeps source dates, missing information, and uncertain matches visible. The goal is to help the buyer decide what to investigate next, not to replace title research, surveys, zoning approval, or a current tax payoff quote.

## The buyer workflow

1. **Discover parcels.** Search the map and list. Filter by acreage, owner-name signals, reported tax evidence, flood information, and soil evidence.
2. **Inspect the evidence.** Read stored parcel details and compare source information. Layer visibility and parcel filters are separate controls.
3. **Save a lead.** Select the star to add a parcel to the private Leads board. Move cards through explicit lead states and keep private notes.
4. **Research the property.** Open a saved parcel's **Research** tab to fetch and review private property-record observations. Collection requires an explicit action or an enabled schedule; opening the tab does not fetch source websites.
5. **Research the owner.** Open **Owner details** from the lead card's action menu. Choose Enformion person search or Brave Search. A stored entity-name match hides and blocks new paid person searches, but Brave remains available. Saved Enformion history stays readable.
6. **Track the next action.** Use the card's **Follow-up tasks** menu item or the parcel's Tasks tab. The account Tasks page shows personal follow-ups and enabled property-check schedules.

The **Owner contacts** hover shows a short, read-only summary of saved names, phone numbers, and email addresses. It does not run a search. Contact candidates remain unreviewed until the buyer checks them.

Handwritten notes and contact with owners remain external manual actions. The application does not send owner outreach, prepare mailing campaigns, or export mailing lists.

## How the system works

Landman separates shared county evidence from private account records.

- **Ingestion jobs** capture, validate, and store source data. The shared job runner records attempts and prevents overlapping runs of the same job. Supported paths retain source evidence for replay. Parcel publication uses a database transaction so an incomplete scan does not publish partial parcel geometry.
- **The Go API** reads PostGIS, validates Google sign-in sessions, and enforces account ownership of private records. It serves bounded map responses and paged parcel lists. Research actions use server-side credentials.
- **The SvelteKit UI** provides discovery, parcel details, Leads, and Tasks. Skeleton supplies standard controls and shared interaction behavior. MapLibre GL renders the map.
- **Private research** is separate from county imports. Saved property observations and contact candidates belong to an account. Brave results remain transient; they are not saved as contact records or search history.

```mermaid
flowchart LR
    Sources[County GIS, USDA, and operator files] --> Jobs[Go ingestion jobs]
    Jobs --> DB[(PostgreSQL and PostGIS)]
    UI[SvelteKit UI] <-->|Same-origin API requests| API[Go API and session checks]
    API <--> DB
    API -->|Explicit research actions| Research[Property websites, Enformion, and Brave]
    Google[Google sign-in] <--> API
```

The API does not start county imports when it starts. The ingestion executable has a separate lifecycle and separate source schedules.

## Requirements

For local development, install:

| Requirement | Purpose |
| --- | --- |
| Go 1.26 or newer | Build and run the API and ingestion executable. |
| Node.js 24.x and npm | Install and run the SvelteKit UI. This matches CI and the locked dependency requirements. |
| Docker Engine and Docker Compose v2 | Run local PostGIS and the migration tool. |
| Poppler, with `pdftotext` on `PATH` | Parse tax PDFs and run the Go PDF fixture tests. |
| GNU Make and a POSIX shell | Run the setup commands below. |
| Google web application credentials | Enable sign-in to the normal application. |
| A current browser with WebGL graphics support | Use the map. The coverage page provides county navigation when WebGL is unavailable. |

The supplied Compose file uses `postgis/postgis:18-3.6-alpine`. Its current `5432:5432` mapping publishes the database on all host interfaces. Restrict it to loopback as shown below before starting it. The API uses **8080** and the UI uses **5173**.

Install Poppler through your operating system's package manager. Its package is `poppler-utils` on Debian/Ubuntu and `poppler` on Arch Linux or Homebrew. The API also needs outbound HTTPS access to `accounts.google.com` at startup to read Google's identity configuration. Browser fixture tests do not need this connection.

A clone does **not** include a populated county database, operator tax files, provider credentials, or a hosted demo. Browser tests use small fixtures and can run without live county data or Google credentials.

## Run locally

The commands below assume a fresh local setup. Do not replace an existing `.env` or run database setup against a database you have not identified.

### 1. Configure the application

From the repository root:

```sh
cp .env.example .env
```

For a fresh local database, replace the example password with a unique, URL-safe password. Update `POSTGRES_PASSWORD` and the password component of both `POSTGRES_URL` and `DATABASE_URL` to match. Keep the default username, database names, and port for these instructions. Changing `.env` does not reset the password in an existing database volume.

Set these Google sign-in values in `.env`:

```dotenv
GOOGLE_CLIENT_ID=your-google-web-client-id
GOOGLE_CLIENT_SECRET=your-google-client-secret
GOOGLE_REDIRECT_URI=http://127.0.0.1:5173/auth/google/callback
AUTH_ALLOWED_EMAILS=you@example.com
```

In Google Cloud, create a web application client. Configure:

- Authorized JavaScript origin: `http://127.0.0.1:5173`.
- Authorized redirect URI: `http://127.0.0.1:5173/auth/google/callback`.
- Test users, if the Google application is in Testing.

Use the client ID and secret from that Google client. Replace the example email with your Google account. `AUTH_ALLOWED_EMAILS` is a comma-separated list of approved accounts. It is required even if the account is a Google test user. An empty client ID, client secret, or account list prevents API startup.

Keep secrets in the root `.env`. Do not commit them or put them in browser code or `VITE_*` variables. Use `127.0.0.1` consistently; changing between it and `localhost` changes the application origin.

### 2. Start PostGIS and apply migrations

In `docker-compose.yml`, under `services.postgis`, replace the existing `ports` entry with:

```yaml
ports:
  - "127.0.0.1:5432:5432"
```

Keep the other service settings. Replace the old mapping; do not add a second mapping. This limits the database listener to the local machine. Keep ports 5432, 8080, and 5173 free for this setup.

```sh
docker compose up -d --wait postgis
docker compose exec -T postgis sh -c \
  'until pg_isready -h 127.0.0.1 -U "$POSTGRES_USER" -d postgres; do sleep 1; done'
make -s db-create
make -s migrate-up
make -s migrate-version
```

The connection check waits for the final database listener, not the temporary server used during first initialization. Compose starts the maintenance database, `postgres`. `db-create` creates the application database, `landman`, if it does not exist. Migrations create the schema; they do not load parcel data. The 16 domain migrations are a [fresh-database baseline](docs/database-migrations.md), not an upgrade for databases that used the former 80-file chain. Baseline downgrades are blocked. Do not reset an existing database or edit Goose history to apply them. The API does not apply migrations automatically.

The application and migration targets and Compose read the root `.env`. Migration targets run Goose, the SQL migration tool, in a Docker container that shares the PostGIS container's network. Only the verification suite needs a local Goose executable. Use `make -s` to suppress recipe output that can contain database connection settings.

The checked-in Compose mapping and the local replacement above both use a fixed host port. Changing `POSTGRES_PORT` alone does not change that mapping. If you change the mapping, distinguish the host connection used by Go from the container connection used by the Make database targets. The Make database targets still use port 5432 inside the container.

### 3. Start the API

From the repository root:

```sh
make -s api
```

Leave this terminal running. The API listens on `127.0.0.1:8080`. This target loads server settings from `.env`; a plain `go run ./cmd/api` does not load that file by itself.

### 4. Start the UI

In a second terminal, start from the repository root:

```sh
cd ui
npm ci
npm run dev
```

Open **http://127.0.0.1:5173/** and sign in with an approved Google account.

The browser uses one origin: the same scheme, host, and port. Vite forwards `/api/*` and `/auth/*` to the Go API. Use the UI URL for sign-in, not port 8080. Both processes must be running. Restart the API after changing server settings.

### 5. Load data separately

An empty migrated database can start the application, but it cannot show county parcels until data is imported. Ingestion is not part of API or UI startup.

From the repository root, build the ingestion executable when needed:

```sh
go build -o landman ./cmd/landman
```

The executable reads environment variables; building it does not load `.env`. Review the [Union job guide](docs/union-jobs.md) before running it. That guide covers source jobs, explicit repair, replay, required inputs, and independent calendar schedules.

- Parcel and soil capture paths contact external county or USDA services. Check their current coverage, access, and operating limits before a live run.
- County tax ingestion reads four complete operator-supplied files. Supply file paths, not source URLs.
- FEMA ingestion needs matching official catalog JSON and county archive ZIP files.
- Retained captures support source-specific replay. A replay may require capture metadata, stored prerequisites, or fixture setup. Replaying one source is not a verified rebuild of an empty database.

Do not use `make run` as a web-app startup command. It runs the aggregate ingestion executable and can contact live sources using `.env`. The aggregate command needs tax files and FEMA artifacts in addition to its network sources. No complete countywide import or rebuild recipe is implied by this local setup guide.

## Optional research services

The UI and API can start without these services. Their controls remain unavailable until the required settings are present.

| Feature | Server configuration | Important behavior |
| --- | --- | --- |
| Paid person search | `ENFORMION_AP_NAME` and `ENFORMION_AP_PASSWORD` | Each deliberate search or results page may incur a charge. Empty credentials disable search. Partial credentials fail startup. Matched entity owners cannot start a new person search. |
| Brave web research | `BRAVE_SEARCH_API_KEY` | Both person and entity owners can search. Results remain in the current page's memory and are not persisted. |
| Private property-record requests | `PROPERTY_RECORDS_ENABLED=true` on the API | Enable only when an independent property-record worker is available. The API saves requests but does not run Chromium. |
| Private property-record worker | `PROPERTY_RECORDS_CHROMIUM` | Set an executable path to Chrome or Chromium for `cmd/property-records`. Sandbox protection stays enabled unless the worker explicitly accepts the documented Fargate exception. |

`.env.example` contains the Enformion, Brave, and property-record settings. Run `cmd/property-records` separately with database and browser settings. Configure task launches and recovery before deployment. The browser needs its platform libraries and writable private temporary storage. The Playwright browser used by UI tests is not an automatically configured application browser. See [Fargate images](containers/README.md) for builds, local checks, and the approved sandbox-disabled Fargate configuration.

Property-record collection is limited to saved Union County parcels. Start it from **Research → Fetch property records**. Optional refresh intervals are off by default. See [private property-record checks](docs/private-property-records.md) for source limits, access boundaries, stored observations, and schedule behavior.

Personal follow-up tasks can be created without saving a parcel as a lead. They do not require an SMS provider. The current reminder implementation stores reminder intents and supports explicit simulation only. It does not send SMS. See [follow-up task limits](docs/parcel-follow-up-stubs.md).

## Verify the project

For automatic checks, review the [setup requirements](docs/checks.md#automatic-local-checks). In Pi, use [one approval for this clone](docs/pi-path-verification.md#one-approval-for-this-clone). For manual setup, run `./scripts/verification/setup.sh` in each trusted worktree. The optional user service checks edits without Pi. A Git hook checks staged files before commit. Pi needs [separate approval](docs/pi-path-verification.md#automatic-completion) for full checks at task completion.

Use Linux with Python 3.10 or later, Poppler, iproute2, and util-linux. Enable user and network namespaces. Install the [verification tools](docs/checks.md#prepare-tools) before you run `make check`. The checks download Go dependencies before they isolate the tests. The tests can use the loopback interface only. Verification targets do not load the root `.env`.

```sh
make check
make check-standards  # Run only the Go engineering standards checks.
make check-go
make check-fuzz  # Optional. Generate inputs for ten seconds per target.
```

Run UI checks from `ui/`:

```sh
npm ci
npm run check
npm run lint
npm test
npm run build
npx playwright install chromium
npm run test:e2e
```

The browser suite starts its own preview on port **5174** and uses explicit API fixtures. It does not require a running application API, a populated database, Google sign-in, or paid providers. Keep that port free or set `PLAYWRIGHT_PORT` to another unused port. Linux may also need Playwright's browser system dependencies.

For database tests, install Docker, `psql`, `socat`, and a packaged Chrome or Chromium browser. Install Goose with `go install github.com/pressly/goose/v3/cmd/goose@v3.30.0`. Put the executable on `PATH`. Run `make check-db` for the disposable PostGIS databases. The runner creates and removes its own containers. It does not use the application database. Run `python3 scripts/verification/postgres.py --check` to check package assignments without Docker.

## Current limits and safety

- This is a private alpha, not a release-complete product. Configured ingestion does not establish current data, complete county coverage, or source permission.
- Owner-name labels are text signals, not verified legal entities, estates, heirs, or ownership. Mailing outside North Carolina does not prove residence.
- Flood, soil, zoning, and road evidence does not establish legal access, permitted use, survey boundaries, or site approval.
- Saved tax observations are not certified balances or payoff quotes. Missing data is not a zero balance or a clean result.
- Stop source work on access denial or a challenge. Do not bypass restrictions or reuse another browser's cookies.
- Shared source evidence and private contact/property records can contain sensitive information. Protect database backups and retained source files.
- No production cloud platform or deployment configuration is selected by these local development instructions.

## Repository guide

| Path | Contents |
| --- | --- |
| `cmd/api/` | Local application API and authentication setup. |
| `cmd/landman/` | Manual ingestion, repair, replay, and source schedules. |
| `cmd/property-records/` | Bounded private property-record worker, independent of the API. |
| `internal/` | Source clients, job runner, spatial/data storage, authenticated APIs, and private workflow modules. |
| [Application architecture](docs/ARCHITECTURE.md) | Current processes, data ownership, and job execution. |
| [AWS deployment architecture](docs/aws-deployment.md) | Target design, cost assumptions, recovery, and hosting decisions. |
| [`infra/terraform/`](infra/terraform/README.md) | AWS provider configuration only. Check the Region before planning. |
| `ui/` | SvelteKit application and fixture-based browser tests. |
| `db/migrations/` | Goose SQL migrations for shared evidence and private account records. |
| `docs/` | Detailed API, source, operation, and verification references. |
| `plans/` | Scoped designs and release contracts. Completed plans and dated status sections are historical records, not a current feature inventory. |

For diagnosis, see the [Go heap profile guide](.agents/skills/landman-heap-profile/SKILL.md), [browser debugging guide](.agents/skills/landman-ui-cdp/SKILL.md), and [UI evidence guide](.agents/skills/landman-ui-evidence/SKILL.md).
