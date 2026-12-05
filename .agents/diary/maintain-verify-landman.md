# maintain-verify-landman

## Out-of-scope decision

The verify pass uses `docker run` for `landman-verify-postgis` and passes `DB_CONTAINER` on the `make` command line. `db-create` still creates the database named `landman` inside that container. A new Compose service or Makefile target is not required, so this pass does not add one.

## Out-of-scope decision

`README.md` says changing `POSTGRES_PORT` moves the published port. `docker-compose.yml` hardcodes `5432:5432`. The skill records that mismatch. The README is product documentation and stays out of this pass.

## Out-of-scope decision

`make migrate-create` writes a migration file. It is not an operator verification drive. Reset stays `db-drop` and `db-create` on the verify container, so `migrate-down` is not a mapped feature.

## Out-of-scope decision

PR 43 writes parcel sales from `SavePart`. `SavePart` upserts each parcel and its kept slots on the import transaction and deletes omitted sequences. `SaveSales` alone does not delete. The earlier note that `SaveSales` has no caller is wrong. This pass does not change product code. `RateLimit` 1 and the 10 minute deadline stay out of scope.

## Live proof

`capture-seed` at 2026-11-14T23:06:21Z replaced `seed.sql` from the public query endpoints. The 36 parcel ids are unchanged. After a fresh migrate to version 14, `check-loaded` reported 18 vacant, 18 built, 7 map units, 9 polygons, 71 overlaps, and 79 sales. Map unit `115369` (`W`) has null names because the previous seed had no name for that key.

The live `./landman` import hit the 10 minute deadline at batch 29/60 with `import parcels: parcelstore: lookup parcel: timeout: context deadline exceeded`. `classify` recorded `inconclusive: county-source-slow`, `seededSales` `not-run`, `fullImport` `missed`. Metadata was fast (parcel 123 ms, soil 43 ms). The first data pages were fast (397 ms and 905 ms). Later parcel batch gaps grew past 15 seconds. That best-effort miss does not block the seed and schema edits. Evidence is `artifacts/verify/20261114T230615-21306`, which is gitignored.

## Out-of-scope decision

`go run` turns a helper exit of 2 into shell exit 1. The skill now says to read the verdict line. This pass does not add a wrapper binary. `control-cli` and `cursor-team-kit` `deslop` are not installed here.

## Out-of-scope decision

Comment review asked to bind sale ids through `database/sql` and to delete the `seed.sql` header. The header is the capture record, and `psql -c` is the helper's query path. Neither change landed. The batch-1 gap skip did land as a behavior fix: `FetchSoilPolygons` returns before `Total parcels to fetch`, so that gap is the first parcel page.

## Out-of-scope decision

Left product code alone after the independent-schedule merge. The live `./landman` run on 2026-11-15 hit the ten minute deadline at parcel batch 31 of 60. `classify` printed `inconclusive: county-source-slow`. That is the documented slow-county result. It is not a map patch.

## Out-of-scope decision

Did not run `./landman run union.gis.parcels` or `./landman run union.gis.soil`. This pass keeps one county fetch, and that fetch is bare `./landman`.

## Out-of-scope decision

Did not refresh `seed.sql`. After migrate to version 15, `check-schema` printed `schema: ok` and `check-loaded` printed `loaded: ok`. Migration `000015_job_pending.sql` adds no column. The capture header is still 2026-11-14T23:06:21Z.

## Out-of-scope decision

Added `features/schedule-union-jobs.md` instead of folding `./landman schedule` into the import feature. The map contract is one user-visible behavior per feature file, and schedule does not import at startup.

## Out-of-scope decision

Left `[union_county_gis] Fetch cancelled after <n> batches` off the stable handles. A cancelled parcel fetch still exits with `context deadline exceeded` and `required union.gis.parcels:`, which the map already names.

## Out-of-scope decision

Did not describe `ANALYZE parcels, parcel_sales` in the feature map. That statement writes no log line.

## Out-of-scope decision

Did not run `./landman run union.gis.parcels` or `./landman run union.gis.soil`. This pass keeps one county fetch, and that fetch is bare `./landman`.

## Out-of-scope decision

`cursor-team-kit` `deslop` and `control-cli` are not installed here. The helper tests and the live drive are the checks.

## Product gap

The live `./landman` import on 2026-11-15 started at 04:07:03Z on `landman-verify-postgis`. Parcel fetch finished in 2m56s. `union.gis.parcels` and `union.gis.soil` recorded `success`. `union.soil.screening` recorded `interrupted` at 04:17:03Z with `soil assessment hits: timeout: context deadline exceeded`. Probe pages were 469 ms and 981 ms. `classify` printed `fail`, with `seededSales` `met` and `fullImport` `missed`. This pass does not change product code. Evidence is `artifacts/verify/20261115T040419Z-8693`, which is gitignored.

## Out-of-scope decision

Left `reprocess` inside the import feature. A second feature file would repeat the same database and the same screening path.

