# P-07 Catch-up of old hours at low priority

Item folder: `.forge/bl-1009-fast-paths/` (spec.md, decisions.md, context.md). Wave W0 step 5. Risk medium (a background loop on Live hosts). Release: rc.84.

## Outcome

Hours recorded before the update (or whose build was skipped) get their roll-up, newest first, a few per pass, one at a time, without slowing the server and without being rebuilt just to be removed by the size rule. History of 7 and 30 days becomes readable at the summary level without a full re-read each time. The loop has its own footprint budget row, its `throttled` marker and a measurement command.

## Write scope

- `internal/blackbox/rollup_backfill.go`
- `internal/blackbox/rollup_backfill_test.go` (also holds `BenchmarkRollupBackfillPass`)
- `internal/blackbox/recorder.go` (the call from the housekeeping pass; UNVERIFIED where the pass runs: `grep -n "Housekeep(" internal/blackbox/*.go`)
- `docs/blackbox/FASTPATHS-FOOTPRINT.md` (one added row: backfill allocation per pass; P-04 owns the rest)

## Must not change

`store.go`, `housekeeping.go`, `manifest.go` (P-05, P-06), sampling cadence, the closed set of `throttled` reasons, the constant rows of the budget table (`TestBL1009DocMatchesLimits` still passes).

## Changes

1. On each housekeeping pass, list closed hours without a roll-up (never the file being written, never a file whose roll-up exists and passes its checksum), sort newest first, build at most `BackfillPerPass` (P-04) using the writer of P-05.
2. One in flight shared with the hour-roll build (same guard). Over the recorder's own CPU, heap or private budget, or busy: skip and write the marker `own-cpu:rollup` or `still-running:rollup` (existing reasons, group `rollup`), try next pass.
3. No build while the folder is over the size limit or when the new file would push it over (REQ-031, the same guard function as P-05): the size rule would remove it again. No marker for this skip; the recorder's own log line counts it.
4. An hour that fails to build twice in a row is left alone for 24 passes (counted, not timed) and listed in the recorder's own log line, so a bad file cannot make every pass retry it.
5. Footprint: `BenchmarkRollupBackfillPass` (allocation per pass at `BackfillPerPass` hours) with the number written as one row of `docs/blackbox/FASTPATHS-FOOTPRINT.md`; measurement command in that row: `go test ./internal/blackbox -bench BenchmarkRollupBackfillPass -benchmem -run '^$'`.
6. Tests: `TestBL1009Backfill` (24 hours without roll-ups, 3 passes, newest first, per-pass count equals the limit), `TestBL1009BackfillSkipsCurrent`, `TestBL1009BackfillBadFileBackoff`, `TestBL1009BackfillSharesGuard`, `TestBL1009BackfillThrottledMarker` (busy and over-budget cases write `still-running:rollup` and `own-cpu:rollup`), `TestBL1009BackfillFootprint` (allocation bytes per pass under the P-04 budget; skipped under `-race`, as `budget_pergroup_test.go` does), `TestBL1009BackfillSkipsWhenOverSize`.

## Proof

`go test -race ./internal/blackbox -run TestBL1009Backfill -count=1`.

## Depends on

P-05 (writer and guard), P-04 (limits), P-06 (the size rule counts roll-up bytes; `housekeeping.go` merged first). No merge lane.

## Eval

1. `go test ./internal/blackbox -run '^(TestBL1009Backfill|TestBL1009BackfillSkipsCurrent|TestBL1009BackfillBadFileBackoff|TestBL1009BackfillSharesGuard|TestBL1009BackfillThrottledMarker|TestBL1009BackfillFootprint|TestBL1009BackfillSkipsWhenOverSize)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 7 (all created here).
2. `go test -race ./internal/blackbox -run '^TestBL1009Backfill' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 6 (the footprint test is skipped under `-race`).
3. `grep -c 'time\.After\|context.WithTimeout\|WithDeadline' internal/blackbox/rollup_backfill.go` is 0.
4. `grep -c 'BackfillPerPass' internal/blackbox/rollup_backfill.go` is at least 1.
5. `grep -c 'BenchmarkRollupBackfillPass' docs/blackbox/FASTPATHS-FOOTPRINT.md` is at least 1; `go test ./internal/blackbox -bench BenchmarkRollupBackfillPass -benchmem -run '^$' -benchtime=3x` exits 0 and prints `B/op`.
6. `go test ./internal/blackbox -count=1` exits 0 (whole package, recorder tests and `TestBL1009DocMatchesLimits` included).
7. `git diff --name-only $BASE..HEAD | grep -vxF -e internal/blackbox/rollup_backfill.go -e internal/blackbox/rollup_backfill_test.go -e internal/blackbox/recorder.go -e docs/blackbox/FASTPATHS-FOOTPRINT.md | wc -l` prints 0 (`$BASE` is the commit the branch was cut from, written in the first commit message as `Base: <sha>`; SHARED-RULES R3).
8. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: no: recorder-side catch-up, readers follow in P-09 to P-12.
- MCP: no: recorder-side catch-up, readers follow in P-09 to P-12.
- Code mode: no: recorder-side catch-up, readers follow in P-09 to P-12.
