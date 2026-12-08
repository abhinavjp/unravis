# P-19 Let one saved server list more than 20 machines

Wave: W1.1. Risk: medium (the sealed registry). Release: rc.85. Covers D-3 (recommended A: 60). Waits for the owner's answer to D-3.

## Outcome

A saved server can list up to 60 Salt machines (today 20), so the master's 27 accepted machines fit in one entry.

## Write scope

- `internal/remote/registry/registry.go` (only `maxMinions` and the text of its error)
- `internal/remote/registry/registry_test.go`

## Must not change

- Any file outside `## Write scope`.
- The sealed secret path: no secret, key or password may enter a new answer, log line, audit line or error (REQ-070).
- Any remote write: this packet only reads servers (REQ-072).
- `servers.dat` format and version, the 1 MiB file cap, `MaxEntries` 50.
- Every other validation.

## Changes

1. Change `maxMinions` from 20 to the value the owner chose in D-3 (60 if A).
2. Test the 27-machine case and the new boundary; confirm a file written with 20 still loads and a file with 60 round-trips under 1 MiB.
3. Check `web/src` for a hard-coded 20 for the machine picker: `grep -rn 'minion' web/src/lib/servers.ts | grep -n '20'` (UNVERIFIED; if found, it is a UI edit and moves to P-15).

## Proof

- Real data path: the test uses the 27 real minion ids' shape (names changed to placeholders). Live: P-21 step 8 ticks 27 machines on the owner's saved server.

## Depends on

Owner decision D-3.

## Eval

1. `go test ./internal/remote/registry -run 'TestMinionIDsLimit' -count=1` passes with cases 20, 27, 60, 61.
2. `go test ./internal/remote/registry -count=1` passes.
3. `grep -n 'maxMinions *=' internal/remote/registry/registry.go` shows the chosen value.
4. `go test ./internal/server -run 'TestServers' -count=1` passes.
5. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0
6. `bash tools/ci/prepush.sh` ends with the line `ready to push` (exit 0)

## Parity

- CLI: `unravis servers list` shows MACHINES for every machine (exists).
- MCP: `servers_list` caps machines at 100 per server (`srvMaxMachines`, exists, no change).
- Code mode: `unravis.servers_list` (exists).
- Eval: eval 1 and the MCP cap staying above 60: `grep -n 'srvMaxMachines' internal/mcp/servers.go` shows at least 100.
