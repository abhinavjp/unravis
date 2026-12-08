# P-03 dashboard-read-route

Wave W1, after P-02 and after BL-1006 P-02 (both edit `internal/clicap/matrix.go` and `matrix_test.go`). Risk **high**. **Touches the Keeper** (the dashboard asks it for the list) and shows a security policy. Flagged for P-07.

## Outcome

`GET /api/keeper/ai-readable` answers the saved MongoDB connections joined with the keeper's marks, with only allow-listed fields, scrubbed labels, a clear `available` flag and a state, and fails closed. It has no write method. The matrix cell `sources.aireadable.list` opens to the window (`Gui` allow); the `mark` and `unmark` cells do not change.

## Write scope

- `internal/server/ai_readable.go` (new: the handler, the join, the state, the allow-list)
- `internal/server/ai_readable_test.go` (new)
- `internal/server/routes.go` (one route line; the route is `/api/keeper/ai-readable`, not under `/api/sources/`, because of the prefix route and reserved-name trap at `routes.go:207-221`)
- `internal/server/routes_test.go` (one line in the route table; `TestRouteTableCoversEveryRoute` at `:220`)
- `internal/server/testdata/parity-routes.txt` (one row: `GET /api/keeper/ai-readable cli sources.aireadable.list`)
- `internal/clicap/matrix.go`, `internal/clicap/matrix_test.go` (the `list` row only: `{a,a,d,d,d}`; golden `matrix_test.go:296-298` keeps `mark` and `unmark` at `{d,a,d,d,d}`)

## Must not change

`internal/clicore/cmdtree/sources_aireadable_test.go`; the `mark` and `unmark` matrix cells; the keeper; the CLI `list` output; `internal/server/keeper.go` beyond a read of `h.keeper`.

## Changes

1. The handler answers GET only. Any other method answers 405 with an `Allow: GET` header. It is behind the dashboard session token like every route.
2. With `h.keeper == nil` (per-user layout) answer `{available:false, state:"no-keeper", rows:[]}` (REQ-003). A keeper that is stopped, untrusted or whose policy cannot be read answers `available:false` with state `keeper-stopped` or `unreadable`, and no row says allowed.
3. Otherwise call `h.keeper.Client.OpsMarks` (P-02; the dashboard never names `OpOpsMark*`). Join with the saved MongoDB connections by id into rows of state `not-allowed`, `allowed`, `stale` (mark exists, `Current` false) or `orphan` (mark exists, connection gone). Add `limit:64`, `markedCount`, `generation`.
4. The allow-list: id, scrubbed label, `state`, database, collection, reads (only the eight known names, others dropped), `markedAt`, `generation`. No address, user, auth source, TLS flag or fingerprint. Labels use the same cleaning as the CLI list (`aiReadableMerge` path at `sources_aireadable.go:268-345`) and the answer sets `untrusted:["label"]`.
5. One keeper call per request, no cache that outlives the request, no timer. A second call inside 5 seconds from the same token answers the same body without a second keeper call, or 429; the test says which (REQ-014).
6. The matrix: change only the `sources.aireadable.list` Gui cell, with the comment text updated to say the window shows the list and has no toggle; the golden updates by that one row.
7. The handler never logs a label, a database or a collection (log the state and the count only).

## Proof

The Go tests below, the route table test, the parity row test and the matrix golden.

## Depends on

P-02 (the method); BL-1006 P-02 (matrix files, merge order); prototype approval.

## Eval

1. `go test ./internal/server -run "TestAIReadableRouteJoinsMarksAndSavedConnections|TestAIReadableRouteFailsClosed|TestAIReadableRouteStates|TestAIReadableRouteHasNoWriteMethod|TestAIReadableRouteScrubsLabels|TestAIReadableRouteFieldsMatchTheListSchema" -count=1` exits 0.
2. `go test ./internal/server -run "TestRouteTableCoversEveryRoute|TestBBRS3RoutesHaveParityEntry" -count=1` exits 0.
3. `go test ./internal/clicap -count=1` exits 0 (`TestMatrixIsTheSpecTable` with the `list` row `{a,a,d,d,d}` and `mark`, `unmark` unchanged).
4. `go test ./internal/clicore/cmdtree -run "TestOnlyTheCommandAndTheKeeperNameThePolicyWrites|TestAIReadableIsNotAnMCPToolAndTheHelpSaysWhy" -count=1` exits 0.
5. `grep -rn "OpOpsMark\|OpOpsUnmark\|\"ops.mark\"\|\"ops.unmark\"" internal/server` prints nothing.
6. `git diff --name-only origin/develop -- internal/clicore/cmdtree/sources_aireadable_test.go` prints nothing.
7. `grep -c "time.NewTicker\|go func" internal/server/ai_readable.go` prints 0.
8. `LIVE: on the owner's PC` with the app running and the key keeper up, the route body seen in the browser's network tab shows the same ids and states as `unravis sources ai-readable list -o json` (read only; checked in P-08 step 2).

## Parity

- CLI: `unravis sources ai-readable list` (exists; the route's fields are a subset of its schema, eval 1).
- MCP: `no: the mark grants an AI access, so the AI it grants must not be able to set it.`
- Code mode: `no: the mark grants an AI access, so the AI it grants must not be able to set it.`
- Eval: item 1 (`TestAIReadableRouteFieldsMatchTheListSchema` proves the doors agree on the fields; `TestAIReadableRouteHasNoWriteMethod` proves the window door cannot write) and item 3 (the matrix still denies MCP and Sandbox).
