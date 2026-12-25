# Backend Verification Follow-ups Diary

- **Unrelated bug / code smell:** Under `-shuffle=5`, running `TestPublicationAndGenerationInvalidation` immediately before `TestCapturedReceiptsAdmissionPublicationAndAPI` fails at `internal/vacancy/capture_journey_postgres_test.go:271` (`union_structures_171: changed same-version source policy refused`) because `TestPublicationAndGenerationInvalidation` does not clean up its `vacancy_source_policy` rows on exit. Kept out of scope for this branch (which scopes vacancy isolation to `TestAutomaticValidationAndReplayFence`).
