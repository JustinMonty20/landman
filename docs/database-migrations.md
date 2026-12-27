# Fresh database baseline

## Supported setup

The first 16 Goose migrations create the baseline on a new empty PostgreSQL database with PostGIS. They replace the former 80-file chain for fresh setup only. Apply all migrations before you start the application or a fixture import.

If the database already uses the 16-file baseline, apply migration 17. It marks previous vacancy results as unknown. Run the [vacancy assessment](vacancy-admission.md) again to calculate likelihood from stored evidence.

There is no supported upgrade from the former chain. Do not run these files against an existing application database. Do not edit Goose versions, reset an existing database, or copy its data into a different schema to make the baseline apply. Preserve existing databases and saved verification inputs. Any replacement of an existing database needs a separate operator decision.

| Version | Domain |
| --- | --- |
| 000001 | PostGIS and pgcrypto extensions |
| 000002 | Jobs and quarantine |
| 000003 | Shared captures, replay attempts, immutable manifests |
| 000004 | Parcels and sales |
| 000005 | Parcel evidence, geometry decisions, source identity |
| 000006 | Owner labels and revision |
| 000007 | Soil evidence and assessments |
| 000008 | Tax evidence, membership, history, and `tax_owed` |
| 000009 | Qualification |
| 000010 | FEMA |
| 000011 | Fixture and live vacancy evidence |
| 000012 | Vacancy admission, policies, validation, assessments |
| 000013 | Vacancy revisions, invalidation, and cross-table locks |
| 000014 | Authentication and account preferences |
| 000015 | Buyer workspace |
| 000016 | Private contacts and property records |
| 000017 | Vacancy likelihood with independent evidence sources |

The empty application has three seed rows: owner-label revision `(true, 0, NULL)`, Union vacancy topology revision `1`, and Union vacancy source revision `0`. It has no parcels, imported evidence, accounts, or private records. Extension reference data is not application data.

## Downgrade and recovery

Every baseline Down section raises an exception before changing anything, even on an empty database. It must not discard retained evidence, account records, repair identity, precision, or admission guards. This is not a reversible upgrade ladder. Use the [deployment approval and recovery rules](aws-deployment.md#migration-approval-and-recovery); initial deployment still needs an explicit exception and a separate recovery procedure. Do not automate database reset or unsafe rollback.

## Verification

`make check-db` uses new disposable PostGIS databases and local fixtures. It checks fresh imports, retained replay, rejected writes, privacy, spatial behavior, lock ordering, and downgrade refusal. `bash scripts/verification/parcel-replay.sh` runs the focused parcel A/B/C replay fence. Neither result proves a complete rebuild from earlier source captures. Source replay may need retained capture metadata and source-specific fixture setup.

For the historical consolidation review, stop at version 16 and compare the former 80-file chain at `3a9004b` from a Git archive with this baseline on two identically created disposable databases. Use Goose v3.30.0 and `postgis/postgis:18-3.6-alpine`. Compare schema-only and data-only dumps with a fixed `--restrict-key`, `--no-owner`, `--no-acl`, and `--exclude-table=public.goose_db_version`. Do not compare a Docker-initialized database with a separately created database: their extension setup can differ. Retain the commands, dumps, differences, and functional check logs outside Git. Do not use operator settings or existing databases for this check.
