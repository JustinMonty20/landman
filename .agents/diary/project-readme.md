# Project README

- **Unrelated documentation:** `ui/README.md` and the scope section of `docs/application-login.md` still describe sample parcels and missing private workflows. Keep this change focused on the root README. Verify current behavior and setup against source code instead of repeating those status claims.

- **Unrelated UI copy:** The coverage page also says that Union parcels are not connected. Keep that UI change outside this documentation task; the README describes the implemented parcel API and map workflow.

- **Out-of-scope decision:** Keep the checked-in Compose configuration unchanged. The README now requires a loopback-only database mapping and a unique local password before startup; changing runtime defaults needs a separate change.
