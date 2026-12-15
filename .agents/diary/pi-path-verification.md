# Pi path verification diary

- **Out-of-scope decision:** Keep `chore/verify-tfe` as the base. The extension only configures Terraform verification. Do not add AWS, deployment, UI, Go, database or ingestion rules.
- **Out-of-scope decision:** The Terraform runner needs a local provider mirror, which this worktree lacks. Do not install from a live backend or use AWS credentials. Runner integration remains unmeasured.
- **Scope tangent:** A new worktree can be created, edited and committed in one bash call. Use its initial Git HEAD reflog entry as the baseline. Fail closed if it is missing; do not treat the final clean HEAD as the initial state.
- **Skipped refactor:** Keep the Git snapshot and receipt logic under one extension writer. Splitting trust and baseline ownership would create two mutable writers with shared invariants.
