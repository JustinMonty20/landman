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

Install the scanner versions in the [lint job](../.github/workflows/go-checks.yml) on `PATH`. Use ShellCheck 0.10.0. Install the Go standards tool with `go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0`. Install the UI packages with `npm ci --prefix ui`. For Pi, install Chromium in the worktree with `cd ui && PLAYWRIGHT_BROWSERS_PATH=0 npx playwright install chromium`. Pi uses a temporary home directory. A browser under the operator's home directory is not sufficient.

Use a complete Git history. Use the direct parent of a stacked PR. If the branches diverge, the path report and the lint checks use their last common commit. The comparison uses findings from that commit, not a file of accepted counts. A fix removes the finding from the next baseline when it reaches the parent. A missing tool or scan error must fail the check.

## Automatic local checks

Use a trusted Linux worktree with systemd user services. Check the [comparison branch](#select-checks) first. Put `$HOME/.local/bin` on the search path for Git and Pi. Install Git, Go, Make, Node.js, npm, and Python first. Install `uv` if ShellCheck or zizmor is missing.

For Pi, use [one approval for this clone](pi-path-verification.md#one-approval-for-this-clone). Pi then runs setup for the active worktree and new task worktrees. Do not also use the manual installer.

For manual setup, run this command once in each trusted worktree:

```sh
./scripts/verification/setup.sh
```

The script installs missing scanners and Goose in `$HOME/.local/bin`. It uses fixed versions for new tools. It does not replace or update tools already on the search path. It runs `npm ci` to replace the installed UI packages and installs Chromium for Playwright in the worktree. It then enables local checks, shows their status, and prints the Pi commands. Only you can approve [Pi verification](pi-path-verification.md#automatic-completion). The script does not use sudo, edit shell startup files, or install [database test prerequisites](../README.md#verify-the-project) other than Goose.

If a step fails, correct the error and run the same command again. To inspect the service without reinstalling packages, run `python3 scripts/verification/local_checks.py status`.

The installer enables a user service and a Git pre-commit hook. It refuses to replace a custom hook path or hide existing executable hooks. It also refuses incompatible shared `core.worktree` or `core.bare=true` settings. It enables Git’s shared `extensions.worktreeConfig` setting to select a hook path for this worktree only. Removal leaves that setting enabled to preserve other worktree settings. The service starts now and at user login. It does not need Pi or an open terminal. It uses the tool search path from installation. Read its output with `journalctl --user -f -u UNIT`. Replace `UNIT` with the service name from the status command. Service status indicates whether the process runs, not whether checks passed.

**Trust:** The watcher and hook execute code from the worktree as your user. They do not use Pi permission prompts. Remove them before you switch to untrusted code, move the worktree, or delete it:

```sh
python3 scripts/verification/local_checks.py remove
```

- **Save:** The service checks the worktree at startup. It then checks changed paths about once per second when idle. It combines changes during a run for the next pass. This includes edits by people and agents. Do not also start `make watch` in that worktree.
- **Commit:** The hook loads the selector and its imports from the Git index. Git checks the staged tree against HEAD in a temporary repository. It uses the current installation of UI dependencies. It does not stash files. Unstaged fixes cannot hide a staged error. A failed check stops the commit. To repeat the installed hook, run `sh "$(git rev-parse --git-path hooks/pre-commit)"` from the worktree root. The direct `node scripts/verification/paths.mjs --staged` command uses the working copy of the selector and its imports. A local hook is not a security boundary. CI checks the pushed changes independently.
- **Fast checks:** The selected subset covers Go format and vet, Go standards, typed UI checks and lint, migration versions, path tests, and fast repository lint. It excludes race tests, database tests, the production build, browser tests, and skill reviews.
- **Agent completion:** Enable [automatic Pi verification](pi-path-verification.md#automatic-completion) separately. Other agents must run the full selected checks before handoff.

## Run checks

| Command | What it checks |
| --- | --- |
| `make check` | Fast source checks, scripts, path rules, and lint checks. |
| `make watch` | Run the same fast checks as the user service. Repeat the applicable subset after each change. Stop with Ctrl+C. |
| `make check-standards` | Check Go errors, resource use, cancellation, and logs against the PR target. |
| `make check-go` | Go formatting, vet, Staticcheck, and race tests. |
| `make check-db` | Migrations and PostgreSQL tests in disposable PostGIS databases. |
| `make check-ui` | Svelte errors and warnings, ESLint, Stylelint, UI unit tests, and the production build. |
| `make check-types` | New unsafe operations and unhandled promises in TypeScript source and test files. |
| `make check-browser` | Playwright tests on desktop and tablet. |
| `make check-paths` | Rule selection, page assignments, and executable test files. |
| `make check-lint` | Static analysis and checks for new findings. |
| `make check-ci` | All required local code checks. This does not check GitHub metadata or approve Pi rules. |
| `make check-fuzz` | Optional generated inputs. Each fuzz target runs for ten seconds. The race tests always run the saved examples. |

Full lint and Go standards use a temporary copy of tracked files and non-ignored new files. They read the working copy, including unstaged edits. Explicit package paths include hidden tools such as the verification CLI. The checks do not select `vendor` or `testdata` directories as packages. An ignored file cannot enter the scan through a package that contains tracked files. A symbolic link to a file stops the copy. The base scan uses the Git archive of the comparison commit.

The watch command saves only hashes and counts for the standards comparison in a temporary directory. It checks the worktree on each applicable edit. It discards the saved counts when the comparison commit or the checker changes. Pi, CI, and `make check-standards` always scan both revisions.

The watch command does not run the database or browser suites. It does not run skill commands. Use the full selected checks before handoff.

## Go engineering standards

Run `make check-standards` for a focused check. The same command runs in `make check`, `make check-ci`, and the GitHub lint job. Pi and `make watch` select it for changes to Go files, module files, the Makefile, or the standards checks.

The command checks a small Go example with known errors. It then scans the base and your worktree with the same tools. It includes untracked Go files, PostgreSQL tests, and the verification CLI. It does not run the examples or connect to a database.

- **Errors.** Correct new unchecked errors, including errors assigned to `_`. Preserve causes with `%w` and use `errors.Is` or `errors.As` for wrapped errors. Close HTTP bodies and SQL resources. Check `rows.Err()` for both `database/sql` and `pgx/v5`. Closing the rows does not check for a failure during iteration. Pass the caller context. Use context-aware structured logging and snake_case keys.
- **Suggestions.** `wrapcheck` reports unwrapped errors from other packages. `err113` reports error creation and comparison patterns. These two checks do not block a change. A caller can already have the necessary context.
- **Existing findings.** The comparison uses the file, rule, diagnostic, and source line without extra whitespace. Moving a line within a file does not create a new finding. Adding a second copy does. A changed line can require a fix. Do not suppress a warning to pass the comparison.
- **Tool errors.** A missing analyzer, a failed scan, or a failed example stops the check. Fix the tool error before you use the result.

### Landman source checks

The Go command in `scripts/verification/landmancheck` reads the syntax of production files in `cmd/` and `internal/`. It does not run application code.

- Name the operation in an error. In ingestion and storage code, the check rejects wrappers such as `fmt.Errorf("failed: %w", err)`.
- In record loops in connectors and data stores, include the failed operation and the stable record ID. The check recognizes direct references to `ID`, `ObjectID`, `FeatureID`, `RowID`, and `PIN`. It does not prohibit a bare `return err` elsewhere.
- Check transaction commit errors. Pass the caller context to database and ingestion operations. Cleanup after cancellation can require a separate context.
- Include the attempt ID in job progress messages. Keep credentials and raw records out of structured logs.

The checks recognize direct calls and literal keys. Review indirect calls, dynamic keys, and messages for private data. Verify that each operation label and ID identifies the actual failure.

## Domain checks

- **Ingestion.** `TestCommandIngestionWiring` checks command syntax for direct importer calls and county tax processing. It does not trace indirect calls. For new entry points, verify that `jobs.Runner.Run` records the stable job ID and attempt. Keep file parsing and storage in the county job.
- **Schedules.** `TestIndependentSchedules` and the scheduler tests check the separate source calendars. Check that a parcel or soil change uses stored soil for derived work. A parcel change must not cause an extra soil download.
- **Deadlines.** Check job membership and both time limits for standalone, aggregate, and scheduled work. An absent job has no aggregate deadline. The property records command tests block a database write after the claim. They check exit and lease recovery after timeout and SIGTERM.
- **Geometry.** `TestPublicationAndGenerationInvalidation` checks hole boundaries that cross a concave shell. `TestStoredTopologyMeasuredEvidence` checks shared edges, gaps, and small positive overlaps. For a new layer, verify full ring containment. Complete the overlay in the stored coordinate system before transforming geometry for measurement. A conflict requires positive area, not a minimum acreage.
- **Privacy.** The database checks use two users for board, scratchpad, contact, task, and record isolation. Test each new private operation with the same parcel and separate users. Check both read and write access.

## Fresh database checks

`make check-db` applies the 16-file baseline to new disposable PostGIS databases. It runs local fixture imports, replay fences, rejected-write checks, and downgrade-refusal checks. It does not upgrade an existing database or establish a complete county rebuild.

Run `bash scripts/verification/parcel-replay.sh` for the focused fresh-baseline parcel replay fence. It verifies A published, B failed and retained, C rejected, then stale B replay without changing the rejection cutoff or published state. The former schema-56 upgrade procedure is not supported. Its saved seed input and past results are historical records only.

## Extend coverage

Add a regression test before you fix an error. Show that the test fails for the original error. Keep a small example in the repository. Check both success and failure for each new verification command. Keep the original failure status.

For a new page, assign a browser test in `scripts/verification/paths.test.mjs`. For a new executable, add tests in the same package. These checks verify test assignments, not the quality of the assertions. Review the [product verification skills](../.cursor/skills/verify-landman/SKILL.md) when a user path changes.

Keep live sources, operator files, performance measurements, and countywide checks separate. A fixture pass does not prove the [V1 release requirements](../plans/v1.md).
