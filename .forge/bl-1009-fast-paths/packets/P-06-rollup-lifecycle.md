# P-06 Roll-ups follow their hour: remove, count, never a recording

Wave W0-d. Risk medium. Release: rc.84.

## Outcome

A roll-up file is deleted when its hour is deleted, counts toward the size limit, and is never treated as a recording by coverage, first and last sample, or gap code.

## Write scope

- `internal/blackbox/store.go` (`remove`, `:717-746`)
- `internal/blackbox/housekeeping.go`
- `internal/blackbox/manifest.go` (a name helper and the not-a-recording rule)
- `internal/blackbox/housekeeping_rollup_test.go`

## Must not change

The keep floor (`KeepFloor`, `housekeeping.go`), `MaxAgeRemovalsPerPass`, the file being written, the age, size and free-space rule order, the hour roll hook of P-05 (same file `store.go`, a different function; P-05 is merged first).

## Changes

1. `remove(name)`: also remove `<name>.min` when it exists; a missing roll-up is not an error; the current file is still refused.
2. Housekeeping: the size rule adds roll-up bytes to the recordings size (`Housekeeping.Bytes`); a pass that removes an hour reports the roll-up bytes freed.
3. `manifest.go`: one helper `RollupNameOf(hourName)` and the rule that a roll-up name is not a recording (`ValidFileName` false; the manifest `Files` list never holds it). Check `scanFile` and `reconcile` (`store.go:213-322`) skip it.
4. Tests: `TestBL1009RemoveTakesRollup`, `TestBL1009HousekeepCountsRollup`, `TestBL1009RollupNotARecording` (coverage, first and last sample and gaps unchanged by the presence of roll-ups), `TestBL1009RemoveMissingRollup`, `TestBL1009KeepFloorHolds` (the newest 24 hours, `KeepFloor`, are never removed by the size or free-space rule, with or without roll-ups).

## Proof

Existing housekeeping and store tests still pass.

## Depends on

P-05 (the file name and `store.go` merged).

## Eval

1. `go test ./internal/blackbox -run 'TestBL1009RemoveTakesRollup|TestBL1009HousekeepCountsRollup|TestBL1009RollupNotARecording|TestBL1009RemoveMissingRollup' -count=1` exits 0.
2. `go test ./internal/blackbox -run 'TestHousekeep|TestStore|TestReconcile' -count=1` exits 0 (names are the existing test prefixes in `housekeeping_test.go`, `store_test.go`; UNVERIFIED: run `grep -h '^func Test' internal/blackbox/housekeeping_test.go internal/blackbox/store_test.go | head -3` and use the real prefixes).
3. `grep -c 'rollup\|Rollup' internal/blackbox/housekeeping.go` is at least 2.
4. `go test ./internal/blackbox -run TestBL1009KeepFloorHolds -count=1` exits 0 (a roll-up of a file inside the newest 24 hours is never removed before its hour).
5. `git diff --name-only origin/develop...HEAD` lists only the four files above.
6. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: no: retention inside the recorder, coverage numbers are unchanged for readers.
- MCP: no: retention inside the recorder, coverage numbers are unchanged for readers.
- Code mode: no: retention inside the recorder, coverage numbers are unchanged for readers.
