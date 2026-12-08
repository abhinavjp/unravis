# P-05 The recorder writes the roll-up when an hour closes

Wave W0-c. Risk high (recorder core, runs on Live hosts). Release: rc.84. A recorder update on Live hosts is a remote write: the owner's own typed message for each host (P-19).

## Outcome

When the recorder closes an hour file it builds that hour's roll-up beside it, at low priority, one build at a time, without ever delaying a sample, and leaves a `throttled` marker with an existing reason when it skips.

## Write scope

- `internal/blackbox/rollup_write.go`
- `internal/blackbox/rollup_write_test.go`
- `internal/blackbox/store.go` (the hook at the hour roll, near `openFileLocked`, `:595`)

## Must not change

The sample format and hourly file names, `Append` durability (`store.go:449-560`), the closed set of `throttled` reasons (`throttle.go:10-17`), `housekeeping.go` and `manifest.go` (P-06), recorder cadence.

## Changes

1. After a file is closed by the hour roll, start one background build: read that file, fold it (P-03), write `<hourly name>.min` atomically (`writeFileAtomicSync`, `store.go:671`) with the codec of P-04. The name is a proposal: UNVERIFIED that `listRecordingFiles` (`store.go:183`), `removeStrayTemps` (`:198`) and `ValidFileName` (`manifest.go:201`) ignore it; read them and, if not, adjust the name or the filter in P-06 (stated in the PR).
2. One build in flight. If one is still running at the next roll, or the recorder is over its own CPU, heap or private-byte budget, skip and write a marker `still-running:rollup` or `own-cpu:rollup` through the existing marker code (`recordThrottled`, `throttle.go:72`). The group name `rollup` passes `validGroupName`.
3. Bounds by bytes and decoded samples (`MaxRollupInputBytes`, P-04); no timer, no deadline, no cancellation by time.
4. Failure leaves no partial file (atomic write) and no error to the sampling loop; the hour stays raw-only and is picked up by backfill (P-07).
5. Tests: `TestBL1009BuildNeverBlocksAppend` (a build held on a channel; `Append` returns while it is held), `TestBL1009ThrottledMarker`, `TestBL1009BuildAtomic` (a failing writer leaves no file), `TestBL1009RollupFootprint` (allocation bytes and counts under the budget of P-04; pattern `budget_pergroup_test.go`, skipped under `-race` as there).

## Proof

`go test -race ./internal/blackbox -run TestBL1009 -count=1` (goroutine added, so the race run is required by the PR template). Live proof is P-19.

## Depends on

P-03, P-04.

## Eval

1. `go test ./internal/blackbox -run 'TestBL1009BuildNeverBlocksAppend|TestBL1009ThrottledMarker|TestBL1009BuildAtomic|TestBL1009RollupFootprint' -count=1` exits 0.
2. `go test -race ./internal/blackbox -run 'TestBL1009BuildNeverBlocksAppend|TestBL1009ThrottledMarker|TestBL1009BuildAtomic' -count=1` exits 0.
3. `grep -c 'time\.After\|context.WithTimeout\|WithDeadline' internal/blackbox/rollup_write.go` is 0 (no time limit).
4. `grep -c 'throttleStillRunning\|throttleOwnCPU' internal/blackbox/rollup_write.go` is at least 2.
5. `go test ./internal/blackbox -run 'TestPerGroupFootprintBudget|TestCompositionFootprintGate' -count=1` exits 0 (the existing gates still hold).
6. `git diff --name-only origin/develop...HEAD` lists only the three files above.
7. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.
8. `LIVE:` this PC's recorder after the update: one hour roll produces `<hour>.min` and the recorder's own CPU in `unravis-blackbox status` stays inside the P-04 budget (checked in P-19, not here).

## Parity

- CLI: no: recorder-side writing, the readers follow in P-09 to P-12.
- MCP: no: recorder-side writing, the readers follow in P-09 to P-12.
- Code mode: no: recorder-side writing, the readers follow in P-09 to P-12.
