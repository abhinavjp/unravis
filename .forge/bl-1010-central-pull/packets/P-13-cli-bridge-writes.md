# P-13 The owner's in-process door for pull and keep-current

Wave: W1.4. Risk: high (widens an allow-list that reaches a write route; Opus review P-20). Release: rc.85. Covers REQ-050 to REQ-053.

## Outcome

The owner side of the CLI (the process that runs the dashboard) gets three operations, `servers.pull`, `servers.keepCurrent` and `servers.pullStatus`, that call exactly three route shapes on the dashboard handler in the same process, set the actor to `cli`, and are denied to MCP, Code mode, automation and the sandbox. Nothing is reachable through the MCP bridge.

## Write scope

- `internal/clisrv/servers_write.go` (new)
- `internal/clisrv/servers_write_test.go` (new)
- `internal/clisrv/sources_import.go` (only the allow-list check of `NewInternalPOST`; generalise to a method and path table)
- `internal/clisrv/sources_import_test.go` (extend `TestInternalPOSTAllowlist`)
- `internal/clisrv/handler.go` (only three `case` lines and the deadline note)
- `cmd/audit-explorer/climode.go` (pass the new call function next to `InternalPost`)

## Must not change

- Any file outside `## Write scope`.
- The sealed secret path: no secret, key or password may enter a new answer, log line, audit line or error (REQ-070).
- Any remote write: this packet only reads servers (REQ-072).
- The `sources.import` behavior and its one path (`/api/sources/import-list`): its tests must pass unchanged.
- `serversTools` (`handler.go:54-58`): the three read ops keep running MCP tool code; the new ops do NOT go through `Backend.Call`.
- The capability matrix (P-14 adds the rows).

## Changes

1. `InternalCall func(ctx, method, path string, body []byte) (status int, resp []byte, err error)`. Allowed exactly: `POST /api/servers/srv-<24 hex>/pulls`, `PUT /api/servers/srv-<24 hex>/keep-current`, `GET /api/servers/srv-<24 hex>/pulls/job-<16 hex>`, and the old `POST /api/sources/import-list`. Any other method, path, extra segment, query, `..`, encoded slash or id shape is refused before the handler runs.
2. The request context carries `audit.WithActor(ctx, audit.ActorCLI)` so the route writes `actor` `cli`; a client header is never read (P-06).
3. `servers.pull` takes `{id, kind, dir, machine?, sinceHours?, fresh?, apply}`. `apply` false answers with the plan only (it calls nothing that writes). `apply` true posts the pull and returns `{jobId, state}` at once. It never waits for the job and sets no deadline beyond the op's own short one.
4. `servers.keepCurrent` takes `{id, machine, kind, dir, on, intervalMinutes?, windowDays?, capBytes?, rateBytesPerSec?, apply}`; `apply` false answers with the change it would make.
5. `servers.pullStatus` takes `{id, job}` and returns the job view with the same field allow-list as the MCP `servers_list` decode (no paths, no server-supplied text other than file names already capped).
6. Errors use fixed text; a response body is never copied into an error (as `importFailure`).

## Proof

- Real data path: tests run the real dashboard handler with a fake `ServersService` (as `sources_import_test.go` does). Live: P-21 step 3.

## Depends on

P-06 (actor helpers), P-09 (the keep-current route).

## Eval

1. `go test ./internal/clisrv -run 'TestInternalCallAllowlist' -count=1` passes with at least 12 refused shapes (wrong method, `..`, `%2f`, query string, uppercase id, 25-hex id, extra segment, `/api/servers`, `/api/servers/{id}` DELETE, `.../secret`, `.../pulls/job-x/files/a`, `/api/blackbox`) and the 4 allowed shapes.
2. `go test ./internal/clisrv -run 'TestServersWrite' -count=1` passes: `TestPullDryRunCallsNothing` (the fake records zero writes), `TestPullApplyWritesAuditActorCLI`, `TestKeepCurrentApplyWritesAuditActorCLI`, `TestNoActorHeaderHonoured`.
3. `go test ./internal/clisrv -run 'TestInternalPOSTAllowlist|TestSourcesImport' -count=1` passes unchanged.
4. `grep -rn 'Backend.Call' internal/clisrv/servers_write.go | wc -l` is 0 (the writes never use the MCP tool path).
5. `go test ./internal/clicap -count=1` passes after P-14 adds the rows; until then this packet's matrix is not touched.
6. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0
7. `bash tools/ci/prepush.sh` ends with the line `ready to push` (exit 0)

## Parity

- CLI: the owner op behind `unravis servers pull` and `unravis servers keep-current` (verbs in P-14).
- MCP: `later: BL-955`, reason: a pull copies files and needs the BL-956 security decision.
- Code mode: `later: BL-955`, same reason.
- Eval: eval 4 proves no MCP path; eval 2 proves the route answer is what the CLI prints.
