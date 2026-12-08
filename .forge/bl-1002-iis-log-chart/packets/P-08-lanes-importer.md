# P-08 Lane picker: IIS request log lanes from the case-store import

Item folder: `.forge/bl-1002-iis-log-chart/` (context.md, decisions.md, spec.md, plan.md).

Wave W1 step 1 (after approval). Release rc.85. Risk medium (touches the importer and the case export list). This packet owns `web/src/lib/tracing/bbLanes.ts` and `web/src/lib/copy/bbLanesCopy.ts` for BL-1002; BL-1003 P-07 edits them later (lane U). The lane picker reads the case store (`ops.case.series`), not the `/series` route.

## Outcome
The Investigation timeline's Choose lanes picker has a group "IIS request logs" with up to four lanes (requests, server errors 5xx, slowest 1 in 20, slow above 5 s) for a Blackbox imported into a case, each named like the chart.

## Write scope
- `internal/importer/bbsource/iislog.go` (new)
- `internal/importer/bbsource/groups.go` (one call)
- `internal/importer/bbsource/bbsource.go` (the "groups read so far" sentence only, line 59)
- `internal/importer/bbsource/iislog_test.go` (new)
- `internal/evidence/caseexport_enums.go` (add the new object name next to line 330)
- `web/src/lib/tracing/bbLanes.ts`
- `web/src/lib/copy/bbLanesCopy.ts`
- `web/tests/blackbox.lanes.iislog.test.cjs` (new)

## Must not change
- Existing lanes and ids (`hq`, `rej`, `wr`, `ping`, `aq`); the 10-lane limit; `internal/blackbox/*`; the HTTP queue import (`groups.go:165-192`).

## Changes
1. Importer: for each sample's `iisLog` rows emit events like the queue rows, object "Blackbox IIS Log", counters "Requests", "Server errors (5xx)", "95th percentile (ms)", "Slow over 5 s", instance = the site id, and no event for a row that counted nothing (a gap, never zero). Cap sites like the queue import (64).
2. `LaneGroupId` gets `iislog` (or the four lanes join `iis`: the prototype decides); four `lane(...)` rows with `counterSel('Blackbox IIS Log', ...)`; copy in `BBL_LANE_TEXT`; the lane `what` says "per reading", not "per second".
3. Update the fixed known-gap sentence and its test; add the object to the case-export list.

## Proof
Go and node tests with a recording that holds iisLog rows (P-02 builds the demo rows). Live: P-11 imports UK-01's recording into a case and opens the lane. Tests created here: `TestIISLogImportEmitsFourCounters` and `TestIISLogImportKeepsGaps` (a row with no counts gives no event).

## Depends on
Prototype BL-1011 approval (lane names and group; Eval 0 shows it). P-02. Lane U (SHARED-RULES R1): BL-1002 is first in the lane for `web/src/lib/tracing/bbLanes.ts` and `web/src/lib/copy/bbLanesCopy.ts`; BL-1003 P-07 waits for this packet to merge.

## Eval
0. Precondition, run before starting: `head -1 docs/prototypes/reviews/blackbox-charts-iislog-design-gate.md | grep -c '^Approved: [0-9]'` prints 1 (the owner approved the prototype in the BL-1011 round and the coordinator wrote the date). If it prints 0 the packet is not buildable yet: stop.
1. `go test ./internal/importer/bbsource -run 'TestIISLogImportEmitsFourCounters|TestIISLogImportKeepsGaps' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 2 (created here), and `go test ./internal/importer/bbsource -count=1` exits 0 (the existing tests of the package).
2. `go test ./internal/evidence -run 'TestCaseExport' -count=1` exits 0 (existing, for example `caseexport_servicestate_test.go:40`).
3. `cd web && node --test tests/blackbox.lanes.iislog.test.cjs tests/blackbox.lanes.test.cjs tests/blackbox.lanes.contract.test.cjs tests/blackbox.lanes.feed.test.cjs` exits 0.
4. `grep -c "Blackbox IIS Log" internal/importer/bbsource/iislog.go` is at least 1 and `grep -c "Blackbox IIS Log" web/src/lib/tracing/bbLanes.ts` is at least 4.
5. `grep -c "IIS request log" internal/importer/bbsource/bbsource.go` is at least 1 (gap sentence updated).
6. `cd web && npm run check` exits 0.
7. `git diff --name-only $BASE..HEAD` lists only paths from `## Write scope` (`$BASE` is the commit the builder branched from, written as `Base: <sha>` in the first commit message; SHARED-RULES R3).

## Parity
- CLI: `unravis ops case series <case> --from T --to T` (reads the imported lane numbers)
- MCP: no: case-store reads are owner-only in the capability matrix (`internal/clicap/matrix.go:107`, `ops.case.series` MCP NA)
- Code mode: no: same reason as MCP (matrix row `ops.case.series`)
Eval: the same figures stay readable through `blackbox_get_series` (P-03); Eval 1 includes `TestIISLogImportKeepsGaps`, which asserts a row with no counts gives no event.
