# Authentication and dependency follow-ups

- **Unrelated security issue:** Make can echo `DATABASE_URL` before migration commands run. Use silent Make for sensitive operator commands until the recipes are fixed; do not copy credentials into logs or diary entries.
- **Unrelated security finding:** Earlier UI audits reported high-severity dependency findings, including `picomatch`. One local guard candidate failed compatibility tests and was rejected; do not restore that candidate or force a breaking toolchain downgrade to clear an audit.
- **Scope tangent:** Confirm dependency versions, advisory scope, and a compatible fix in a separate check. Historical audit counts are not a current security verdict; completed login or browser tests do not clear a dependency finding.
- **Unrelated authentication issue:** The login start handler reads the previous `landman_login` cookie, but the cookie path is `/auth/google/callback`. A browser therefore does not send it to the start endpoint, and the prior pending attempt remains until expiry; the old callback still fails the cookie check.
- **Scope tangent:** A correction needs a shared login-cookie path and a browser cookie-jar regression test. This issue is separate from the completed authentication migration.

Consolidates security notes from `county-map-outlines.md` and `goose-go-version.md`, plus the cookie-path finding from `ui-pr-verification.md`.
