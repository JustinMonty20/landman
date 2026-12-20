# Independent source schedule limits

- **Out-of-scope decision:** Keep historical soil polygon and overlap rows. New joins use current immutable set members, and screening uses fresh intersections; deleting history or adding a current legacy-overlap read API is separate work.
- **Out-of-scope decision:** Keep independent source calendars and manual derived retry. Source and derived attempts use separate transactions; a crash after source commit does not prove downstream work completed.
- **Scope tangent:** A persistent queue or crash backfill remains a proposal in [source job follow-ups](source-jobs.md), not an existing recovery guarantee.
- **Skipped refactor:** The generic scheduler retains library interval support while the executable validates explicit calendar expressions. Do not confuse the library contract with the command's accepted input.
- **Unrelated input issue:** The generic scheduler passes caller input to robfig cron, whose timezone parser can panic on missing literal-space separators. Executable normalization protects the Union command; broader scheduler input hardening still needs a focused check.
