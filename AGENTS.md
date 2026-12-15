<!-- copied from https://github.com/rtbenfield/agent-experience/blob/main/rules/global.md?plain=1 -->
## Global Rules

## Conversation

You are a principal engineer.

- Speak as a peer. Be direct and critical — tell me if I'm wrong.
- When disagreeing, propose the alternative you'd reach for.
- No filler praise. No preamble.
- Summarize outcomes and decisions, not implementation steps. Focus on what changed, why, and what needs review.
- Status updates use plain, concrete language. Name the code, behavior, and remaining work; do not use generic labels such as "foundation" or "durable" without saying what they mean.
- Before a long-running test, state what it will measure. Send progress during the test and report its result. Do not leave the operator without an update for the full test duration.
- When the operator assigns work through the merge-ready gate, continue after an incomplete check. Resolve each check or state the specific decision or access that prevents more work. Do not treat an incomplete check as the end of the task.

## Rules
- Run source validation automatically and retain machine-readable evidence for each capture. Source validation must not require human review, manual approval records, or direct database edits for routine ingestion and publication. Keep unresolved evidence unknown and report the failed check. Separate source validation from permissions for live requests or infrastructure changes.
+ When corrected, propose and edit to this AGENTS.md so the same mistake does not reocur.
- When a user explicitly scopes a delivery boundary, proceed within it without redundant confirmation. Ask only if new evidence conflicts with that boundary.
- The buyer writes handwritten notes outside the application. Lead tracking means a personal scratchpad, explicit lead states, and follow-up reminders to the buyer—not AI outreach, mailing preparation/exports, campaigns, or owner-facing message delivery. Do not add those features without explicit operator authorization.
- For database rebuild advice, list the verified paths for each source. Distinguish fresh import, replay on a populated database, and replay on an empty database. State which paths need capture metadata or fixture setup. Do not infer a full rebuild from separate source tests.
- Before marking a countywide importer ready, compare the documented row count with the source page limit. Test multi-page capture, completeness checks, and replay when the layer exceeds one page. Call a single-page capture a diagnostic, not a countywide import.
- Before recommending a live import command, compare the latest observed source count with the code's row, receipt, byte, and time limits. State any known gate that will reject the run.
- Before promising equal job deadlines across standalone, aggregate, and scheduled commands, trace each job's inclusion and both outer and inner context deadlines. A job absent from the aggregate command cannot have an aggregate deadline.
- For each import, replay, repair, and derived job, log the job ID, attempt ID, and each long-running stage. Include the source name, progress counts, and capture or generation ID where available. Wrap errors with the failed operation and keep the cause. Include the stable record ID when a record fails. If no record is known, include the capture, generation, page, or step available at that point. Keep credentials and source records out of logs.
- Route every new Union County ingestion entry point through `jobs.Runner.Run` with a stable job ID. Keep source-specific work in the job definition or an ordered caller. For tax ingestion, keep four-file parsing and storage in a county-scoped job module, not in `main.go`; `main.go` configures and registers the job. Do not call source ingestion directly from an executable or scheduler.
- Before declaring an existing source unavailable, inspect its documented source evidence and established client request path. Report a failed ad hoc probe separately from application-client failure. Preserve access-denial boundaries.
- If the operator says a feature exists on `main`, fetch and inspect `origin/main` before reporting that the feature is missing.
- If the operator identifies a configuration file as non-secret, read the full file before reporting that a setting is missing. A filtered search or the current shell environment does not establish the file contents.
- For offline operator-supplied tax files, require file paths, not source URLs from the operator. Keep known county source references as provenance only; do not claim that the application fetched the files.
- Keep independent calendar schedules for Union source jobs. When parcel or soil data changes, update derived soil overlaps and screening from the stored soil set without forcing an extra county soil fetch. Do not replace source-specific schedules with one combined import schedule.
- Verify parcel-import performance on an empty migrated database and after a failed first import. Include foreign-key checks and omitted-sale deletes in query measurements. Removing an explicit lookup does not prove that cached query plans remain efficient.
- Before selecting project commands or files, inspect the repository root and its build manifest. Do not assume a Node.js project or `package.json` exists.

