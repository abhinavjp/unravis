# P-08 Read roll-ups with raw fallback, predicted size, honest labels and one resolution parser

Item folder: `.forge/bl-1009-fast-paths/` (spec.md, decisions.md, context.md). Wave W0 step 4. Risk medium. Release: rc.84.

## Outcome

One function in `internal/blackbox` that every reader calls: read the minute bins of a window, hour by hour, from the roll-up where it is good and from raw where it is missing or unreadable, never both for one hour, with the same admission slots and caps as `ReadSamples`, and a report that says how each hour was read. It also predicts the raw bytes of a window from the manifest, and it holds the one parser of the `resolution` value with its plain refusal sentence, so the four doors cannot disagree (REQ-010, REQ-035).

## Write scope

- `internal/blackbox/rollup_read.go`
- `internal/blackbox/rollup_read_test.go`
- `internal/blackbox/rollup_resolution.go`
- `internal/blackbox/rollup_resolution_test.go`

## Must not change

`internal/blackbox/reader.go` (call its helpers, do not edit them), the roll-up format (P-04), the writer (P-05).

## Changes

1. `ReadMinutes(ctx, src, m, from, to, opt)` returns minute bins per figure for a window widened to whole minutes (REQ-011) and a report: hours from roll-up, hours from raw, hours with neither, unreadable roll-ups, `Capped`, `Limited` (same meaning as `ReadReport`, `reader.go:887-899`).
2. Per hour: roll-up present and checksum good: use it. Absent or bad: fold the raw hour with P-03's fold (REQ-013, REQ-018). The open hour is always raw.
3. Admission: `acquireSlot(ctx, readAdmit)` as `ReadSamples` does; same file and byte budgets; no time limit.
4. `PredictRawBytes(m, from, to)`: sum of manifest file sizes that overlap the window and have no good roll-up (REQ-014). `PredictedRawLimitBytes` from P-04.
5. Resolution merge to N minutes (P-03 merge) as an option.
6. `ParseResolution(text) (Resolution, error)` in `rollup_resolution.go`: accepts `raw`, `auto`, `minute` (as 1) and whole numbers 1 to 60 (text or integer); refuses everything else (`0`, `61`, `5m`, `1.5`, empty, `"; rm -rf"`) with the one sentence "resolution: raw, auto, or 1 to 60 minutes". The CLI, MCP, Code mode and Salt doors call it (P-09, P-10, P-12); none writes its own check except the Python module, which mirrors the same accepted set.
7. Tests: `TestBL1009RollupEqualsRaw` (3 hours, gaps, restart, reset: count, lowest, highest, average equal raw), `TestBL1009MixedHours`, `TestBL1009TornRollup`, `TestBL1009PredictRaw`, `TestBL1009MinuteWindow` (10:00:20 to 10:59:40 widens to 10:00:00 to 11:00:00), `TestBL1009ReadNoDoubleCount`, `TestBL1009ResolutionParse` (every accepted and refused value), `TestBL1009RefusalSentences` (each refused value yields a sentence holding the accepted range).

## Proof

The equality test is the proof of REQ-009.

## Depends on

P-03, P-04, P-05 (file name). No merge lane.

## Eval

1. `go test ./internal/blackbox -run '^(TestBL1009RollupEqualsRaw|TestBL1009MixedHours|TestBL1009TornRollup|TestBL1009PredictRaw|TestBL1009MinuteWindow|TestBL1009ReadNoDoubleCount|TestBL1009ResolutionParse|TestBL1009RefusalSentences)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 8 (all created here).
2. `grep -c 'acquireSlot' internal/blackbox/rollup_read.go` is at least 1.
3. `grep -c 'time\.After\|context.WithTimeout\|WithDeadline' internal/blackbox/rollup_read.go` is 0.
4. `go test ./internal/blackbox -count=1` exits 0 (whole package: the existing reader tests, `TestFolder*` and others in `reader_test.go`, still pass).
5. `git diff --name-only $BASE..HEAD | grep -vxF -e internal/blackbox/rollup_read.go -e internal/blackbox/rollup_read_test.go -e internal/blackbox/rollup_resolution.go -e internal/blackbox/rollup_resolution_test.go | wc -l` prints 0 (`$BASE` is the commit the branch was cut from, written in the first commit message as `Base: <sha>`; SHARED-RULES R3).
6. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: no: shared reader code, the doors follow in P-09 to P-12.
- MCP: no: shared reader code, the doors follow in P-09 to P-12.
- Code mode: no: shared reader code, the doors follow in P-09 to P-12.
Parity eval: `TestBL1009ResolutionParse` is the one parser that P-09, P-10 and P-12 call; their door tests name it.
