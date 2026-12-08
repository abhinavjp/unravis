# P-13 The owner's in-process door for pull (and the call function keep-current uses)

> **Update 2026-12-08 (owner chose BL-1007 D-1 B).** Wherever this file says BL-1007 P-03, read BL-1007 P-13 then BL-1007 P-15 (the old P-03 is held); BL-1007 P-05 is now BL-1007 P-17 (lane U); BL-1007 P-07 is now BL-1007 P-19 (the Opus code review). The lane order is in `docs/research/rc-agent-grooming/SHARED-RULES.md` R1.

> **DEFERRED LAST (owner order, 8 Dec 2026). Release label: later. This note overrides the Release and Wave fields below.** The owner's main flow is: the RC agent reaches the Salt master, the master reaches the minion, and the minion reaches that server's own Unravis. There is no common (central) Unravis for now. This packet belongs to the central flow (one PC Unravis copying Blackbox files from many servers, its saved-computer screens, the pull scheduler or keep-up-to-date), so it is NOT built in rc.84 or rc.85 and nothing in rc.84 or rc.85 waits for it. The rest of this packet is unchanged and is built only when the owner re-opens the central flow. Owner answers already given: D-2 (any server can be selected, no restriction; still no remote write without his typed message) and D-8 A (low priority and a short pause for scheduled copies only, after the security review approves the command).

Item folder: `.forge/bl-1010-central-pull/` (spec.md, decisions.md, context.md). Wave: W1 step 2. Risk: high (widens an allow-list that reaches a write route; Opus review P-20). Release: rc.85. Covers REQ-050, REQ-052, REQ-053 (pull half).

## Outcome

The owner side of the CLI (the process that runs the dashboard) gets two operations, `servers.pull` and `servers.pullStatus`, and the one in-process call function `InternalCall` that all owner operations use. `InternalCall` reaches exactly four route shapes on the dashboard handler in the same process, sets the actor to `cli`, and is denied to MCP, Code mode, automation and the sandbox. The operation `servers.keepCurrent` is added on the same function by P-22. Nothing is reachable through the MCP bridge. The matrix rows and the CLI verbs come with P-14, so this packet's tests call the new code directly and never go through the gate.

## Write scope

- `internal/clisrv/servers_write.go` (new)
- `internal/clisrv/servers_write_test.go` (new)
- `internal/clisrv/sources_import.go` (only the allow-list check of `NewInternalPOST`; generalise to a method and path table)
- `internal/clisrv/sources_import_test.go` (extend `TestInternalPOSTAllowlist`)
- `internal/clisrv/handler.go` (only the `case` lines for `servers.pull` and `servers.pullStatus` and the deadline note)
- `cmd/audit-explorer/climode.go` (pass the new call function next to `InternalPost`)

## Must not change

- Any file outside `## Write scope`.
- The sealed secret path: no secret, key or password may enter a new answer, log line, audit line or error (REQ-070).
- Any remote write: this packet only reads servers (REQ-072).
- The `sources.import` behavior and its one path (`/api/sources/import-list`): its tests must pass unchanged.
- `serversTools` (`handler.go:54-58`): the three read ops keep running MCP tool code; the new ops do NOT go through `Backend.Call`.
- The capability matrix, `matrix_test.go`, `parity-routes.txt` and `drift_test.go` (P-14 adds the rows with the verbs, because a Human-Allow row with no command fails `TestParityMatrixCoversTheCommandTree`, `internal/clicore/cmdtree/parity_test.go:704`).

## Changes

