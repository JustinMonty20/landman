# Recorded-owner review

## Deferred feature

[Out-of-scope decision] Defer recorded-owner change review because dated manual activity is absent from `main` at `3a9004b5656da6e9e7dbd652faaa9c69cf802264`. The activity contract in `plans/parcel-favorites-board.md` has no storage, route, or UI implementation, and open PRs #137 and #189 do not supply it. Keep the prerequisite outside this task.

## Deferred delivery design

[Scope tangent worth pursuing later] Defer push notifications, SMS (text messages), and email, with no delivery code, feed, or automatic lead-state changes. A future channel-agnostic interface (independent of the delivery channel) could accept an event identity, private recipient ID, stable parcel ID, source-version ID, and in-app review reference. Return accepted, already accepted, or failed for that event identity, without treating acceptance as delivery.

[Out-of-scope decision] Keep this interface as a design note, not an implementation or delivery commitment. Future review must separate source observations from corrections and must not describe a GIS observation as a deed transfer. Record review against one specific source version so later changes remain unreviewed.
