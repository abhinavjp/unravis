# P-03 dashboard-read-route

> **HELD 2026-12-08 (owner answered BL-1007 D-1 B).** This packet was written for the A design (a prepared command, no switch in the window). It is superseded by the B plan (P-10 to P-20) and is NOT built. It stays here for reference: P-10 decides what carries over, and P-13 and P-16 carry over the read helper, the read route and the web library. It has no place in the dependency graph.

Item folder: `.forge/bl-1007-ai-readable-mark/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root, except lines starting `powershell`.

Wave W1, after P-02 and after BL-1006 P-02 (both edit `internal/clicap/matrix.go` and `matrix_test.go`). It does not wait for BL-1006 P-04: its `entrypoints.json` and `parity-routes.txt` edits are added lines (SHARED-RULES R1b). Release: rc.85. Risk **high**. **Touches the Keeper** (the dashboard asks it for the list) and shows a security policy. Flagged for P-07.

## Outcome

`GET /api/keeper/ai-readable` answers the saved MongoDB connections joined with the keeper's marks, with only allow-listed fields, scrubbed labels, a clear `available` flag and a state, and fails closed. It has no write method. The matrix cell `sources.aireadable.list` opens to the window (`Gui` allow); the `mark` and `unmark` cells do not change.

## Write scope

- `internal/server/ai_readable.go` (new: the handler, the join, the state, the allow-list)
- `internal/server/ai_readable_test.go` (new)
- `internal/server/routes.go` (one route line; the route is `/api/keeper/ai-readable`, not under `/api/sources/`, because of the prefix route and reserved-name trap at `routes.go:207-221`)
- `internal/server/routes_test.go` (one line in the route table; `TestRouteTableCoversEveryRoute` at `:220`)
- `internal/server/testdata/parity-routes.txt` (one added row: `GET /api/keeper/ai-readable cli sources.aireadable.list`; append-only, SHARED-RULES R1b)
- `internal/clicap/matrix.go`, `internal/clicap/matrix_test.go` (the `list` row only: `{a,a,d,d,d}`; golden `matrix_test.go:296-298` keeps `mark` and `unmark` at `{d,a,d,d,d}`)
- `docs/ui/entrypoints.json` (one added line, append-only, SHARED-RULES R1b: `"GET /api/keeper/ai-readable": {"cli":"sources ai-readable list"}`; `TestEntrypointsCoverEverything`, `internal/server/entrypoints_test.go:170`, fails for a route with no entry; P-05 adds the `ui` click path to the same line)

## Must not change

`internal/clicore/cmdtree/sources_aireadable_test.go`; the `mark` and `unmark` matrix cells; the keeper; the CLI `list` output; `internal/server/keeper.go` beyond a read of `h.keeper`.

## Changes

1. The handler answers GET only. Any other method answers 405 with an `Allow: GET` header. It is behind the dashboard session token like every route.
2. With `h.keeper == nil` (per-user layout) answer `{available:false, state:"no-keeper", rows:[]}` (REQ-003). A keeper that is stopped, untrusted or whose policy cannot be read answers `available:false` with state `keeper-stopped` or `unreadable`, and no row says allowed.
3. Otherwise call `h.keeper.Client.OpsMarks` (P-02; the dashboard never names `OpOpsMark*`). Join with the saved MongoDB connections by id into rows of state `not-allowed`, `allowed`, `stale` (mark exists, `Current` false) or `orphan` (mark exists, connection gone). Add `limit:64`, `markedCount`, `generation`.
4. The allow-list: id, scrubbed label, `state`, database, collection, reads (only the eight known names, others dropped), `markedAt`, `generation`. No address, user, auth source, TLS flag or fingerprint. Labels use the same cleaning as the CLI list (`aiReadableMerge` path at `sources_aireadable.go:268-345`) and the answer sets `untrusted:["label"]`.
5. One keeper call per request, no cache that outlives the request, no timer, no goroutine. A second request inside 5 seconds answers `429` with the header `Retry-After: 5` and the fixed body `{"error":"wait","retryAfter":5}`; the route never replays an earlier answer, so a stale "allowed" cannot be shown (REQ-014). The last-request time is one value under a mutex in `ai_readable.go`; the clock is a package variable `aiReadableNow = time.Now` that the test replaces, so no test sleeps. The reason it is not cached: an administrator may have just changed the setting, and the screen must show the keeper's answer or an honest wait.
6. The matrix: change only the `sources.aireadable.list` Gui cell, with the comment text updated to say the window shows the list and has no toggle; the golden updates by that one row.
7. The handler never logs a label, a database or a collection (log the state and the count only).
8. Doors for the read, written down: the matrix row `sources.aireadable.list` keeps `MCP`, `Sandbox` and `Auto` at Deny (the labels are text a person typed, and the AI agent already learns its limits from the `ops_live` refusal), so MCP and Code mode have no twin of this route. The PR `## Parity` section says so in the read reason below.

