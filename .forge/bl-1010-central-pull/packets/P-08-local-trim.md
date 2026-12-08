# P-08 Trim old pulled files from a kept-current folder

Wave: W1.1. Risk: medium (deletes files on this PC). Release: rc.85. Covers REQ-037.

## Outcome

A function that, after a pull into a stable folder, removes staged files that are no longer in the server's plan and are older than the window, and nothing else.

## Write scope

- `internal/remote/pull/trim.go` (new)
- `internal/remote/pull/trim_test.go` (new)

## Must not change

- Any file outside `## Write scope`.
- The sealed secret path: no secret, key or password may enter a new answer, log line, audit line or error (REQ-070).
- Any remote write: this packet only reads servers (REQ-072).
- `pull.Prune` and its safety tests (`prune_safety_test.go`).
- Any file still in the plan, any `pull-record.json`, `pull-origin.txt`, or a file newer than the window.

## Changes

1. `Trim(root *os.Root, plan Plan, keepDays int, now time.Time) TrimReport` removes only regular files whose name ends in a recorder file pattern the job wrote (`bb-*.ndjson`), are not in the plan and whose own mtime is older than `keepDays`. It also removes the matching `.state`.
2. Use `os.Root` (no-follow) like `prune.go`; a link, a junction or a name that does not match is skipped and counted, never followed.
3. A dry-run mode returns what would be removed; the scheduler (P-12) logs the count in the pull state.

## Proof

- Real data path: the test builds a folder like the 28 Nov job (52 files) plus 10 older files and a junction; expected: 10 removed, 52 kept, junction untouched (Windows-only part marked `// winok:`).

## Depends on

None.

## Eval

1. `go test ./internal/remote/pull -run 'TestTrim' -count=1` passes with `TestTrimKeepsPlanFiles`, `TestTrimNeverFollowsLinks`, `TestTrimDryRunRemovesNothing`.
2. `go test ./internal/remote/pull -count=1` passes (existing prune and reuse tests unchanged).
3. `node tools/ci/windows-risk.mjs` exits 0 (or each line carries `// winok: <reason>`).
4. `grep -c 'os.Remove(' internal/remote/pull/trim.go` is 0 outside the `root.Remove` calls: `grep -c 'root.Remove' internal/remote/pull/trim.go` is at least 1 and `grep -c 'os\.Remove(' internal/remote/pull/trim.go` is 0.
5. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0
6. `bash tools/ci/prepush.sh` ends with the line `ready to push` (exit 0)

## Parity

- CLI: `no: an internal clean-up run by the scheduler; its count appears in servers list pullState`.
- MCP: `no: not a tool; the count is read through servers_list`.
- Code mode: `no: same reason as MCP`.
- Eval: the trimmed count reaches the doors through P-12 eval 6.
