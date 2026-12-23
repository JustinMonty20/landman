# Recent Review Findings

- **Unrelated bug / code smell:** `TestAutomaticValidationAndReplayFence` leaves `vacancy_latest_observations`, `ingest_captures`, and `vacancy_live_generations` rows behind on the shared disposable database. Running it before `TestPublicationAndGenerationInvalidation` (for example under `-shuffle=on`) fails at `internal/vacancy/publication_postgres_test.go:37` (`published without reviewed live generations`). Kept out of scope for this branch; `TestStructureShapeInvalidation` now restores prior observation heads and deletes its own fixture rows.