1. `InternalCall func(ctx, method, path string, body []byte) (status int, resp []byte, err error)`. Allowed exactly: `POST /api/servers/srv-<24 hex>/pulls`, `PUT /api/servers/srv-<24 hex>/keep-current`, `GET /api/servers/srv-<24 hex>/pulls/job-<16 hex>`, and the old `POST /api/sources/import-list`. Any other method, path, extra segment, query, `..`, encoded slash or id shape is refused before the handler runs.
2. The request context carries `audit.WithActor(ctx, audit.ActorCLI)` (P-06) so the route writes `actor` `cli`; a client header is never read for it. This is the one mechanism for every owner operation; BL-1006 P-02 uses it too (ADV-21).
3. `servers.pull` takes `{id, kind, dir, machine?, sinceHours?, fresh?, apply}`. `apply` false answers with the plan only (it calls nothing that writes). `apply` true posts the pull and returns `{jobId, state}` at once. It never waits for the job and sets no deadline beyond the op's own short one.
4. `servers.pullStatus` takes `{id, job}` and returns the job view with the same field allow-list as the MCP `servers_list` decode (no paths, no server-supplied text other than file names already capped).
5. Errors use fixed text; a response body is never copied into an error (as `importFailure`).
6. The functions are exported from `servers_write.go` (`RunServersWrite(ctx, call InternalCall, op string, args json.RawMessage)`), so the tests call them without the matrix gate.

## Proof

- Real data path: tests run the real dashboard handler with a fake `ServersService` (as `sources_import_test.go` does) for the pull route, and a stub handler for the keep-current shape (the real route is P-09). Live: P-21 step 3.

## Depends on

P-06 (actor helpers) and BL-1006 P-02 merged to develop. Lane K (SHARED-RULES R1, row `sources_import.go`): BL-1006 P-02 -> this packet; this packet edits `internal/clisrv/sources_import.go` (the allow-list check of `NewInternalPOST`), so it rebases on develop after BL-1006 P-02. It does not touch the matrix, `matrix_test.go`, `drift_test.go` or `parity-routes.txt` (P-14 does, after BL-1007 P-03). Successors: P-14 and P-22 (they call `RunServersWrite` through the verbs); nothing waits for this packet for a shared file.

## Eval

1. Scope check: `git diff --name-only $BASE..HEAD | grep -vxF -f <(sed -n '/^## Write scope/,/^## Must not/s/^- `\([^`]*\)`.*/\1/p' .forge/bl-1010-central-pull/packets/P-13-*.md) | wc -l` prints 0 (`$BASE` = the `Base: <sha>` of the first commit, SHARED-RULES R3).
2. `go test ./internal/clisrv -run 'TestInternalCallAllowlist|TestPullDryRunCallsNothing|TestPullApplyWritesAuditActorCLI|TestNoActorHeaderHonoured|TestPullStatusFieldAllowList|TestKeepCurrentShapeReachesAStubRoute' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 6 (created here; they call `RunServersWrite` directly, not the gate; `TestInternalCallAllowlist` has at least 12 refused shapes (wrong method, `..`, `%2f`, query string, uppercase id, 25-hex id, extra segment, `/api/servers`, `/api/servers/{id}` DELETE, `.../secret`, `.../pulls/job-x/files/a`, `/api/blackbox`) and the 4 allowed shapes; `TestPullDryRunCallsNothing` has a fake that records zero writes).
3. `go test ./internal/clisrv -run 'TestInternalPOSTAllowlist|TestSourcesImport' -count=1` passes unchanged (these exist: `grep -c 'func TestInternalPOSTAllowlist\|func TestSourcesImport' internal/clisrv/sources_import_test.go` prints at least 6).
4. `grep -rn 'Backend.Call' internal/clisrv/servers_write.go | wc -l` prints 0 (the writes never use the MCP tool path).
5. `go test ./internal/clicap ./internal/clicore/cmdtree -count=1` passes (the matrix and the command tree are untouched).
6. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.
7. `bash tools/ci/prepush.sh` ends with the line `ready to push` (exit 0).

## Parity

- CLI: the owner op behind `unravis servers pull` (verb and matrix row in P-14) and `unravis servers keep-current` (P-22).
- MCP: `later: BL-955`, reason: a pull copies files and needs the BL-956 security decision.
- Code mode: `later: BL-955`, same reason.
- Eval: eval 4 proves no MCP path; eval 2 `TestPullApplyWritesAuditActorCLI` proves the route answer is what the CLI will print (P-14 eval 1 completes it).
