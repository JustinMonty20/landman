# Owner contact actions

- **Out-of-scope decision:** Keep existing server search capabilities unchanged. The operator requested conditional actions in the triage UI, not new API access restrictions. The review proposed rejecting direct requests for the hidden search path; defer that behavior change because it would also restrict existing API callers.

- **Unrelated test failure:** The full browser run passed 249 checks, but the tablet task-calendar check at 1366×768 left the Set time button disabled. This PR does not change the task calendar or its test. Three isolated repeats passed. Keep calendar changes outside this fix and report the initial failure and repeats in the PR.
