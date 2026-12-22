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

## Review findings (second commit, "BL-621: address review findings")
1. Busy only on ErrAlreadyRunning. runner.go Execute sets Busy only for errors.Is(err, ErrAlreadyRunning); any other lock
   error says "Setup could not check whether another Unravis setup is running" with its own Fix. preflight.go: a lock error
   that is not ErrAlreadyRunning fails as its own check "setup-lock", not "other-setup". Tests:
   TestBL621_ALockErrorThatIsNotAnotherSetupIsNotBusy (before: Execute Busy=true with "Another Unravis setup" message),
   TestBL621_UnattendedUpdateWithABrokenLockStillWritesTheFailedResult (before: no result written).
2. Busy only when other-setup is the only failed check (proto.go otherSetupRunning). Tests:
   TestBL621_OtherSetupRunningOnlyWhenItIsTheOnlyFailedCheck, TestBL621_PerformIsBusyOnlyWhenTheOtherSetupIsTheOnlyFailedCheck
   (both failed before). Off Windows the program folder has no drive letter, so "disk-app" also fails in every Perform on
   the fake PC; the two Perform tests that need Busy=true (TestBL621_PerformMarksTheOtherSetupPreflightBusy,
   TestBL621_UnattendedUpdateThatLostTheLockWritesNoResultAndStartsNothing) now requireWindows, as the other full-flow tests
   do; the rule itself is covered everywhere by the otherSetupRunning table test.
3. launchSetup's post-start bookkeeping is awaitStart (setupalive.go, platform-neutral); launchSetup returns
   awaitStart(cmd.Wait, silentApply, launchGrace). Test: TestBL621_LaunchCountsOnlyTheSilentApplyItStarted.
4. Only LaunchSilent/LaunchSilentReopen are counted (launchSetup's silentApply flag); a counted process older than
   setupRunningLimit (2 hours; the setup program's own waits are 10 and 5 minutes, launchedLimit is 20) no longer counts.
   Test: TestBL621_SetupRunningEndsAfterTheHardLimit (setupClock package variable).
5. main.go afterUnattended comment now describes both paths: preflight finds the lock within launchGrace (the app reports
   "the setup program closed right away" and the automatic apply retries on a later tick), or a slow start / Execute losing
   the lock (the app's 20-minute time limit ends the wait). The app's message is unchanged.

## Not done
- Not seen on a real PC (the tick needs that). A setup process that hangs keeps the state "launched" for at most
  setupRunningLimit (2 hours), then the time limit ends the wait.
- No Windows test starts a real process through launchSetup; the silentApply flag per Launch* is checked by reading only.
