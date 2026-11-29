---
name: verify-landman
description: Select Landman verification skills for CLI ingestion and replay, manual tax files, API sessions, private parcel records, owner-contact storage, or browser UI changes. Use when a change can affect more than one Landman executable path.
---
# Verify Landman

Select every skill that covers the changed user path. Default to small seeded datasets and local edge-case fixtures. Live-source requests, full-county imports, operator-file drives, and performance checks require explicit selection. Report those optional checks as not run, not as blockers for a default fixture pass. A default pass is not a full release verification.

## Select

- Use [CLI verification](../verify-landman-cli/SKILL.md) for `cmd/landman`, parcel or soil ingestion and replay, FEMA, vacancy and assessed-value ingestion, GIS, scheduler, qualification jobs, CLI migrations, and CLI storage.
- Use [tax verification](../verify-landman-tax/SKILL.md) for `union.tax`, manual tax-file inputs, tax artifacts, tax parsers, tax tables, and tax publication.
- Use [API verification](../verify-landman-api/SKILL.md) for `cmd/api`, `internal/auth`, `internal/parcelapi`, `internal/parcelcrm`, `internal/enformion`, `internal/bravesearch`, API migrations, Google sign-in, sessions, private favorites, lead states, detail preferences, parcel notes, personal tasks, stubbed SMS reminders, owner-contact storage and recovery, transient web research, and API routes.
- Use [UI verification](../verify-landman-ui/SKILL.md) for `ui/`, SvelteKit, MapLibre, parcel discovery and evidence, layers, favorites and Leads, owner-contact review on Leads, the `/tasks` page, parcel notes, stubbed SMS reminders, browser routing, authentication behavior, and Playwright tests.

## Combine

- A migration change requires each skill that reads or writes the changed table.
- A change to shared parcel, tax, soil, or qualification evidence requires the CLI skill and the API skill when API output can change.
- A browser change that changes API requests requires the UI skill and the API skill. Private favorites and lead-state changes require the API skill's private database lane; browser fixtures cannot prove account isolation or storage.
- Personal tasks, parcel notes, and stubbed reminders require the API skill and the UI skill. Migration `000051` creates `user_parcel_tasks` and `user_task_reminders`. The API lane proves stored tasks, notes, ownership, and the stub log. The UI lane proves `/tasks` and the simulate action. Neither proves SMS delivery.
- Owner contact storage, recovery, and transient web research require the API skill. Review of those contacts on Leads also requires the UI skill. Migration `000052` creates `user_parcel_contact_lookups` and `user_parcel_contact_candidates`. The routes are `GET` and `POST /api/me/favorites/{id}/contacts` and `/api/me/favorites/{id}/research`. A missing session returns 401 before either provider is called. The contacts response sets `business_enabled` to false. Empty Enformion or Brave credentials disable those clients. A partial Enformion pair or an invalid Brave key fails API startup. Leave `ENFORMION_AP_NAME`, `ENFORMION_AP_PASSWORD`, `BRAVE_SEARCH_API_KEY`, `BRAVE_API_KEY`, and `BRAVE_SEARCH_BASE_URL` unset. The API skill's CRM `-run` list omits the contact, recovery, and research tests. Its offline command omits `./internal/enformion` and `./internal/bravesearch`. The UI feature table omits `ui/tests/owner-contacts.spec.ts`. On `landman_auth_test_verify`, run the two database commands below, then `go test -race -count=1 ./internal/enformion ./internal/bravesearch`. From `ui/`, run `npm run test:e2e -- tests/owner-contacts.spec.ts --workers=2`. Those tests use a local server. They do not call Enformion or Brave.
- Stored tax display uses the API and UI skills. Tax file ingestion uses the tax skill. External tax research links do not prove tax ingestion.
- A release that changes CLI, API, and UI paths requires all relevant skills. Keep isolated databases, test fixtures, and live-source checks separate.

```sh
AUTH_TEST_DATABASE_URL="$VERIFY_DATABASE_URL" \
  go test -race -tags postgres ./internal/auth \
  -run '^(TestContactRouteSessionHostAndOrigin|TestResearchAuthenticatedRoute)$' \
  -count=1 -v
CRM_TEST_DATABASE_URL="$VERIFY_DATABASE_URL" \
  go test -race -tags postgres ./internal/parcelcrm \
  -run '^(TestContactLookupHistoryIsolationAndFailure|TestContactClaimGuardsAndConcurrentRequests|TestContactReservationOrderIgnoresDisplayTimestamps|TestContactRejectsMalformedRawUTF8BeforeProvider|TestContactsHistoryCursorAndDisabled|TestContactTransportUncertaintyRequiresNewConfirmedAction|TestContactInterruptedClaimRequiresConfirmation|TestContactClaimWaitsForInFlightCompletion|TestContactStorageFailureLogSanitized|TestResearchPrivateTransientAction)$' \
  -count=1 -v
```

## Completion

Report each selected skill as `in sync`, `updated`, `bug`, or `blocked`. Name each skipped skill and the reason.
