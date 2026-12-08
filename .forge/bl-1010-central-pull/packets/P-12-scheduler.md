# P-12 The keep-up-to-date scheduler

> **DEFERRED LAST (owner order, 8 Dec 2026). Release label: later. This note overrides the Release and Wave fields below.** The owner's main flow is: the RC agent reaches the Salt master, the master reaches the minion, and the minion reaches that server's own Unravis. There is no common (central) Unravis for now. This packet belongs to the central flow (one PC Unravis copying Blackbox files from many servers, its saved-computer screens, the pull scheduler or keep-up-to-date), so it is NOT built in rc.84 or rc.85 and nothing in rc.84 or rc.85 waits for it. The rest of this packet is unchanged and is built only when the owner re-opens the central flow. Owner answers already given: D-2 (any server can be selected, no restriction; still no remote write without his typed message) and D-8 A (low priority and a short pause for scheduled copies only, after the security review approves the command).

Item folder: `.forge/bl-1010-central-pull/` (spec.md, decisions.md, context.md). Wave: W1 step 4. Risk: high (starts reads on its own and deletes local files; Opus review P-20). Release: rc.85. Covers REQ-032 to REQ-036, REQ-040, REQ-041, REQ-044, REQ-045, REQ-074, REQ-080 to REQ-082, REQ-084, REQ-085 and D-4 A.

## Outcome

While the app is open, a due computer is pulled into its stable folder at low priority, one computer at a time, with the owner's rate and byte cap, newest files first, resuming where the last run stopped. A missed run is run once on the next open. Nothing is started for an unpinned key, an unlisted computer, a folder that another window is copying, or a PC drive that would be nearly full. A computer that is refused three times in a row is paused until the owner saves the choice again. Old local files are trimmed only after an audit line says how many. No time limit exists.

## Write scope

- `internal/remote/keep/scheduler.go` (new)
- `internal/remote/keep/scheduler_test.go` (new)
- `internal/server/servers_schedule.go` (new)
- `internal/server/servers_schedule_test.go` (new)
- `internal/remote/service/pullopts.go` (new: a `Pull` variant that takes per-run `pull.Limits` and newest-first order)
- `internal/remote/service/pullopts_test.go` (new)
- `cmd/audit-explorer/servers.go` (start and stop the scheduler with the app; wire the `keep.Store`)

## Must not change

- Any file outside `## Write scope`.
- The sealed secret path: no secret, key or password may enter a new answer, log line, audit line or error (REQ-070).
- Any remote write: this packet only reads servers (REQ-072).
- `pull.Run` internals; `pull.DefaultLimits` and its `MaxDuration` of 0 (a test asserts it stays 0).
- Any use of a Windows service, scheduled task or another account (D-4 A): the scheduler is a goroutine of the running app.
- The sealed secret: the scheduler asks `service.Pull` like a manual pull does; it never reads or copies a secret.
- `internal/remote/pull/trim.go`, `lock.go` and `internal/remote/keep/store.go` (P-08, P-07, P-09): call them, do not edit them.

## Changes

1. Loop wakes at most once a minute, compares `now` with `lastPullAt + interval` for each computer with the choice on and not paused (REQ-044), and puts due computers in a FIFO queue (REQ-033). No network call is made by the wake-up.
2. One in flight across all computers, and none for a server that already has a running manual job (`srvJobs.add` busy answer means wait, record `skipped: busy`). Before a run it takes `pull.AcquireFolderLock` (P-07); when another window holds it, record `skipped: busy` and start nothing (REQ-085).
3. Disk (REQ-082): before a run read the free space of the staging drive through an injectable `FreeBytes` function; if the free space left after the run's byte cap would be under 5 GiB, skip the run and record `skipped: low-disk`.
4. Plan: `BuildPlan` lists files oldest first and refuses a plan over `PerJob` (`internal/remote/pull/plan.go:121-124`), so `pullopts.go` calls it with the default `PerJob` ceiling and the owner's `Since` (now minus the window), sorts the files newest first, and cuts the list at the byte cap itself, recording `skipped: cap-reached`; a cap smaller than the plan is therefore never a refusal.
5. Run: `Parallel` 1, `BytesPerSec` = the setting, `PerJob` = the byte cap, files newest first, `WithLowPriority(ctx)` when D-8 A holds, stable folder (P-07), the context carries `audit.WithActor(ctx, audit.ActorSchedule)` (P-06) so the audit lines of a scheduled run carry actor `schedule`, verb `pull-start`, reason `Scheduled run.`.
6. A run that reaches the cap ends `stopped` with `skipped: cap-reached`; the next due time is one interval later (the next run resumes at its normal time).
7. Refusals (REQ-084): a run that ends with not allowed, sign-in refused or host key changed adds one to the computer's count; a good run resets it; at 3 the scheduler asks the store (P-09) to pause the row (`paused` true, `pausedReason` `refused`), writes one audit line (verb `keep-current-pause`, actor `schedule`) and starts nothing for it until the owner saves the choice again.
8. After a run whose server folder list was read, call the trim of P-08 in three steps: (a) a dry run with the window; (b) if it would remove files, write one audit line first (verb `trim`, actor `schedule`, server id, computer, file count, byte count, never names); if the audit write fails, remove nothing; (c) run the real trim, save the ledger at `Store.LedgerPath` (P-09) and record `trimNote` (`plan-unreliable` or `too-many`) in the row's `lastRun`. Then update the saved Blackbox through P-07's function.
9. After each run write `lastRun{at, skipped, trimNote}` into the store row; the doors read it as `pullState.skipped` and `trimNote` (P-01).
10. On app start, a computer whose last pull is older than twice its interval runs once (REQ-036), not once per missed interval.
11. No `context.WithTimeout` and no `time.After` as a limit anywhere in the package; sleeping uses an injectable clock.

