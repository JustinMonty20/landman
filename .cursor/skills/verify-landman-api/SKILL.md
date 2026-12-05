---
name: verify-landman-api
description: Verify the Landman Go API and private parcel data. Use for cmd/api, internal/auth, internal/parcelapi, internal/parcelcrm, internal/parcelrecords, API migrations, routes, or sessions.
---
# Verify Landman API

Use the small seeded authentication and parcel API fixtures by default. They make no live Google or county requests. Run commands from the repository root. Read `docs/application-login.md` and `docs/parcel-api.md`. Never load `.env` or use Make. Each database lane requires its own new container from [database setup](../verify-landman/database.md).

## Authentication database lane

Select `VERIFY_DB_NAME=landman_auth_test_verify` and complete database setup. Then run:

```sh
export AUTH_TEST_DATABASE_URL="$VERIFY_DATABASE_URL"
go test -race -tags postgres ./internal/auth -count=1 -v
```

Require tests to run, not skip. The database name must start with `landman_auth_test_`. Tests use a local signed-token provider. They check identity, session rotation, hashing, expiry, revocation, allowed accounts, callback replay, rejected claims, origin checks, migration rollback, saved detail fields, and private owner information. Exit the lane shell to remove its container.

## Private favorites, notes, tasks, and contacts database lane

Use a new setup shell with `VERIFY_DB_NAME=landman_auth_test_verify`. Run this package separately from the authentication package:

```sh
CRM_TEST_DATABASE_URL="$VERIFY_DATABASE_URL" \
  go test -race -tags postgres ./internal/parcelcrm \
  -skip '^TestBoardFixtureMeasurement$' \
  -count=1 -v
```

Require every selected database test to execute. Check account isolation, board pages, lead states, exclusions, favorite removal, revision conflicts, retries, and exact-origin checks. Also check private notes, follow-up tasks, reminder simulation, saved contacts, explicit provider actions, uncertain results, and research links. Contact tests use local provider substitutes. They must not call paid providers. These tests do not prove browser behavior or actual reminder delivery. `TestBoardFixtureMeasurement` uses 1,000 favorites and 50 states; run it only as an explicitly selected local performance check. Do not make it a default pass requirement. Exit this shell to remove its container.

## Parcel API database lane

Use a new setup shell with `VERIFY_DB_NAME=landman_api_test_verify`. Then run:

```sh
export API_TEST_DATABASE_URL="$VERIFY_DATABASE_URL"
go test -race -tags postgres ./internal/parcelapi \
  -skip '^(TestFloodMapAndParcelEvidence|TestQualificationMapActiveGenerations|TestStoredEvidenceGeometry)$' \
  -count=1 -v
```

Require `TestHTTPPostGIS` and the tax, source, discovery, and owner-label database tests to run. An unset URL causes skips and is not a pass. Check list/map agreement, parcel lookup, cursor and source stamps, bounds, response limits, tax active-file selection, missing evidence, soil provenance, estate/heirs filters, and vacancy tiers. Parcel detail `site_address` carries `line_1`, `line_2`, `city`, `state`, and `postal_code` from the situs columns. `line_1` is the list address. The mailing city stays separate. `estate_heirs_name_indicator` accepts `matched`, `not_detected`, or `unknown`, and the row must be classifier version 1. `vacancy_tier` accepts `strong_candidate`, `review`, `conflict`, or `unknown`. The excluded map and evidence-geometry tests use the FEMA database guard. Run them in the next lane. Exit this shell after the fixture tests. Keep it only when the optional process check is explicitly selected.

## Flood and qualification-map database lane

Use a new setup shell with `VERIFY_DB_NAME=landman_api_test_fema`:

```sh
FEMA_API_TEST_DATABASE_URL="$VERIFY_DATABASE_URL" \
  go test -race -tags postgres ./internal/parcelapi \
  -run '^(TestFloodMapAndParcelEvidence|TestQualificationMapActiveGenerations|TestStoredEvidenceGeometry)$' \
  -count=1 -v
```

Require the named tests to pass without skips. They reject the ordinary API database name. Check stored flood evidence, stored evidence geometry for a selected zoning, road, or flood result, list/map agreement, active qualification generations, jurisdiction filters, response limits, and unavailable-source behavior. `TestStoredEvidenceGeometry` reads `GET /api/v1/parcels/{id}/evidence`. Exit this shell to remove its container.

