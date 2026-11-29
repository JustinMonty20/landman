---
name: verify-landman
description: Select Landman verification skills for CLI ingestion and replay, manual tax files, API sessions, private parcel records, transient business research, owner contacts, or browser UI changes. Use when a change can affect more than one Landman executable path.
---
# Verify Landman

Select every skill that covers the changed user path. Default to small seeded datasets and local edge-case fixtures. Live-source requests, full-county imports, operator-file drives, and performance checks require explicit selection. Report those optional checks as not run, not as blockers for a default fixture pass. A default pass is not a full release verification.

## Select

- Use [CLI verification](../verify-landman-cli/SKILL.md) for `cmd/landman`, parcel or soil ingestion and replay, FEMA, vacancy and assessed-value ingestion, GIS, scheduler, qualification jobs, CLI migrations, and CLI storage.
- Use [tax verification](../verify-landman-tax/SKILL.md) for `union.tax`, manual tax-file inputs, tax artifacts, tax parsers, tax tables, and tax publication.
- Use [API verification](../verify-landman-api/SKILL.md) for `cmd/api`, `internal/auth`, `internal/parcelapi`, `internal/parcelcrm`, `internal/bravesearch`, `internal/enformion`, API migrations, Google sign-in, sessions, private favorites, lead states, detail preferences, parcel notes, personal tasks, stubbed SMS reminders, transient business research, owner-contact lookups, and API routes.
- Use [UI verification](../verify-landman-ui/SKILL.md) for `ui/`, SvelteKit, MapLibre, parcel discovery and evidence, layers, favorites and Leads, the Owner contacts popup, the `/tasks` page, parcel notes, stubbed SMS reminders, browser routing, authentication behavior, and Playwright tests.

## Combine

- A migration change requires each skill that reads or writes the changed table.
- A change to shared parcel, tax, soil, or qualification evidence requires the CLI skill and the API skill when API output can change.
- A browser change that changes API requests requires the UI skill and the API skill. Private favorites and lead-state changes require the API skill's private database lane; browser fixtures cannot prove account isolation or storage.
- Personal tasks, parcel notes, and stubbed reminders require the API skill and the UI skill. Migration `000051` creates `user_parcel_tasks` and `user_task_reminders`. The API lane proves stored tasks, notes, ownership, and the stub log. The UI lane proves `/tasks` and the simulate action. Neither proves SMS delivery.
- Transient business research and stored owner contacts require the API skill. The Owner contacts popup on `/leads` also requires the UI skill. Migration `000052` creates `user_parcel_contact_lookups` and `user_parcel_contact_candidates`. Use the API skill's `landman_auth_test_verify` lane for the database tests below. The favorites `-run` list in that skill omits these tests, so run them as well.
- The UI skill's feature table omits `ui/tests/owner-contacts.spec.ts`. From `ui/`, run `npm run test:e2e -- tests/owner-contacts.spec.ts --workers=2`. The spec fulfills the contact and research routes on a local preview. It does not call Brave or Enformion.
- A blank `BRAVE_SEARCH_API_KEY`, with `BRAVE_API_KEY` also blank, leaves the API running and disables research. On a saved active lead, `GET /api/me/favorites/{id}/research` returns `enabled` false and the reason `Research is unavailable for this saved lead`. `POST` on that path returns 409 with the same sentence. Results stay in that response. The handler leaves `user_parcel_contact_lookups` and the lead revision unchanged. A request with no session returns 401 before that check. A live Brave search needs a non-placeholder key, a buyer session, Host and Origin equal to the configured redirect origin, and `POST /api/me/favorites/{id}/research` with the current 64-character source fingerprint. `TestResearchPrivateTransientAction` covers a nil Brave client, including that 409.
- Empty `ENFORMION_AP_NAME` and `ENFORMION_AP_PASSWORD` leave the API running and disable person search. `GET /api/me/favorites/{id}/contacts` still reads stored rows. `enabled` is false, and `business_enabled` is false. `POST` with a nil client returns 409, `contact lookup disabled`. `kind` `business` returns 409, `business contact lookup unavailable`, before any provider call. A request with no session returns 401. A live person search needs both credentials. One credential or a placeholder stops startup. `TestContactsHistoryCursorAndDisabled` covers the nil client.
- Stored tax display uses the API and UI skills. Tax file ingestion uses the tax skill. Links to county and tax websites do not prove tax ingestion, Brave search, or an owner-contact lookup.
- A release that changes CLI, API, and UI paths requires all relevant skills. Keep isolated databases, test fixtures, and live-source checks separate.

With `VERIFY_DATABASE_URL` from the `landman_auth_test_verify` lane, and with Brave and Enformion credentials unset:

```sh
go test -race ./internal/bravesearch ./internal/enformion -count=1
AUTH_TEST_DATABASE_URL="$VERIFY_DATABASE_URL" \
  go test -race -tags postgres ./internal/auth \
  -run '^(TestResearchAuthenticatedRoute|TestContactRouteSessionHostAndOrigin)$' -count=1
CRM_TEST_DATABASE_URL="$VERIFY_DATABASE_URL" \
  go test -race -tags postgres ./internal/parcelcrm \
  -run '^(TestResearch|TestContact)' -count=1
```

Require those tests to run. An unset database URL is a skip, and a skip is not a pass. The client tests use a local stub or no network. They do not call Brave or Enformion.

## Completion

Report each selected skill as `in sync`, `updated`, `bug`, or `blocked`. Name each skipped skill and the reason.
