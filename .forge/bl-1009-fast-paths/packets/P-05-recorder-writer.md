# P-05 The recorder writes the roll-up when an hour closes

Item folder: `.forge/bl-1009-fast-paths/` (spec.md, decisions.md, context.md). Wave W0 step 3. Risk high (recorder core, runs on Live hosts). Release: rc.84. A recorder update on Live hosts is a remote write: the owner's own typed message for each host (P-19).

## Outcome

When the recorder closes an hour file it builds that hour's roll-up beside it, at low priority, one build at a time, without ever delaying a sample, and leaves a `throttled` marker with an existing reason when it skips for load. It does not build when the new file would put the folder over the size limit (REQ-031).

## Write scope

- `internal/blackbox/rollup_write.go`
- `internal/blackbox/rollup_write_test.go`
- `internal/blackbox/store.go` (the hook at the hour roll, near `openFileLocked`, `:595`)

## Must not change

The sample format and hourly file names, `Append` durability (`store.go:449-560`), the closed set of `throttled` reasons (`throttle.go:10-17`), `housekeeping.go` and `manifest.go` (P-06), recorder cadence.

## Changes

1. After a file is closed by the hour roll, start one background build: read that file, fold it (P-03), write `<hourly name>.min` atomically (`writeFileAtomicSync`, `store.go:671`) with the codec of P-04. The name is a proposal: UNVERIFIED that `listRecordingFiles` (`store.go:183`), `removeStrayTemps` (`:198`) and `ValidFileName` (`manifest.go:201`) ignore it; read them (grep: `grep -n "func listRecordingFiles\|func removeStrayTemps\|func ValidFileName" internal/blackbox/*.go`) and, if not, adjust the name or the filter in P-06 (stated in the PR).
2. One build in flight. If one is still running at the next roll, or the recorder is over its own CPU, heap or private-byte budget, skip and write a marker `still-running:rollup` or `own-cpu:rollup` through the existing marker code (`recordThrottled`, `throttle.go:72`). The group name `rollup` passes `validGroupName`.
3. Size guard (REQ-031): the writer takes the recorder's current limits (`r.limits()`, `internal/blackbox/recorder.go:216`; UNVERIFIED how the store reaches them at the hour roll: `grep -n "limits()" internal/blackbox/*.go`) and skips the build, without a marker, when the folder size plus the expected file would exceed `MaxBytes`. The skip is counted in the recorder's own log line.
4. Bounds by bytes and decoded samples (`MaxRollupInputBytes`, P-04); no timer, no deadline, no cancellation by time.
5. Failure leaves no partial file (atomic write) and no error to the sampling loop; the hour stays raw-only and is picked up by backfill (P-07).
6. Tests: `TestBL1009BuildNeverBlocksAppend` (a build held on a channel; `Append` returns while it is held), `TestBL1009ThrottledMarker` (the marker detail `still-running:rollup` passes `parseThrottleDetail`), `TestBL1009BuildAtomic` (a failing writer leaves no file), `TestBL1009RollupFootprint` (allocation bytes and counts under the budget of P-04; pattern `budget_pergroup_test.go`, skipped under `-race` as there), `TestBL1009BuildSkippedWhenOverSize` (no file, no marker, log line counted).

## Proof

`go test -race ./internal/blackbox -run TestBL1009 -count=1` (goroutine added, so the race run is required by the PR template). Live proof is P-19.

## Depends on

P-03, P-04. No merge lane. The disk number (decision D-1b) is approved by the owner before this packet is merged; if it is not answered, this packet stays built but unmerged.

## Eval

1. `go test ./internal/blackbox -run '^(TestBL1009BuildNeverBlocksAppend|TestBL1009ThrottledMarker|TestBL1009BuildAtomic|TestBL1009RollupFootprint|TestBL1009BuildSkippedWhenOverSize)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 5 (all created here).
2. `go test -race ./internal/blackbox -run '^(TestBL1009BuildNeverBlocksAppend|TestBL1009ThrottledMarker|TestBL1009BuildAtomic|TestBL1009BuildSkippedWhenOverSize)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 4.
3. `grep -c 'time\.After\|context.WithTimeout\|WithDeadline' internal/blackbox/rollup_write.go` is 0 (no time limit).
4. `grep -c 'throttleStillRunning\|throttleOwnCPU' internal/blackbox/rollup_write.go` is at least 2.
5. `go test ./internal/blackbox -run '^(TestPerGroupFootprintBudget|TestCompositionFootprintGate)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 2 (both exist: `budget_pergroup_test.go:725`, `budget_composition_test.go:679`).
6. `go test ./internal/blackbox -count=1` exits 0 (whole package: the existing store and recorder tests still pass).
7. `git diff --name-only $BASE..HEAD | grep -vxF -e internal/blackbox/rollup_write.go -e internal/blackbox/rollup_write_test.go -e internal/blackbox/store.go | wc -l` prints 0 (`$BASE` is the commit the branch was cut from, written in the first commit message as `Base: <sha>`; SHARED-RULES R3).
8. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.
9. `LIVE:` this PC's recorder after the update: one hour roll produces `<hour>.min` and the recorder's own CPU in `unravis-blackbox status` stays inside the P-04 budget (checked in P-19, not here; this is never the only eval).

## Parity

- CLI: no: recorder-side writing, the readers follow in P-09 to P-12.
- MCP: no: recorder-side writing, the readers follow in P-09 to P-12.
- Code mode: no: recorder-side writing, the readers follow in P-09 to P-12.
