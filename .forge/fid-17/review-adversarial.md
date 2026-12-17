# FID-17 — independent adversarial review (fresh context, read-only)

Reviewer: a separate agent with no knowledge of this workstream. It read the diff (`origin/develop...HEAD`), the two test files, the
evidence logs and the web consumers, and re-ran `go test ./internal/server -run FID17` and
`go test ./internal/blackbox -run KnownCapabilityWords` (both ok on HEAD). It changed no file.

Verdict: **accept**.

| # | Level | Finding | Disposition |
|---|-------|---------|-------------|
| 1 | NOTE | The filter is exact and complete: `slices.Contains` against `RecorderCapabilities()`, order preserved, input not mutated, nil safe; empty, case-variant, whitespace-padded, prefix/suffix, non-UTF8 and long words are dropped; the `len > 32` cap runs before the filter; no other capability constant exists in the tree, so nothing is over-filtered. | No change. |
| 2 | NOTE | `KnownCapabilityWords(nil)` returns a non-nil empty slice where `slices.Clone(nil)` returned nil; the field is `omitempty` and the only Go reader is `SupportsSignInFacts`, so the JSON and the behaviour are identical. | No change. |
| 3 | NOTE | Duplicates are kept (no dedupe); every consumer uses `includes` / `length > 0`, so it is harmless. | No change: the item asks for a filter, not a new list shape. |
| 4 | NOTE | The other readers (`recorderReports`, `bbDisksGet`) ask for one known word by exact match and echo nothing, so they are safe and out of scope. | No change. |
| 5 | SHOULD | Intended behaviour change: a recorder that prints only unknown words now yields an empty list, so the page stops treating it as "an older recorder that answered" and stops offering an update. | Accepted as the point of the item (the app must not act on a word it cannot name) and recorded in `notes.md`; the web wording consequence is listed under "needs nachi". |
| 6 | SHOULD | Evidence hygiene: `red-server.log` was rewritten inside the implementation commit, and the red commit's third assertion used a 9-word list while claiming "more than 32". | Documented: `881ab9887` keeps the original red log (with the mis-specified assertion); the `red-server.log` at HEAD is a re-run of the **final** test file against the original code. Both are in history; `notes.md` says which is which. |
| 7 | NOTE | A comment in the test said "cannot be asked" where the test sets an empty capability list. | **Fixed** (the comment now says "reports no words at all"). |
| 8 | NOTE | Scope: only `internal/blackbox`, `internal/server` and `.forge/fid-17/*` are touched. | No change. |
