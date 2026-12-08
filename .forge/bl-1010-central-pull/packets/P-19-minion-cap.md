# P-19 Let one saved server list more than 20 computers

> **DEFERRED LAST (owner order, 8 Dec 2026). Release label: later. This note overrides the Release and Wave fields below.** The owner's main flow is: the RC agent reaches the Salt master, the master reaches the minion, and the minion reaches that server's own Unravis. There is no common (central) Unravis for now. This packet belongs to the central flow (one PC Unravis copying Blackbox files from many servers, its saved-computer screens, the pull scheduler or keep-up-to-date), so it is NOT built in rc.84 or rc.85 and nothing in rc.84 or rc.85 waits for it. The rest of this packet is unchanged and is built only when the owner re-opens the central flow. Owner answers already given: D-2 (any server can be selected, no restriction; still no remote write without his typed message) and D-8 A (low priority and a short pause for scheduled copies only, after the security review approves the command).

Item folder: `.forge/bl-1010-central-pull/` (spec.md, decisions.md, context.md). Wave: W1 step 1. Risk: medium (the sealed registry). Release: rc.85. Covers D-3 (recommended A: 60). Waits for the owner's answer to D-3.

## Outcome

A saved server can list up to 60 Salt computers (today 20), so the master's 27 accepted computers fit in one entry, on the screen as well as in the saved file.

## Write scope

- `internal/remote/registry/registry.go` (only `maxMinions` and the text of its error)
- `internal/remote/registry/registry_test.go`
- `web/src/lib/servers.ts` (only the constant `MAX_MACHINES`, line 318, and any sentence that quotes 20)

## Must not change

- Any file outside `## Write scope`.
- The sealed secret path: no secret, key or password may enter a new answer, log line, audit line or error (REQ-070).
- Any remote write: this packet only reads servers (REQ-072).
- `servers.dat` format and version, the 1 MiB file cap, `MaxEntries` 50.
- Every other validation, and every other line of `web/src/lib/servers.ts` (P-15 edits that file later).

## Changes

1. Change `maxMinions` (`internal/remote/registry/registry.go:46`) from 20 to the value the owner chose in D-3 (60 if A), and change `MAX_MACHINES` (`web/src/lib/servers.ts:318`, today 20, found by `grep -n 'MAX_MACHINES' web/src/lib/servers.ts`) to the same value. The screen picker is not a new design: it only lets the same list grow.
2. Test the 27-computer case and the new boundary; confirm a file written with 20 still loads and a file with 60 round-trips under 1 MiB.
3. Check that no other file quotes the number: `grep -rn 'MAX_MACHINES\|maxMinions' web/src internal | grep -v _test`; the MCP cap `srvMaxMachines` (100, `internal/mcp/servers.go:36`) stays above 60.

## Proof

- Real data path: the test uses the 27 real minion ids' shape (names changed to placeholders). Live: P-21 step 8 ticks 27 computers on the owner's saved server.

## Depends on

Owner decision D-3: needs `decisions.md` D-3 Status answered; if it is still open, build A (60) and say so in the PR. No lane place (SHARED-RULES R1); `web/src/lib/servers.ts` is edited here first, then by P-15.

## Eval

1. Scope check: `git diff --name-only $BASE..HEAD | grep -vxF -f <(sed -n '/^## Write scope/,/^## Must not/s/^- `\([^`]*\)`.*/\1/p' .forge/bl-1010-central-pull/packets/P-19-*.md) | wc -l` prints 0 (`$BASE` = the `Base: <sha>` of the first commit, SHARED-RULES R3).
2. `go test ./internal/remote/registry -run 'TestMinionIDsLimit' -count=1 -v 2>&1 | grep -c -- '--- PASS: TestMinionIDsLimit/'` prints 4 (created here; sub-tests 20, 27, 60, 61).
3. `go test ./internal/remote/registry -count=1` passes.
4. `grep -c 'maxMinions *= *60' internal/remote/registry/registry.go` prints 1 and `grep -c 'MAX_MACHINES = 60' web/src/lib/servers.ts` prints 1 (if the owner chose another number, the same number in both; the values are 20 before this packet).
5. `go test ./internal/server -run 'TestServers' -count=1` passes and `cd web && npm test` exits 0.
6. `grep -c 'srvMaxMachines *= *100' internal/mcp/servers.go` prints 1 (the MCP cap stays above 60).
7. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.
8. `bash tools/ci/prepush.sh` ends with the line `ready to push` (exit 0).

## Parity

- CLI: `unravis servers list` shows MACHINES for every computer (exists).
- MCP: `servers_list` caps computers at 100 per server (`srvMaxMachines`, exists, no change).
- Code mode: `unravis.servers_list` (exists).
- Eval: eval 2 and eval 6 (the MCP cap stays above 60).