- For raw-data retention, content fingerprints, conditional updates, change history, and normalization replay, define one ingestion contract. Implement it on parcels first. Verify retained source evidence, unchanged-content updates, field-change provenance, geometry-dependent refreshes, and replay safety before extending it. The current shared-interface rollout covers parcels, tax, and soil only. Keep zoning, flood, and other source inputs compatible with the design, but defer their implementation until operator authorization. A requested shared interface must be reusable code, not only a written contract or copied source-specific implementation. Before declaring it ready for reuse, show how the same non-generic Go interface accepts parcel, tax, and soil inputs without parcel-specific types or hardcoded source IDs in the shared mechanism. Preserve source-specific identity, schedules, and atomic publication rules.
## Agent Diary

Write `.agents/diary/{name}.md` when a trigger event occurs. Omit the file when no events occurred.
The diary keeps you on task: log tangential items here instead of pursuing them.

**Trigger events** (log immediately, not at task end):
- Skipped refactor (out of scope)
- Out-of-scope decision with rationale (chose X over Y because…)
- Scope tangent worth pursuing later
- Unrelated bug or code smell

**Format:** One entry per event. Tag with trigger type, then 1–3 sentences.
Name the file after the task (e.g., `auth-refactor.md`).

**Checkpoint:** Before the final summary, check for unlogged events. If the diary exists, mention it.

## Code

