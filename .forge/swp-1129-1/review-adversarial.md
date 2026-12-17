# SWP-1129-1 adversarial review: findings and their state

Source of the findings: `external/HANDOVER.md` (integration worktree), "What is left", item 2. The review itself was done
in an earlier session and its text was never written into this worktree. Every "What it said" line below is
**reconstructed from handover; the reviewer's original text was not kept**. Only the handover's one-line summary of each
finding is known; anything more specific is marked as this round's reading of it.

Each state was checked against the code on branch `external/swp-1129-1` on 2026-12-17, not taken from the checkpoint's
commit message.

| Id | Severity | What it said (reconstructed from handover) | State |
|---|---|---|---|
| M1 | MUST | Read the snapshot before starting the walk: a scheduler race let the sample that starts a walk carry that walk's catalogue. | Fixed, and now tested deterministically |
| S2 | SHOULD | Split the defers in the walk goroutine. | Fixed, tested |
| S3 | SHOULD | Test with the real `Recorder.stop`. | Fixed, tested |
| S4 | SHOULD | Unit tests of the stop channel. | Fixed, tested |
| S5 | SHOULD | Goroutine and select guard. | Fixed, tested (one test added this round) |
| S6 | SHOULD | Rate-limited diagnostics. | Fixed, tested |
| S7 | SHOULD | Commit the footprint document. | Fixed |
| S8 | SHOULD | Wording. | Fixed this round (what is checkable) |

## M1 (MUST): read the snapshot before starting the walk

