# FID-17 — independent security review (fresh context, read-only)

Reviewer: a separate agent with no knowledge of this workstream, asked to review against a stated threat model (the recorder's `/status`
is input the app does not control: a newer recorder, a hand-edited or replayed status, a compromised recorder process, a file placed
where the status is read). It traced every producer of `recorderCapabilities` / `sqlSignInFacts` and re-ran the two test commands.
It changed no file.

Verdict: **accept**. No MUST finding.

| # | Level | Finding | Disposition |
|---|-------|---------|-------------|
| 1 | NOTE | No bypass of the exact word: the filter is a byte-exact `slices.Contains`, so case variants, padded words, the empty word and Unicode look-alikes are dropped; `sqlSignInFacts` can only be true for the literal `sql.signInFacts`; more than 32 words still gives nil, exactly 32 is filtered. | No change. |
| 2 | NOTE | The filter runs on every producer: `blackbox_sqlstatus.go:112-113` via `fillSQL` ← `statusPC` ← both `/api/blackbox/this-pc` and `/api/blackbox/list`; the restart cache holds an already-filtered value; demo and folder sources give none; the record and disks routes read raw words only through exact-word `Supports*`. No MCP, CLI or status-card consumer exists. | No change. |
| 3 | NOTE | The helper does not mutate the caller's slice, cannot panic, and its allocation is bounded by the 32-word cap applied before the call; the status body is capped at 1 MiB. | No change. |
| 4 | NOTE | Nothing weakened: the closed lists (`bbSQLStates`, `bbSQLSignIns`, `bbSQLReasons`) and every `DisallowUnknownFields` parser are untouched; the `omitempty` shape is unchanged. | No change. |
| 5 | NOTE | Nothing new reaches the page, the audit log, an error or a log line. | No change. |
| 6 | SHOULD | The web direction is right but the wording regresses: an unknown-only recorder now yields an empty list, so `oldRecorder` and `recorderTooOldForLevels` are false and the page stops offering "update the recorder". It is safe because `recordGate` still refuses with 409; the suggested fix is an explicit "recorder could not be understood" state. | **Not done here**: that is a visible screen/copy change and needs nachi's standalone prototype approval first. Recorded under "needs nachi" in the final report; the safety argument (the server still refuses) is in `notes.md`. |
| 7 | NOTE | Duplicates are preserved (32 copies of one word give a 32-entry list); `slices.Compact` would match the field's "closed list" comment. | No change (no false capability is granted); noted for a future tidy-up. |