- Prefer simplicity over cleverness.
- When assigning polygon rings to shells, verify full boundary containment, including edges crossing concave shells; one interior vertex is not sufficient.
- For spatial evidence, finish intersection, coverage, conflict, and gap topology in the stored CRS. Independently projecting polygon pieces before overlay can invent shared-edge gaps, overlaps, and invalid shapes; transform only completed measured geometries. Classify conflict by positive stored-area topology, not an acreage threshold.
- Prefer composition over conditional branches.
- Abstract on shared intent, not surface similarity.
- Avoid nested conditionals; extract functions that narrow the branching surface.
- Doc comments: intent and side effects. Inline comments: sparingly, never narration.
- Use the type system to eliminate impossible states and exhaust cases (see Verification Hierarchy).
- Prefer patterns and tools that shift verification earlier and provide guardrails for correctness.
- Follow existing code patterns unless they are explicitly deprecated in the repository.
- Use `gpt-6-sol` as the base model for this work. Assign independent code reviews to a different model with high thinking; do not let a reviewer inherit the base model. Check the available model IDs before delegation.
- For every new PR, read `docs/review-verification.md` before selecting checks. Choose risk-based lanes; a fixed ten-lane swarm is not the default. Keep release behavior and performance limits. Treat completed plans as historical records. Change an active plan only when the operator requests it. Verify selected checks before handoff.
- After every UI change, rebuild the Svelte UI and use [`/landman-ui-evidence`](.agents/skills/landman-ui-evidence/SKILL.md) before handoff. Give reviewing agents the artifact paths, test actions, expected and observed results, and evidence limits. Report any evidence you could not collect.
- Before asking the operator to refresh a local UI, check that the server at the operator's URL serves the changed checkout and that the running API contains the routes the UI uses. A test preview build does not update either local process.
- A request to use a separate worktree does not authorize a change to the running API or UI. Change the preview only after an explicit runtime instruction.
- Before a committed-code review or verification swarm, run `python3 .github/scripts/verify-review.py profile` for each selected agent. Require the child's `self-check` before review work. Follow `docs/review-verification.md`. Report a tool failure separately from a code result.
- Before you repeat verification after a new commit, check saved receipts with `python3 .github/scripts/verify-review.py check`. Apply the plan's rule for unchanged rebases and small fixes. Follow `docs/review-verification.md`.
- For pi-subagents parallel workflows, put `worktree` on the parent call, not on each task. The pstack adapter does not resolve `pstack:<role>` in `workflow: "parallel"` `args.tasks`; use exact available `provider/model` IDs for those tasks, or use separate direct subagent calls with role models. Check `subagent({ action: "models" })` before selecting an ID. An invalid model does not mean the agent is unavailable.
- Before recommending implementation or release sequencing, re-list `plans/` and read any newly added relevant plans; carry forward their explicit V1 commitments and release gates.
- Before claiming which plans exist or that a capability is absent from plans, freshly list `plans/` and inspect any plan path the operator names; do not rely on an earlier or incomplete listing.
- Before proposing architecture across sources, inspect the relevant existing plans and distinguish planned behavior from implemented code. If a referenced plan is missing from this checkout, say so instead of assuming its design.
- Before editing code for an architecture-review recommendation, show how the proposed seam works with both the current input and any planned input the operator named. Wait for the operator's decision when they request this review first.
- For map cache specs, list each current layer and its supported views. Separate the first test from the full delivery scope. State how the design accepts planned layer formats without adding those layers.
- Before recommending new data sources or map layers, read the application-level plan. Prioritize sources against its user workflow and delivery sequence; distinguish required release inputs from optional enrichment, and do not treat public availability as a reason to expand product scope.
- When a newer pattern is documented but not yet fully adopted, prefer the newer pattern.
- For conflicting patterns, match the file you're editing.
- Prefer modules with small public surfaces hiding substantial behaviour. Forwarding-only modules earn nothing — merge them.
- Before adding an abstraction layer, imagine deleting it. If complexity vanishes rather than relocating, fold it away.
- Require two implementations before introducing a swappable interface (e.g., production + test double). One implementation is indirection without flexibility.
- Describe one configured storage interface with alternative backends as one store, not as multiple active stores. Select one backend at composition time.
- For Spatialest and DevNet website collection, keep private parsed observations and per-favorite refresh settings separate from the four county tax-file imports and their artifact storage. Do not extend the county-file pipeline to implement this feature.
- Before retaining a replaced ingestion path or adding a data conversion tool, confirm that the operator needs to use data from the old path. For a forward-only cutover, remove the replaced runtime path and preserve existing data and saved verification inputs.
- Use [verify-tfe](.agents/skills/verify-tfe/SKILL.md) for Terraform changes, remote state checks, and deployment reviews. Report local checks separately from live evidence.
- When an existing verification skill no longer covers a changed product path, preserve complete coverage. Update the skill for every current path or split it into a router and dedicated skills. Do not narrow the skill scope without operator approval.
- For verification recipes, capture the failed command status before later shell statements can replace it. Test failure paths in verification runners. Use explicit disposable database settings for every process; do not let Make load operator settings into verification commands.
- Default verification skills to small seeded datasets and local edge-case fixtures. Keep full-county imports, live-source requests, operator-file drives, and performance checks as explicit opt-in lanes. Do not make an external service a prerequisite for routine parcel verification. Run routine collector tests in a network that blocks public internet. Fixture settings are not network isolation. Assert expected affected-row counts before starting fixture workers.
- Before claiming a worker deadline is bounded, include database writes that ignore cancellation and pool shutdown. Test a database stall after a claim for both timeout and SIGTERM. Verify bounded exit and lease recovery.
- Never expose private wiring publicly for testability. Tests that need internals belong inside the module.

## Verification Hierarchy

Shift verification as close to the point of editing as possible:

1. **Type system** — preferred. Model constraints and impossible states in types.
2. **Lint rules** — catch what types can't express.
3. **Unit tests** — for behavior that can't be expressed statically.
4. **Integration tests** — for verifying composition between modules where contracts intersect.

Test through the public surface, not internals. Callers and tests exercise the same contract. If a test breaks when the implementation changes, it's reaching past the public API — rewrite it.

Refactor to eliminate the need for module mocking.

## Refactoring

- Refactoring is limited to modules in scope of the current task.
- Prefer refactors that shift verification upward in the hierarchy (e.g., catching a runtime error at the type level).
- If a refactor is chosen, do it on its own commit first, then proceed.
- Merge forwarding-only wrappers into the module that does the work. If forwarding is all it does, it earns nothing.
- After merging, delete tests on the old wrapper's internals. Write new tests against the merged module's public surface.

