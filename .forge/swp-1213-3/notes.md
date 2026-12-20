# SWP-1213-3: the facts read decodes only the hourly facts and paths lines

Goal: `POST /api/blackbox/<id>/facts` (and its CLI, MCP and Code mode doors, which call the same route) read every sample of the window
(up to 7 days, about 40,000 lines at 15 s) into full `Sample` structs to find about 168 hourly facts readings, and `BuildFactsView` kept
every change before cutting to `FactsMaxChanges`.

Change:
- `blackbox.ReadSamplesWith(..., ReadOptions{Groups})`: a line that holds none of the asked groups (`"facts":`, `"paths":`) is checked
  for version, time, torn and corrupt as before and counted in `ReadReport.Samples` when inside the window, but decoded only into
  `{v, t}`, not kept, and it does not spend the sample budget. The byte budget, file cap, admission slot and cancellation are unchanged.
  `ReadSamples` is `ReadSamplesWith` with no options (every other caller unchanged).
- The facts route reads with `Groups: FactsReadGroups()` through `readSamplesWith` (server `readSamples` unchanged for other routes).
- `BuildFactsView` stops keeping changes at `FactsMaxChanges` while it builds the list and counts the rest (same answer).

Measured (test `TestFactsReadAllocatesAQuarterOfAFullRead`, 4 hours with a 40-row process list): 94,204 allocations for a full read,
2,380 for the facts read (about 1/40); the test enforces at most 1/4.

Review fixes (fresh reviewer, 20 Dec): the server's read summary kept only len(kept), so read.samples fell to the hourly count; it now
adds the checked lines (test in blackbox_facts_test.go fails without it). Checked-only lines spend their own budget
(maxReadTotalChecks, 1,000,000) so a recording of tiny lines stops as Limited. Known difference: a checked line is validated only for
v and t, so a type error elsewhere in it is not reported as corrupt on this route.

Not done (left on the backlog line): the 60 s per-window cache; the 128 MB byte budget can still cut a 7-day read of a busy recorder,
and the budget keeps the oldest files first, so a cut read can still miss the newest facts.

Tests: `TestFactsReadDecodesOnlyTheHourlyLinesAndGivesTheSameAnswer` (same facts and paths answer, same sample count),
`TestFactsReadStillReportsTornCorruptAndNewerLines`, `TestFactsReadIsNotCutByTheSampleBudget`, `TestFactsReadAllocatesAQuarterOfAFullRead`,
`TestFactsViewCountsChangesPastTheCapWithoutKeepingThem` (fails on the old code: cap 1396). Existing facts route tests pass.

Contracts: no route, CLI verb, MCP tool or state format change; the answer is the same. No UI change.
