# BL-621 notes (workstream 3, branch external3/bl-621)

Item: review follow-ups from the factory sweep on #347 (2e370193f, RV-SUP-1: a launched update with no result times out to
ready). S1 and S2 of that review are already in internal/server/updater_launched_test.go; this item is S3 and S4.

## S3: afterUnattended after a lost setup lock — fixed
- Still held. The one-setup-at-a-time lock (setup.System.Lock, Global\UnravisSetupRun) is taken in two places: preflight
  (internal/setup/preflight.go:90, check "other-setup") and Runner.Execute (internal/setup/runner.go:186). Both end in
  OutcomePreflightFailed with nothing to tell it apart, so cmd/unravis-setup afterUnattended (main.go:355) wrote a
  "failed" update-result (covering the other setup's own note) and started unravis.exe when it was not running (in the
  middle of the other setup's work).
- Fix: setup.Result.Busy (runner.go:88), set by Execute when the lock is held and by Perform when preflight's
  "other-setup" check failed (proto.go:58 otherSetupRunning). afterUnattended returns early on Busy: no note, no start, a
  log line. With no note, the app's #347 time limit lets the automatic apply try again later.
- Failing tests first:
  - TestBL621_UnattendedUpdateThatLostTheLockWritesNoResultAndStartsNothing (cmd/unravis-setup/lostlock_test.go): a real
    `--silent --upgrade --close-app --expect-*` run on the fake PC with the lock held. Before: unravis.exe started and a
    "failed" note written.
  - TestBL621_AfterUnattendedLeavesTheNoteAndTheAppAloneWhenBusy: before, started 1 time and the other note replaced.
  - TestBL621_ExecuteMarksALostLockBusy, TestBL621_PerformMarksTheOtherSetupPreflightBusy (internal/setup/lostlock_test.go).

## S4: setupAlive wired — fixed
- Still held: Updater.setupAlive (internal/server/updater.go:74) was nil in production ("the time limit alone decides"),
  so a setup still working after launchedLimit (20 min) was taken for lost and a second one could start (which would
  then find the lock held, see S3).
- Fix: internal/update/setupalive.go WatchSetup/SetupRunning counts the setup programs this app started until their
  process ends; launchSetup (launch_windows.go:110) follows its process with it, and NewUpdater sets
  setupAlive = update.SetupRunning (updater.go:86). After an app restart it says false and the time limit decides.
- Tests: TestBL621_NewUpdaterWaitsForTheSetupProgramItStarted (internal/server/updater_setupalive_test.go; before:
  "NewUpdater left the setup probe unwired"), TestBL621_SetupRunningUntilTheStartedSetupEnds (internal/update).

## Not done
- Not seen on a real PC (the tick needs that). A setup process that hangs forever keeps the state "launched"; that was
  already the accepted design of TestNoTimeoutWhileTheSetupProgramIsStillRunning.
