# Parcel owner labels

The Union GIS parcel publisher writes name-based indicators and mailing-state labels in the same transaction as the parcel. The labels do not establish the owner's residence, identity, or corporate registration. `not_detected` does not mean that the owner is a person.

**Migration order.** The earlier base-label delivery required FEMA migration `000036` before owner-label migration `000037`; that dependency is historical. This extension adds `000073` after existing applied migrations through `000072`. Do not edit applied migrations or run out-of-order migration mode. Apply and test migrations on named disposable PostGIS databases before any separately authorized operator maintenance.

After migration, classify existing stored Union GIS parcels without contacting the county:

```sh
DATABASE_URL='postgres://…' go run ./cmd/owner-label-backfill
```

The command commits up to 500 stored parcels per batch. It fills missing labels and upgrades existing pre-extension rows (classifier version 0), then skips completed version-1 rows on rerun. It fails if the final version-1 count differs from the stored Union GIS parcel count. The publisher refreshes labels on changed snapshots; unchanged replay fills a missing label. The command recomputes base and new labels from the current stored snapshot, without county requests.

The API source stamp reads one snapshot-visible revision row. A deferred trigger advances the revision once per transaction that changes owner labels, after parcel row locks have been acquired. This briefly serializes owner-label transaction commits on the revision row, but avoids scanning all labels for every API stamp. A 500-parcel backfill batch advances the revision once, not 500 times. The trigger still executes per changed label, so large batches incur per-row trigger checks. Backfill and publication can wait for each other's parcel rows, but neither acquires the revision lock until commit. The commit trigger takes only the revision lock and never requests a parcel lock, so a revision-to-parcel wait edge cannot close a cycle. Do not lock the revision row explicitly before parcel rows; that reverses the lock order and risks deadlock.

The authenticated `GET /api/v1/parcels` and `GET /api/v1/parcels/map` endpoints accept `out_of_state_mailing=yes|no|unknown` and `entity_name_indicator` or `corporate_name_indicator` with `matched|not_detected|unknown`. The detail endpoint includes `owner_labels` with status, evidence, and classification time. A null `owner_labels` means that the stored parcel has not yet been classified; run the backfill. `source_parcel_id` in the detail response identifies the source record for manual inspection. The base-label delivery originally did not expose these filters in the browser; the estate / heirs extension below adds its combined Owner control.

No source-record false-positive review was performed without approved access. Do not use these labels for outreach before inspecting the required positive and negative samples against source evidence.

## Estate / heirs extension
After migration `000073`, run `DATABASE_URL='<explicit operator database URL>' go run ./cmd/owner-label-backfill` as a separate authorized maintenance action. It uses stored Union GIS parcel names only, batches 500, and reclassifies old version-0 labels as well as missing rows. Restarting skips completed version-1 rows. New and changed parcel publications classify immediately; unchanged legacy version-0 rows require this separate stored-data backfill. Do not run this command against the operator database during feature verification.

The authenticated list and map accept `estate_heirs_name_indicator=matched|not_detected|unknown` and combine it with other filters using AND. The browser offers one **Estate / heirs** checkbox for matched only. Detail `owner_labels` includes the indicator, nullable matched term (`ESTATE OF`, `ESTATE`, `HEIR`, `HEIRS`), and current owner line (1 or 2). A null label row or null estate/heirs indicator is not yet classified; the `unknown` estate/heirs indicator applies only after version-1 classification and means both current names are absent. This is current-name text evidence, not verified estate, heirship, probate, death, acquisition, residence, or seller motivation. Trust-only names and `REAL ESTATE` alone are not matches.
