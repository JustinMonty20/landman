# Container image limits and verification incident

- **Out-of-scope decision:** The operator accepted disabled Chromium sandbox protection only in the Fargate property-record image. Keep sandbox protection enabled elsewhere; this exception does not approve Lambda, AgentCore Browser, or another browser service.
- **Unrelated security finding:** The earlier image review reported `CVE-2026-116587` for API dependency `go-jose/v4 v4.1.4` and named `v4.1.6` as the fix. Removing authentication imports from the property-record image did not update the API; confirm the advisory and API exposure separately before treating that report as current evidence.
- **Skipped refactor:** Keep `landman schedule` in the shared ingestion image. Packaging does not authorize removal of the command or changes to running schedules.
- **Verification incident:** A fixture pause update ran before its settings row existed and changed no row. A later host race check then attempted an unintended DevNet request, which timed out; the disposable database was removed.
- **Scope tangent:** Require an affected-row assertion before fixture workers start, and block public internet access in collector tests. The unintended request is not evidence about source availability or permission.
- **Out-of-scope decision:** Ingestion still selects local artifact storage on some paths. Temporary task storage is not persistent storage; container packaging does not approve a storage migration or schedule change.
