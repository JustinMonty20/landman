---
name: verify-landman-cli
description: Verify CLI ingestion with local fixtures and PostGIS data. Use for parcels, soil, retained capture or replay, FEMA, vacancy, storage, quarantine, repair, scheduler, or qualification changes.
---
# Verify Landman CLI

Use small local fixtures by default. No routine check in this skill calls county GIS or USDA. A fixture is a fixed test input. The existing tests create a few parcel rows, serve local ArcGIS responses, and remove their rows after each test. Do not fetch a county to test one parcel edge case.

## Default parcel checks

Run from the repository root. First check translation and source identities without a database:

```sh
go test -race ./internal/connector/union \
  -run '^(TestGISTranslator_Translate|TestGISTranslator_TranslateGeometry|TestGISTranslatorSaleSlots|TestGISTranslatorAssociatesHoleWithContainingShell|TestGISSource_NullPIDUsesObjectID)$' \
  -count=1 -v
```

Use [database setup](../verify-landman/database.md) in a new shell with `VERIFY_DB_NAME=landman_tax_integration`. Then run these bounded fixture groups serially:

```sh
# A misspelled -run regex must fail before the verification lane starts.
for name in TestSaveParcelKeepsID TestShapeWriterPreservesNumericZeroBuildingFacts TestShapeWriterRejectsMissingShapeAndRollsBack TestShapeWriterReplacesSales TestShapeWriterSaleFailureRollsBack; do
  go test -tags postgres ./internal/parcelstore -list "^${name}$" | grep -Fx "$name" || exit 1
done
DATABASE_URL="$VERIFY_DATABASE_URL" go test -race -tags postgres ./cmd/landman \
  -run '^(TestParcelQuarantineWholePIDAcrossPages|TestParcelQuarantineSurvivesFailureAndStorageFailureRollsBack|TestParcelReprocessCurrentMultipartAndRecurrence|TestParcelNumericStorageBoundaries|TestParcelContradictoryObjectIdentityFailsAtomically|TestParcelRepeatedObjectSamePIDPreservesLastPart|TestParcelEvidenceObservationAndOfflineReplay)$' \
  -count=1 -v
DATABASE_URL="$VERIFY_DATABASE_URL" go test -race -tags postgres ./internal/parcelstore \
  -run '^(TestSaveParcelKeepsID|TestShapeWriterPreservesNumericZeroBuildingFacts|TestShapeWriterRejectsMissingShapeAndRollsBack|TestShapeWriterReplacesSales|TestShapeWriterSaleFailureRollsBack)$' \
  -count=1 -v
```

Require the named tests to execute. Check each required name appears as a `--- PASS:` line in the verbose log; fail the lane when any name is missing or skipped. An unset database URL can cause skips and is not a pass. Save verbose logs and exit codes. Exit the setup shell to remove its container.

## Parcel cases and expected results

| Case | Required result |
| --- | --- |
| Missing PID | Stable fallback identity; no favorable vacancy assumption |
| Zero and missing numeric fields | Preserve zero and NULL independently; the seed and check-loaded commands compare reported `year_built` without asserting vacancy from either value |
| Numeric column boundary or overflow | Accept valid bounds; quarantine invalid values without losing unrelated parcels |
| Multipart geometry and holes | Preserve all valid parts and assign holes to the containing shell |
| Invalid part on another page | Quarantine the whole parcel identity; preserve prior published data |
| Repeated or contradictory object identity | Preserve valid last-part semantics; reject contradictory identity atomically |
| Identical observations and offline replay | Retain observation evidence without false field changes; preserve newer values and make no source request during replay |
| Repair and recurrence | Use current multipart data; resolve selected evidence and retain recurrent evidence |
| Sale replacement or failed write | Delete omitted slots on complete replacement; retain stable IDs; roll back failed publication |

## Scheduler and qualification changes

Use the same isolated setup, with local fixtures only:

```sh
go test -race ./cmd/landman -count=1 -v
DATABASE_URL="$VERIFY_DATABASE_URL" go test -race -tags postgres ./internal/qualification \
  -run '^(TestQualificationSpatialAndFreshness|TestQualificationGroupPublicationAndRetirement|TestQualificationHoleAndUnavailableStates)$' \
  -count=1 -v
```

The command-package unit tests check dispatch and failure ordering. For aggregate ingestion changes, verify that a failed source does not stop independent sources or tax. Verify that failed parcel or soil prerequisites skip screening, cancellation stops further dispatch, and the final error preserves every failed source cause. Check source deadlines and the final job summary. The selected qualification tests check a few stored shapes, source retirement, missing evidence, and independent refresh failures. For a qualification algorithm change, also run the full local qualification suite in [qualification checks](features/qualification.md). This uses local data, not live county requests.

## Other ingestion paths

Select the matching row when its source or shared ingestion behavior changes. Use a new container from [database setup](../verify-landman/database.md) for each row. All commands use small local fixtures. Run from the repository root and require the database tests to execute.

