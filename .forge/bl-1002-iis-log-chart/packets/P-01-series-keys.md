# P-01 Series answer: every recorded key and the flags

Wave W0a (can start now). Release rc.84. Risk medium (touches the shared series answer and its size). One builder, one sitting.

## Outcome
The series answer for group `iisLog` carries all 19 numbers per site (REQ-001), the six flags as per-site lines (REQ-003), keeps the old 11 keys as they were (REQ-002), and cannot exceed the response limit (REQ-005). Nothing is recorded differently; this reads what is already in the samples.

## Write scope
- `internal/server/blackbox_series_iislog.go`
- `internal/server/blackbox_series_iislog_test.go`
- `internal/server/testdata/series-iislog-keys.json` (new, the shared key list; P-03 and P-07 read it, never write it)

## Must not change
- `internal/blackbox/*` (the recorder and the sample types); `internal/server/blackbox_series.go` (shared, other groups); the names, units, labels and relative order of the existing 11 keys; the `lineOf`/`fullSample` test helpers.

## Changes
1. Add the 8 missing numbers to `bbIISLogFields` (`status2xx`, `status3xx`, `status500`, `status502`, `status503`, `status504`, `p50Ms`, `timed`) with plain labels. Order: the existing 9 keys up to `p99Ms`, then the 8 new ones, then `skipped`, `behindBytes`. Label wording follows REQ-013 and REQ-015 (percentiles "at most").
2. Add six flag lines per site: `flagReset`, `flagRollover`, `flagNoTimeTaken`, `flagLayoutUnverified`, `flagBehind`, `flagUnreadable`. A point (value 1) is added in the bucket of every sample whose row carried the flag; no point otherwise. The label says what a point means and that absence means "did not happen". Created only when seen in the window. Flag lines come after all number lines.
3. Raise the group's key cap to 32 x 25 + 2 and add the budget rule of REQ-005: if the estimated bytes of the group's lines exceed 8 MiB, keep every key for the first 8 sites and cut the rest lowest-priority first, set `truncated`. Record the measured sizes in the test comment.
4. Write the fixture `series-iislog-keys.json` as `{"siteKeys":[19 suffixes in order],"flagKeys":[6],"groupKeys":["coverSec","omitted"],"firstNineExisting":[...]}`.
5. Tests: full key list of one site against the fixture; flag lines (present only when flagged, value 1, absent otherwise); 32 sites with 600 points in JSON and in the M4 form returns 200 and under 16 MiB; other groups keep their lines; the old tests still pass.

## Proof
Unit and server tests only. Live proof is P-05 and P-11.

## Depends on
Nothing.

## Eval
1. `go test ./internal/server -run 'TestIISLogSeries' -count=1` passes.
2. `go test ./internal/server -run TestIISLogSeriesFullKeyList -count=1` passes (it reads `internal/server/testdata/series-iislog-keys.json`).
3. `node -e "const k=require('./internal/server/testdata/series-iislog-keys.json');process.exit(k.siteKeys.length===19&&k.flagKeys.length===6?0:1)"` exits 0.
4. `go test ./internal/server -run TestIISLogSeriesWorstCaseSize -count=1` passes (32 sites, 600 points, JSON and binary, status 200).
5. `go test ./internal/server -run TestBlackboxSeries -count=1` passes (other groups unchanged).
6. `gofmt -l internal/server` prints nothing; `go vet ./internal/server` exits 0.
7. `grep -c "status504" internal/server/blackbox_series_iislog.go` is at least 1.
8. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity
- CLI: `unravis blackbox series --group iisLog`
- MCP: `blackbox_get_series` (groups `["iisLog"]`)
- Code mode: `unravis.blackbox_get_series`
Eval: the same fixture is asserted through the MCP tool in P-03 (adjacent packet, same wave W0): `go test ./internal/mcp -run TestBBIISLogKeysThroughTheTool -count=1` (added by P-03).