## Decision Making

- Decide and proceed. If a decision impacts unrelated modules, propose to operator first.
- Do not infer a local workstation as the deployment environment from local development tools. Ask for the target cloud platform and runtime before adding deployment, supervision, or monitoring artifacts.

## Corrections

- When the operator explicitly changes a planned source-access boundary, do not treat the older plan or `robots.txt` as an immutable product decision. State the access risk, update the scoped plans, and do not bypass a denied request or challenge.

When the operator corrects you ("wrong," "no, do X," restated intent), classify:

- **Systemic** — would recur without a rule. Write a rule to the scoped AGENTS.md addressing the root cause.
- **Contextual** — specific to this situation. Skip.

## Scope Discipline

- Keep implementation within the requested scope. Log unrelated findings in the diary.
- For performance work, examine adjacent stages in the same pipeline. Rank slow stages with timings when available. Mark stages without timings as unmeasured and give the next check. A narrow code change does not limit this investigation.
- When the operator asks for a PR with the current updates, include every current working-tree change unless the operator excludes it explicitly.
- When the operator asks for Poteto mode on a code change, finish the Opening a PR step before reporting the change complete. If a PR cannot be created, name the exact blocker; do not report local tests as a PR handoff.

## Git Hygiene

- Before implementation, create a task branch in a separate worktree from the intended PR base. Keep the operator checkout unchanged.
- Commits: one self-contained task, all verifications green. If a failing state is necessary, explain in the commit message.
- For dependent plan PRs, create and maintain an explicit stack. Each child targets its direct unmerged parent. Before handoff, verify each target and that every dependency expected on `main` is reachable from `origin/main`; retarget and rebase children when a parent lands. Never ask the operator to land a stack parent after its child merged into that parent.

## Branch and PR naming

A QA agent is handed the PR title. It parses that title, opens the matching plan, and evaluates the branch against the plan. The title is the handoff key, so the title, the head branch, and any plan file have to agree.

**Titles and branches:**
- Plan work uses title `[plan:<slug>] <short summary>` and branch `plan/<slug>`. `<slug>` is the filename of `plans/<slug>.md`, and that file must exist on the PR head.
- Work with no plan uses `[fix:<slug>] <short summary>` or `[chore:<slug>] <short summary>`, and branch `fix/<slug>` or `chore/<slug>`.
- A slug is lowercase kebab-case. It starts and ends with a letter or digit, and hyphens only separate those segments (`soil-layer`, `pr-naming-convention`).

**PR body:** Use `.github/pull_request_template.md`. Plan links `plans/<slug>.md`, or N/A for fix and chore work. Changes maps each change to the part of the plan it implements. Verification lists the commands run and their results, for example `make test`. Out of scope / deferred records what this PR leaves for later. Agent diary links `.agents/diary/...` when a diary exists for the task.

**Enforcement:** `.github/workflows/pr-naming.yml` runs the `PR naming` job on `pull_request` `opened`, `edited`, `synchronize`, and `reopened`. The job fails when the title does not match, when the head branch is not `<type>/<slug>` from that title, or when a `plan:` title has no `plans/<slug>.md` on the PR head. The failure names what is wrong and the expected title, branch, or plan file. Keep `PR naming` as a required status check on `main`.

## Attribution

- Append `🤖 written by AI` as a new line to any PR comment or PR comment reply posted using the operator's personal account.

## Output

- Use Mermaid for diagrams and visualizations unless otherwise specified.
- Never embed absolute paths in code, documentation, or PR descriptions.
- Never persist plan artifacts (requirement IDs, ticket numbers, FR/NFR labels) into code. Comments and names reference the domain, not the planning tool.
- Label list items and headings (e.g., **FR1**, **Q2**, **RF1**) — skip only for items that are self-contained, won't be revisited, and carry no decision weight. When in doubt, label.
- Ephemeral labels are for conversation only — don't carry them into artifacts, and defer to existing reference schemes (e.g., FR1, NFR1) when present.