| Path | Database name | Command |
| --- | --- | --- |
| Parcel publication, owner labels, and replay | `landman_parceljob_test_verify` | `DATABASE_URL="$VERIFY_DATABASE_URL" go test -race -tags postgres ./internal/connector/union/parceljob -count=1 -v` |
| Soil capture, screening, and replay | `soil_test_verify` | `SOIL_TEST_DATABASE_URL="$VERIFY_DATABASE_URL" go test -race -tags postgres ./internal/connector/union/soiljob -count=1 -v` |
| Retained FEMA publication and replay | `landman_api_test_fema` | `FEMA_API_TEST_DATABASE_URL="$VERIFY_DATABASE_URL" go test -race -tags postgres ./internal/connector/fema -count=1 -v` |
| Vacancy fixtures | `landman_api_test_verify` | `API_TEST_DATABASE_URL="$VERIFY_DATABASE_URL" go test -race -tags postgres ./internal/vacancy -count=1 -v` |
| Structure and assessed-value capture/replay | `landman_api_test_verify` | `API_TEST_DATABASE_URL="$VERIFY_DATABASE_URL" go test -race -tags postgres ./internal/connector/union/vacancyjob -count=1 -v` |

FEMA is the Federal Emergency Management Agency. Its database fixture checks publication retention and replay. It does not parse a saved official archive or download a release. `TestSavedUnionArchive` needs an explicitly selected `FEMA_TEST_ARCHIVE` path; report its default skip. Structure and assessed-value fixtures use local HTTP services, not county requests. These checks do not prove full-county completeness or runtime limits. Tax capture and replay use `verify-landman-tax`. Full stored-soil assessment and performance checks remain separate selected checks; do not infer them from capture fixtures.

## Live assessment capture changes

Run `make check-go` for the source fixtures in a network without public access. Use the vacancy and capture/replay database rows above for publication checks. Require the range-walk tests to execute. Verify normal source growth, duplicate IDs, complete range coverage, resolved transfer limits, local count changes, invalid responses, resource limits, and cancellation. Verify that replay produces the same rows and capture-quality state without source requests. Preserve the rejection rules for older capture revisions.

A stable multi-page capture must not become uncertain merely because an intermediate response reached its transfer limit. A resolved split is normal paging. Actual source-change evidence is separate from parser integrity. Verify that uncertain observations cannot establish an absence-based vacancy tier. Fixture tests do not prove a fixed county snapshot or live runtime limits.

## Isolated Make targets

For the extended bootstrap, migration, and scheduler recipes, define this function in Bash at the repository root:

```sh
verify_make() { .cursor/skills/verify-landman-cli/verify-make.sh "$@"; }
```

The executable helper removes the `.env` include from a temporary Makefile and clears inherited settings. It accepts one target only. Build accepts no additional arguments. Database targets accept only `DB_CONTAINER`, `POSTGRES_URL`, `DATABASE_URL`, `GOOSE_VERSION`, and `GOOSE_CMD` assignments. Each database target requires one `DB_CONTAINER=landman-verify-<name>` assignment. Extra targets, Make options, and other assignments are rejected. Confirm that this run owns the container before any reset. Pass each database URL on the command line. The helper does not prove container ownership.

Use `verify_make build`, not `make run`. The helper leaves the product Makefile unchanged. Do not use it to run arbitrary Make targets.

After a change to this helper or the GIS bootstrap block, run its local failure-path tests. They use temporary files and command substitutes, not Docker or source requests:

```sh
python3 .cursor/skills/verify-landman-cli/verify-harness.py
```

## Optional checks

- [Feature map](features/README.md): local bootstrap, migrations, scheduler, and qualification checks, plus the optional GIS journey. Bootstrap and scheduler waiting do not need a live-source request.
- [Live GIS journey](live-gis.md): explicit approval only. It fetches county soil and parcels and calls USDA. The one-page timing probe is a diagnostic, not countywide capture proof.
- [Qualification checks](features/qualification.md): extended local spatial cases and a separately approved live-source path.
- County-sized synthetic performance and retained live-capture replay: use `docs/ingestion-gaps-verification.md` only when explicitly selected.
- Manual tax files and the combined bare command: use `verify-landman-tax` only when that opt-in drive is requested.

## Vacancy cutover

`capture-seed` writes parcel facts without the removed `likely_vacant` column. `check-loaded` compares retained sample `year_built` and situs fields against the seeded database; it does not certify a vacancy tier. For classifier publication and cursor freshness use the disposable PostGIS vacancy tests and the current live capture writer with local HTTP fixtures. The checked-in seed covers parcel, soil, sales, and ownership verification, not county coverage or source admission.

## Completion

Report the selected edge cases, commands, executed test names, skips, exits, and elapsed time. A default pass proves only the selected local cases. It does not prove live-source access, county-wide performance, or complete V1 behavior. Preserve the optional release gates; do not run them as a prerequisite for this default check.
