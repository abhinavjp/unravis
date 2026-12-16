# BL-630 SQL service crash capture

## Goal and current behavior
The host captures crashes; the separate UnravisBlackboxSql process does not. Add a private sql/crash folder and one bounded count/newest-UTC report at next start to LOCAL SQL status, never the recording manifest or HTTP /status. Factory is already started at 29a123d21. Work only on external/bl-630; local commits authorized, publication and independent/security review owned by coordinator.

## Acceptance and failure states
Capture starts immediately after CheckFolderAccess, before login loading. Capture/security/sweep/report failures are nonfatal and log fixed sentences only. Disabled, service down, unreadable login, denied folder, damaged crash files, failed durable status write, immediate SCM restart and repeated restart must remain safe. Mark reports only after synced durable status succeeds; preserve report through tick/auto-off/clean stop. No new route, screen, capability, sign-in wiring or approved C11 contract changes. CLI sql-status is the reachable local door; reading locked status requires elevation and a stale sidecar must not hide a readable local report. No live verification claim.

## Reuse map
- internal/crashlog: Start, CloseUnlessPanic, Unreported, MarkReported, Sweep/Prune reuse runtime capture, sanitation and retention; do not duplicate capture.
- internal/bbsql/runner.go: StatusDoc/writeStatus reuse single SQL status writer; add optional local-only report and durable acknowledgement.
- internal/blackbox/sqlservice_windows.go: protected SQL DACL, owner/ancestor checks reuse security primitives; narrowly adopt verified crash folder/known files only.
- internal/blackbox/server.go and sqlpublic.go: extend strict local readers together, SQLStatus extra fields json:"-" preserves HTTP shape.
- cmd/unravis-blackbox: existing runner/fake DB and CLI fixtures reuse local wiring and projection; SQLPublisher has no production caller and will not be wired.

## Plan and contracts
1. Commit this plan before code. Add regression tests and preserve actual red Windows output.
2. Implement bounded report/status durability and strict readers, with tests.
3. Wire direct crashlog capture with private Windows security and narrow adoption; panic/restart subprocess tests with fake DB seam and injected clock/grace.
4. Add Help and honest What's New fix note, persistent footprint assertions and exact Windows commands. Run targeted Windows and CGO race tests, commit coherent steps, leave clean.
5. Run full prepush after final commit when practicable, report actual outcome or exact background task state. Never push/PR/merge, change auth/settings, edit AGENTS/CLAUDE, backlog/progress, factory state/usage/report, forbidden packages, generated UI or baselines.

## Security and footprint
Raw and scrubbed dumps remain private to SYSTEM, Administrators and the pinned SQL service SID; reject reparse chains, untrusted adoption, hardlinks and unexpected nested files. Do not relax other SQL folder rules. Reuse bounded crashlog retention/read limit; explicitly assert persistent count/byte footprint including reported files and pending leftovers. Report carries count and UTC only, no paths, panic, SQL or driver text. Any inability to prove privacy disables capture, not SQL recording.

## Tests and evidence plan
Tests first: multiple crashes produce one report; immediate panic/restart sanitizes; no repeat marking; failed synced writes retry; tick/status-off/PublishSQLStopped preserve; strict local/sidecar readers and CLI show bounded report while HTTP JSON unchanged. Windows t.TempDir/filepath.Join, no timing ordering; injected Now/Grace. Security tests reuse Windows helpers and exercise private ACL, reparse, hardlink and untrusted cases without claiming real service deployment.

Exact Git Bash command from this worktree (nachi):
```bash
export PATH="$(cd ../toolchains && pwd):$(cd ../toolchains && pwd)/go/bin:$(cd ../toolchains && pwd)/mingw64/bin:$PATH"
CGO_ENABLED=1 go test -count=1 ./internal/crashlog ./internal/bbsql ./internal/blackbox ./cmd/unravis-blackbox
CGO_ENABLED=1 go test -race -count=1 ./internal/crashlog ./internal/bbsql ./internal/blackbox ./cmd/unravis-blackbox
bash tools/ci/prepush.sh
```
Evidence and final limitations will be appended here, never in dispatcher state or backlog.

## Checkpoint state (2026-12-17, coordinator)

The delegated agent stopped before finishing. Its uncommitted work is committed here as a checkpoint, **not** as a finished item.

What exists and is verified in this worktree (Go 1.27.5, Windows 10.0.26300, `CGO_ENABLED=1`):

- `go build ./...` and `go vet ./internal/crashlog ./internal/bbsql ./internal/blackbox ./cmd/unravis-blackbox` are clean.
- `go test -count=1` is green for `internal/crashlog`, `internal/bbsql` and `internal/blackbox`
  (`.forge/bl-630/review-tests.log`).
- **One test fails, in both the plain and the race run**: `cmd/unravis-blackbox.TestSQLCrashReportReachableFromLocalCLI`
  ("local CLI lost crash report"). The red log from before the implementation shows the same failure, so the local CLI door was never
  finished. This must be diagnosed and fixed (or the test corrected with evidence) before the item can be called implemented.
- The changed and new Go files were **not gofmt-clean** (single-space indentation); they are formatted in this checkpoint and the
  package still builds.

Missing against the plan in this packet:

1. The Windows security tests the plan promises: private ACL on the crash folder and files, reparse/junction rejection, hardlink
   rejection, untrusted-owner adoption refusal (`SecureSQLCrashDir`, `SecureSQLCrashFile`, `knownSQLCrashFile` are currently untested).
2. The subprocess panic/restart tests: `runSQLServiceLoopWith` and its `sqlLoopHooks` seams exist but **no test uses them**.
3. Persistent footprint assertions (count/bytes of finished, reported and pending files inside the reserved budget).
4. Operator documentation. No `docs/user` page and no `docs/whatsnew` fragment: the report is local-only (`SQLStatus.CrashReport` is
   `json:"-"`, so the fixed HTTP `/status` and the app page are unchanged). A new in-app Help page would be a visible screen change and
   needs nachi's prototype approval; the honest note for the pull request is "no visible change".
5. Independent adversarial review and separate security review; full prepush; integration.

Points a reviewer must weigh (found while reading, not yet judged):

- `runSQLServiceLoopWith` passes `Grace: -time.Nanosecond` to `crashlog.Start`; `internal/crashlog` documents a negative grace as
  "no grace (tests)". The comment in the code argues SCM restarts only after the previous process exited. Is skipping the pending-file
  grace safe when a second copy could be running?
- `readSQLStatus` now also parses `slowReads` and `lastSlowAt`; before this change those keys were unknown to a
  `DisallowUnknownFields` parser, so a status file carrying them was blanked to "off". That is a behaviour change beyond the crash
  report and needs its own test.
- `ReadSQLStatusFacts` prefers the local status file's crash report over the sidecar's; `SQLPublisher` gained dormant fields and has no
  production caller.
- `sqlDiskBounds` now subtracts `blackbox.SQLCrashBudget(share)` from the sample share; `SQLCrashBudget` is `min(50 MiB, share/4)`.
