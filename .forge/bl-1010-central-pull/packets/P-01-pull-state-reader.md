# P-01 Pull state reader

Wave: W0 (read-only plumbing). Risk: low. Release: rc.84. Covers REQ-020 to REQ-024.

## Outcome

`GET /api/servers` returns, for every saved server, a `pullState` list (one row per machine, kind and folder that has a job folder on disk) read from `pull-origin.txt`, `pull-record.json` and `*.state`, so the last pull time survives an app restart. Nothing connects to a server and nothing is written.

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

1. New package `pullstate` with `Read(stagingRoot, serverID string) []State`. A `State` has `Machine`, `Kind`, `Dir`, `LastPullAt`, `LastOKAt`, `State` (`never|running|up-to-date|behind|stopped|failed|unknown`), `Files`, `Bytes`, `Resume{Done,Total}`, `JobID`, `BlackboxID`, `BlackboxName`, `Skipped` (`busy|waiting|cap-reached|''`), plus the origin parsed from `pull-origin.txt` (`machine|kind|folder`).
2. Read with the same no-follow handling as `internal/remote/pull/prune.go` (`os.Root`); never open a path outside `<StagingRoot>/<server id>`; never read a file's content apart from the three bookkeeping kinds; cap bytes read per file at 1 MiB and files per server at 500.
3. Pick, per origin, the newest finished job by `pull-record.json` `finished`; a job with `.state` files and no record is `running` when the in-memory job list says so, else `stopped` with the resume numbers.
4. `servers_state.go` adds `pullState` to `srvItem` in `srvList`. A damaged record gives `state: unknown` and a fixed plain reason string, never a path.
5. `behind` is decided with the interval from the keep-current store only when that store exists (P-09); until then `behind` is never produced (REQ-022). Leave one function `Behind(now, last, interval)` ready.

## Proof

- Real data path: the reader runs against the staging folder of the owner's PC that holds the 28 Nov pull of BG-SRV-UK-01 (`%LOCALAPPDATA%\APIAuditExplorer\pulled\srv-*\job-*`) when it still exists; the test fixture copies the shape of that folder (a record, an origin file, two `.state` files).
- What is verified by this packet: read of a real-shaped folder. What is not: that the real folder from 28 Nov still exists (prune may have removed it; UNVERIFIED, `grep -rn Prune cmd/audit-explorer/servers.go` shows pruning is on).

## Depends on

None. Starts now.

## Eval

1. `go test ./internal/remote/pullstate -count=1` passes and its output lists a test named `TestReadNeverFollowsLinks`.
2. `go test ./internal/server -run 'TestServersListPullState' -count=1` passes (new tests: restart survival uses a fresh handler over the same folder; damaged record gives `unknown`; two jobs of one origin give one row with the newer finished time).
3. `grep -c 'pullState' internal/server/servers_state.go` is at least 3.
4. `grep -rn 'os.Open\|ioutil' internal/remote/pullstate/state.go | wc -l` is 0 (only `os.Root` calls are allowed).
5. `go test ./internal/server -run 'TestParityRoutes' -count=1` passes (no new route was added).
6. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0
7. `bash tools/ci/prepush.sh` ends with the line `ready to push` (exit 0)

## Parity

- CLI: `unravis servers list` shows the new rows in P-02 (adjacent packet, same wave).
- MCP: `servers_list` in P-02.
- Code mode: `unravis.servers_list` in P-02.
- Eval that proves the three doors return the same field as the screen's route: the Go test `TestServersListPullStateSharedWithMCP` in P-02 calls the shared `pullstate.Read` fixture and compares the JSON field names with the MCP decode struct.
