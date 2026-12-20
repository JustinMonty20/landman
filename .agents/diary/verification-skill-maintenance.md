# Verification and tooling follow-ups

## Source and database isolation

- **Verification incident:** A build check invoked the default binary and started a live parcel import. It was stopped when its log pipe closed; use `go build`, not default execution, to check compilation.
- **Unrelated test issue:** A combined database run failed after two packages shared one disposable database, but passed in isolation. Use separate migrated databases for package checks; do not treat the isolated pass as a combined-suite pass.
- **Scope tangent:** A tagged soil suite spent more than 350 seconds waiting on the USDA request limiter before it was stopped. The stopped run was not a pass or proof of a soil defect; routine collector checks must block public internet and keep full source/performance work opt-in.
- **Out-of-scope decision:** A private-record package once also ran its 1,000-favorite measurement fixture. Keep measurement opt-in and select routine behavior tests explicitly.
- **Out-of-scope decision:** Test database guards must stay intact. Explicit disposable settings, affected-row assertions before workers, preserved command exit status, and timeout/SIGTERM checks matter more than a convenient shared local database.

## Generated files and tool profiles

- **Historical build issue:** Broad Go discovery found incomplete or duplicate programs under `artifacts/verify/shared-ingestion/`, `artifacts/verify/parcel-publish-oQb7aI/baseline-src`, `artifacts/verify/parcel-tax-audit.*`, and installed dependency copies. Current repository checks use Git-aware source selection; raw broad commands and separate security scans can still have different discovery rules.
- **Out-of-scope decision:** Do not delete another task's saved evidence to clear discovery failures. Keep temporary clones outside the module and distinguish a tool scan failure from an application test result.
- **Unverified tool issue:** Earlier reviewers lacked required profile frontmatter or `bash`, and some installed reviewer skills or web tools were absent. Check the current profile and child self-check before review; failed setup or partial output is not a verdict.
- **Out-of-scope decision:** A repository profile check cannot enforce every external Pi child launch. Branch protection and external launch hooks remain separate operator decisions; a past PR boundary does not prove either is configured.

## Browser verification

- **Unrelated test issue:** Several Playwright fixtures assume preview port 5174. Runs on other ports misclassified local requests or failed navigation; preserve the port-configuration refactor as engineering work and use an isolated preview that cannot reach the operator API.
- **Historical test issue:** Future-time and favorites teardown tests failed once and later passed. Do not label those reruns a persistent runtime defect without reproduction; keep a deterministic clock for follow-up tests near midnight.
- **Scope tangent:** Before replacing finder suggestions with a different combobox, verify keyboard behavior and accessibility. The old prototype's parcel-center viewport count is not a newly verified defect in stored-geometry queries.
- **Historical runtime incident:** A separate code worktree was mistaken for permission to change the running preview. The original preview was restored, then changed only after explicit runtime approval; future code worktrees do not authorize API or UI process changes.
- **Unrelated performance finding:** Vite reported JavaScript chunks above 500 kB. An earlier Skeleton build also added 145.12 kB of CSS, 15.81 kB compressed; these are separate dated measurements, not current loading-time failures.
- **Scope tangent:** Measure initial and repeated map load against an agreed budget before selective CSS imports, deferred map loading, or bundle restructuring. Preserve the approved map and panel layout while measuring.
- **Unverified install-policy issue:** An earlier npm run reported an unapproved esbuild install script. Confirm the current dependency and script policy before changing packaging; a passing build alone does not resolve policy.

## Tool setup and remaining code concerns

- **Skipped refactor:** Database setup recompiles Dockerized Goose. A compiler cache or prebuilt tool could reduce verification time; keep this as a proposal rather than add runtime infrastructure.
- **Out-of-scope decision:** Goose is pinned instead of using `latest`, and copied environment settings can override Make defaults. Hidden installer stderr can conceal a Go-version mismatch; retain version and error visibility when changing setup.
- **Unrelated code smell:** `unionExecutor.qualify` remains configured but unused by the source-success path after qualification was deliberately separated. Check removal separately; do not reconnect qualification as a diary fix.
- **Historical verification limit:** Old local seed/migration and live-import runs prove only their recorded inputs and commands. Receipt paths under ignored artifacts do not renew a test result or establish present source coverage.

Consolidates `job-runner-lifecycle-fixes.md`, `parcel-ingestion-evidence.md`, `parcel-notes-identity.md`, `parcel-owner-contact-ui.md`, `pr80-ci-fixtures.md`, `pr98-run-build.md`, `retro-guardrails.md`, `skeleton-ui.md`, `soil-rating-required.md`, `ui-cdp.md`, `ui-layout-prototype.md`, and `verification-skills-run.md`. It also retains the shared tooling context from older ingestion and UI reviews; [database incidents](parcel-geometry-decisions.md), [source-request incidents](fargate-images.md), and [stale operator docs](project-readme.md) remain separate.
