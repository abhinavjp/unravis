# P-04 coverage-app-route: one read route the web app can call, running the shared code

> **Update 2026-12-08.** The owner answered BL-1005 D-1 A and D-2 A. The merge gate on D-1 and D-2 below is cleared and removed from the graph (`graph-edges.json`: node "OWNER BL-1005 D-1 and D-2" and its three edges are gone). This packet may merge as soon as its other conditions hold.

Item folder: `.forge/bl-1005-coverage-screen/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root. `$BASE` is the commit this packet branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).

Wave W0, step 4 (after P-02; parallel with P-03 and P-07, no shared path). MERGE GATE: D-1 and D-2 answered in `decisions.md` (`Status: answered`; coding may start before, built for the recommended options). Release rc.84. Risk: high (new route on the dashboard; read only but under the Blackbox read budget). Builder: Sonnet, high effort; security reviewer: a fresh Sonnet (read route, no secrets; "scoped bridge" means the limited path the MCP tools use to call the dashboard, `internal/mcp/blackbox.go`, which only allows the listed calls: this route is not added to it).

## Outcome
`POST /api/blackbox/{id}/coverage` returns exactly the data the MCP tool returns for one Blackbox (an `item` in the same shape), computed in the server from the same recording reads the series route does (24 hours and the last 10 minutes), through the P-01 package. The screen has an honest data source. The MCP and CLI keep reading through the bridge; a test proves the two agree.

## Write scope
- `internal/server/blackbox_coverage.go` (new)
- `internal/server/blackbox_coverage_test.go` (new)
- `internal/server/blackbox.go` (two small edits: the `bbRoute` entry next to `/series`, `:244`, and the `Facts` struct at `:263` gets `PulledThrough *time.Time` with json `pulledThrough,omitempty`, filled from `coverage.PulledThrough(dir)` for a folder Blackbox when the list is built, so the MCP bridge sees it, REQ-016; if the list is built without the folder path the builder fills it in the route only and says so in the PR)
- `docs/ui/entrypoints.json` (one `backendOnly` row for the route: `{"id":"BL-1005","missing":"the Coverage screen is not built yet","clickPath":"Home > More > Blackbox > (a Blackbox) > Coverage"}`; P-10 turns it into a `ui` row)
- `docs/ui/BACKEND-ONLY.md` (one line for the same gap; the test `TestBackendOnlyDocListsEveryGap` needs it; P-10 removes it)
- `internal/server/testdata/parity-routes.txt` (one row: `POST /api/blackbox/{id}/coverage` then tab `cli` then tab `blackbox.coverage`; SHARED-RULES R4: the packet that adds the route adds the row)
- `internal/clicore/cmdtree/blackbox_routes_parity_test.go` (one `blackboxRouteMap` row: `"POST /api/blackbox/{id}/coverage": "blackbox.coverage"`)
- `internal/mcp/blackbox_coverage_route_test.go` (new: the agreement test; the in-package tests of `internal/mcp` already import `internal/server`)

## Must not change
The series route and its answer, the recorder, `bbRequest` allow-list in `internal/mcp/blackbox.go` (the bridge keeps its two series calls; no new op), the rate limits, any write route.

## Changes
1. Handler: validate the id exactly as `bbSeries` does (`internal/server/blackbox_series.go:408`), read the 24 h window and the 10 min tail through the same in-process helpers (`readSamples` and `readSQLSamples`, methods of `blackboxHub` in `internal/server/blackbox.go:1916` and `:1966`, and `buildBBSeriesWith` in `internal/server/blackbox_series.go:482`), turn each answer into the small neutral input of the P-01 package (type times per group, first and last, bucket seconds, gaps, truncated), and return the item. SQL verdict and retention for the item come from `coverage.SQLVerdict` and `coverage.Retention` (P-01b) fed with the same facts the list holds (This PC: recorder sql-status, `internal/server/blackbox_sqlstatus.go`; remote: the four status-page fields, so `not-reported`).
2. Build rows only through `coverage.Detail` (P-01). The server adapter turns its series answer (`bbSeriesAnswer`) into `coverage.DetailInput`; it must not copy any rule from `internal/mcp`. A test fails if the server file contains the 5 minute constant or a second type map (Eval 8).
3. Count the call on the existing Blackbox read counter and refuse a window above 24 hours (the route takes no window: it always reads the last 24 h and 10 min).
4. Refusal text for an unknown id is the same fixed sentence the series route gives.
5. Saved copy and clock (REQ-016, REQ-017): the route sets `copy` and `clockAhead` through the same P-01 functions as the other doors; the one small file read (`pull-record.json`) is the only file read besides the two series reads (REQ-014).
6. Entry rows for the route (see Write scope): the entrypoints row, the BACKEND-ONLY line and the parity-routes row are added here so the three consistency tests stay green; the screen packets replace them.

## Proof
Run the evals. Live: with the app running, `POST` the route for `web` and compare `dataTypes` with `unravis blackbox coverage --host web -o json` (owner PC).

## Depends on
- P-01, P-01b (shared SQL verdict and retention), P-02 (the agreement test needs the MCP side done; P-02 decodes the `pulledThrough` fact this packet fills).
- Append-only files (SHARED-RULES R1b, not lanes): `internal/server/testdata/parity-routes.txt`, `docs/ui/entrypoints.json` and `docs/ui/BACKEND-ONLY.md` each get one added line from this packet. It waits for no other packet for them, rebases on develop and keeps both sides on a conflict, then re-runs Eval 6. It claims no place in any order and no packet waits for it because of these files.
- Lane K files (`matrix.go`, `matrix_test.go`, `drift_test.go`, `sources_import.go`): this packet writes none, so it has no lane K place.
- P-08 depends on this packet.

## Eval
1. The route tests exist and pass: `go test ./internal/server -run '^(TestBL1005CoverageRoute|TestBL1005CoverageRouteReadsTwoWindowsOnly|TestBL1005CoverageRouteUnknownIDAndBadMethod|TestBL1005CoverageRouteHoldsNoSecret|TestBL1005CoverageRouteNoRuleCopies|TestBL1005CoverageRouteSavedCopy|TestBL1005CoverageRouteClockAhead)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 7, and `grep -c '^func TestBL1005' internal/server/blackbox_coverage_test.go` prints 7.
2. `go test ./internal/mcp -run '^TestBL1005CoverageRouteAgreesWithMCP$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 1: one recording fixture, the route answer and `blackbox_get_coverage` answer have equal `dataTypes` (type, recorded, first, last, gaps, status, stale, behindHostSeconds), equal `sql`, equal `retention`, equal `copy` and `clockAhead`, after dropping `recordId` (it holds the read time).
3. `TestBL1005CoverageRouteReadsTwoWindowsOnly`: a counting reader sees exactly 2 series reads per call, and at most one file read (`pull-record.json`).
4. `TestBL1005CoverageRouteUnknownIDAndBadMethod`: unknown id gives the series route's fixed error; GET gives 405.
5. `TestBL1005CoverageRouteHoldsNoSecret`: a planted password, path and event text in the fixture never appear in the body.
6. `go test ./internal/clicore/cmdtree -run '^(TestBlackboxRoutesAreAllClassified|TestBlackboxRouteMapNamesRealRowsOrGaps|TestBlackboxRouteCheckFailsForAnUnmappedRoute)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 3 (the route is mapped; tests at `blackbox_routes_parity_test.go:312,323,376`), and `go test ./internal/server -run 'TestBBRS3RoutesHaveParityEntry|TestCheckParityMutants|TestEntrypointsCoverEverything|TestBackendOnlyDocListsEveryGap' -count=1` exits 0.
7. `grep -c '/api/blackbox/{id}/coverage' docs/ui/entrypoints.json internal/server/blackbox.go internal/clicore/cmdtree/blackbox_routes_parity_test.go internal/server/testdata/parity-routes.txt` prints at least 1 for each of the four files.
8. `TestBL1005CoverageRouteNoRuleCopies`: it reads `internal/server/blackbox_coverage.go` and fails when it holds `300 *`, `5 * time.Minute` or `"iisLog"`.
9. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.
10. Only the write scope changed: `git diff --name-only $BASE..HEAD | grep -vxF -e internal/server/blackbox_coverage.go -e internal/server/blackbox_coverage_test.go -e internal/server/blackbox.go -e docs/ui/entrypoints.json -e docs/ui/BACKEND-ONLY.md -e internal/server/testdata/parity-routes.txt -e internal/clicore/cmdtree/blackbox_routes_parity_test.go -e internal/mcp/blackbox_coverage_route_test.go | wc -l` prints 0.

## Parity
- CLI: `unravis blackbox coverage --host web` (exists; same data, Eval 2).
- MCP: `blackbox_get_coverage` (exists).
- Code mode: `unravis.blackbox_get_coverage` (exists).
The route is the web door of the same data; Eval 2 proves it.
