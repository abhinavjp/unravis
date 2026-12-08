# P-07 Catch-up of old hours at low priority

Wave W0-d. Risk medium. Release: rc.84.

## Outcome

Hours recorded before the update (or whose build was skipped) get their roll-up, newest first, a few per pass, one at a time, without slowing the server. History of 7 and 30 days becomes readable at the summary level without a full re-read each time.

## Write scope

- `internal/blackbox/rollup_backfill.go`
- `internal/blackbox/rollup_backfill_test.go`
- `internal/blackbox/recorder.go` (the call from the housekeeping pass; UNVERIFIED where the pass runs: `grep -n "Housekeep(" internal/blackbox/recorder.go`)

## Must not change

`store.go`, `housekeeping.go`, `manifest.go` (P-05, P-06), sampling cadence, the closed set of `throttled` reasons.

## Changes

1. On each housekeeping pass, list closed hours without a roll-up (never the file being written, never a file whose roll-up exists and passes its checksum), sort newest first, build at most `BackfillPerPass` (P-04) using the writer of P-05.
2. One in flight shared with the hour-roll build (same guard). Over budget or busy: skip with the existing marker reasons, try next pass.
3. A hour that fails to build twice in a row is left alone for 24 passes (counted, not timed) and listed in the recorder's own log line, so a bad file cannot make every pass retry it.
4. Tests: `TestBL1009Backfill` (24 hours without roll-ups, 3 passes, newest first, per-pass count equals the limit), `TestBL1009BackfillSkipsCurrent`, `TestBL1009BackfillBadFileBackoff`, `TestBL1009BackfillSharesGuard`.

## Proof

`go test -race ./internal/blackbox -run TestBL1009Backfill -count=1`.

## Depends on

P-05 (writer and guard), P-04 (limits). Not P-06.

## Eval

1. `go test ./internal/blackbox -run 'TestBL1009Backfill' -count=1` exits 0.
2. `go test -race ./internal/blackbox -run 'TestBL1009Backfill' -count=1` exits 0.
3. `grep -c 'time\.After\|context.WithTimeout\|WithDeadline' internal/blackbox/rollup_backfill.go` is 0.
4. `grep -c 'BackfillPerPass' internal/blackbox/rollup_backfill.go` is at least 1.
5. `go test ./internal/blackbox -count=1` exits 0 (whole package, recorder tests included).
6. `git diff --name-only origin/develop...HEAD` lists only the three files above.
7. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: no: recorder-side catch-up, readers follow in P-09 to P-12.
- MCP: no: recorder-side catch-up, readers follow in P-09 to P-12.
- Code mode: no: recorder-side catch-up, readers follow in P-09 to P-12.
