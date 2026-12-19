# Project path verification in Pi

## Install

Use Pi 1.8.0 or later. Start Pi in a trusted Git worktree. Pi loads `.pi/extensions/path-verification/index.ts` from this project after project trust. Do not install the extension globally. Run `/reload` after you change extension code or skill files.

This extension does not replace Pi project trust. Review the extension and the project skill before you grant project trust. Project trust does not approve commands in verification rules. Use `/verify-trust` to approve the exact rules file content and branch in the active worktree. The command asks you to confirm. Its approval binds every available Pi-discovered skill’s canonical SKILL.md path and full contents, even with `dependencies: []`, as well as optional supporting dependency fingerprints. A skill absent from Pi discovery or absent at its discovered path has an explicit unavailable trust identity. If it later becomes available, the prior approval is invalid and the user must review and approve again before its runner can run. Detached HEAD approval binds the commit, not a shared detached label. A model cannot approve its own rules. Changed rules, skill dependencies and branch switches need new approval. Use `/verify-trust <absolute-worktree-path>` to approve rules for another session worktree after review. `/verify-reset <absolute-worktree-path>` targets its receipts. `/verify-exception <key> <absolute-worktree-path>` records a user exception there. Non-interactive runs cannot approve rules. `/verify-reset` asks before it clears passed receipts. Reset keeps the original baseline and rule trust.

## One approval for this clone

