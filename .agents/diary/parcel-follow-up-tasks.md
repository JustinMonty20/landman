# Personal follow-up work

- **Scope tangent:** Real personal SMS delivery, verified-phone consent, and selection of the delivery product and runtime remain required V1 work. The current schedule and SMS paths are stubs; saved tasks and simulated logs do not fulfill delivery.
- **Out-of-scope decision:** Keep scheduled intent and the private message in one concrete `parcelcrm` transaction. Do not add a generic notification service for one stub workflow.
- **Scope tangent:** Future activity history and tax-derived actions remain separate proposals. Preserve them in [parcel actions](parcel-actions.md); task scheduling does not authorize them or owner-facing messages.
- **Unrelated UI issue:** Earlier Vite tests reported `ownership_invalid_mutation` for shared note drafts and retry state. Browser checks preserved drafts and retry IDs across navigation; the warning needs a focused current check before changing that state contract.
