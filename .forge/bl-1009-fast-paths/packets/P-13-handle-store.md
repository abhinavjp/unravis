# P-13 "Still running" handle on the series route

Item folder: `.forge/bl-1009-fast-paths/` (spec.md, decisions.md, context.md). Wave W0 step 7. Risk high. Release: rc.84 (cut line: see `plan.md`). Lane S: after BL-1012 P-02 is merged, which is after P-11 (SHARED-RULES R1: the last packet of lane S); rebase on develop first.

## Outcome

A series call whose predicted raw read is too big (REQ-014) and that asks for a handle (`acceptHandle: true`, REQ-036) returns HTTP 202 and a status object with a handle, starts the read in the background at normal reader priority, and the same route returns the full answer when the call is repeated with the handle. One background read runs at a time; an identical request gets the same handle; a running read can be cancelled. No time trigger, no repeat of the read by itself. A caller that does not ask (the shipped charts) gets today's behaviour, so the web client never sees a status object where it expects lines.

## Write scope

- `internal/server/blackbox_handle.go` (new)
- `internal/server/blackbox_handle_test.go` (new)
- `internal/server/blackbox_series.go` (the decision point, `:408-447`)

## Must not change

The route list (`internal/server/testdata/parity-routes.txt`: same route, new body fields), the MCP result slot (`internal/mcp/bridge.go`), BL-388's future store (this one is small and named so it can be replaced), the series answer shape when no handle is used, the web client (`web/src/lib/blackbox.ts` is a lane U file for rc.85).

## Changes

1. In-memory store: at most 8 handles, kept 10 minutes (constant shared in name with `resultTTL`, `internal/mcp/bridge.go:23`; UNVERIFIED how to share it without an import cycle: server cannot import mcp; use two constants and a test that they are equal), dropped at shutdown, keyed by a random id, bound to the same Blackbox id and the same request body hash. Another request body with a handle is refused.
2. Status object (REQ-015): `status` in `running|ready|failed|expired|cancelled`, `handle`, `retryAfterSeconds`, `keepsForSeconds`, `queued`, `progress {hoursRead, hoursTotal}` (from the manifest; hours read counted by the reader callback). On `ready`, the call with `resultId` returns the normal answer plus `status: "ready"`. On `failed`, the plain reason from the read error; the read is not repeated.
3. Opt-in (REQ-036): the 202 path runs only when the body carries `acceptHandle: true`; without it the read is inline within the existing caps, exactly as today.
4. One background read at a time on the dashboard, not per Blackbox (REQ-032): an identical request (same Blackbox, same body hash) while its handle is `running` or `ready` returns that handle and starts no new read; a different request waits in order as `running` with `queued: true`, bounded by the 8-handle limit; the 9th gets a plain "Too many long reads are waiting. Ask again in a moment." Never an unbounded queue.
5. Cancel (REQ-033): body `cancel: true` with the handle stops a `running` or `queued` read, frees the slot, starts the next queued read and answers `cancelled`; any other status is answered as it is and changes nothing.
6. Context: the background read is not tied to the HTTP request but is cancelled by `cancel` and when the dashboard shuts down. No deadline.
7. Tests: `TestBL1009HandleLifecycle`, `TestBL1009NoTimeTrigger` (fake clock), `TestBL1009HandleBody` (wrong body refused), `TestBL1009HandleLimit` (9th refused with a plain message), `TestBL1009HandleFailedNotRetried`, `TestBL1009HandleShutdown`, `TestBL1009HandleOptIn` (a body without `acceptHandle` never gets 202, even over the limit), `TestBL1009SameRequestSameHandle`, `TestBL1009OneBackgroundRead` (a fake read counts concurrency, maximum 1), `TestBL1009HandleCancel` (the fake read sees its context cancelled; status `cancelled`).

## Proof

`go test -race ./internal/server -run 'TestBL1009' -count=1`.

## Depends on

P-11; BL-1012 P-02 (lane S: it edits `internal/server/blackbox_series.go` between P-11 and this packet). Owner decision D-3 (see `decisions.md` `Status:`; if open, build the recommendation and say so in the pull request).

## Eval

1. `go test ./internal/server -run '^(TestBL1009HandleLifecycle|TestBL1009NoTimeTrigger|TestBL1009HandleBody|TestBL1009HandleLimit|TestBL1009HandleFailedNotRetried|TestBL1009HandleShutdown|TestBL1009HandleOptIn|TestBL1009SameRequestSameHandle|TestBL1009OneBackgroundRead|TestBL1009HandleCancel)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 10 (all created here).
2. `go test -race ./internal/server -run '^(TestBL1009HandleLifecycle|TestBL1009HandleLimit|TestBL1009HandleShutdown|TestBL1009OneBackgroundRead|TestBL1009HandleCancel)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 5.
3. `grep -c 'time\.After\|WithTimeout\|WithDeadline' internal/server/blackbox_handle.go` is 0.
4. `grep -c 'running\|ready\|failed\|expired\|cancelled' internal/server/blackbox_handle.go` is at least 5.
5. `go test ./internal/server -count=1` exits 0 (whole package: the existing series tests and `TestBBRS3RoutesHaveParityEntry` pass).
6. `git diff --name-only $BASE..HEAD | grep -vxF -e internal/server/blackbox_handle.go -e internal/server/blackbox_handle_test.go -e internal/server/blackbox_series.go | wc -l` prints 0 (`$BASE` is the commit the branch was cut from, written in the first commit message as `Base: <sha>`; SHARED-RULES R3).
7. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.
8. `LIVE:` this PC, a 7-day series with `resolution raw` and `acceptHandle` on a recorder with more than the limit returns 202 and later the answer (checked in P-19; never the only eval).

## Parity

- CLI: `unravis blackbox series --result-id ID` (added by P-14).
- MCP: `blackbox_get_series` with `resultId` (P-14).
- Code mode: `unravis.blackbox_get_series` with `resultId` (P-14).
- `ops_blackbox`: no: a one-shot child process that exits cannot hold a handle; it answers partial and points to `resolution` minute (decision D-3).
Parity eval: P-14's `TestBL1009HandleDoorsEqual` calls the route builder from the MCP tool and the CLI and compares the status object.