Use this option only for trusted Landman code. First, check the [local setup requirements](checks.md#automatic-local-checks). Start Pi in the trusted worktree you want to enable. Review the verification extension, scripts and Makefile. Run these commands in Pi:

```text
/reload
/verify-rules
/verify-trust --project
/verify-project status
```

Confirm only after you review the scope. This option replaces the manual setup command and session-only approval for automatic Make checks. It does not grant Pi project trust. It does not approve skill reviews or manual tool calls. For those, use the session commands below. If you installed the manual watcher, remove it before changing modes.

**Scope.** Pi stores one approval in the clone's common Git directory. It covers the active worktree and new direct children of the primary checkout's `.worktrees/` directory. Other worktrees that existed at approval are excluded. This includes no other clone. Git cannot distinguish a worktree made by an agent from one made by a person. Both qualify in this directory. The approval remains valid across sessions and branches with matching verification files.

**Setup.** At session start and after a completed tool turn, Pi checks for new worktrees. It runs the setup script once per matching worktree and policy. This can install tools, UI dependencies, Chromium, a systemd user service, and a Git pre-commit hook. The first run can take several minutes. Create a worktree in a separate tool turn before you commit. Pi cannot install a hook between commands in one shell call. If setup fails, correct the problem and run `/verify-project retry`. Inspect the service with `python3 scripts/verification/local_checks.py status`.

**Agent feedback.** The service runs fast checks after a save, even when Pi is closed. After a tool turn with edits, Pi waits up to 90 seconds for the corresponding result. It gives the agent the failed targets and up to eight source locations. It does not send raw output. Use the service journal for details. A missing or outdated report is not a pass. These results never replace the full verification receipts. Pi runs the eligible full checks at the end of the task.

**Trust boundary.** This approval permits execution outside Pi Bash prompts. The policy covers the rules, Makefile, Go module files, verification scripts, Pi extension, and UI package and tool configuration. It checks the Git index and files on disk. A change stops managed execution until the approved content returns or you review and approve a new policy. An unapproved policy blocks the managed commit hook. Inspect the new policy from the worktree that contains it before you approve it. The approval is not a sandbox. Make and tests still run application code under your user identity. A process with write access to your private Git directory can change local settings. Do not enable this option for untrusted work.

**Removal.** Run `/verify-project off` to revoke future project execution. This does not cancel work already running or remove installed hooks and services. Run `python3 scripts/verification/local_checks.py remove` in each managed worktree before you delete it or switch to untrusted code.

## Automatic completion

For session-only automation, run `/reload` after you install the extension changes. Use `/verify-rules` and review the Make targets and project code. Approve the current rules with `/verify-trust`. Then use `/verify-auto on` and confirm. To select another session worktree, append its path to both approval commands. Use `/verify-status` to inspect the setting and results. Use `/verify-auto off` to stop future runs.

**Permission boundary:** This second approval permits execution outside Pi's Bash tool and its permission prompts. It does not install a service or Git hook. Only enable it for trusted code. A Make target can run project code, use Docker, download dependencies, and access files available to your user. The temporary home directory does not isolate the process. Install the tools on Pi's PATH. Install Chromium for Playwright with `cd ui && PLAYWRIGHT_BROWSERS_PATH=0 npx playwright install chromium`. The temporary home directory cannot use your personal browser cache.

At the end of a completed assistant turn without tool calls or a requested continuation, the extension runs the pending or stale required Make checks for the session changes. It runs them in sequence with `make -f Makefile`. This turn still has Pi’s cancellation signal. If that signal is unavailable, automatic execution does not start. The final settlement event checks the results. The only eligible targets are `check-go`, `check-db`, `check-ui`, `check-browser`, `check-scripts`, `check-paths`, `check-standards`, and `check-lint`. The command must match exactly and use the project root. A current pass needs no repeat. A failed check does not repeat for the same inputs. Review failures with `/verify-status`. Use the regular tool for a manual retry, a permission block, or a skill review. Incomplete verification still triggers the limited continuation below.

Approval applies to this Pi session, worktree, branch, and rule approval. Changes to the Makefile, verification scripts, Pi extension, or UI package scripts invalidate it. Review the changes before you enable it again. A new session requires new approval. The extension marks automatic receipts with `automatic: true`. Neither the watcher nor a Git commit can issue one.

## Configure rules

Edit `.pi/verification-rules.json`. The file uses `version: 1`. Each rule has an `id`, `paths`, `required`, and `checks`. Optional `exclude` filters paths for that rule only. Optional `inputs` adds files that affect its checks. Paths and inputs use project-relative `*`, `**`, and `?` globs. The extension rejects unknown fields and invalid values. A check can be:

```json
{"type":"command","command":"npm run check","cwd":"ui","timeoutSeconds":120}
```

A skill check can name a Pi-discovered project, user or package skill with `{"type":"skill","name":"verify-tfe"}`. This is valid but remains BLOCKED until a deterministic runner is configured. To run it, add a runner and declare its dependencies:

```json
{"type":"skill","name":"verify-tfe","runner":{"command":"bash .agents/skills/verify-tfe/verify.sh","cwd":".","timeoutSeconds":300},"dependencies":[".agents/skills/verify-tfe/**"]}
```

The SKILL.md instructions are always bound automatically. Include other files the check needs in `inputs` or `dependencies`; these globs are project-relative and do not silently include external runner dependencies. Pi discovery, not a hardcoded skills directory, determines available skills. Project-local custom skill paths follow the corresponding target worktree; external discovered skills use their canonical path. An unavailable skill blocks its selected check individually, not unrelated checks or unchanged worktrees. An unavailable advisory check remains visibly BLOCKED but does not gate required completion. Unreadable policy or skill files and escaping skill paths still fail closed. The same check in more than one rule runs once. All matching rules apply.

See [repository checks](checks.md) for the command checks. Use `make check-plan` to list checks for a branch. The Terraform rule still calls the local Terraform runner. It does not use live AWS, deploy resources, run apply or destroy, or access a remote backend. The runner needs a trusted local provider mirror. If it is missing, mark the check incomplete. Do not install providers from a live backend to make it pass.

## Run and inspect

1. Run `/verify-rules` to see configured rule IDs, paths, exclusions, inputs, required status and full check configurations (including commands). This deliberately displays configured commands to the user; do not put secrets in rules. Run `/verify-status` for the current result.
2. Approve the current executable rules with `/verify-trust` after you review the commands and skill.
3. For manual execution, run `/verify`. Pi asks the agent to use `path_verification`. The agent gets the full skill instructions from `path_verification` with `action: status`.
4. For a skill, the agent reviews inputs and sends structured preflight findings with `action: preflight`. The review must have `outcome: "passed"`; failed, blocked and incomplete judgments cannot pass. The extension requires this before the runner. It invokes the runner through Pi's built-in bash tool and its permission hooks with `action: run`. The agent then reports structured postflight results and artifact references with `action: postflight`.
5. Read the footer and `/verify-status` before completion. PASS means all required checks have current receipts. WAIT or BLOCK means completion remains incomplete. An agent report about a skill is **agent-reported judgment**, not independent proof of every instruction. The runner exit status is machine-checked. A selected missing required skill, runner failure, missing prerequisites, or review gap is incomplete. A selected missing advisory skill remains BLOCKED but does not gate required completion.

The extension takes an initial snapshot before agent work. It compares Git status and HEAD across turns, not tool names. It sees tracked, staged, unstaged, untracked, deleted and renamed paths. Git-ignored files do not trigger rules. It retains the first snapshot for each session across reloads. It snapshots preexisting worktrees before work. It uses a new worktree's initial HEAD reflog and treats its dirty files as changes if the worktree appeared during a bash invocation. It blocks if the initial reflog entry is missing. A secondary worktree that had no rules file at baseline and still has none is ignored when its changed paths match no active-worktree rule; its baseline remains available to detect later relevant edits. A change matching an active-worktree rule blocks explicitly for the missing secondary policy. Removing a policy that existed at baseline always blocks. Adding or weakening a policy, even to empty rules, still requires explicit trust. No check runs against an absent secondary policy. It does not attribute unchanged preexisting dirty files to the current session. It stores the snapshot and each secondary worktree’s original policy identity together in the active worktree's private Git directory, and receipts in the target worktree's private Git directory. A saved session made by an older extension without a recoverable secondary policy identity blocks on resume; start a fresh session rather than treating the current policy as original. It does not write receipts to tracked files. It checks all relevant files, including unchanged siblings, the index, rules and skill dependencies before and after a runner. Unrelated files do not stale a receipt.

## Troubleshoot and limits

A command with `"compareBase": true` receives the comparison commit in `CHECK_BASE`. Pi includes this commit in the receipt and its fingerprint. A different comparison commit invalidates the result. See [base selection](checks.md#select-checks). Only the session worktree uses a `CHECK_BASE` override from the Pi process. Each other worktree uses its own branch setting.

The command environment starts with `env -i`. Apart from this optional commit, it receives only `PATH`, a temporary `HOME`, `CHECKPOINT_DISABLE`, `AWS_EC2_METADATA_DISABLED`, and `TF_INPUT`. Pi does not load the app `.env` for this extension. The runner must obtain any optional mirror from its own local default; an inherited `TF_MIRROR` is not passed. The extension suppresses raw runner output from its own tool result and stores only its hash, exit status and duration. Private receipts retain a configured-command reference (`command:<check-key>` or `skill:<name>:runner`) and SHA-256 command hash, project-relative cwd, timeout seconds, timeout/cancellation booleans, explicit null for unavailable exit code, combined fingerprint, source/config/skill fingerprints, and hashed preflight/postflight agent reports. They never persist raw command text, skill instructions or source text. `/verify-rules` shows configured commands for deliberate user inspection. Pi's nested bash events and other extensions can still observe raw runner output. Do not put secrets in rule commands. Pi's tool history and other permission extensions can see command arguments. The command can still read files or reach the network if the Pi process can. A relevant symlink blocks fingerprinting because its target can change outside the declared inputs. Run Pi in an isolated environment without live credentials or network when you need a strong boundary.

A failed command keeps its original exit code in the receipt. Status shows the full command check key for `path_verification` calls. A timeout, cancellation, blocked tool or changed input does not pass. `/verify-exception <check-key>` asks you before it marks a check SKIPPED. A required skipped check is still incomplete. `/verify-status` shows the reason. Repair the input and rerun. If a new worktree is missing, the extension blocks completion instead of forgetting it. Do not reset to hide failed checks. Reset needs your confirmation when passed receipts exist.

The extension cannot prevent streamed assistant text from claiming success. It can request one bounded continuation at the final settlement boundary. It cannot disable CI, stop hostile same-user changes, or secure its own private Git files from the same user. Git snapshots and local receipts are workflow evidence, not a security sandbox. A review that cannot be completed must say incomplete, even if the local runner passes. The Terraform skill requires manual review of provider mocks and unsupported inputs before its runner. Neither simulated Terraform tests nor this extension prove live deployment controls.
