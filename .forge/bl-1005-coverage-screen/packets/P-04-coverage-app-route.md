# P-04 coverage-app-route: one read route the web app can call, running the shared code

Wave W0, step 4 (after P-02; parallel with P-03 and P-07, no shared path). MERGE GATE: D-1 and D-2 answered. Release rc.84. Risk: high (new route on the dashboard; read only but under the Blackbox read budget). Builder: Sonnet, high effort; security reviewer: a fresh Sonnet (read route, no secrets, scoped-bridge parity).

## Outcome
`POST /api/blackbox/{id}/coverage` returns exactly the data the MCP tool returns for one Blackbox (an `item` in the same shape), computed in the server from the same recording reads the series route does (24 hours and the last 10 minutes), through the P-01 package. The screen has an honest data source. The MCP and CLI keep reading through the bridge; a test proves the two agree.

## Write scope
- `internal/server/blackbox_coverage.go` (new)
- `internal/server/blackbox_coverage_test.go` (new)
- `internal/server/blackbox.go` (ONE line: the `bbRoute` entry next to `/series`, `:244`)
- `docs/ui/entrypoints.json` (one row for the route; the UI entry text is added in P-10)
- `internal/clicore/cmdtree/blackbox_routes_parity_test.go` (one `blackboxRouteMap` row: `"POST /api/blackbox/{id}/coverage": "blackbox.coverage"`)
- `internal/mcp/blackbox_coverage_route_test.go` (new: the agreement test; the in-package tests of `internal/mcp` already import `internal/server`)

## Must not change
The series route and its answer, the recorder, `bbRequest` allow-list in `internal/mcp/blackbox.go` (the bridge keeps its two series calls; no new op), the rate limits, any write route.

## Changes
1. Handler: validate the id exactly as `bbSeries` does (`internal/server/blackbox_series.go:408`), read the 24 h window and the 10 min tail through the same in-process helpers (`readSamples`, `readSQLSamples`, `buildBBSeriesWith`), turn each answer into the small neutral input of the P-01 package (type times per group, first and last, bucket seconds, gaps, truncated), and return the item. SQL verdict and retention for the item come from `coverage.SQLVerdict` and `coverage.Retention` (P-01b) fed with the same facts the list holds (This PC: recorder sql-status, `internal/server/blackbox_sqlstatus.go`; remote: the four status-page fields, so `not-reported`).
2. Build rows only through `coverage.Detail` (P-01). The server adapter turns its series answer (`bbSeriesAnswer`) into `coverage.DetailInput`; it must not copy any rule from `internal/mcp`. A test fails if the server file contains the 5 minute constant or a second type map (Eval 8b).
3. Count the call on the existing Blackbox read counter and refuse a window above 24 hours (the route takes no window: it always reads the last 24 h and 10 min).
4. Refusal text for an unknown id is the same fixed sentence the series route gives.

## Proof
Run the evals. Live: with the app running, `POST` the route for `web` and compare `dataTypes` with `unravis blackbox coverage --host web -o json` (owner PC).

## Depends on
P-01, P-01b (shared SQL verdict and retention), P-02 (the agreement test needs the MCP side done).

## Eval
1. `go test ./internal/server -run TestBL1005CoverageRoute -count=1` exits 0.
2. `go test ./internal/mcp -run TestBL1005CoverageRouteAgreesWithMCP -count=1` passes: one recording fixture, the route answer and `blackbox_get_coverage` answer have equal `dataTypes` (type, recorded, first, last, gaps, status, stale, behindHostSeconds), equal `sql` and equal `retention`, after dropping `recordId` (it holds the read time).
3. `go test ./internal/server -run TestBL1005CoverageRouteReadsTwoWindowsOnly -count=1` passes: a counting reader sees exactly 2 series reads per call.
4. `go test ./internal/server -run TestBL1005CoverageRouteUnknownIDAndBadMethod -count=1` passes: unknown id gives the series route's fixed error; GET gives 405.
5. `go test ./internal/server -run TestBL1005CoverageRouteHoldsNoSecret -count=1` passes: a planted password, path and event text in the fixture never appear in the body.
6. `go test ./internal/clicore/cmdtree -run "TestBlackboxRoutesAreAllClassified|TestBlackboxRouteMapNamesRealRowsOrGaps|TestBlackboxRouteCheckFailsForAnUnmappedRoute" -count=1` exits 0 (the route is mapped; tests at `blackbox_routes_parity_test.go:312,323,376`).
7. `grep -c "/api/blackbox/{id}/coverage" docs/ui/entrypoints.json internal/server/blackbox.go internal/clicore/cmdtree/blackbox_routes_parity_test.go` prints at least 1 for each file.
8b. `go test ./internal/server -run TestBL1005CoverageRouteNoRuleCopies -count=1` passes: it reads `internal/server/blackbox_coverage.go` and fails when it holds `300 *`, `5 * time.Minute` or `"iisLog"`.
8. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity
- CLI: `unravis blackbox coverage [--id ID | --host NAME]` (exists; same data, Eval 2).
- MCP: `blackbox_get_coverage` (exists).
- Code mode: `unravis.blackbox_get_coverage` (exists).
The route is the web door of the same data; Eval 2 proves it.
