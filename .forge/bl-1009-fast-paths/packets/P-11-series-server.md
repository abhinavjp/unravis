# P-11 The series route builds from per-minute summaries

Wave W0-e. Risk high (hot path of the charts). Release: rc.84.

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

1. Body field `resolution` (REQ-010); answer fields `resolution`, `resolutionMinutes`, `rollup` (REQ-012); `start` and `end` widened to whole minutes (REQ-011).
2. `auto`: roll-up when the window is longer than 2 hours or `PredictRawBytes` exceeds the limit (REQ-014); raw otherwise. In the roll-up path `processes` is empty and `rollup.processesNote` says "not in the per-minute summary" (D-6 A).
3. Replace the local `walk` and helpers with the `blackbox` fold (copy from P-03 removed here); the raw path calls the same fold for key names. IIS log lines keep their own caps (`blackbox_series_iislog.go`).
4. Bucket rule for the roll-up path: bucket width is a whole number of minutes, at least the recorder cadence and at least 1 minute; points still obey `points` and `width`.
5. Tests: `TestBL1009SeriesKeysMatchFold` (key set of the raw series equals the key set of the fold, REQ-002), `TestBL1009SeriesFromRollupEqualsRaw` (REQ-009), `TestBL1009SeriesAuto` (2 h edge), `TestBL1009SeriesProcessesNote`, plus all existing `TestBlackboxSeries*`.

## Proof

Equality test; existing series tests unchanged and green.

## Depends on

P-08.

## Eval

1. `go test ./internal/server -run 'TestBL1009Series' -count=1` exits 0.
2. `go test ./internal/server -run 'TestBlackboxSeries' -count=1` exits 0 (existing tests; list with `grep -h '^func Test' internal/server/blackbox_series_test.go | head -3` and use the real prefix).
3. `grep -c 'func (b \*bbBuckets) walk' internal/server/blackbox_series.go` is 0.
4. `grep -rn 'func.*[Ff]old' internal/server --include=*.go | grep -v _test | wc -l` is 0 (no second fold).
5. `go test ./internal/server -run 'TestRoutesParity|TestParityRoutes' -count=1` exits 0 (the route list is unchanged: `internal/server/testdata/parity-routes.txt`; UNVERIFIED test name, run `grep -n '^func Test' internal/server/parity_routes_test.go`).
6. `git diff --name-only origin/develop...HEAD` lists only files from the write scope.
7. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: `unravis blackbox series --resolution minute` (added by P-12).
- MCP: `blackbox_get_series` with `resolution` (P-12).
- Code mode: `unravis.blackbox_get_series` with `resolution` (P-12).
Parity eval: `TestBL1009SeriesMCPEqualsRoute` (P-12) calls this route's builder through the MCP tool and compares lines.