## Proof

The Go tests below, the route table test, the parity row test and the matrix golden.

## Depends on

P-02 (the method); prototype approval (the contract file `docs/prototypes/contracts/bl-1007-ai-readable.md` exists). Lane place (SHARED-RULES R1, lane K): `internal/clicap/matrix.go` and `matrix_test.go` go BL-1006 P-02, then this packet, then BL-1010 P-14 and P-22; it starts when BL-1006 P-02 is merged to develop and rebases first. `internal/server/testdata/parity-routes.txt` and `docs/ui/entrypoints.json` (the `cli` line it adds) are append-only (R1b): it rebases on develop, keeps both sides on a conflict and waits for nobody. This packet is backend: it does not wait for BL-1006 P-04 (a screen) or for any other screen packet. Before this item's P-05, which adds the `ui` click path to the same line.

## Eval

1. `go test ./internal/server -run '^(TestAIReadableRouteJoinsMarksAndSavedConnections|TestAIReadableRouteFailsClosed|TestAIReadableRouteStates|TestAIReadableRouteHasNoWriteMethod|TestAIReadableRouteScrubsLabels|TestAIReadableRouteFieldsMatchTheListSchema|TestAIReadableRouteRateLimitAnswers429)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 7 (all seven are created here).
2. `go test ./internal/server -run '^(TestRouteTableCoversEveryRoute|TestBBRS3RoutesHaveParityEntry|TestEntrypointsCoverEverything)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 3 (all three exist).
3. `go test ./internal/clicap -count=1` exits 0 (`TestMatrixIsTheSpecTable` with the `list` row `{a,a,d,d,d}` and `mark`, `unmark` unchanged), and `go test ./internal/capabilities -count=1` exits 0.
4. `go test ./internal/clicore/cmdtree -run '^(TestOnlyTheCommandAndTheKeeperNameThePolicyWrites|TestAIReadableIsNotAnMCPToolAndTheHelpSaysWhy)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 2.
5. `grep -rn "OpOpsMark\|OpOpsUnmark\|\"ops.mark\"\|\"ops.unmark\"" internal/server` prints nothing.
6. `git diff --name-only $BASE..HEAD -- internal/clicore/cmdtree/sources_aireadable_test.go` prints nothing, and `git diff --name-only $BASE..HEAD | grep -vxF -e internal/server/ai_readable.go -e internal/server/ai_readable_test.go -e internal/server/routes.go -e internal/server/routes_test.go -e internal/server/testdata/parity-routes.txt -e internal/clicap/matrix.go -e internal/clicap/matrix_test.go -e docs/ui/entrypoints.json | wc -l` prints 0 (`$BASE` = the `Base: <sha>` line of this packet's first commit, SHARED-RULES R3; a rebase on develop does not change it).
7. `grep -c "time.NewTicker\|go func" internal/server/ai_readable.go` prints 0, and `grep -c '"GET /api/keeper/ai-readable"' docs/ui/entrypoints.json` prints 1.
8. `LIVE: on the owner's PC` with the app running and the key keeper up, the route body seen in the browser's network tab shows the same ids and states as `unravis sources ai-readable list -o json` (read only; checked in P-08 step 2).

## Parity

- CLI: `unravis sources ai-readable list` (exists; the route's fields are a subset of its schema, eval 1).
- MCP: `no: the mark grants an AI access, so the AI it grants must not be able to set it.` For the read route itself: `no: the list shows labels a person typed and the AI agent already learns what it may read from the ops_live refusal.`
- Code mode: `no: the mark grants an AI access, so the AI it grants must not be able to set it.` For the read route itself: `no: the list shows labels a person typed and the AI agent already learns what it may read from the ops_live refusal.`
- Eval: item 1 (`TestAIReadableRouteFieldsMatchTheListSchema` proves the doors agree on the fields; `TestAIReadableRouteHasNoWriteMethod` proves the window door cannot write) and item 3 (the matrix still denies MCP and Sandbox).
