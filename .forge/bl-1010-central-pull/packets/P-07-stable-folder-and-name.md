# P-07 One stable folder and one saved Blackbox per computer, named by the minion id

> **DEFERRED LAST (owner order, 8 Dec 2026). Release label: later. This note overrides the Release and Wave fields below.** The owner's main flow is: the RC agent reaches the Salt master, the master reaches the minion, and the minion reaches that server's own Unravis. There is no common (central) Unravis for now. This packet belongs to the central flow (one PC Unravis copying Blackbox files from many servers, its saved-computer screens, the pull scheduler or keep-up-to-date), so it is NOT built in rc.84 or rc.85 and nothing in rc.84 or rc.85 waits for it. The rest of this packet is unchanged and is built only when the owner re-opens the central flow. Owner answers already given: D-2 (any server can be selected, no restriction; still no remote write without his typed message) and D-8 A (low priority and a short pause for scheduled copies only, after the security review approves the command).

Item folder: `.forge/bl-1010-central-pull/` (spec.md, decisions.md, context.md). Wave: W1 step 2. Risk: medium. Release: rc.85. Covers REQ-001 to REQ-009, REQ-085, REQ-091 and D-6, D-7.

## Outcome

Every new pull of the same computer, kind and folder lands in the same job folder, and the pulled Blackbox is saved once under the exact Salt minion id. A second pull changes nothing in the Blackbox list. MCP `host=<minion id>` finds it. Two pulls of one folder at the same time (two Unravis windows, or the command line) cannot run: the second says so.

## Write scope

- `internal/remote/pull/origin.go` (new)
- `internal/remote/pull/origin_test.go` (new)
- `internal/remote/pull/lock.go` (new)
- `internal/remote/pull/lock_test.go` (new)
- `internal/server/servers.go` (only `srvPullStart` job id choice, its busy answer and `srvListPulledBlackbox`)
- `internal/server/servers_blackbox_name_test.go` (new)
- `internal/mcp/blackbox_pulled_host_test.go` (new test only)

## Must not change

- Any file outside `## Write scope`.
- The sealed secret path: no secret, key or password may enter a new answer, log line, audit line or error (REQ-070).
- Any remote write: this packet only reads servers (REQ-072).
- `bbsaved` (the saved list): this packet adds no method to it; the stable folder makes the location constant, so `Add` returns the existing entry as `ErrDuplicate` (`internal/bbsaved/bbsaved.go:131-137, 205-250`).
- Old saved Blackboxes with `(pulled ...)` in the name (REQ-008).
- `pull.Run` and the `.state` format.

## Changes

1. `pull.StableJobID(machine, kind, dir string) string` returns `job-` + the first 16 lowercase hex characters of SHA-256 of `v1|<lowercase machine>|<kind>|<dir exactly as saved>`; it matches `srvJobRe` (`internal/server/servers.go:116`).
2. `srvPullStart`: when the body has no `resume`, use `StableJobID` (REQ-003, REQ-005); a body `resume` keeps working for a legacy random job id.
3. `srvListPulledBlackbox`: the name is the minion id (`job.machine`) when set, otherwise the saved server's name; `RecorderName` is set to the same value. If the list already has an entry with that name (ignoring case) whose canonical location is not this folder, save as `<name> (pulled copy)` and set `bbNote` to one plain sentence (D-6). A second Blackbox folder of the same computer is `<minion id> / <last folder name>`, cleaned of control characters and cut at 80 characters (the minion id is never cut); if that name is also taken it gets ` 2`, ` 3` (REQ-007). Never two entries with the same name.
4. Do not rename or delete any existing entry (REQ-008).
5. The in-memory job list: a finished job of the same id is replaced by the new one; a running job of the same server still blocks a second start (`srvJobs.add`), and its answer is the fixed sentence "Already copying this computer." (REQ-091).
6. `pull.AcquireFolderLock(root *os.Root) (release func(), err error)`: creates `.unravis-pull.lock` in the stable folder with `O_EXCL`; a running pull refreshes its modification time every 30 seconds; a lock not refreshed for 2 minutes is taken over (the owner process is gone); the lock is removed on a normal end, an error and a cancel. `srvPullStart` takes it before the job starts; when it is held the answer is "Another Unravis window is already copying this computer." and nothing starts (REQ-085). P-12 takes the same lock for a scheduled run.

## Proof

- Real data path: the new server test starts two fake pulls of one computer and asserts one saved entry, same location, name equal to the minion id; the MCP test resolves `host` against a list shaped like the real `blackbox_get_status` answer.
- Not verified until P-21 step 3 and 4: the same on the owner's PC with the real saved list.

## Depends on

P-01 (`internal/server/servers.go` is edited in order), P-06 (`servers.go`, audit signature). Needs `decisions.md` D-6 Status answered; if it is still open, build for the recommendation (A) and say so in the PR. No lane place (SHARED-RULES R1).

## Eval

1. Scope check: `git diff --name-only $BASE..HEAD | grep -vxF -f <(sed -n '/^## Write scope/,/^## Must not/s/^- `\([^`]*\)`.*/\1/p' .forge/bl-1010-central-pull/packets/P-07-*.md) | wc -l` prints 0 (`$BASE` = the `Base: <sha>` of the first commit, SHARED-RULES R3).
2. `go test ./internal/remote/pull -run 'TestStableJobID|TestFolderLockExclusive|TestStaleLockTakenOver' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 3 (created here: same inputs same id, different computer different id, case of the computer does not change the id, id matches `^job-[0-9a-f]{16}$`; a held lock refuses a second taker; a lock with an old modification time is taken over).
3. `go test ./internal/server -run 'TestPulledBlackboxNamedByMinionID|TestSecondPullKeepsOneEntry|TestNameClashGetsPulledCopyName|TestLegacyPulledEntriesUntouched|TestTwoBlackboxFoldersOneMachine|TestPulledNameCollisionsGetSuffix|TestSecondPullWhileRunningSaysAlreadyCopying|TestAnotherWindowHoldingTheLockStartsNothing' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 8 (created here).
4. `go test ./internal/mcp -run 'TestBBResolvePulledHost' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 1 (created here: `host` equal to the minion id in any letter case returns the one entry; two entries with that name return the existing "more than one" error).
5. `go test ./internal/remote/pull -count=1` and `go test ./internal/server -run 'TestServers' -count=1` pass (resume of a legacy random job id still works).
6. `grep -n '" (pulled "' internal/server/servers.go | wc -l` prints 0 (it is 1 before this packet: no time-stamped label is built any more).
7. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.
8. `bash tools/ci/prepush.sh` ends with the line `ready to push` (exit 0).

## Parity

- CLI: `unravis blackbox coverage --host BG-SRV-UK-01` (exists; now finds the pulled set) and `unravis blackbox status`.
- MCP: `blackbox_get_coverage` and `blackbox_get_series` with `host` (exist).
- Code mode: `unravis.blackbox_get_coverage` (exists).
- Eval: eval 4 proves the host name resolves; eval 3 proves the list the screen shows is the list the tools read (same route `GET /api/blackbox`, the MCP bridge reads it).