## Proof

- Real data path: tests use a fake clock, a fake free-space function and the fake `ServersService`; the live run is P-21 step 5 on UK-01 with the app open for one interval.
- Closed-app behavior (D-4 B) is not built; the screen says "Not caught up" after a reopen until the run completes.

## Depends on

P-07 (stable folder, lock, saved Blackbox), P-08 (trim), P-09 (store and route), P-10 (patient reads), P-11 (low priority; it is built only when `decisions.md` D-8 is answered A. If D-8 is answered C, P-11 is not built and this packet leaves out the `WithLowPriority` call of Change 5. If D-8 is still open, this packet waits for it, because the scheduler is written to use the low-priority read). No lane place (SHARED-RULES R1). Needs `decisions.md` D-4 Status answered (A); if it is still open, build A and say so in the PR.

## Eval

1. Scope check: `git diff --name-only $BASE..HEAD | grep -vxF -f <(sed -n '/^## Write scope/,/^## Must not/s/^- `\([^`]*\)`.*/\1/p' .forge/bl-1010-central-pull/packets/P-12-*.md) | wc -l` prints 0 (`$BASE` = the `Base: <sha>` of the first commit, SHARED-RULES R3).
2. `go test ./internal/remote/keep -run 'TestSchedulerOneInFlight|TestSchedulerQueuesNeverDrops|TestMissedRunsRunOnce|TestCapReachedIsStoppedNotFailed|TestSchedulerNoDurationLimit|TestSchedulerStopsOnAppShutdown|TestSchedulerSkipsLowDisk|TestSchedulerPausesAfterThreeRefusals|TestTwoSchedulersOneFolder' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 9 (created here; `TestSchedulerNoDurationLimit` asserts `Limits.MaxDuration == 0`; `TestSchedulerPausesAfterThreeRefusals` uses a fake clock: 3 refused runs, then no 4th call; `TestSchedulerSkipsLowDisk` uses a fake free-space function).
3. `go test ./internal/server -run 'TestServersSchedule|TestServersListPullStateSkippedMarkers' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 5 (created here: `TestServersScheduleUnpinnedStartsNothing`, `TestServersScheduleUnlistedMachineStartsNothing` (REQ-074), `TestServersScheduleBusyIsSkipped`, `TestServersScheduleTrimWritesAuditFirst` (a failed audit write removes nothing), `TestServersListPullStateSkippedMarkers` (values `busy`, `waiting`, `cap-reached`, `low-disk`, `paused`, and `trimNote`: the state the screen reads is the state the doors read)).
4. `go test ./internal/remote/service -run 'TestPullOptsNewestFirst|TestPullOptsCapTruncatesPlanNotRefuses|TestPullOptsLimitsApplied' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 3 (created here: plan 3 GiB with cap 2 GiB is accepted and the newest files are kept; per-run limits applied; `MaxDuration` 0).
5. `go test -race ./internal/remote/keep ./internal/server -run '^(TestSchedulerOneInFlight|TestSchedulerQueuesNeverDrops|TestSchedulerNoDurationLimit|TestSchedulerStopsOnAppShutdown|TestSchedulerSkipsLowDisk|TestSchedulerPausesAfterThreeRefusals|TestTwoSchedulersOneFolder|TestServersScheduleUnpinnedStartsNothing|TestServersScheduleUnlistedMachineStartsNothing|TestServersScheduleBusyIsSkipped|TestServersScheduleTrimWritesAuditFirst)$' -count=1 -v 2>&1 | grep -c -- '--- PASS: '` prints 11 (the race detector runs the goroutine and lock tests created here, 7 in `internal/remote/keep` and 4 in `internal/server`; the names are listed so the count cannot be met by a pattern that matches nothing).
6. `grep -rn 'context.WithTimeout\|time.After(' internal/remote/keep internal/server/servers_schedule.go | wc -l` prints 0.
7. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0.
8. `bash tools/ci/prepush.sh` ends with the line `ready to push` (exit 0).

## Parity

- CLI: `unravis servers list` (state, `skipped` and `trimNote` shown), `unravis servers keep-current` (P-22).
- MCP: `servers_list` (state, `skipped`, `trimNote`); no scheduler control: `later: BL-955`.
- Code mode: `unravis.servers_list`; `later: BL-955`.
- Eval: eval 3 (`TestServersListPullStateSkippedMarkers`) proves the state the screen reads is the state the doors read.
