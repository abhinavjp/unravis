# P-01 Series answer: every recorded key and the flags

Item folder: `.forge/bl-1002-iis-log-chart/` (context.md, decisions.md, spec.md, plan.md).

Wave W0 step 1 (can start now). Release rc.84. Risk medium (touches the shared series answer and its size). One builder, one sitting.

## Outcome
The series answer for group `iisLog` carries all 19 numbers per site (REQ-001), the six flags as per-site lines (REQ-003), keeps the old 11 keys as they were (REQ-002), and cannot exceed the response limit (REQ-005). Nothing is recorded differently; this reads what is already in the samples.

## Write scope
- `internal/server/blackbox_series_iislog.go`
- `internal/server/blackbox_series_iislog_test.go`
- `internal/server/testdata/series-iislog-keys.json` (new, the shared key list; P-03 and P-07 read it, P-04 adds three group keys, nobody else writes it)
- `docs/mcp/contract-fragments/BL-1002-P-01.md` (new, plain text: what changed and why; SHARED-RULES R2)

## Must not change
- `internal/blackbox/*` (the recorder and the sample types); `internal/server/blackbox_series.go` (shared, other groups); the names, units, labels and relative order of the existing 11 keys; the `lineOf`/`fullSample` test helpers.
- `internal/mcp/contract.go` and `docs/mcp/CHANGELOG.md` (BL-1009 P-17 owns the contract number, SHARED-RULES R2).

## Changes
1. Add the 8 missing numbers to `bbIISLogFields` (`status2xx`, `status3xx`, `status500`, `status502`, `status503`, `status504`, `p50Ms`, `timed`) with plain labels. Order: the existing 9 keys up to `p99Ms` (requests, status5xx, p95Ms, maxMs, over1s, over5s, status4xx, over30s, p99Ms), then the 8 new ones, then `skipped`, `behindBytes`. Label rules (REQ-013, REQ-015): plain words, percentile lines say "at most", no raw key as a label.
2. Add six flag lines per site: `flagReset`, `flagRollover`, `flagNoTimeTaken`, `flagLayoutUnverified`, `flagBehind`, `flagUnreadable`. A point (value 1) is added in the bucket of every sample whose row carried the flag (the recorder words `reset`, `rollover`, `noTimeTaken`, `layoutUnverified`, `behind`, `unreadable`, constants `IISLogFlag*` at `internal/blackbox/iislog.go:74-79`); no point otherwise. The label says what a point means and that absence means "did not happen". Created only when seen in the window. Flag lines come after all number lines.
3. Raise the group's key cap to 32 x 25 + 2 and add the budget rule of REQ-005: if the estimated bytes of the group's lines exceed 8 MiB, keep every key for the first 8 sites and cut the rest lowest-priority first, set `truncated`. Record the measured sizes in the test comment.
4. Write the fixture `series-iislog-keys.json` as `{"siteKeys":[19 suffixes in order],"flagKeys":[6],"groupKeys":["coverSec","omitted"],"firstNineExisting":[...]}`. (`readCapped` stays out of the answer, see REQ-004.)
5. Tests (names fixed here so the evals can count them): `TestIISLogSeriesFullKeyList` (the 19 keys of one site equal the fixture), `TestIISLogSeriesFlagLines` (a flag line exists only when flagged, value 1), `TestIISLogSeriesWorstCaseSize` (32 sites, 600 points, JSON and M4 binary form return 200 and stay under 16 MiB). Update the existing `TestIISLogSeriesKeysLabelsUnitsAndOrder` to the 19-key order (the 11 old keys keep their relative order); `TestIISLogSeriesCannotCrowdOutOtherGroups` and `TestIISLogSeriesAdversarialRows` stay as they are.
6. Fragment `docs/mcp/contract-fragments/BL-1002-P-01.md`: "blackbox_get_series group iisLog now answers 19 numbers per site and six flag lines; additive, no new argument."

## Proof
Unit and server tests only. Live proof is P-05 and P-11.

## Depends on
Nothing. Lane S (SHARED-RULES R1): place 1 in the lane order; BL-1002 P-03, BL-1002 P-04 and BL-1003 P-02 follow it and rebase on develop after it merges. Successor: BL-1009 P-17 folds this packet's contract fragment and merges after this packet (SHARED-RULES R2).

## Eval
1. `go test ./internal/server -run 'TestIISLogSeriesFullKeyList|TestIISLogSeriesFlagLines|TestIISLogSeriesWorstCaseSize' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 3 (the three tests created here).
2. `go test ./internal/server -run 'TestIISLogSeriesKeysLabelsUnitsAndOrder|TestIISLogSeriesCannotCrowdOutOtherGroups|TestIISLogSeriesAdversarialRows' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 3 (existing, `blackbox_series_iislog_test.go:19,113,158`).
3. `node -e "const k=require('./internal/server/testdata/series-iislog-keys.json');process.exit(k.siteKeys.length===19&&k.flagKeys.length===6&&k.groupKeys.length===2?0:1)"` exits 0.
4. `go test ./internal/server -run 'TestSeries|TestIISQueueCounterSeries|TestBlackboxSeries' -count=1` exits 0 (other groups unchanged; these are existing tests in `blackbox_series_test.go` and `blackbox_series_binary_test.go`).
5. `gofmt -l internal/server` prints nothing; `go vet ./internal/server` exits 0.
6. `grep -c "status504" internal/server/blackbox_series_iislog.go` is at least 1 (it is 0 before this packet).
7. `git diff --name-only $BASE..HEAD` lists only paths from `## Write scope` (`$BASE` is the commit the builder branched from, written as `Base: <sha>` in the first commit message; SHARED-RULES R3).
8. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity
- CLI: `unravis blackbox series --group iisLog`
- MCP: `blackbox_get_series` (groups `["iisLog"]`)
- Code mode: `unravis.blackbox_get_series`
Eval: Evals 1 and 2 call `buildBBSeries`, the one function every door reads. The door-equals-screen test is `go test ./internal/mcp -run TestBBIISLogKeysThroughTheTool -count=1` (created by P-03, the next packet in lane D).
