# Deferred owner signals

- **Scope tangent:** Preserve mailing-versus-situs mismatch, January tax-owner versus current-owner discrepancy, and valuation, building, or acreage changes as candidate features. Incomplete situs addresses and expected snapshot delays limit confidence.
- **Scope tangent:** Preserve a separate trust-name signal for later authorized work. The [owner-label plan](../../plans/parcel-owner-labels.md) defines whole-word trust terms, unknown values, independent matches, and source-change clearing; a trust name does not establish trust type or trustee authority.
- **Scope tangent:** Preserve owner-plus-mailing-address clustering as a possible portfolio feature. Homonyms, shared mailing agents, and multiple owners mean one mailbox is not proof of one legal owner; measure false positives before alerts or definitive categories.
- **Out-of-scope decision:** Estate and heirs name filtering and its browser controls now have code. Do not retain them as missing features, and do not infer an open estate, death, inheritance, or seller motivation from name text.
- **Unrelated UI issue:** An earlier review found that owner display removed empty strings but not whitespace-only names. Keep this as an unverified display issue until a focused current check closes it.
- **Scope tangent:** Alerts and transition actions remain in [parcel actions](parcel-actions.md). The old migration-order and API-only release notes are historical, not current feature requirements.

Consolidates the remaining display concern from `estate-heirs-owner-filter.md`.
