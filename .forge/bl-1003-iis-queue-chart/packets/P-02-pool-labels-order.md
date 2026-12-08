# P-02 Pool labels, order and the key list in the series answer

Wave W0a (can start now; assumes the recommended D-2 A and D-3 A wording, which a later edit can change). Release rc.84. Risk medium (changes the order of `http` lines for every reader). Owns `internal/server/blackbox_series.go` for BL-1003.

## Outcome
Every per-pool `http` line carries a plain label naming the pool and the counter (REQ-001), lines come in field order across pools (REQ-002), the oldest-age label says "no value while nothing is waiting" (REQ-004), no pool label says "Integrated" (REQ-005), and odd pool names stay one pool (REQ-006). The three machine-wide labels and their order stay.

## Write scope
- `internal/server/blackbox_series.go`
- `internal/server/blackbox_series_http_test.go` (new)
- `internal/server/testdata/series-http-keys.json` (new, the shared key list)

## Must not change
- `internal/server/blackbox_series_iislog.go` (BL-1002); the three machine-total labels; key names; `internal/blackbox/*`; units (P-03 owns `bbSeriesUnit`).

## Changes
1. A label function for keys `http.<pool>.<field>`: split on the first dot after `http.` and the last dot (pool names may contain dots), build "<plain name> (<Perfmon name>), pool <pool>". Plain names: size "Requests waiting in the queue (CurrentQueueSize)", oldest "Oldest waiting request (MaxQueueItemAge); no value while nothing is waiting", turned away "Requests turned away (RejectedRequests)", arriving "New requests arriving (ArrivalRate)". The size label ends "0 means nothing was waiting."
2. Sort: the three totals first (as now), then size of all pools, oldest of all pools, rejected, arrival, pools in name order.
3. Fixture `series-http-keys.json`: `{"totals":[3 keys],"fieldOrder":["currentQueueSize","maxQueueItemAge","rejectedRequests","arrivalRate"],"pools":["DefaultAppPool","OrdersPool","api.example.com pool (blue)#2"],"labels":{key:label...}}`.
4. Tests: labels of 12 lines; order; no "Integrated" in a pool label; the existing `TestIISQueueCounterSeries` and `TestSeriesUnitsSkipsAndPartialCover` pass; with 12 pools and the 40-line cap model (the server returns all, the cut is the tool's) the first 15 lines are 3 totals and 12 sizes.

## Proof
Unit tests. Live: P-01 then P-10.

## Depends on
Nothing.

## Eval
1. `go test ./internal/server -run 'TestHTTPPoolSeries' -count=1` passes.
2. `go test ./internal/server -run 'TestIISQueueCounterSeries|TestSeriesUnitsSkipsAndPartialCover|TestBlackboxSeries' -count=1` passes.
3. `node -e "const k=require('./internal/server/testdata/series-http-keys.json');process.exit(k.totals.length===3&&k.pools.length===3&&Object.keys(k.labels).length===12?0:1)"` exits 0.
4. `grep -c "Integrated" internal/server/blackbox_series_http_test.go` is at least 1 (the negative assertion) and `grep -n "Integrated" internal/server/blackbox_series.go | wc -l` prints 1 (only the ASP.NET application queue label).
5. `gofmt -l internal/server` prints nothing; `go vet ./internal/server` exits 0.
6. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity
- CLI: `unravis blackbox series --group http`
- MCP: `blackbox_get_series` (group `http`)
- Code mode: `unravis.blackbox_get_series`
Eval: the fixture is read by `go test ./internal/mcp -run TestBBHTTPPoolLinesThroughTheTool -count=1` (P-04).
