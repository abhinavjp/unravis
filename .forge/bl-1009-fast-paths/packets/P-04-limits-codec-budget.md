# P-04 Sizing: file encoding, limits and the footprint budget

Wave W0-b. Risk medium. Release: rc.84. The sizing packet: every packet that holds a size number depends on this one.

## Outcome

From the numbers of P-01 and P-02, this packet chooses how a roll-up file is stored (text or binary, with or without first and last), sets the limits as named constants, and writes the footprint budget with the measurement commands. If the numbers show a roll-up cannot stay under the disk target (one quarter of the raw hour, decision D-1), the packet says so in the budget doc and stops; the owner decides again.

## Write scope

- `internal/blackbox/rollup_codec.go` (encode, decode, checksum, version)
- `internal/blackbox/rollup_codec_test.go`
- `internal/blackbox/rollup_limits.go` (constants)
- `internal/blackbox/rollup_limits_test.go`
- `docs/blackbox/FASTPATHS-FOOTPRINT.md` (new)

## Must not change

`internal/blackbox/rollup.go` and `rollup_fold.go` (P-03), any recorder code, `docs/blackbox/LOAD-NOT-DURATION.md`.

## Changes

1. Read `docs/blackbox/FASTPATHS-TIMINGS-LOCAL.md` and `FASTPATHS-TIMINGS-UK01.md`. Compute: figures per sample, raw bytes per hour, roll-up bytes per hour for each candidate encoding (JSON lines, packed float64, packed float32 with a key dictionary written once per file). Put the table in the budget doc.
2. Codec: one file per hour, a version byte, a key dictionary, minute rows, a checksum, an `overflow` flag and a count of left-out figures. A reader that finds a short file, a wrong version or a bad checksum returns a typed error (used by REQ-018). No text other than figure keys.
3. Constants, each with a comment naming this packet and the measurement: `MaxRollupKeys`, `MaxRollupInputBytes`, `BackfillPerPass`, `PredictedRawLimitBytes`. The last must not exceed the existing caps (128 MiB per read, `internal/blackbox/reader.go:88`; 256 MiB for `ops`, `internal/ops/caps.go:14`).
4. Budget doc (pattern: `docs/blackbox/IIS-QUEUE-COUNTERS-FOOTPRINT.md` "Budget" table): CPU of one hour's build (proposal to confirm: at most 300 ms on a 400-figure hour at below-normal priority), peak extra heap (proposal: at most 16 MiB), extra disk per hour as a share of the raw hour (target: at most 25%), backfill hours per pass, the exact measurement commands (`go test ./internal/blackbox -bench BenchmarkRollupFold -benchmem -run '^$'`; on a host: `unravis-blackbox status` own CPU, heap and private bytes before and after one hour roll), and the rule that no wall-clock limit is enforced.
5. A test that reads the budget doc table and asserts its numbers equal the constants (`TestBL1009DocMatchesLimits`), so the two cannot drift.

## Proof

Codec round trips; tampering a byte fails the checksum; the doc table equals the constants.

## Depends on

P-01, P-02 (numbers), P-03 (types).

## Eval

1. `go test ./internal/blackbox -run 'TestBL1009Codec|TestBL1009Limits|TestBL1009DocMatchesLimits|TestBL1009Overflow' -count=1` exits 0.
2. `grep -c '^| ' docs/blackbox/FASTPATHS-FOOTPRINT.md` is at least 10.
3. `grep -c 'MaxRollupKeys\|MaxRollupInputBytes\|BackfillPerPass\|PredictedRawLimitBytes' docs/blackbox/FASTPATHS-FOOTPRINT.md` is at least 4.
4. `grep -ci 'TBD\|TODO\|SET-BY-P-04' docs/blackbox/FASTPATHS-FOOTPRINT.md internal/blackbox/rollup_limits.go` is 0.
5. `go test ./internal/blackbox -run TestBL1009LimitsBelowCaps -count=1` exits 0 (`PredictedRawLimitBytes` is at most 128 MiB).
6. `go test ./internal/blackbox -bench BenchmarkRollupFold -benchmem -run '^$' -benchtime=3x` exits 0 and prints `B/op`.
7. `git diff --name-only origin/develop...HEAD` lists only the five files above.
8. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: no: sizing constants and a note, no tool or screen changes.
- MCP: no: sizing constants and a note, no tool or screen changes.
- Code mode: no: sizing constants and a note, no tool or screen changes.
