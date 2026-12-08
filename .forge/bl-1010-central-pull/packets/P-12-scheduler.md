# P-12 The keep-current scheduler

Wave: W1.4. Risk: high (starts reads on its own; Opus review P-20). Release: rc.85. Covers REQ-032 to REQ-036, REQ-040, REQ-041, REQ-044, REQ-045, REQ-074 and D-4 A.

## Outcome

While the app is open, a due machine is pulled into its stable folder at low priority, one machine at a time, with the owner's rate and byte cap, newest files first, resuming where the last run stopped. A missed run is run once on the next open. Nothing is started for an unpinned key or an unlisted machine. No time limit exists.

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

## Changes

1. Loop wakes at most once a minute, compares `now` with `lastPullAt + interval` for each machine with the choice on (REQ-044), and puts due machines in a FIFO queue (REQ-033). No network call is made by the wake-up.
2. One in flight across all machines, and none for a server that already has a running manual job (`srvJobs.add` busy answer means wait, record `skipped: busy`).
3. Plan: `BuildPlan` lists files oldest first and refuses a plan over `PerJob` (`plan.go:121-124`), so `pullopts.go` calls it with the default `PerJob` ceiling and the owner's `Since` (now minus the window), sorts the files newest first, and cuts the list at the byte cap itself, recording `skipped: cap-reached`; a cap smaller than the plan is therefore never a refusal.
4. Run: `Parallel` 1, `BytesPerSec` = the setting, `PerJob` = the byte cap, files newest first, `WithLowPriority(ctx)` when D-8 A holds, stable folder (P-07), the audit lines of a scheduled run carry actor `schedule` (a value P-06 adds: the app acting on a choice the owner made earlier), verb `pull-start`, reason `Scheduled run.`.
5. A run that reaches the cap ends `stopped` with `skipped: cap-reached`; the next due time is one interval later, or at once if files remain and the owner turned on "catch up" (not in this packet: next run resumes at its normal time).
6. After the run, call `pull.Trim` (P-08) with the window, and update the saved Blackbox through P-07's function.
7. On app start, a machine whose last pull is older than twice its interval runs once (REQ-036), not once per missed interval.
8. No `context.WithTimeout` and no `time.After` as a limit anywhere in the package; sleeping uses an injectable clock.

## Proof

- Real data path: tests use a fake clock and the fake `ServersService`; the live run is P-21 step 5 on UK-01 with the app open for one interval.
- Closed-app behavior (D-4 B) is not built; the screen says "behind" after a reopen until the run completes.

## Depends on

P-07, P-08, P-09, P-10, P-11.

## Eval

1. `go test ./internal/remote/keep -run 'TestScheduler' -count=1` passes: `TestSchedulerOneInFlight`, `TestSchedulerQueuesNeverDrops`, `TestMissedRunsRunOnce`, `TestCapReachedIsStoppedNotFailed`, `TestSchedulerNoDurationLimit` (asserts `Limits.MaxDuration == 0`), `TestSchedulerStopsOnAppShutdown`.
2. `go test ./internal/server -run 'TestServersSchedule' -count=1` passes: unpinned host key and unlisted machine start nothing (REQ-074); a busy server is recorded as `skipped: busy`.
3. `go test -race ./internal/remote/keep ./internal/server -run 'TestScheduler|TestServersSchedule' -count=1` passes (goroutines and locks are added).
4. `grep -rn 'context.WithTimeout\|time.After(' internal/remote/keep internal/server/servers_schedule.go | wc -l` is 0.
5. `go test ./internal/remote/service -run 'TestPullOpts' -count=1` passes: `TestPullOptsNewestFirst`, `TestPullOptsCapTruncatesPlanNotRefuses` (plan 3 GiB, cap 2 GiB, plan accepted, newest files kept), per-run limits applied, `MaxDuration` 0.
6. `go test ./internal/server -run 'TestServersListPullState' -count=1` passes with `skipped` values `busy`, `waiting`, `cap-reached` (REQ-045).
7. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0
8. `bash tools/ci/prepush.sh` ends with the line `ready to push` (exit 0)

## Parity

- CLI: `unravis servers list` (state and `skipped` shown), `unravis servers keep-current` (P-14).
- MCP: `servers_list` (state and `skipped`); no scheduler control: `later: BL-955`.
- Code mode: `unravis.servers_list`; `later: BL-955`.
- Eval: eval 6 above proves the state the screen reads is the state the doors read.
