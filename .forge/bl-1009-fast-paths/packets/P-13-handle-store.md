# P-13 "Still running" handle on the series route

Wave W0-g. Risk high. Release: rc.84 if P-01 to P-12 are done in time, else rc.85 (see `plan.md`, cut line).

## Outcome

A series call whose predicted raw read is too big (REQ-014) returns HTTP 202 and a status object with a handle, starts the read in the background at normal reader priority, and the same route returns the full answer when the call is repeated with the handle. No time trigger, no repeat of the read by itself.

## Write scope

- `internal/server/blackbox_handle.go` (new)
- `internal/server/blackbox_handle_test.go` (new)
- `internal/server/blackbox_series.go` (the decision point, `:408-447`)

## Must not change

The route list (`internal/server/testdata/parity-routes.txt`: same route, a new body field), the MCP result slot (`internal/mcp/bridge.go`), BL-388's future store (this one is small and named so it can be replaced), the series answer shape when no handle is used.

## Changes

1. In-memory store: at most 8 handles, kept 10 minutes (constant shared in name with `resultTTL`, `internal/mcp/bridge.go:23`; UNVERIFIED how to share it without an import cycle: server cannot import mcp; use two constants and a test that they are equal), dropped at shutdown, keyed by a random id, bound to the same Blackbox id and the same request body hash. Another request body with a handle is refused.
2. Status object (REQ-015): `status` in `running|ready|failed|expired`, `handle`, `retryAfterSeconds`, `keepsForSeconds`, `progress {hoursRead, hoursTotal}` (from the manifest; hours read counted by the reader callback). On `ready`, the call with `resultId` returns the normal answer plus `status: "ready"`. On `failed`, the plain reason from the read error; the read is not repeated.
3. One background read at a time per Blackbox id; a second request for a different window while one runs gets the existing handle of the running read only if the body is equal, else a plain "another long read is running, ask again in a moment" (never a queue that grows).
4. Context: the background read is not tied to the HTTP request but is cancelled when the dashboard shuts down. No deadline.
5. Tests: `TestBL1009HandleLifecycle`, `TestBL1009NoTimeTrigger` (fake clock), `TestBL1009HandleBody` (wrong body refused), `TestBL1009HandleLimit` (9th refused with a plain message), `TestBL1009HandleFailedNotRetried`, `TestBL1009HandleShutdown`.

## Proof

`go test -race ./internal/server -run TestBL1009Handle -count=1`.

## Depends on

P-11 (shared file `blackbox_series.go`, the predicted size).

## Eval

1. `go test ./internal/server -run 'TestBL1009Handle|TestBL1009NoTimeTrigger' -count=1` exits 0.
2. `go test -race ./internal/server -run 'TestBL1009Handle' -count=1` exits 0.
3. `grep -c 'time\.After\|WithTimeout\|WithDeadline' internal/server/blackbox_handle.go` is 0.
4. `grep -c 'running\|ready\|failed\|expired' internal/server/blackbox_handle.go` is at least 4.
5. `go test ./internal/server -run 'TestBlackboxSeries|TestBL1009Series' -count=1` exits 0.
6. `git diff --name-only origin/develop...HEAD` lists only the three files above.
7. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.
8. `LIVE:` this PC, a 7-day series with `resolution raw` on a recorder with more than the limit returns 202 and later the answer (checked in P-19).

## Parity

- CLI: `unravis blackbox series --result-id ID` (added by P-14).
- MCP: `blackbox_get_series` with `resultId` (P-14).
- Code mode: `unravis.blackbox_get_series` with `resultId` (P-14).
- `ops_blackbox`: no: a one-shot child process that exits cannot hold a handle; it answers partial and points to `resolution` minute (decision D-3).
Parity eval: P-14's `TestBL1009HandleDoorsEqual` calls the route builder from the MCP tool and the CLI and compares the status object.
