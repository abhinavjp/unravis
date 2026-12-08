# P-11 The series route builds from per-minute summaries

Item folder: `.forge/bl-1009-fast-paths/` (spec.md, decisions.md, context.md). Wave W0 step 5. Risk high (hot path of the charts). Release: rc.84. Lane S: after BL-1008 P-04 is merged (and everything before it in lane S, SHARED-RULES R1), before BL-1012 P-02; rebase on develop first.

## Outcome

`POST /api/blackbox/{id}/series` takes `resolution`, reads per-minute bins through `blackbox.ReadMinutes` when asked (or in `auto` for long windows), builds the same lines (average, lowest, highest, first, last) and says what it used. The tree walk and key rules live only in `internal/blackbox` (REQ-020). A window up to 7 days is allowed with a minute resolution (REQ-030).

## Write scope

- `internal/server/blackbox_series.go`
- `internal/server/blackbox_series_rollup.go` (new: build lines from bins)
- `internal/server/blackbox_series_rollup_test.go` (new)
- `internal/server/blackbox_series_iislog.go` (only if the IIS log lines need bins; read `:1-173` first)

## Must not change

The answer when `resolution` is `raw` or absent on a window of 2 hours or less (byte-equal to today), `points` and `width` rules (`bbSeriesPointCount`), the binary M4 format (`blackbox_series_binary.go`), `bbMaxSpan` (7 days, `blackbox.go:179`), other files of `internal/server`.

## Changes

1. Body field `resolution` (REQ-010), parsed by `blackbox.ParseResolution` (P-08); answer fields `resolution`, `resolutionMinutes`, `rollup` (REQ-012); `start` and `end` widened to whole minutes (REQ-011).
2. `auto`: roll-up when the window is longer than 2 hours or `PredictRawBytes` exceeds the limit (REQ-014); raw otherwise. In the roll-up path `processes` is empty and `rollup.processesNote` says "not in the per-minute summary" (D-6 A).
3. Replace the local `walk` and its helper tables (`bbSeriesSkip`, `bbNameFields`, `bbTCPStateNames`) with the `blackbox` fold (the copy of P-03 is removed here); the raw path calls the same fold for key names. IIS log lines keep their own caps (`blackbox_series_iislog.go`).
4. Bucket rule for the roll-up path: bucket width is a whole number of minutes, at least the recorder cadence and at least 1 minute; points still obey `points` and `width`.
5. Tests: `TestBL1009SeriesKeysMatchFold` (key set of the raw series equals the key set of the fold, REQ-002), `TestBL1009SeriesFromRollupEqualsRaw` (REQ-009), `TestBL1009SeriesAuto` (2 h edge), `TestBL1009SeriesProcessesNote`; the existing series tests stay unchanged and green.

## Proof

Equality test; existing series tests unchanged and green.

## Depends on

P-08. Lane S place: after BL-1008 P-04 and BL-1008 P-13 (the schema file), before BL-1012 P-02 (SHARED-RULES R1). Owner decisions D-2 and D-6 (see `decisions.md` `Status:`; if open, build the recommendation).

## Eval

1. `go test ./internal/server -run '^(TestBL1009SeriesKeysMatchFold|TestBL1009SeriesFromRollupEqualsRaw|TestBL1009SeriesAuto|TestBL1009SeriesProcessesNote)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 4 (all created here).
2. `go test ./internal/server -count=1` exits 0 (whole package: the existing series tests, `TestSeries*`, `TestBBSeries*`, `TestIISLogSeries*`, `TestIISQueueCounterSeries`, `TestBlackbox*`, are unchanged and pass).
3. `grep -c 'func (b \*bbBuckets) walk' internal/server/blackbox_series.go` is 0.
4. `grep -rn 'bbSeriesSkip\|bbNameFields\|bbTCPStateNames' internal/server --include=*.go | grep -v _test | wc -l` prints 0 (it is positive today: no second tree walk).
5. `go test ./internal/server -run '^TestBBRS3RoutesHaveParityEntry$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 1 (exists, `parity_routes_test.go:91`; the route list in `internal/server/testdata/parity-routes.txt` is unchanged).
6. `git diff --name-only $BASE..HEAD | grep -vxF -e internal/server/blackbox_series.go -e internal/server/blackbox_series_rollup.go -e internal/server/blackbox_series_rollup_test.go -e internal/server/blackbox_series_iislog.go | wc -l` prints 0 (`$BASE` is the commit the branch was cut from, written in the first commit message as `Base: <sha>`; SHARED-RULES R3).
7. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: `unravis blackbox series --resolution minute` (added by P-12).
- MCP: `blackbox_get_series` with `resolution` (P-12).
- Code mode: `unravis.blackbox_get_series` with `resolution` (P-12).
Parity eval: `TestBL1009SeriesMCPEqualsRoute` (P-12) calls this route's builder through the MCP tool and compares lines.
