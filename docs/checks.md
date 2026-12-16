# Repository checks

Use the project root. Use Linux with user and network namespaces, Python 3.10 or later, Go from `go.mod`, Node.js 24, and Make. See [project setup](../README.md#verify-the-project) for the other tools.

## Select checks

Fetch the PR target. Run `make check-plan` in each worktree. The command lists checks for committed, staged, unstaged, and untracked changes. It does not run them.

For a child PR, set the Git comparison branch in the child worktree. For example:

```sh
git config --local "branch.$(git branch --show-current).gh-merge-base" origin/chore/browser-checks
```

Update this setting when the PR target changes. For one command, set `CHECK_BASE` to override the setting. Without either setting, the default is `origin/main`.

Pi and the command use the same [path rules](../.pi/verification-rules.json). Pi compares the session changes, not the PR. In Pi, inspect `/verify-rules`. Only the operator can approve the exact rules for a branch with `/verify-trust`. Use `/verify` and inspect `/verify-status`. Report blocked checks separately. A local command cannot issue a Pi receipt. See [Pi verification](pi-path-verification.md) for the trust and receipt limits.

Outside Pi, run each listed command. For a skill, follow its instructions. Give each agent its worktree, PR base, and required checks. Report the command, result, and missing evidence. Use [review verification](review-verification.md) before a PR.

## Prepare tools

Install the scanner versions in the [lint job](../.github/workflows/go-checks.yml) on `PATH`. Use ShellCheck 0.10.0. Install the UI packages with `npm ci --prefix ui`. For Pi, install Chromium in the worktree with `cd ui && PLAYWRIGHT_BROWSERS_PATH=0 npx playwright install chromium`. Pi uses a temporary home directory. A browser under the operator's home directory is not sufficient.

Use a complete Git history. Use the direct parent of a stacked PR. If the branches diverge, the path report and both lint checks use their last common commit. The comparison uses findings from that commit, not a file of accepted counts. A fix removes the finding from the next baseline when it reaches the parent. A missing tool or scan error must fail the check.

## Run checks

| Command | What it checks |
| --- | --- |
| `make check` | Fast source checks, scripts, path rules, and lint checks. |
| `make watch` | Run the fast checks and UI checks. Repeat the applicable subset after each change. Stop with Ctrl+C. |
| `make check-go` | Go formatting, vet, Staticcheck, and race tests. |
| `make check-db` | Migrations and PostgreSQL tests in disposable PostGIS databases. |
| `make check-ui` | Svelte errors and warnings, ESLint, Stylelint, UI unit tests, and the production build. |
| `make check-types` | New unsafe operations and unhandled promises in TypeScript source and test files. |
| `make check-browser` | Playwright tests on desktop and tablet. |
| `make check-paths` | Rule selection, page assignments, and executable test files. |
| `make check-lint` | Static analysis and checks for new findings. |
| `make check-ci` | All required local code checks. This does not check GitHub metadata or approve Pi rules. |
| `make check-fuzz` | Optional generated inputs. Each fuzz target runs for ten seconds. The race tests always run the saved examples. |

The watch command does not run the database or browser suites. It does not run skill commands. Use the full selected checks before handoff.

## Domain checks

- **Ingestion.** `TestCommandIngestionWiring` checks command syntax for direct importer calls and county tax processing. It does not trace indirect calls. For new entry points, verify that `jobs.Runner.Run` records the stable job ID and attempt. Keep file parsing and storage in the county job.
- **Schedules.** `TestIndependentSchedules` and the scheduler tests check the separate source calendars. Check that a parcel or soil change uses stored soil for derived work. A parcel change must not cause an extra soil download.
- **Deadlines.** Check job membership and both time limits for standalone, aggregate, and scheduled work. An absent job has no aggregate deadline. The property records command tests block a database write after the claim. They check exit and lease recovery after timeout and SIGTERM.
- **Geometry.** `TestPublicationAndGenerationInvalidation` checks hole boundaries that cross a concave shell. `TestStoredTopologyMeasuredEvidence` checks shared edges, gaps, and small positive overlaps. For a new layer, verify full ring containment. Complete the overlay in the stored coordinate system before transforming geometry for measurement. A conflict requires positive area, not a minimum acreage.
- **Privacy.** The database checks use two users for board, scratchpad, contact, task, and record isolation. Test each new private operation with the same parcel and separate users. Check both read and write access.

## Extend coverage

Add a regression test before you fix an error. Show that the test fails for the original error. Keep a small example in the repository. Check both success and failure for each new verification command. Keep the original failure status.

For a new page, assign a browser test in `scripts/verification/paths.test.mjs`. For a new executable, add tests in the same package. These checks verify test assignments, not the quality of the assertions. Review the [product verification skills](../.cursor/skills/verify-landman/SKILL.md) when a user path changes.

Keep live sources, operator files, performance measurements, and countywide checks separate. A fixture pass does not prove the [V1 release requirements](../plans/v1.md).
