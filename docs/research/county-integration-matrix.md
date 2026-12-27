# County integration matrix

Use this index to compare source availability and estimate the work to add a county to Landman. The initial list comes from the [map county list](../../ui/src/lib/counties.ts). A county on the map does not necessarily have an importer.

**Research order:** Use [Union](../union-jobs.md) as the implementation reference. Research Cabarrus next, then Stanly, then Anson. Next, research the South Carolina counties along the Union and Anson border: Lancaster and Chesterfield. The other map counties have no assigned priority.

| County | State | Priority | Parcels | Tax | Zoning | Roads | Structures | Assessments | Flood | Soil | Effort | Last researched |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| Union | NC | Reference | Built | Manual | Built | Built | Built | Built | Built | Built | Implemented | — |
| Cabarrus | NC | 1 | — | — | — | — | — | — | — | — | Unknown | — |
| Stanly | NC | 2 | — | — | — | — | — | — | — | — | Unknown | — |
| Anson | NC | 3 | — | — | — | — | — | — | — | — | Unknown | — |
| Lancaster | SC | 4 | — | — | — | — | — | — | — | — | Unknown | — |
| Chesterfield | SC | 4 | — | — | — | — | — | — | — | — | Unknown | — |
| Mecklenburg | NC | Unranked | — | — | — | — | — | — | — | — | Unknown | — |
| Gaston | NC | Unranked | — | — | — | — | — | — | — | — | Unknown | — |
| York | SC | Unranked | — | — | — | — | — | — | — | — | Unknown | — |

## Read the results

- **—**: No research result or date recorded here.
- **Built**: Landman has an importer. This does not establish current coverage or release readiness.
- **Manual**: An operator must supply files. Union has an importer for all four tax files.
- **Sample**: The researcher retrieved and inspected representative records. This does not establish countywide coverage.
- **Metadata**: The researcher inspected the schema but not the records.
- **Documented**: The publisher describes the source. Retrieval is untested.
- **Restricted**, **Failed**, or **Not found**: Access was restricted, a test failed, or the search found no suitable source. These are different results.
- **Mixed**: Sources or jurisdictions have different results. See the county report for each result.

Tax includes billing, delinquency, foreclosure sales, and cases in the foreclosure process. Zoning includes municipal and planning jurisdiction coverage. Structures and assessments provide separate vacancy evidence. Soil is optional. See the [V1 requirements](../../plans/v1.md) for release checks.

## Reusable Orca prompt

Replace `<county>` and `<state>` with the county name and two-letter state code.

> Research <county> County, <state>, for Landman. Write an integration specification, not a list of URLs. Follow repository access rules. Test permitted small samples, inspect the responses, and document field mappings, parcel joins, coverage gaps, and validation checks. Do not collect the full dataset. Save the report at `docs/research/counties/<state-code>/<county-slug>/README.md` with lowercase path components. Update only this county in `docs/research/county-integration-matrix.md`. Add a row if necessary. Link the county name to the report and record the research date as YYYY-MM-DD. Use the status definitions in the matrix. Estimate the remaining implementation effort as low, medium, high, or unknown. Explain the estimate in the report with evidence of reusable code, new work, and blockers. Preserve the research order and all other rows.
