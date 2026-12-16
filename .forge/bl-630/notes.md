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
