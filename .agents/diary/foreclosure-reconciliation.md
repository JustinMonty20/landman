# Future tax upload trigger

- **Scope tangent:** The operator requested a later bucket-upload action to start tax ingestion after cloud infrastructure exists. Keep this feature request; local four-file ingestion does not fulfill it.
- **Out-of-scope decision:** A future trigger must call the same county tax job through `jobs.Runner.Run`. Reuse verified source metadata and database reconciliation; do not add local-path assumptions to the reconciliation module.
- **Out-of-scope decision:** Select and approve the cloud runtime, infrastructure, and event adapter separately. This diary cleanup does not authorize deployment or live requests.

Consolidates the bucket-trigger request from `tax-data-ingest.md`.
