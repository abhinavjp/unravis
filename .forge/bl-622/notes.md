# BL-622 notes (workstream 3, branch external3/bl-622)

Item: review nits from #353 (902da3c7f, RV-BB-1 / W-04) on the Blackbox slow host read.

## Nit 1: busy rounds count toward the step-up — ruled out
- The adaptive host budget (hostStep, noteHost, hostLimit; 1x/2x/4x after 3 slow rounds) was removed by
  BL-813 (aef5d60ca, 2026-11-29). The host read now runs in its own worker slot
  (internal/blackbox/group_collector.go, collect): a round waits for it at most until the round deadline; a read
  still in flight from an earlier round marks the round `host: busy` and is not waited for. No history is kept.
- Test: TestBL622BusyHostRoundsFeedNoStepUp (internal/blackbox/bl622_test.go): 10 busy rounds, the late read lands,
  then a 2 s read in a 100 ms round is still cut at the deadline (as on a fresh collector) and the budget is unchanged.

## Nit 2: a host that stays slow fills the 200-event ring — fixed
- Still held: host-still-slow every 15 min (failureEventEvery, recorder.go failureEvent) plus a throttled
  `still-running:host` marker every 10 min (throttle.go recordThrottled) = 10 events/hour; the manifest kept the
  newest 200 of any kind (store.go event), so after ~20 h the rare events (the one before, host-slow, ...) were gone.
- Failing test first: TestBL622HostThatStaysSlowDoesNotPushOtherEventsOut (3 days of busy 15-min rounds through a real
  recorder and store). Before the fix: diag-log-stopped at +0, host-slow at +0 and diag-log-resumed at +36h were
  pushed out (200 events, 199 repeats).
- Fix: store.go trimEvents — when the window is over 200, the oldest repeat events go first (host-still-slow,
  collect-still-failing, write-still-failing, throttled); only when too few repeats are left do the oldest of any kind
  go. Same idea as makeRoomForScheduledLocked for scheduled markers. Also TestBL622TrimEventsDropsRepeatsFirst.
- Choice to review: throttled markers of every reason are treated as repeats (they are all rate-limited repeats of an
  ongoing condition), and so are the collect/write still-failing kinds, which have the same flood.

## Nit 3: `isHostLine` and dotless keys — ruled out
- isHostLine is still in web/src/lib/blackboxSeries.ts:381 (`!key.includes('.') && key !== 'diskFreePct'`).
  The review note (BACKLOG RV-BB-1) was that it treats any dotless key except diskFreePct as a host line.
- Dotless series keys come only from top-level sample numbers (bbJoin/walk prefixes every group key; events, procs,
  sqlDmv, sqlLog, iisLog keys are prefixed) plus netInBps/netOutBps. Every top-level number except v, seq and
  diskFreePct is written only by the host read (collector.go HostCollector.Collect, hostTotals, procChurn).
- Tests: TestBL622DotlessKeysAreTheHostRead (reflection list of top-level numbers pinned; a busy round has none of
  them, a landed read has all) and TestBL622DotlessSeriesKeysAreHostLines (internal/server/
  blackbox_series_bl622_test.go: every field and group filled, the dotless line keys are exactly the host numbers and
  diskFreePct). A new top-level number fails the first test until someone checks the web rule.
- The web test (web/tests/blackbox.charts.test.cjs) was not changed: web/node_modules (typescript) is not installed
  here, so it could not be run.

## Checks
- gofmt -l: empty; go vet and GOOS=windows go vet on internal/blackbox and internal/server: clean.
- go test -count=1 ./internal/blackbox/ (full) and ./internal/server/ (full): ok.
- Unit tests only, not seen on a live recorder.
