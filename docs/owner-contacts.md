# Private owner contact API

The API stores contact candidates for a saved parcel and the signed-in account. The buyer must review each person. The API does not verify that a candidate owns the parcel. No action sends a message to a candidate.

## Read a saved parcel

`GET /api/me/favorites/{parcel_id}/contacts` reads only the database. The account must have an active favorite for the parcel. Excluded favorites remain readable. Other accounts and removed favorites receive HTTP 404. A session and the configured application Host are required.

The response has these fields:

| Field | Meaning |
| --- | --- |
| `enabled` | A person lookup can start only when credentials exist and the favorite is not excluded. |
| `business_enabled` | Always `false`. Business contact coverage and product scope are under review. |
| `business_reason` | The reason no business lookup is available. |
| `source` | `owner_1`, `owner_2`, `mailing` with `line1`, `line2`, `city`, `state`, `postal_code`, `provider`, and `fingerprint`. The read source provider is `enformion`. |
| `excluded` | The favorite is excluded from new lookups. |
| `lookups` | At most 10 lookup attempts, newest first. Each includes `id`, `request_id`, `status`, `snapshot`, `created_at`, `finished_at`, `error_code` when set, and `candidates`. |
| `next` | An opaque reservation-order history cursor. Empty string means there is no next page. |

Pass `?cursor={next}` to read the next page. History is newest reservation first, stable even when attempts finish out of order or their display timestamps differ. Treat the cursor as opaque. A lookup contains all its candidates. The API does not cut a candidate list at the history page boundary. The source fingerprint is SHA-256 of the current recorded owner lines and mailing fields. Display the owner lines and the mailing address beside the form. Never copy the parcel situs into the mailing form.

## Start one explicit person lookup

`POST /api/me/favorites/{parcel_id}/contacts` requires a session, the configured Host, exact `Origin`, and `Content-Type: application/json`. The body limit is 2,048 bytes. Unknown JSON fields and trailing JSON are invalid. Use a new UUID for each deliberate paid action. Do not issue this POST from a GET, a page render, a favorite action, or a search field change.

```json
{
  "request_id": "c0d24f9c-9b9b-4bbb-9c72-f424d40fc9a9",
  "source_fingerprint": "<fingerprint from GET>",
  "kind": "person",
  "owner_slot": 1,
  "first_name": "Ada",
  "middle_name": "",
  "last_name": "One",
  "address_line1": "1 Main St",
  "address_line2": "",
  "city": "Monroe",
  "state": "NC",
  "postal_code": "28112",
  "page": 1,
  "confirm_uncertain": false
}
```

`owner_slot` is 1 or 2. The selected recorded owner line must exist. Do not split an owner line into name fields without buyer review. The buyer supplies name components and the reviewed MAILING address. `first_name` or `middle_name`, `last_name`, `address_line1`, a city, and a state are required. The server uses the recorded mailing city, state, and postal code when the matching request fields are empty. If county mailing fields are absent, require buyer input. The server never uses the parcel situs. The server combines `address_line2`, city, state, and postal code for the provider's `AddressLine2`. The provider receives `Page` in 1 through 10 and fixed `ResultsPerPage:10`. Each page is a separate paid action with a new request ID. No automatic pages or retries occur.

The response is one lookup with its typed `candidates`. The snapshot holds `kind`, the recorded owner, the submitted fields, and the provider source. A person candidate has `source_id`, `full_name`, `name`, distinct display `name_variants`, `addresses`, `phones`, `emails`, and `review_status:"Unreviewed"`. Phone entries hold `number`, optional `type`, optional `connected`, and optional `last_reported_date`. Candidates remain separate even when names match. Review editing is not available. No raw provider JSON, birth data, relatives, associates, or marketing profiles are stored.

The status is `pending`, `success`, `no_matches`, `failed`, or `unknown`. `no_matches` means the provider returned the observed empty array `[]` or only opted-out candidates. An unsupported response shape becomes `failed`; it never means no matches. A server error after a claim can leave `pending`. GET shows pending attempts. The client may replay the **same** request ID to read its stored state. A replay ignores changed form fields and never contacts the provider, even if the previous response was lost. Do not generate a new ID automatically after a timeout.

A new request while another attempt is pending returns HTTP 409. After one minute, the buyer can send a new request ID with `confirm_uncertain:true`. Show a duplicate-charge warning before this action. If the most recent attempt has `unknown` status, a new request also needs this flag. A known failed attempt does not erase earlier successful candidates. A contact lookup does not edit the lead state or its revision.

HTTP 409 also covers an excluded favorite, disabled lookup, or changed source fingerprint. HTTP 404 covers an unsaved favorite or another user's parcel. HTTP 400 covers malformed requests. HTTP 403 covers a wrong Origin. HTTP 503 covers storage errors. Do not show a provider response body or infer no matches from HTTP 503.

## Business boundary

The server returns `business_enabled:false` and rejects `kind:"business"` with HTTP 409 before any provider call. Business contact coverage and the place for Business Search in the product are under review. Do not show a paid business action. The existing BusinessV2 request client remains unchanged. Two user-authorized diagnostics gave an empty result and then one new business filing with empty phone and email arrays. That evidence does not establish a business contact action. No real provider response is in the test fixtures. Do not infer an officer's personal phone or email from a filing. Do not automatically search associated people.

## Configuration

The server reads `ENFORMION_AP_NAME` and `ENFORMION_AP_PASSWORD` with the existing Enformion configuration. Empty credentials keep the app available with `enabled:false` and `business_enabled:false`. Invalid partial credentials or an invalid endpoint stop startup with a sanitized configuration error. A GET never calls the provider.
