# Automatic vacancy source validation

## Database setup

Use the full [fresh-database baseline](database-migrations.md). Vacancy evidence, validation, and revision triggers are in domain migrations 11–13. The final schema uses MultiPolygon footprints and parser-bound admission. It includes automatic policies, validation results, reported appraisal-year selection, and revision lock ordering.

The baseline is for new empty databases only. It does not upgrade the former 79-file chain. Never edit Goose history or discard an existing database to apply it. Every baseline downgrade is blocked. Existing source captures and saved verification records remain separate from fresh setup.

The footprint parser rejects invalid, nonnumeric, touching, crossing, ambiguous, unsupported-CRS, and empty rings. These shapes keep assessments unknown rather than implying absence. A geometry-only scan does not establish county coverage.

## Current assessed-value capture protocol

New live captures download bounded ID ranges as the capture proceeds. They do not calculate a complete countywide count tree before downloading rows. A response that cannot establish a complete range causes a bounded split or repeat. Partial split responses remain in retained evidence, but their rows do not enter the published observation. Repeated IDs and repeated rows remain valid source evidence. The walk covers the nonnegative ID domain. It checks for missing or negative IDs before and after the walk because statistics counts can omit NULL IDs. Initial ID bounds do not silently exclude later additions.

Whole-source counts and bounds are recorded diagnostics. A change during capture produces a warning rather than a source-job failure. Complete retained responses can support an observation collected over a time interval. They do not prove that every row existed at one instant. Source-change evidence remains separate from parser integrity. Uncertain capture evidence cannot authorize an absence-based vacancy conclusion.

Live capture and offline replay use the same versioned request sequence. Historical captures retain their original offline parsers and rejection rules. The page, row, receipt, response-byte, aggregate-byte, and deadline limits remain. Invalid HTTP responses, malformed records, unresolved incomplete ranges, and exhausted limits remain errors. No partial source generation replaces an accepted generation. The advertised 20,000-row page size remains unverified and is not enabled by this change.

The schema stores `temporal_uncertain` on source generations and admits the `assessment-range-walk-v3` parser contract. A complete walk retains its parser integrity proof even when the source changes. An uncertain generation cannot pass automatic validation or direct SQL admission. Existing validation also stops qualifying as current if that generation becomes uncertain. Stored captures and assessments remain evidence; a baseline downgrade is blocked.

## Automatic validation

Source policies and validation results control automatic publication. Previous manual approvals do not qualify a capture for automatic publication. Baseline downgrade is blocked because older readers cannot enforce validation refusals.

The `union.gis.vacancy_assessments` job validates both stored sources before it calculates tiers. It does not contact the county. The job has no schedule. The aggregate import does not run it. No person needs to approve a capture or edit a database row.

### Policy input

Set `VACANCY_SOURCE_POLICY_PATH` to a trusted JSON file in the deployment. A policy defines source facts that the captured rows cannot establish. Use one version across captures that share those facts. The file contains an array with one object per source. See the [synthetic test file](../internal/vacancy/testdata/source_policy.json) for the format only. Its URLs, dates and classifications are not county evidence.

| Fields | Meaning |
| --- | --- |
| `source`, `version`, `source_url` | Source identifier, positive version number and exact HTTPS query endpoint without query parameters. |
| `source_as_of`, `valid_from`, `valid_until` | Source date in YYYY-MM-DD format and the validity interval in RFC 3339 format. The start is inclusive. The end is exclusive. |
| `coverage_evidence`, `terms_evidence`, `snapshot_evidence` | Source definitions for county coverage, permitted use and snapshot consistency. Each field has a corresponding HTTPS reference, for example `coverage_reference`. |
| `union_structures_171` | Supply `status_evidence`, `current_statuses` and `other_statuses`. The two lists must not overlap. Unmapped status values prevent publication. |
| `union_assessed_value_0` | Do not supply an appraisal year. The job uses the newest usable year reported by `AV` rows in the current capture. It ignores `PY` rows and does not fall back to an older year for an individual parcel. Existing policy files may retain `effective_av_year`, but it does not select a year. |

The job reads the file. It does not retrieve or verify the contents of reference URLs. Protect the file as trusted configuration. A policy change requires a higher version for the affected source. Do not create a new policy for each import.

No production policy is included. The reported appraisal year is a screening input, not proof of an official effective year or of vacancy. A reported zero can support a strong candidate only when the other required evidence agrees. Missing or conflicting values are unknown. Counts alone do not prove geographic coverage. Do not substitute the retrieval date for the source date.

### Results

The job commits the policy versions before it checks the captures. It stores each result separately. One source failure does not erase the other result. New live captures start with `pending_validation`. A replay that creates a generation without making it current gets `non_current_capture`. It cannot replace the live capture. If a newer capture replaces an unchecked capture, the database records `superseded_before_validation`. The job publishes tiers only when both current captures pass. A newer policy or an expired interval hides earlier tiers. A refusal for a previously accepted capture also hides its tiers. If a corrected replay changes an accepted normalized hash, the job requires a fresh capture. An unchanged repeat does not need new approval.

The job reports file and policy errors before it checks individual captures. For capture checks, inspect `vacancy_validation_result` for the source, capture, generation, policy and reason. The job checks the current normalized data and retained capture evidence. If the required checks fail, the job cannot publish new tiers. Correct the failed input and repeat the job. Do not insert approval rows.

List, map and detail reads require current parcel and source evidence. An unmatched parcel version gives `unknown`. Valid single and multiple rings use positive-area overlap in the stored Web Mercator coordinate system. Code 102100 is an alias of 3857. Invalid or ambiguous footprints cannot prove absence. Identical selected-year appraisal values count once. Missing or competing values give `unknown`.
