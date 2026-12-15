# Pi path verification diary

- **Out-of-scope decision:** Keep `chore/verify-tfe` as the base. The extension only configures Terraform verification. Do not add AWS, deployment, UI, Go, database or ingestion rules.
- **Out-of-scope decision:** The Terraform runner needs a local provider mirror, which this worktree lacks. Do not install from a live backend or use AWS credentials. Runner integration remains unmeasured.
- **Scope tangent:** A new worktree can be created, edited and committed in one bash call. Use its initial Git HEAD reflog entry as the baseline. Fail closed if it is missing; do not treat the final clean HEAD as the initial state.
- **Skipped refactor:** Keep the Git snapshot and receipt logic under one extension writer. Splitting trust and baseline ownership would create two mutable writers with shared invariants.
- **Root-cause trigger:** The registered nested bash tool returns `{result, isError}`, not the tool result directly. A real Pi RPC fixture caught the crash and stuck `running` receipt that helper tests missed. Preserve receipt finalization on every nested-tool exit.
- **Contract trigger:** A skill with only `type` and `name` is valid but cannot pass without a deterministic runner. Keep it blocked until the operator configures one; do not guess a command.
- **Review trigger:** A newly created worktree must inherit baseline rules from its initial commit, not trust its edited rules on discovery. Accept explicit worktree arguments for rule approval.
- **Harness trigger:** Pi stores user prompts as text blocks and nested tool results in `response.result`. The fixture provider must read text blocks, and tests must inspect the actual registered tool event before trusting a receipt.
- **Boundary trigger:** An advisory failure does not gate settlement; a required failure gets one continuation and then an explicit incomplete message. Check both from Pi RPC events.
- **Review trigger:** Initial secondary policy identity must be paired with its baseline in primary private state, even without any secondary receipt. Real saved-session restart and `/reload` regressions cover both existing and newly discovered worktrees.
- **Review trigger:** Approval binds Pi-discovered SKILL.md canonical path and content independently of optional dependency globs. Custom project and disposable user-skill discovery fixtures cover provenance; detached approval binds commit ID.
- **Evidence trigger:** Private runner receipts retain command reference/hash, cwd, timeout/cancellation state, explicit missing exit code, fingerprints and agent report hashes. `/verify-rules` displays configured commands deliberately; never copy them into receipts.
- **Migration trigger:** An old saved secondary baseline may lack its original policy hash. Fail closed rather than synthesize it from the current policy; a new session is required if there is no persisted secondary state.
