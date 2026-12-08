# P-07 One stable folder and one saved Blackbox per host, named by the minion id

Wave: W1.2. Risk: medium. Release: rc.85. Covers REQ-001 to REQ-009 and D-6, D-7.

## Outcome

Every new pull of the same machine, kind and folder lands in the same job folder, and the pulled Blackbox is saved once under the exact Salt minion id. A second pull changes nothing in the Blackbox list. MCP `host=<minion id>` finds it.

## Write scope

- `internal/remote/pull/origin.go` (new)
- `internal/remote/pull/origin_test.go` (new)
- `internal/server/servers.go` (only `srvPullStart` job id choice and `srvListPulledBlackbox`)
- `internal/server/servers_blackbox_name_test.go` (new)
- `internal/mcp/blackbox_pulled_host_test.go` (new test only)

## Must not change

- Any file outside `## Write scope`.
- The sealed secret path: no secret, key or password may enter a new answer, log line, audit line or error (REQ-070).
- Any remote write: this packet only reads servers (REQ-072).
- `bbsaved` (the saved list): this packet adds no method to it; the stable folder makes the location constant, so `Add` returns the existing entry as `ErrDuplicate` (`bbsaved.go:131-137, 205-250`).
- Old saved Blackboxes with `(pulled ...)` in the name (REQ-008).
- `pull.Run` and the `.state` format.

## Changes

1. `pull.StableJobID(machine, kind, dir string) string` returns `job-` + the first 16 lowercase hex characters of SHA-256 of `v1|<lowercase machine>|<kind>|<dir exactly as saved>`; it matches `srvJobRe` (`servers.go:116`).
2. `srvPullStart`: when the body has no `resume`, use `StableJobID` (REQ-003, REQ-005); a body `resume` keeps working for a legacy random job id.
3. `srvListPulledBlackbox`: the name is the minion id (`job.machine`) when set, otherwise the saved server's name; `RecorderName` is set to the same value. If the list already has an entry with that name (ignoring case) whose canonical location is not this folder, save as `<name> (pulled copy)` and set `bbNote` to one plain sentence (D-6). A second Blackbox folder of the same machine is `<minion id> / <last folder name>` (REQ-007).
4. Do not rename or delete any existing entry (REQ-008).
5. The in-memory job list: a finished job of the same id is replaced by the new one; a running job of the same server still blocks a second start (`srvJobs.add`).

## Proof

- Real data path: the new server test starts two fake pulls of one machine and asserts one saved entry, same location, name equal to the minion id; the MCP test resolves `host` against a list shaped like the real `blackbox_get_status` answer.
- Not verified until P-21 step 3 and 4: the same on the owner's PC with the real saved list.

## Depends on

P-01 (servers.go is edited in order), P-06 (servers.go, audit signature).

## Eval

1. `go test ./internal/remote/pull -run 'TestStableJobID' -count=1` passes: same inputs same id, different machine different id, case of the machine does not change the id, id matches `^job-[0-9a-f]{16}$`.
2. `go test ./internal/server -run 'TestPulledBlackbox' -count=1` passes: `TestPulledBlackboxNamedByMinionID`, `TestSecondPullKeepsOneEntry`, `TestNameClashGetsPulledCopyName`, `TestLegacyPulledEntriesUntouched`, `TestTwoBlackboxFoldersOneMachine`.
3. `go test ./internal/mcp -run 'TestBBResolvePulledHost' -count=1` passes: `host` equal to the minion id in any letter case returns the one entry; two entries with that name return the existing "more than one" error.
4. `go test ./internal/remote/pull -count=1` and `go test ./internal/server -run 'TestServers' -count=1` pass (resume of a legacy random job id still works).
5. `grep -c 'pulled ' internal/server/servers.go` is 0 on the label line: `grep -n 'pulled "' internal/server/servers.go | wc -l` is 0 (no time-stamped label is built any more).
6. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0
7. `bash tools/ci/prepush.sh` ends with the line `ready to push` (exit 0)

## Parity

- CLI: `unravis blackbox coverage --host BG-SRV-UK-01` (exists; now finds the pulled set) and `unravis blackbox status`.
- MCP: `blackbox_get_coverage` and `blackbox_get_series` with `host` (exist).
- Code mode: `unravis.blackbox_get_coverage` (exists).
- Eval: eval 3 proves the host name resolves; eval 2 proves the list the screen shows is the list the tools read (same route `GET /api/blackbox`, the MCP bridge reads it).
