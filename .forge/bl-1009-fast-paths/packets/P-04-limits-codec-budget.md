# P-04 Sizing: file encoding, limits and the footprint budget

Item folder: `.forge/bl-1009-fast-paths/` (spec.md, decisions.md, context.md). Wave W0 step 2. Risk medium. Release: rc.84. The sizing packet: every packet that holds a size number depends on this one.

## Outcome

From the numbers of P-01 and P-02, this packet chooses how a roll-up file is stored (text or binary, with or without first and last), sets the limits as named constants, and writes the footprint budget with the measurement commands and the number of raw days kept before and after. If the numbers show a roll-up cannot stay under the disk target (one quarter of the raw hour, decision D-1), the packet says so in the budget doc and stops; the owner decides again.

## Write scope

- `internal/blackbox/rollup_codec.go` (encode, decode, checksum, version)
- `internal/blackbox/rollup_codec_test.go` (also holds `BenchmarkRollupFold`)
- `internal/blackbox/rollup_limits.go` (constants)
- `internal/blackbox/rollup_limits_test.go`
- `docs/blackbox/FASTPATHS-FOOTPRINT.md` (new)

## Must not change

`internal/blackbox/rollup.go` and `rollup_fold.go` (P-03), any recorder code, `docs/blackbox/LOAD-NOT-DURATION.md`.

## Changes

1. Read `docs/blackbox/FASTPATHS-TIMINGS-LOCAL.md` and `FASTPATHS-TIMINGS-UK01.md`. Compute: figures per sample, raw bytes per hour, roll-up bytes per hour for each candidate encoding (JSON lines, packed float64, packed float32 with a key dictionary written once per file). Put the table in the budget doc.
2. Codec: one file per hour, a version byte, a key dictionary, minute rows, a checksum, an `overflow` flag (set when a recording has more than `MaxRollupKeys` figures, REQ-006) and a count of left-out figures. A reader that finds a short file, a wrong version or a bad checksum returns a typed error (used by REQ-018). No text other than figure keys.
3. Constants, each with a comment naming this packet and the measurement: `MaxRollupKeys`, `MaxRollupInputBytes`, `BackfillPerPass`, `PredictedRawLimitBytes`. The last must not exceed the existing caps (128 MiB per read, `internal/blackbox/reader.go:88`; 256 MiB for `ops`, `internal/ops/caps.go:14`).
4. Budget doc (pattern: `docs/blackbox/IIS-QUEUE-COUNTERS-FOOTPRINT.md` "Budget" table): CPU of one hour's build (proposal to confirm: at most 300 ms on a 400-figure hour at below-normal priority), peak extra heap (proposal: at most 16 MiB), extra disk per hour as a share of the raw hour (target: at most 25%), backfill hours per pass, the exact measurement commands (`go test ./internal/blackbox -bench BenchmarkRollupFold -benchmem -run '^$'`; on a host: `unravis-blackbox status` own CPU, heap and private bytes before and after one hour roll), and the rule that no wall-clock limit is enforced.
5. The doc also states "raw days kept before and after" for the default `keep.maxGB`, computed from the measured raw bytes per hour: the size rule removes roll-ups before raw hours (REQ-031), so the two numbers must be equal. The table row is named `raw days kept`.
6. A test that reads the budget doc table and asserts its numbers equal the constants (`TestBL1009DocMatchesLimits`), so the two cannot drift. Rows that name no constant (such as `raw days kept` and the backfill row P-07 adds later) are ignored by it.

## Proof

Codec round trips; tampering a byte fails the checksum; the doc table equals the constants.

## Depends on

P-01, P-02 (numbers), P-03 (types). No merge lane. Owner decision D-1 (`Status:` in `decisions.md`; if open, build the recommendation and say so in the pull request). The disk number this packet reports is decision D-1b: the owner approves it before P-05 to P-08 are merged; if D-1b is not answered, those packets stay built but unmerged.

## Eval

1. `go test ./internal/blackbox -run '^(TestBL1009CodecRoundTrip|TestBL1009CodecTamper|TestBL1009Limits|TestBL1009LimitsBelowCaps|TestBL1009DocMatchesLimits|TestBL1009Overflow)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 6 (all six created here).
2. `grep -c '^| ' docs/blackbox/FASTPATHS-FOOTPRINT.md` is at least 10.
3. `grep -c 'MaxRollupKeys\|MaxRollupInputBytes\|BackfillPerPass\|PredictedRawLimitBytes' docs/blackbox/FASTPATHS-FOOTPRINT.md` is at least 4.
4. `grep -ci 'TBD\|TODO\|SET-BY-P-04' docs/blackbox/FASTPATHS-FOOTPRINT.md internal/blackbox/rollup_limits.go` prints 0 for each file.
5. `grep -c 'raw days kept' docs/blackbox/FASTPATHS-FOOTPRINT.md` is at least 1.
6. `go test ./internal/blackbox -bench BenchmarkRollupFold -benchmem -run '^$' -benchtime=3x` exits 0 and prints `B/op`.
7. `git diff --name-only $BASE..HEAD | grep -vxF -e internal/blackbox/rollup_codec.go -e internal/blackbox/rollup_codec_test.go -e internal/blackbox/rollup_limits.go -e internal/blackbox/rollup_limits_test.go -e docs/blackbox/FASTPATHS-FOOTPRINT.md | wc -l` prints 0 (`$BASE` is the commit the branch was cut from, written in the first commit message as `Base: <sha>`; SHARED-RULES R3).
8. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: no: sizing constants and a note, no tool or screen changes.
- MCP: no: sizing constants and a note, no tool or screen changes.
- Code mode: no: sizing constants and a note, no tool or screen changes.