- What it said (reconstructed from handover; the reviewer's original text was not kept): read the walk snapshot before
  starting a new walk; with the old order a scheduler race could make the sample that starts a walk carry the
  catalogue that same walk produced.
- State: **fixed**.
  - Code: `internal/blackbox/recorder.go`, `Recorder.Tick`, the `Record.LogsCatalogue` block: `r.walk.snapshot()` is
    read first, then `r.walk.start(r.logRoots)`.
  - Tests: `TestRecorderLogsCatalogueOnFirstAndEveryFiveMinutes` and `TestRecorderLogsCatalogueIncludesExtraRoots`
    (`recorder_test.go`) check sample by sample that the starting sample carries nothing. With the real goroutine they
    only catch the wrong order when the walk happens to finish first, so this round added
    `TestTickReadsTheWalkSnapshotBeforeStartingTheWalk` (`recorder_test.go`). It uses a new seam,
    `logsWalk.spawn` (`internal/blackbox/logs_walk.go`; `go f()` in production), to run the walk to its end before
    `start` returns. With the order swapped by hand it failed 50 of 50 runs
    (`.forge/swp-1129-1/red-m1-deterministic.log`); with the committed order it passed 50 of 50, also under `-race`
    (`green-m1-deterministic.log`).

## S2: split the defers

- What it said (reconstructed from handover; the reviewer's original text was not kept): split the walk goroutine's
  defers. This round's reading: one defer that both recovered and wrote the log line meant a panic in that write would
  skip clearing the in-flight mark, freezing the catalogue for the life of the process.
- State: **fixed**.
  - Code: `internal/blackbox/logs_walk.go`, `logsWalk.run`: the state-clearing defer is registered first (runs last),
    the recovering defer second; `logsWalk.note` also recovers around the diagnostics write.
  - Tests: `TestLogsWalkPanicWritesOneDiagLineAndClearsTheState` (state cleared, next walk starts, one line written);
    added this round, `TestLogsWalkPanicInsideTheDiagWriteStillClearsTheState` (the diagnostics clock panics while the
    panic line is written). Checked by hand: with the recover in `note` removed the test process dies with the panic.
  - Limit: because `note` recovers, a panic cannot reach the split itself today; the split is the second guard and no
    test can trigger it alone without removing the first.

## S3: a test of the real `Recorder.stop`

- What it said (reconstructed from handover; the reviewer's original text was not kept): test the stop path through
  the real `Recorder.stop`, not only `logsWalk.close`.
- State: **fixed**.
  - Code: `internal/blackbox/recorder.go`, `Recorder.stop` calls `r.walk.close()` first and never waits for the walk.
  - Test: `TestLogsWalkEndsWhenTheRecorderStops` (`logs_walk_test.go`) holds the walk in the `logReadDir` seam, calls
    `g.r.stop("stopped")`, requires it to return within 5 s, then checks the walk ends, publishes nothing and no new
    walk starts.

## S4: unit tests of the stop channel

- What it said (reconstructed from handover; the reviewer's original text was not kept): unit-test the stop channel
  added to the scan.
- State: **fixed**.
  - Code: `internal/blackbox/logs.go`, `catalogueLogsStatus(roots, stop)`, `halt()` checked before opening a folder and
    at the top of each batch.
  - Tests (`logs_test.go`): `TestCatalogueLogsStatusIsTheScanWithANilStop` (a nil stop never cancels and the result is
    the public scan's), `TestCatalogueLogsStatusStopsAtTheNextBoundaryWhenStopCloses` (subtests batch1, batch2,
    batch3, before a subfolder, before the next root).

## S5: goroutine and select guard

- What it said (reconstructed from handover; the reviewer's original text was not kept): a goroutine and select guard.
  This round's reading: tests must not hang on a regression (a select with a timeout around the tick) and must prove
  no walk goroutine is left behind.
- State: **fixed**.
  - Select guard: `tickWithin` (`logs_walk_test.go`) runs the tick on its own goroutine and fails after 5 s instead of
    blocking until the `go test` timeout; the stop test has the same guard around `Recorder.stop`.
  - Goroutine guard: `heldWalk`'s cleanup and every walk test's cleanup close the walk and require `idle(30 s)`, so a
    walk left running fails the test.
  - Gap closed this round: nothing tested `close` racing `start`. Added
    `TestLogsWalkCloseRacingStartLeavesNoWalkRunning` (`logs_walk_test.go`): 200 rounds releasing `start` and `close`
    together on a walk whose scan only ends when stop closes; no walk outlives close, nothing is published, no later
    start begins a walk, a second close is a no-op. Passes under `-race`. A walk started after close is also refused
    in `TestLogsWalkEndsWhenTheRecorderStops`.
  - Code: `logsWalk.start` checks `closed` and copies `stop` under the same lock `close` takes, so a walk that starts
    before close receives the channel close later closes.

## S6: rate-limited diagnostics

- What it said (reconstructed from handover; the reviewer's original text was not kept): the walk's diagnostics must be
  rate limited.
- State: **fixed**.
  - Code: `logsWalk.slowNote` (`logs_walk.go`), called by `Recorder.Tick`: one fixed-words line once a walk has been in
    flight for more than 2 x `logsEvery`, then at most once per `logsEvery` while the same walk stays in flight, never
    for a walk that has ended. The panic line is written at most once per walk, and walks start at most once per
    `logsEvery` (5 minutes). The truncated line is written only when the truncation state changes.
  - Test: `TestLogsWalkInFlightTooLongIsReportedRateLimited` (`logs_walk_test.go`); the panic line count is checked in
    `TestLogsWalkPanicWritesOneDiagLineAndClearsTheState`.

## S7: commit the footprint document

- What it said (reconstructed from handover; the reviewer's original text was not kept): commit the footprint
  document.
- State: **fixed**. `docs/blackbox/SWP-1129-1-footprint.md` carries the second-step section and the allocation
  measurement, committed in `bcb57399`. This round corrected one sentence and the test list (S8).

## S8: wording

- What it said (reconstructed from handover; the reviewer's original text was not kept): wording. The specific
  sentences the reviewer meant are not known.
- State: **fixed where it could be checked**. This round checked the comments and documents of the change against the
  code and corrected what was wrong or missing:
  - `docs/blackbox/SWP-1129-1-footprint.md`: "the next sample carries it" was only true when the walk finished in
    time; it now says the first sample after the walk finished carries it. The "Tests that hold it" list now names
    every SWP-1129-1 test.
  - `internal/blackbox/recorder.go`: `RecorderOptions.ExtraLogRoots` now says it is called on the walk goroutine and
    must be safe for concurrent use; `Recorder.Run` now says a Recorder runs once.
  - `.forge/swp-1129-1/notes.md`: the evidence list named `green-vet.log`, which did not exist; it is now written, and
    `green-race.log`, which was empty, now holds the `-race` run of this round.
  - Not checkable: any sentence the reviewer flagged that is not among these.

## Other checks this round (not review findings)

- Recorder reuse after `stop()`: not possible in this code base; see `notes.md`, "Review fix round".
- `ExtraLogRoots` from the walk goroutine: `SourcesKeeper.LogRoots` reads `Doc()` under the keeper's `RWMutex`, the
  keeper publishes a whole new document on each refresh and never writes a published one, and `LogRoots` and
  `MergeLogRoots` build new slices. No fix needed. Held by `TestKeeperLogRootsIsSafeFromTheWalkGoroutine`
  (`sources_logroots_test.go`, under `-race`); checked by hand that removing the `RLock` in `Doc` makes `-race` fail it.
