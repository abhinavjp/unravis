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

## Second branch: external3/swp-1213-3b (2026-12-22)

Linked with `factory link swp-1213-3 --branch external3/swp-1213-3b --bl SWP-1213-3 --executor external-3` (`start` refused: state exists);
the item was already at stage implement, so no `advance`.

Found: no keyed cache existed in internal/server. The nearest patterns are `statusCache` (internal/blackbox/program_sqlstatus.go: one
ask at a time, waiters share, errors never kept, single key, wall clock), the MCP list cache (internal/mcp, 30 s) and `ownNamesCache`
(internal/server/blackbox.go). The facts cache follows statusCache's rules, keyed and bounded.

1. Cache (`internal/server/blackbox_facts_cache.go`, `bbFactsCache`): key = Blackbox id, kind, canon, hasKey and the exact window
   (UnixNano). 60 s from when the answer was made; at most 32 answers, expired ones then the least recently used dropped. One
   computation per key on the caller's goroutine and context; others wait (and stop waiting when their own request ends); a failed or
   unkept answer is removed and a waiter makes its own, so nobody gets another caller's error. Kept only when the read was full:
   Limited, Capped, Dropped, Missing are read again; Torn/Corrupt/Newer describe the bytes on disk and are kept. Clock = hub `b.now`
   (deps.Now). Sits at the route, so the page, CLI, MCP (blackbox_get_facts posts /facts) and Code mode all share it. The store lookup
   (Store.Get) stays outside, so a removed Blackbox is not answered from the cache.
2. Budget (`internal/blackbox/reader.go`): with ReadOptions.Groups, bytes are counted per line once its kind is known: decoded lines
   spend maxReadTotalBytes (128 MB), checked lines spend `maxReadCheckBytes` (4 GiB, about a week at the "every program" level of
   ~550 MB/day). Full reads still use budgetReader unchanged. A groups read may pass a budget by one line (maxLineBytes, 4 MB).
3. MCP description and CLI long text say the answer is kept 60 s; Code mode typings and the MCP catalog digest regenerated with -update.

Tests: internal/server/blackbox_facts_cache_test.go (TestSWP12133FactsCache*, TestSWP12133FactsRouteReadsOncePerWindowFor60s),
internal/blackbox/reader_facts_budget_swp12133_test.go (TestSWP12133FactsReadIsNotCutBySkippedBytes: kept 16 of 168 before the fix).

Open/unsure: a 7-day read of a real busy recorder (~3.9 GB of checked lines) must fit the 40 s read timeout; in memory the check runs
at about 185 MB/s (~21 s), a slow share may time out, and a timeout is an error for the whole answer (unchanged behaviour). The MCP and
CLI doors allow at most 24 hours and no web page calls /facts today, so a 7-day window comes only from a direct route call
(the route allows bbMaxSpan, 7 days). Windows that end at "now" differ per call and so rarely hit the cache.

## 2026-12-22 review fixes (branch external3/swp-1213-3b)
- Merged origin/develop (internal/mcp/blackbox.go merged without conflict; catalog digest unchanged; the additive shape fixtures of the audit tools grew from develop's fields only and were left as they were).
- A compute that panicked left its key stuck (done never closed, entry kept, trim never drops entries being made). The leader now has a deferred cleanup that drops the entry and closes done; the panic goes on to its caller. TestSWP12133FactsCachePanickingComputeDoesNotStickTheKey (failed: waiter stuck 10 s).
- SetKey kept hasKey true, so a new key was answered from the old key's answer. bbFactsCache.forget(id) on every SetKey and Remove path (bbSetKey, install re-place, servers key save, bbRemoveEntry, remove from this PC). TestSWP12133FactsRouteReadsAgainAfterANewReadKey, TestSWP12133FactsCacheForgetDropsOneBlackbox.
- The 4 GiB check budget could run a 7-day read past the 40 s read timeout. ReadOptions.StopBefore (reader stops as Limited, newest hours kept, reusing the budget-stop path); facts route uses 8 s; maxReadCheckBytes 1 GiB (32 s x 32 MiB/s). TestSWP12133FactsReadStopsBeforeTheDeadlineAndKeepsTheNewestHours, TestSWP12133CheckByteBudgetFitsTheReadTimeout, TestSWP12133FactsReadStopsBeforeTheReadTimeout.
- Single-flight test now waits until all waiters are registered (bbFactsFlight.waiting); keys test varies kind, canon and hasKey.
