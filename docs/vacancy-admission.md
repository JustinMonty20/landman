# Automatic vacancy source validation

## Database upgrade

The vacancy migrations use versions 55–72 and additive versions 74–76. Version 73 is an unrelated owner-label migration. Versions 48–54 remain the migrations from `main` for favorites, profile photos, notes, tasks, owner contacts, and private property records. Apply the vacancy migrations after the current `main` schema. They do not delete private parcel work.

Version 75 preserves retained captures and approvals. It clears the derived footprint cache, widens shapes to MultiPolygon, and advances the parcel topology revision. All previous tiers read as unknown until the updated publisher rederives the cache from raw rings after both source gates pass.

Before applying version 75, stop vacancy publication and drain every in-flight publisher using the old binary. Rebuild the application from code that includes version 75 and its updated publisher. Apply the migration. Resume publication only with the rebuilt binary. A database lock does not prevent an old binary from later caching NULL for valid multi-ring shapes, even with the MultiPolygon column type.

The migration transaction takes exclusive locks on the shape and assessment tables. Readers can wait during cache deletion and the shape type and index change. Concurrent parcel or source writers can delay the migration. If a concurrent writer causes a lock timeout or deadlock, the entire migration rolls back. Retry only after that writer finishes. The revision bump avoids a mass assessment update. Invalid, nonnumeric, touching, crossing, ambiguous, unsupported-CRS, or empty footprints remain NULL. These shapes keep county assessments unknown rather than implying absence. A geometry-only scan does not establish county coverage.
Earlier PR-only fixtures used different vacancy migration numbers. The historical replay test maps those numbers only in its disposable database. Do not use that test procedure to change an operator database.

## Current assessed-value capture protocol

New live captures use `assessment-statistics-v2`: retain bounded HTTP response bytes and exact revision-tagged request/response receipts, then replay the same root-statistics, combined branch-count, page, post-page count, and final-statistics sequence offline. Observed root OBJECTID minimum and maximum bound the exhaustive inclusive range tree; completed downloaded rows must also attain both bounds. Count-first-v1 and untagged historical captures retain their original offline replay parsers, not a new live path. Pages remain capped at 2,000 rows; row, receipt, response-byte, aggregate-byte, and deadline gates remain. Count and bounds agreement does not establish a snapshot or county coverage. The reported 20,000-row page limit is unverified for capture; larger pages and retries are deferred.

## Automatic validation

Migration 76 adds source policies and validation results. Upgrade the API and the ingestion executable together. Stop old publishers before the upgrade. Retain the source captures. Previous manual approvals do not qualify a capture for automatic publication. After the first policy installation, the migration rejects a downgrade. Older readers cannot enforce validation refusals.

The `union.gis.vacancy_assessments` job validates both stored sources before it calculates tiers. It does not contact the county. The job has no schedule. The aggregate import does not run it. No person needs to approve a capture or edit a database row.

### Policy input

Set `VACANCY_SOURCE_POLICY_PATH` to a trusted JSON file in the deployment. A policy defines source facts that the captured rows cannot establish. Use one version across captures that share those facts. The file contains an array with one object per source. See the [synthetic test file](../internal/vacancy/testdata/source_policy.json) for the format only. Its URLs, dates and classifications are not county evidence.

| Fields | Meaning |
| --- | --- |
| `source`, `version`, `source_url` | Source identifier, positive version number and exact HTTPS query endpoint without query parameters. |
| `source_as_of`, `valid_from`, `valid_until` | Source date in YYYY-MM-DD format and the validity interval in RFC 3339 format. The start is inclusive. The end is exclusive. |
| `coverage_evidence`, `terms_evidence`, `snapshot_evidence` | Source definitions for county coverage, permitted use and snapshot consistency. Each field has a corresponding HTTPS reference, for example `coverage_reference`. |
| `union_structures_171` | Supply `status_evidence`, `current_statuses` and `other_statuses`. The two lists must not overlap. Unmapped status values prevent publication. |
| `union_assessed_value_0` | Supply the officially effective appraisal year in `effective_av_year`. The year must not exceed the source year. A provisional year or a prior-year category cannot establish the effective year. |

The job reads the file. It does not retrieve or verify the contents of reference URLs. Protect the file as trusted configuration. A policy change requires a higher version for the affected source. Do not create a new policy for each import.

No production policy is included. The observed 2027 field alone does not establish the effective appraisal year. Counts alone do not prove geographic coverage. Do not substitute the retrieval date for the source date.

### Results

The job commits the policy versions before it checks the captures. It stores each result separately. One source failure does not erase the other result. New live captures start with `pending_validation`. A replay that creates a generation without making it current gets `non_current_capture`. It cannot replace the live capture. If a newer capture replaces an unchecked capture, the database records `superseded_before_validation`. The job publishes tiers only when both current captures pass. A newer policy or an expired interval hides earlier tiers. A refusal for a previously accepted capture also hides its tiers. If a corrected replay changes an accepted normalized hash, the job requires a fresh capture. An unchanged repeat does not need new approval.

The job reports file and policy errors before it checks individual captures. For capture checks, inspect `vacancy_validation_result` for the source, capture, generation, policy and reason. The job checks the current normalized data and retained capture evidence. If the required checks fail, the job cannot publish new tiers. Correct the failed input and repeat the job. Do not insert approval rows.

List, map and detail reads require current parcel and source evidence. An unmatched parcel version gives `unknown`. Valid single and multiple rings use positive-area overlap in the stored Web Mercator coordinate system. Code 102100 is an alias of 3857. Invalid or ambiguous footprints cannot prove absence. Identical selected-year appraisal values count once. Missing or competing values give `unknown`.
