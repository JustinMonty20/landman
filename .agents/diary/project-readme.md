# Documentation and local database follow-ups

- **Unrelated documentation issue:** `ui/README.md` and `docs/application-login.md` still describe missing parcel or private workflows that now have code. Verify their setup and status claims against current source rather than repeating that historical state.
- **Unrelated UI copy:** The coverage page still says Union parcels are not connected. This is a copy correction, not an unimplemented parcel feature.
- **Unrelated documentation issue:** `docs/parcel-api.md` still documents the former `likely_vacant` filter. Compare it with current vacancy admission and filter behavior before publishing new operator instructions.
- **Out-of-scope decision:** Keep the local database safety issue separate from this diary cleanup. Compose maps `5432:5432`, while operator guidance requires a loopback-only mapping and a unique local password; the old claim that changing `POSTGRES_PORT` changes this mapping also needs correction.

Consolidates `parcel-scratchpad.md`, `maintain-verification-skill.md`, and the documentation concern from `verification-skill-maintenance.md`.
