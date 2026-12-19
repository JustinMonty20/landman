# Live assessment ingestion

- **Out-of-scope decision.** Keep the existing page size and public-source request rate. The saved capability audit did not validate larger pages, so this change removes the separate count-planning pass without enabling larger requests.

- **Unrelated bug or code smell.** The installed `reviewer` agent profile does not declare Bash access. Select a profile that passes the repository tool check for the independent review. Do not change agent configuration in this task.

- **Unrelated bug or code smell.** The delegation controller marked an active workflow stale after an invalid process-ownership check. Preserve both worktrees and resume the paused capture child through the delegation tool. Do not change the delegation implementation in this task.

- **Unrelated bug or code smell.** Cached scanner binaries did not match the newly merged repository pins. The old `gosec` binary crashed before it emitted JSON. Build the pinned scanner versions in the private verification directory rather than change the lint rules.

- **Unrelated bug or code smell.** Automatic Pi verification reported a missing worktree even though Git resolved the assigned review worktree. Keep this tool error separate from code findings. Use the repository's direct checks and saved receipts; do not change or trust unrelated verification rules in this task.
