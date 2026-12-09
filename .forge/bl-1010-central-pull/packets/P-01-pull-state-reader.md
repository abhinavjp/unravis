# P-01 Pull state reader

> **DEFERRED LAST (owner order, 8 Dec 2026). Release label: later. This note overrides the Release and Wave fields below.** The owner's main flow is: the RC agent reaches the Salt master, the master reaches the minion, and the minion reaches that server's own Unravis. There is no common (central) Unravis for now. This packet belongs to the central flow (one PC Unravis copying Blackbox files from many servers, its saved-computer screens, the pull scheduler or keep-up-to-date), so it is NOT built in rc.84 or rc.85 and nothing in rc.84 or rc.85 waits for it. The rest of this packet is unchanged and is built only when the owner re-opens the central flow. Owner answers already given: D-2 (any server can be selected, no restriction; still no remote write without his typed message) and D-8 A (low priority and a short pause for scheduled copies only, after the security review approves the command).

Item folder: `.forge/bl-1010-central-pull/` (spec.md, decisions.md, context.md). Wave: W0 step 1 (read-only plumbing). Risk: low. Release: rc.84. Covers REQ-020 to REQ-024, REQ-088, REQ-092.

## Outcome

`GET /api/servers` returns, for every saved server, a `pullState` list (one row per computer, kind and folder that has a job folder on disk) read from `pull-origin.txt`, `pull-record.json` and `*.state`, so the last pull time survives an app restart. Other readers (the BL-1005 coverage) can ask for the row of one saved Blackbox. Nothing connects to a server and nothing is written.

## Write scope

- `internal/remote/pullstate/state.go` (new)
- `internal/remote/pullstate/state_test.go` (new)
- `internal/server/servers_state.go` (new)
- `internal/server/servers_state_test.go` (new)
- `internal/server/servers.go` (only `srvItem` and `srvList`, lines near 500-520)

## Must not change

- Any file outside `## Write scope`.
- The sealed secret path: no secret, key or password may enter a new answer, log line, audit line or error (REQ-070).
- Any remote write: this packet only reads servers (REQ-072).
- `pull.Run`, `pull.Prune` and the job folder layout (`internal/remote/pull/*`): read them, do not edit.
- The in-memory job list (`srvJobs`).

## Changes

1. New package `pullstate` with `Read(stagingRoot, serverID string) []State`. A `State` has `Machine`, `Kind`, `Dir`, `LastPullAt`, `LastOKAt`, `State` (`never|running|up-to-date|behind|stopped|failed|unknown`), `Files`, `Bytes`, `Resume{Done,Total}`, `JobID`, `BlackboxID`, `BlackboxName`, `Skipped` (`busy|waiting|cap-reached|low-disk|paused|''`), `TrimNote` (`plan-unreliable|too-many|''`), `Reason` (a fixed key: `damaged-record` or `clock-looks-wrong`, only for `unknown` and for a clock that looks wrong), plus the origin parsed from `pull-origin.txt` (`machine|kind|folder`). `Skipped` and `TrimNote` come from an optional provider `LastRun(server, machine, kind, dir)` that the keep store (P-09) fills after P-12 runs; with no provider they are empty and absent from the JSON. Defining these values here keeps P-12 and the doors from reopening this file.
2. Read with the same no-follow handling as `internal/remote/pull/prune.go` (`os.Root`); never open a path outside `<StagingRoot>/<server id>`; never read a file's content apart from the three bookkeeping kinds; cap bytes read per file at 1 MiB and files per server at 500.
3. Pick, per origin, the newest finished job by `pull-record.json` `finished`; a job with `.state` files and no record is `running` when the in-memory job list says so, else `stopped` with the resume numbers.
4. `servers_state.go` adds `pullState` to `srvItem` in `srvList`. A damaged record gives `state: unknown`, `reason: damaged-record` and a fixed plain sentence, never a path.
5. `behind` is decided with the interval from the keep-current store only when that store exists (P-09); until then `behind` is never produced (REQ-022). Leave one function `Behind(now, last, interval) bool` ready. It returns true when `last` is later than `now` (the PC clock was set back, REQ-092); with no choice the reader returns `unknown` with `reason: clock-looks-wrong` instead, never `up-to-date`.
6. Two lookups for other packets: `ForBlackbox(stagingRoot, blackboxID string) (State, bool)` (REQ-088: the row of a saved Blackbox that came from a pull, with its `LastPullAt`) and `IsRecorded(stagingRoot, path string) (machine string, ok bool)` (REQ-086: true only when `path` is inside a stable folder under the staging root and its file name and size are in that folder's `pull-record.json`). P-03 and the BL-1005 coverage call them.

## Proof

- Real data path: the reader runs against the staging folder of the owner's PC that holds the 28 Nov pull of BG-SRV-UK-01 (`%LOCALAPPDATA%\APIAuditExplorer\pulled\srv-*\job-*`) when it still exists; the test fixture copies the shape of that folder (a record, an origin file, two `.state` files).
- What is verified by this packet: read of a real-shaped folder. What is not: that the real folder from 28 Nov still exists (prune may have removed it; UNVERIFIED, `grep -rn Prune cmd/audit-explorer/servers.go` shows pruning is on).

## Depends on

None. Starts now. File order: `internal/server/servers.go` is edited here first, then by P-06, P-07 and P-09 (plan.md, shared files). No lane place (SHARED-RULES R1).

## Eval

1. Scope check: `git diff --name-only $BASE..HEAD | grep -vxF -f <(sed -n '/^## Write scope/,/^## Must not/s/^- `\([^`]*\)`.*/\1/p' .forge/bl-1010-central-pull/packets/P-01-*.md) | wc -l` prints 0 (`$BASE` = the `Base: <sha>` of the first commit, SHARED-RULES R3).
2. `go test ./internal/remote/pullstate -run 'TestReadNeverFollowsLinks|TestReadOneRowPerOrigin|TestBehindFutureTime|TestForBlackbox|TestIsRecorded' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 5 (created here).
3. `go test ./internal/server -run '^(TestServersListPullStateSurvivesRestart|TestServersListPullStateDamagedIsUnknown|TestServersListPullStateNewestJobWins|TestServersListPullStateFutureTime)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 4 (created here: `TestServersListPullStateSurvivesRestart` uses a fresh handler over the same folder, `TestServersListPullStateDamagedIsUnknown`, `TestServersListPullStateNewestJobWins`, `TestServersListPullStateFutureTime`).
4. `grep -c 'pullState' internal/server/servers_state.go` is at least 3.
5. `grep -rn 'os.Open\|ioutil' internal/remote/pullstate/state.go | wc -l` prints 0 (only `os.Root` calls are allowed).
6. `go test ./internal/server -run 'TestBBRS3RoutesHaveParityEntry|TestCheckParityMutants' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 2 (both exist: `grep -c 'func TestBBRS3RoutesHaveParityEntry\|func TestCheckParityMutants' internal/server/parity_routes_test.go` prints 2; no route is added).
7. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.
8. `bash tools/ci/prepush.sh` ends with the line `ready to push` (exit 0).

## Parity

- CLI: `unravis servers list` shows the new rows in P-02 (adjacent packet, same wave).
- MCP: `servers_list` in P-02.
- Code mode: `unravis.servers_list` in P-02.
- Eval that proves the three doors return the same field as the screen's route: the Go test `TestServersListPullStateSharedWithMCP` (created in P-02) calls the shared `pullstate.Read` fixture and compares the JSON field names with the MCP decode struct.