## Out-of-scope decision

Did not refresh `seed.sql` after migration 16. `attempt_kind` has a default, the seed does not insert `job_attempts`, and `check-loaded` printed `loaded: ok`. The capture header is still 2026-11-14T23:06:21Z.

## Out-of-scope decision

Did not put the vacant-count stdout line back into the product. `docs/union-jobs.md` does not mention it. The helper now reads publication from `job_attempts`.

## Out-of-scope decision

Did not run `./landman run union.gis.parcels` or `./landman run union.gis.soil`. This pass keeps one county parcel fetch, and that fetch is bare `./landman`.

## Live proof

On 2026-11-15 at 11:13:08Z, bare `./landman` against `landman-verify-postgis` fetched 118202 parcel records in 1m0s. Stdout was empty. `union.gis.parcels` and `union.gis.soil` recorded `full_scan` `success` with zero quarantine. `union.soil.screening` recorded `interrupted` at 11:23:08Z with `timeout: context deadline exceeded`. Probe pages were 510 ms and 969 ms. `classify` printed `fail`, with `seededSales` `met` and `fullImport` `missed`. `./landman reprocess union.gis.parcels --limit 1` then exited 0 with empty output and no parcel fetch. Its parcel attempt was `reprocess` `success` with processed 0, and screening recorded `success`. Evidence is `artifacts/verify/20261115T111044-10364`, which is gitignored.

## Out-of-scope decision

Did not edit `.cursor/skills/verify-landman-api` or `.cursor/skills/verify-landman-ui`. Their test lists omit the research and contact tests. This pass may edit `.cursor/skills/verify-landman/` only. The router now names the routes, the blank-key behavior, the extra test commands, and `ui/tests/owner-contacts.spec.ts`.

## Out-of-scope decision

Did not add `user_parcel_contact_lookups` or `user_parcel_contact_candidates` to the CLI bootstrap table list. `check-schema` does not read that list, and the list file is outside this pass.

## Out-of-scope decision

Did not refresh `seed.sql`. After migrate to version 52, `check-schema` printed `schema: ok` and `check-loaded` printed `loaded: ok`. Migration `000052` only creates the two contact tables. The capture header is still 2026-11-14T23:06:21Z.

## Out-of-scope decision

Left the CLI journey wording from the earlier pass. `live-gis.md` builds during setup, and one doctor block reads the goose version with the binary check. This pass does not reopen that map.

## Skipped refactor

Did not add a feature file under `verify-landman/`. The router already selects by package and path. A second feature map would repeat the API skill.

## Live proof

On 2026-11-29 at 01:34:28Z, `run-gis.sh` on `landman-verify-postgis` published soil (`11250` records, `success`) and parcels (`118206` records, `Parcel capture complete:`, `success`). The parcel command then interrupted `union.soil.screening` at 01:48:12Z during assessments with `timeout: context deadline exceeded`. `classify` printed `fail`, with `seededSales` `met` and `fullImport` `missed`. Evidence is `artifacts/verify/20261129T013221Z-maintain`, which is gitignored.

## Live proof

On 2026-11-29, a second `run-gis.sh` on a reset `landman-verify-postgis` migrated to goose version 52. `check-schema` printed `schema: ok` and `check-loaded` printed `loaded: ok` for the 2026-11-14 seed. Soil published 11250 records with zero quarantine. Parcel capture completed 118206 records and the parcel command recorded `success` in 8m12s with zero quarantine. Derived screening then recorded `interrupted` at assessments with `timeout: context deadline exceeded`. `classify` printed `fail`, with `seededSales` `met` and `fullImport` `missed`. Evidence is `artifacts/verify/20261129T013517Z-maintain`, which is gitignored.

## Out-of-scope decision

`features/import-parcels-and-soil.md` says a pass requires empty stdout. `classify` uses stdout only when it looks for deadline text. A non-empty stdout can still be `pass` when the runner exit is 0 and the stored counts match. `live-gis.md` already says quiet output is not a success condition. This pass does not edit the CLI map. After `migrate-up`, `goose version` and `goose status` read `goose_db_version`. They create that table only when it is missing.

## Out-of-scope decision

`auth.CheckSchema` checks `app_users`, `auth_sessions`, `auth_login_attempts`, `parcel_detail_fields`, and `profile_image_url`. It does not require `user_parcel_contact_lookups` or `user_parcel_contact_candidates`. `cmd/api` can listen on a database stopped at migration `000051` and then fail contact queries. This pass edits verification skills only, so the schema check stays in product code.

## Product gap

On 2026-11-29 a third `run-gis.sh` on `landman-verify-postgis` published 11250 soil polygons and 118206 parcels. Derived screening inside the parcel command then stopped during map unit areas with `context deadline exceeded`. `classify` printed `fail`, with `seededSales` `met` and `fullImport` `missed`. Evidence is `artifacts/verify/20261129T013810Z-maintain`, which is gitignored.

