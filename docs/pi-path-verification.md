# Project path verification in Pi

## Install

Use Pi 1.8.0 or later. Start Pi in a trusted Git worktree. Pi loads `.pi/extensions/path-verification/index.ts` from this project after project trust. Do not install the extension globally. Run `/reload` after you change extension code or skill files.

This extension does not replace Pi project trust. Review the extension and the project skill before you grant project trust. Project trust does not approve commands in verification rules. Use `/verify-trust` to approve the exact rules file content and branch in the active worktree. The command asks you to confirm. Its approval also binds the skill dependency fingerprint. A model cannot approve its own rules. Changed rules, skill dependencies and branch switches need new approval. Use `/verify-trust <absolute-worktree-path>` to approve rules for another session worktree after review. `/verify-reset <absolute-worktree-path>` targets its receipts. `/verify-exception <key> <absolute-worktree-path>` records a user exception there. Non-interactive runs cannot approve rules. `/verify-reset` asks before it clears passed receipts. Reset keeps the original baseline and rule trust.

## Configure rules

Edit `.pi/verification-rules.json`. The file uses `version: 1`. Each rule has an `id`, `paths`, `required`, and `checks`. Optional `exclude` filters paths for that rule only. Optional `inputs` adds files that affect its checks. Paths and inputs use project-relative `*`, `**`, and `?` globs. The extension rejects unknown fields and invalid values. A check can be:

```json
{"type":"command","command":"npm run check","cwd":"ui","timeoutSeconds":120}
```

A skill check can name a Pi-discovered project skill with `{"type":"skill","name":"verify-tfe"}`. This is valid but remains BLOCKED until a deterministic runner is configured. To run it, add a runner and declare its dependencies:

```json
{"type":"skill","name":"verify-tfe","runner":{"command":"bash .agents/skills/verify-tfe/verify.sh","cwd":".","timeoutSeconds":300},"dependencies":[".agents/skills/verify-tfe/**"]}
```

Include every file the check needs in `inputs` or `dependencies`. The same check in more than one rule runs once. All matching rules apply. An advisory failure appears in status but does not gate required checks.

The initial configuration only matches `infra/terraform/**` and `.agents/skills/verify-tfe/**`. It calls the existing local Terraform runner. It does not use live AWS, deploy resources, run apply or destroy, or access a remote backend. The runner needs a trusted local provider mirror. If it is missing, mark the check incomplete. Do not install providers from a live backend to make it pass.

## Run and inspect

1. Run `/verify-rules` to see changes and matching checks. Run `/verify-status` for the current result.
2. Approve the current executable rules with `/verify-trust` after you review the commands and skill.
3. Run `/verify`. Pi asks the agent to use `path_verification`. The agent gets the full skill instructions from `path_verification` with `action: status`.
4. For a skill, the agent reviews inputs and sends structured preflight findings with `action: preflight`. The review must have `outcome: "passed"`; failed, blocked and incomplete judgments cannot pass. The extension requires this before the runner. It invokes the runner through Pi's built-in bash tool and its permission hooks with `action: run`. The agent then reports structured postflight results and artifact references with `action: postflight`.
5. Read the footer and `/verify-status` before completion. PASS means all required checks have current receipts. WAIT or BLOCK means completion remains incomplete. An agent report about a skill is **agent-reported judgment**, not independent proof of every instruction. The runner exit status is machine-checked. A missing skill, runner failure, missing prerequisites, or review gap is incomplete.

The extension takes an initial snapshot before agent work. It compares Git status and HEAD across turns, not tool names. It sees tracked, staged, unstaged, untracked, deleted and renamed paths. Git-ignored files do not trigger rules. It retains the first snapshot for each session across reloads. It snapshots preexisting worktrees before work. It uses a new worktree's initial HEAD reflog and treats its dirty files as changes if the worktree appeared during a bash invocation. It blocks if the initial reflog entry is missing. A secondary worktree that had no rules file at baseline and still has none is ignored when its changed paths match no active-worktree rule; its baseline remains available to detect later relevant edits. A change matching an active-worktree rule blocks explicitly for the missing secondary policy. Removing a policy that existed at baseline always blocks. Adding or weakening a policy, even to empty rules, still requires explicit trust. No check runs against an absent secondary policy. It does not attribute unchanged preexisting dirty files to the current session. It stores the snapshot in the active worktree's private Git directory and receipts in the target worktree's private Git directory. It does not write receipts to tracked files. It checks all relevant files, including unchanged siblings, the index, rules and skill dependencies before and after a runner. Unrelated files do not stale a receipt.

## Troubleshoot and limits

The command environment starts with `env -i`. It receives only `PATH`, a temporary `HOME`, `CHECKPOINT_DISABLE`, `AWS_EC2_METADATA_DISABLED`, and `TF_INPUT`. Pi does not load the app `.env` for this extension. The runner must obtain any optional mirror from its own local default; an inherited `TF_MIRROR` is not passed. The extension suppresses raw runner output from its own tool result and stores only its hash, exit status and duration. Pi's nested bash events and other extensions can still observe raw runner output. Do not put secrets in rule commands. Pi's tool history and other permission extensions can see command arguments. The command can still read files or reach the network if the Pi process can. A relevant symlink blocks fingerprinting because its target can change outside the declared inputs. Run Pi in an isolated environment without live credentials or network when you need a strong boundary.

A failed command keeps its original exit code in the receipt. Status shows the full command check key for `path_verification` calls. A timeout, cancellation, blocked tool or changed input does not pass. `/verify-exception <check-key>` asks you before it marks a check SKIPPED. A required skipped check is still incomplete. `/verify-status` shows the reason. Repair the input and rerun. If a new worktree is missing, the extension blocks completion instead of forgetting it. Do not reset to hide failed checks. Reset needs your confirmation when passed receipts exist.

The extension cannot prevent streamed assistant text from claiming success. It can request one bounded continuation at the final settlement boundary. It cannot disable CI, stop hostile same-user changes, or secure its own private Git files from the same user. Git snapshots and local receipts are workflow evidence, not a security sandbox. A review that cannot be completed must say incomplete, even if the local runner passes. The Terraform skill requires manual review of provider mocks and unsupported inputs before its runner. Neither simulated Terraform tests nor this extension prove live deployment controls.
