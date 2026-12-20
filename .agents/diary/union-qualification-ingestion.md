# Qualification source evidence limits

- **Historical source finding:** Earlier Python metadata and two-feature probes returned HTTP 403. The established Go client using `ParcelDataCollection/0.0.1` returned HTTP 200 and captured metadata plus two features for all 15 listed layers; failed ad hoc probes did not establish application-client failure.
- **Out-of-scope decision:** Keep only sanitized county attributes in committed fixtures. Initial Marshville and Waxhaw samples included owner data and were not suitable full fixtures.
- **Historical source finding:** Bounded samples showed municipal district codes in `Zoning` and descriptions in `ZoneDesc`. Roads supplied `FullName`, `FTR_CODE`, and `STATUS`, while `RoadClass` was blank in the first samples; do not invent semantics from those blanks.
- **Out-of-scope decision:** Bounded samples do not establish county coverage, official zoning authority, or current effective dates. Preserve source validation and the [qualification release gates](../../plans/parcel-qualification-layers.md); the old statement that the application and runner had no code is superseded.