## CI

Browser UI failed once on `2302b1f` while `ui/` matched green main `2dd8fb5`. `owner-contacts.spec.ts:278` timed out waiting for Reload saved history. The tablet project of `task-future.spec.ts:95` saw Sunday 2030-12-08 already disabled; the desktop project passed that test. The GitHub integration cannot rerun the job. This note retriggers the check. Product code stays unchanged.

## Out-of-scope decision

Did not add a CLI feature file for private property records. `cmd/landman` has no records command. The CLI skill points that surface at the API skill.

## Live proof

On 2026-11-29 at 03:48:47Z, `landman-verify-postgis` on `127.0.0.1:55432` migrated to goose 52, printed `schema: ok`, and loaded the 2026-11-14 seed (`loaded: ok`, 36 parcels). Probe metadata for layers 215 and 197 returned HTTP 200. `run-gis.sh` published soil (`11250` records, screening `success`) and parcels (`118206` records, `quarantined=0`, `Parcel publication complete:`). Derived screening inside the parcel command then stopped during intersections with `timeout: context deadline exceeded`. `classify` printed `fail`, with `seededSales` `met` and `fullImport` `missed`. `./landman reprocess union.gis.parcels --limit 1` selected 0 pending records and wrote no parcel fetch line. Its derived screening was canceled when this database was reset. Evidence is `artifacts/verify/20261129T034847Z-maintain`, which is gitignored.

## Live proof

After merging PR #143, the same container was reset and migrated to goose 54. `check-schema` printed `schema: ok`. The 2026-11-14 seed loaded again: `loaded: ok`, census `parcels=36 vacant=18 built=18`. `goose: version 54`. No Spatialest, DevNet, Enformion, or Brave call was made.

## Product gap

The parcel command spent its ten minute deadline on publication of 118206 parcels, then interrupted `union.soil.screening` at intersections. This pass does not change product code.

## Product gap

`auth.CheckSchema` still checks only the authentication tables, `parcel_detail_fields`, and `profile_image_url`. It does not require the property record tables from migrations `000053` and `000054`. `cmd/api` can listen without those migrations and then fail record queries. This pass edits verification skills only.

## Out-of-scope decision

Did not run `./internal/parcelrecords` or a `landman_records_test_verify` container. This pass keeps one verify database and does not call Spatialest or DevNet. The records lane is mapped and left unrun.

## Out-of-scope decision

Merged `origin/main` at goose 73, including #145 through #154. Kept #152 where it already described the vacancy columns, the Leads owner page, and property records on Research. Kept the GIS runner and the `go run` exit 2 shell status, which still match the helper.

## Live proof

On 2026-12-05, `landman-verify-postgis` on `127.0.0.1:55432` was reset and migrated to goose 73. `check-schema` printed `schema: ok`. The existing seed loaded without a refresh: `loaded: ok`, census `parcels=36`, `07102010` `year_built=0`, `07102051` `year_built=1961`. Probe metadata for layers 215 and 197 returned HTTP 200 in 202 ms and 76 ms. The one-page samples returned HTTP 200 in 484 ms and 974 ms. Soil captured `11250/11250` and finished `success`. Screening finished `success` in 17.95s. Parcel capture logged `Parcel capture complete: 118206 records`. The parcel command then finished `interrupted`, `processed=0`, elapsed `10m0.015s`, with `required union.gis.parcels: context deadline exceeded` during publication. `classify` printed `fail`, with `seededSales` `not-run` and `fullImport` `missed`. No Enformion, Brave, Spatialest, or DevNet call was made. `landman-postgis` was not present. Evidence is `artifacts/verify/20261205T212742Z-maintain`, which is gitignored.

## Product gap

`./landman run union.gis.parcels` spent its ten minute deadline inside publication after capturing 118206 records. The attempt ended `interrupted` with `processed=0`. This pass does not change product code.

## Product gap

`docs/parcel-api.md` still documents `likely_vacant=true` on the list and map routes. `internal/parcelapi` accepts `vacancy_tier` and rejects `likely_vacant`. This pass does not edit that document.

## Product gap

When the loaded flood release id differs from the parcel flood detail, the flood section replaces the zone list and Show on map with "FEMA data changed. Refresh map to compare releases." The highlight banner can still say "Evidence versions differ. Select current evidence." while those buttons stay hidden. This pass does not change the UI.

## Out-of-scope decision

Did not run Playwright or a second database lane. The live drive was the one verify-database import. Owner details and Research placement already matched the skills after #152. Evidence highlights, the estate/heirs request parameter, the county parcel number, and the notes page site address did not, so those skill rows changed.

## Proven correction

The matching list and the finder still print `Parcel ID not recorded` when the county parcel number is missing. The discovery row now names `parcel-notes-identity.spec.ts` for those two controls. The visible-parcel list uses the same words, and no spec asserts that branch, so the row does not claim it. CLI feature files still match source.
