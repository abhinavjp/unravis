# P-02 Pool labels, order and the key list in the series answer

Item folder: `.forge/bl-1003-iis-queue-chart/` (context.md, decisions.md, spec.md, plan.md).

Wave W0 step 1 for this item (can be written now, merges in lane order after BL-1002 P-04; assumes the recommended D-2 A and D-3 A wording, which a later edit can change). Release rc.84. Risk medium (changes the order of `http` lines for every reader). Owns `internal/server/blackbox_series.go` for BL-1003.

## Outcome
Every per-pool `http` line carries a plain label naming the pool and the counter (REQ-001), lines come in field order across pools (REQ-002), the oldest-age label says "no value while nothing is waiting" (REQ-004), no pool label says "Integrated" (REQ-005), odd pool names stay one pool (REQ-006) and no two labels are equal (REQ-020). The three machine-wide labels and their order stay. The BACKLOG text of BL-1003 stops tying the Integrated-mode note to the pool queue (D-2).

## Write scope
- `internal/server/blackbox_series.go`
- `internal/server/blackbox_series_http_test.go` (new)
- `internal/server/testdata/series-http-keys.json` (new, the shared key list)
- `docs/BACKLOG.md` (the BL-1003 line only: the wording of the Integrated-mode note, no tick)
- `docs/mcp/contract-fragments/BL-1003-P-02.md` (new; SHARED-RULES R2)

## Must not change
- `internal/server/blackbox_series_iislog.go` (BL-1002); the three machine-total labels; key names; `internal/blackbox/*`; units (P-03 owns `bbSeriesUnit`); every BACKLOG line except the BL-1003 item; `internal/mcp/contract.go` and `docs/mcp/CHANGELOG.md` (SHARED-RULES R2).

## Changes
1. A label function for keys `http.<pool>.<field>`: split on the first dot after `http.` and the last dot (pool names may contain dots), build "<plain name> (<Perfmon name>), pool <pool>". Plain names: size "Requests waiting in the queue (CurrentQueueSize)", oldest "Oldest waiting request (MaxQueueItemAge); no value while nothing is waiting", turned away "Requests turned away (RejectedRequests)", arriving "New requests arriving (ArrivalRate)". The size label ends "0 means nothing was waiting." The pool name shown is the recorded name with control characters removed. If two pools have names that are equal ignoring case and surrounding spaces after that cleaning, the later one (in name order) gets " (2)", " (3)" after the pool name, so no two labels in the answer are equal (REQ-020); the keys are not changed.
2. Sort: the three totals first (as now), then size of all pools, oldest of all pools, rejected, arrival, pools in name order. The change is in the `sort.Slice` comparator at `internal/server/blackbox_series.go:610-625`, which today sorts pool-major.
3. Fixture `series-http-keys.json`: `{"totals":[3 keys],"fieldOrder":["currentQueueSize","maxQueueItemAge","rejectedRequests","arrivalRate"],"pools":["DefaultAppPool","OrdersPool","api.example.com pool (blue)#2"],"labels":{key:label...}}`.
4. Tests created here (names fixed so the evals can count them): `TestHTTPPoolSeriesLabels` (labels of 12 lines are plain, no label equals its key, the size label ends "0 means nothing was waiting."), `TestHTTPPoolSeriesOrder` (field order; with 12 pools and the 40-line cap model the first 15 lines are 3 totals and 12 sizes; the server returns all lines, the cut is the tool's), `TestHTTPPoolSeriesOddNames` (a dotted name with spaces, parentheses and `#2`, "api.example.com pool (blue)#2", stays one pool in four keys), `TestPoolLabelsAreUnique` (pools "Orders" and "orders " get distinct labels). Existing tests that must still pass: `TestIISQueueCounterSeries` (`blackbox_series_test.go:16`) and `TestSeriesUnitsSkipsAndPartialCover` (`:203`).
5. BACKLOG: in the BL-1003 line replace "the note that 0 is normal in Integrated mode" with "the note that 0 is normal in Integrated mode sits on the ASP.NET application queue line only (Microsoft Learn, 9 May 2020), not on the per-pool group". Nothing else in the file changes.
6. Fragment `docs/mcp/contract-fragments/BL-1003-P-02.md`: "group http: per-pool lines now carry plain labels and come in field order across pools; key names unchanged; additive."

## Proof
Unit tests. Live: P-01 then P-10.

## Depends on
No packet of this item. Cross-item, lane S (SHARED-RULES R1): BL-1002 P-01, then BL-1002 P-04 (or P-03 if P-04 is dropped), then this packet, then BL-1003 P-03, then BL-1004 P-01; the builder may write it at once but merges it in that order; it rebases on develop after BL-1002 P-04 (or P-03) has merged. Lane D: none. Successor: BL-1009 P-17 folds this packet's contract fragment and merges after this packet (SHARED-RULES R2).

## Eval
1. `go test ./internal/server -run 'TestHTTPPoolSeriesLabels|TestHTTPPoolSeriesOrder|TestHTTPPoolSeriesOddNames|TestPoolLabelsAreUnique' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 4 (created here).
2. `go test ./internal/server -run 'TestIISQueueCounterSeries|TestSeriesUnitsSkipsAndPartialCover' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 2 (existing), and `go test ./internal/server -run 'TestSeries|TestBlackboxSeries' -count=1` exits 0.
3. `node -e "const k=require('./internal/server/testdata/series-http-keys.json');process.exit(k.totals.length===3&&k.pools.length===3&&Object.keys(k.labels).length===12?0:1)"` exits 0.
4. `grep -c "Integrated" internal/server/blackbox_series_http_test.go` is at least 1 (the negative assertion; the file is new) and `grep -n "Integrated" internal/server/blackbox_series.go | wc -l` prints 1 (only the ASP.NET application queue label, line 36 today).
5. `grep -n '\*\*BL-1003\*\*' docs/BACKLOG.md | grep -c "ASP.NET application queue line only"` prints 1 (it prints 0 before this packet), and `grep -n '\*\*BL-1003\*\*' docs/BACKLOG.md | grep -c "series name, the note that 0 is normal in Integrated mode"` prints 0.
6. `gofmt -l internal/server` prints nothing; `go vet ./internal/server` exits 0.
7. `git diff --name-only $BASE..HEAD` lists only paths from `## Write scope` (`$BASE` is the commit the builder branched from, written as `Base: <sha>` in the first commit message; SHARED-RULES R3).
8. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity
- CLI: `unravis blackbox series --group http`
- MCP: `blackbox_get_series` (group `http`)
- Code mode: `unravis.blackbox_get_series`
Eval: the fixture is read by `go test ./internal/mcp -run TestBBHTTPPoolLinesThroughTheTool -count=1` (P-04, the door-equals-answer test); Eval 1 calls `buildBBSeries`, the one function every door reads.
