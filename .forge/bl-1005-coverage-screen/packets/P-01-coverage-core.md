# P-01 coverage-core: one shared table for types, classes and the staleness judge

Wave W0, step 1. Release rc.84. Free to start (does not wait for D-1 or D-2). Risk: medium (new package, no behaviour change in any door yet). Builder: Sonnet, medium effort.

## Outcome
A new neutral Go package that holds, in one place: the seven data type ids, the group-name to type table, the class of each type (heartbeat, sparse, steady), the status words with their fixed `say` sentences, and one function that judges a row from (class, newest record, heartbeat, now, truncated), and one pure function `Detail` that builds the per-type rows (first, last, gaps, recorded) from a neutral input (type times in milliseconds per type from the 24 hour read and from the 10 minute tail, the recorder's own first and last sample, bucket seconds, retained-from, truncated). It moves the logic that today sits inside `bbCoverageDetail` (`internal/mcp/blackbox_coverage.go:148-243`) so the MCP bridge and the app server share it. No door uses it yet. It imports no `internal/mcp`, no `internal/server`, so BOTH can import it (the in-package tests of `internal/mcp` import `internal/server`, so a server import of `internal/mcp` would be an import cycle).

## Write scope
- `internal/blackbox/coverage/types.go` (new)
- `internal/blackbox/coverage/judge.go` (new)
- `internal/blackbox/coverage/judge_test.go` (new)
- `internal/blackbox/coverage/detail.go` (new)
- `internal/blackbox/coverage/detail_test.go` (new)
- `internal/blackbox/coverage/groups_test.go` (new)

## Must not change
Any file outside the four above. In particular not `internal/mcp/*`, `internal/clicore/*`, `internal/server/*`, the golden files or `docs/mcp/CHANGELOG.md` (those are P-02 and P-03).

## Changes
1. Constants `TypeHost = "host_metrics"`, `TypeProcesses`, `TypeEvents`, `TypeSQL`, `TypeIISLog = "iis_log"`, `TypeQueue = "queue"`, `TypeServices = "services"`; `Order` slice in the fixed order of REQ-005.
2. `TypeOfGroup(group string) string`: `proc10`, `procIO`, `processes` to processes; `events`, `dumps` to events; `sqlHost`, `sqlDmv`, `sqlLog` to sql (decide `sqlLog` in the test; today it falls to host: record the decision in a comment); `iisLog` to iis_log; `http` to queue; the service state group (`services`, the name used by BL-1008; UNVERIFIED until BL-1008 merges) to services; everything else host_metrics. One map, not a switch spread over files.
3. `ClassOf(type) Class` returning heartbeat, sparse or steady.
4. `Status` words and `Say(status, type)` fixed sentences from `spec.md`.
5. `Judge(in Input) Verdict`. Input: type, class, last (nil allowed), heartbeat (nil allowed), now, truncated, staleAfter (default 5 min). Verdict: status, stale, behindHostSeconds (nil for host and when no last), say. Rules exactly as the precedence list in `spec.md` (rules 0 to 6) and REQ-002 to REQ-004, REQ-012. Boundary: exactly staleAfter is not stale.
6. `SQLStatus(verdict string) Status` per REQ-007.
7. `Detail(in DetailInput) []Row`: the same rules as `bbCoverageDetail` today (bucket-end for non-host types, clamp first to retained-from, gaps counted from the start of the recording, `recorded` for events with only id counts), then `Judge` per row, always the seven rows in `Order`. A local pure `CountStretches(times, start, end, bucketSeconds)`; a test in P-02 proves it equals `len(bbStretches(...))` on the same data.

## Proof
Table tests. No Go compile is needed to write the packet; the builder runs the commands below.

## Depends on
Nothing (P-01b follows it). Spec decisions D-1 A and D-2 A (if the owner picks B, `Judge` for steady types treats the heartbeat as the only rule: one `if`).

## Eval
1. `go test ./internal/blackbox/coverage -run TestBL1005 -count=1` exits 0.
2. `go test ./internal/blackbox/coverage -run TestBL1005GroupMapIsComplete -count=1` passes: it takes every name from a copy of `groupPresent` (`internal/clioffline/blackbox_window.go:82`) and `bbSeriesGroupNames` (`internal/mcp/blackbox.go:49`) listed in the test file and fails when a name has no explicit entry in the table (explicit "host_metrics" counts as an entry).
3. `go test ./internal/blackbox/coverage -run TestBL1005DetailRules -count=1` passes: it reproduces the cases of the existing `TestBBCoverageDetailPerDataType`, `TestBBCoverageNeverReachesBeforeRetainedFromAndCountsNoGapThere` and `TestBBCoverageStaleUsesTheBucketEndForBucketAccurateTypes` (names in `internal/mcp/blackbox_host_test.go:684`, `blackbox_review_test.go:67` and `:96`) as table rows on the neutral input.
3b. `go test ./internal/blackbox/coverage -run TestBL1005JudgeTable -count=1` passes with at least 18 table rows: heartbeat fresh, exactly 300 s, 301 s, 600 s; sparse with and without records; steady behind by 301 s and 300 s; no record; truncated with no record; clock ahead (lag 0); and the collisions: host stopped with SQL `too-many-rights` (expect `stopped`), host stopped with SQL `not-installed` (`stopped`), SQL verdict `ready` with SQL 400 s behind (`behind`), truncated with host stopped (`stopped`), no heartbeat with a `lastSample` fact (rule 0 uses it), no heartbeat and no fact (`not-recorded`), SQL `not-reported` with no record (`cannot-tell`).
4. `go list -deps ./internal/blackbox/coverage | grep -c "internal/mcp\|internal/server"` prints `0` (a leaf package: the in-package tests of `internal/mcp` import `internal/server`, so `internal/server` must not import `internal/mcp`).
5. `grep -c "func Test" internal/blackbox/coverage/*_test.go` totals at least 5.
6. `go vet ./internal/blackbox/coverage` exits 0.

## Parity
- CLI: later: BL-1005 P-02 wires `unravis blackbox coverage` to this package (no door changes in this packet, a pure library).
- MCP: later: BL-1005 P-02 `blackbox_get_coverage`.
- Code mode: later: BL-1005 P-02 `unravis.blackbox_get_coverage`.
Parity eval for the library: Eval 2 and 3 are the single source the doors reuse; P-02 and P-03 prove each door returns what this package decides.
