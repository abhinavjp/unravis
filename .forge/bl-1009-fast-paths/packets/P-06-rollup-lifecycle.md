# P-06 Roll-ups follow their hour: remove, count, never a recording

Item folder: `.forge/bl-1009-fast-paths/` (spec.md, decisions.md, context.md). Wave W0 step 4. Risk medium. Release: rc.84.

## Outcome

A roll-up file is deleted when its hour is deleted, counts toward the size limit, is removed before any raw hour when the folder is full (so the raw days kept do not fall, REQ-031), and is never treated as a recording by coverage, first and last sample, or gap code.

## Write scope

- `internal/blackbox/store.go` (`remove`, `:717-746`)
- `internal/blackbox/housekeeping.go`
- `internal/blackbox/manifest.go` (a name helper and the not-a-recording rule)
- `internal/blackbox/housekeeping_rollup_test.go`

## Must not change

The keep floor (`KeepFloor`, `housekeeping.go`), `MaxAgeRemovalsPerPass`, the file being written, the order of the age, size and free-space rules, the hour roll hook of P-05 (same file `store.go`, a different function; P-05 is merged first).

## Changes

1. `remove(name)`: also remove `<name>.min` when it exists; a missing roll-up is not an error; the current file is still refused.
2. Housekeeping size rule: the roll-up bytes are added to the recordings size (`Housekeeping.Bytes`). When the folder is over the limit (or free space is short), remove roll-up files first, oldest hour first, skipping roll-ups of hours inside the newest 24 hours (`KeepFloor`); only if the folder is still over, remove whole hours oldest first (raw and roll-up together). A pass reports the roll-up bytes freed.
3. `manifest.go`: one helper `RollupNameOf(hourName)` and the rule that a roll-up name is not a recording (`ValidFileName` false; the manifest `Files` list never holds it). Check `scanFile` and `reconcile` (`store.go:213-322`) skip it.
4. Tests: `TestBL1009RemoveTakesRollup`, `TestBL1009HousekeepCountsRollup`, `TestBL1009RollupNotARecording` (coverage, first and last sample and gaps unchanged by the presence of roll-ups), `TestBL1009RemoveMissingRollup`, `TestBL1009KeepFloorHolds` (the newest 24 hours, `KeepFloor`, are never removed by the size or free-space rule, with or without roll-ups), `TestBL1009RollupsGoBeforeRaw` (a fixture at the byte limit keeps the same number of raw hours with and without roll-ups).

## Proof

Existing housekeeping and store tests still pass.

## Depends on

P-05 (the file name and `store.go` merged). No merge lane.

## Eval

1. `go test ./internal/blackbox -run '^(TestBL1009RemoveTakesRollup|TestBL1009HousekeepCountsRollup|TestBL1009RollupNotARecording|TestBL1009RemoveMissingRollup|TestBL1009KeepFloorHolds|TestBL1009RollupsGoBeforeRaw)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 6 (all created here).
2. `go test ./internal/blackbox -count=1` exits 0 (whole package: `TestHousekeep*` in `housekeeping_test.go` and `TestStore*` in `store_test.go` still pass).
3. `grep -c 'rollup\|Rollup' internal/blackbox/housekeeping.go` is at least 2.
4. `git diff --name-only $BASE..HEAD | grep -vxF -e internal/blackbox/store.go -e internal/blackbox/housekeeping.go -e internal/blackbox/manifest.go -e internal/blackbox/housekeeping_rollup_test.go | wc -l` prints 0 (`$BASE` is the commit the branch was cut from, written in the first commit message as `Base: <sha>`; SHARED-RULES R3).
5. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: no: retention inside the recorder, coverage numbers are unchanged for readers.
- MCP: no: retention inside the recorder, coverage numbers are unchanged for readers.
- Code mode: no: retention inside the recorder, coverage numbers are unchanged for readers.