## Private property-record database lane

Property records are saved observations from Spatialest and DevNet. They are separate from the four county tax files. Use a new setup shell with `VERIFY_DB_NAME=landman_records_test_verify`. Install the local browser dependencies with the setup commands in `verify-landman-ui` first. Then run:

```sh
TEST_CHROMIUM=$(cd ui && node --input-type=module -e \
  'import { chromium } from "@playwright/test"; console.log(chromium.executablePath())')
test -x "$TEST_CHROMIUM"
RECORDS_TEST_DATABASE_URL="$VERIFY_DATABASE_URL" TEST_CHROMIUM="$TEST_CHROMIUM" \
  go test -race -tags postgres ./internal/parcelrecords -count=1 -v
```

Require the full local suite to execute without skips. It checks private queues, settings, publication, change review, lease recovery, source limits, and access-denial handling. Browser tests use local HTTP pages. Do not enable the real API worker or contact external property services. Exit this shell to remove its container.

## Optional real API process

Run only when explicitly selected. This is not a prerequisite for a default fixture pass.

Run only when port 8080 is unused. Do not stop another process to free it. This check contacts Google's public provider metadata endpoint, but does not sign in or exchange tokens. Record a metadata/network failure separately from a code failure. Dummy client settings cannot verify a real Google callback.

In the parcel API setup shell:

```sh
command -v ss >/dev/null
if [ -n "$(ss -H -ltn 'sport = :8080')" ]; then
  echo 'API process check blocked: port 8080 is in use'
  exit 1
fi
mkdir -p artifacts/verify/api
GOFLAGS= go build -o artifacts/verify/api/server ./cmd/api
env -i PATH="$PATH" HOME="$HOME" \
  DATABASE_URL="$VERIFY_DATABASE_URL" \
  GOOGLE_CLIENT_ID=verify-client GOOGLE_CLIENT_SECRET=verify-secret \
  GOOGLE_REDIRECT_URI=http://127.0.0.1:5173/auth/google/callback \
  AUTH_ALLOWED_EMAILS=buyer@example.test \
  artifacts/verify/api/server >artifacts/verify/api/server.stdout.txt \
  2>artifacts/verify/api/server.stderr.txt &
api_pid=$!
trap 'kill -TERM "$api_pid" 2>/dev/null || true; wait "$api_pid" || true; cleanup_verify' EXIT
api_ready=false
for attempt in {1..30}; do
  kill -0 "$api_pid" 2>/dev/null || break
  code=$(curl -s -o artifacts/verify/api/denied.json -w '%{http_code}' \
    -H 'Host: 127.0.0.1:5173' http://127.0.0.1:8080/api/v1/parcels || true)
  if [ "$code" = 401 ]; then api_ready=true; break; fi
  sleep 1
done
[ "$api_ready" = true ]
kill -TERM "$api_pid"
wait "$api_pid"
trap cleanup_verify EXIT
```

Require HTTP 401 without a session and a clean process exit. Database fixtures verify allowed-session data requests. A real Google consent/callback requires separate operator approval.

## Offline checks and completion

```sh
env -u DATABASE_URL -u AUTH_TEST_DATABASE_URL -u API_TEST_DATABASE_URL \
  -u CRM_TEST_DATABASE_URL \
  -u RECORDS_TEST_DATABASE_URL \
  go test -race ./internal/auth ./internal/parcelapi ./internal/parcelcrm ./internal/parcelrecords -count=1
go vet ./cmd/api ./internal/auth ./internal/parcelapi ./internal/parcelcrm ./internal/parcelrecords
go build ./cmd/api ./internal/auth ./internal/parcelapi ./internal/parcelcrm ./internal/parcelrecords
```

Record commands, exits, test execution or skips, and process evidence under ignored `artifacts/verify/`. Check required names against `--- PASS:` lines; a missing or skipped test is not a pass. Offline browser tests can skip without `TEST_CHROMIUM`; the property-record lane must execute them. Use `verify-landman-ui` for proxy or browser changes. Never substitute browser fixture success for API database evidence. Keep secrets and session tokens out of logs.
