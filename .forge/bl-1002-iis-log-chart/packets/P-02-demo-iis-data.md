# P-02 Demo recording carries IIS request-log and pool-queue rows

Item folder: `.forge/bl-1002-iis-log-chart/` (context.md, decisions.md, spec.md, plan.md).

Wave W0 step 1. Release rc.84. Risk low. This packet owns `internal/server/blackbox_demo.go` for BL-1002 and BL-1003 (BL-1003 depends on it).

## Outcome
The demo Blackbox `web-a` (used by the e2e specs) records `iisLog` rows for three sites and `http` queue rows for three pools, so every state of both chart groups can be opened in a browser test. The rows are marked in the file as demo numbers, never as readings.

## Write scope
- `internal/server/blackbox_demo.go`
- `internal/server/blackbox_demo_iis_test.go` (new)

## Must not change
- Existing demo hosts, their names, CPU curves, dumps, events and markers (`bb-charts.spec.ts` and `bb-open-charts.spec.ts` read them); `internal/blackbox/*`.

## Changes
1. Add an option `IIS bool` to `simRec` (like `SQL bool`) and, when set for `web-a`, add to every sample an `IISLog` group (type `blackbox.IISLogGroup` in `internal/blackbox/iislog.go:83`; a site is `blackbox.IISLogSite` with `*IISLogCounts` and `*IISLogTimes`, read `iislog.go:96-135` first) with sites `W3SVC1` ("Default Web Site"), `W3SVC2` ("Orders API"), `W3SVC12` (no name). The three sites together cover, in different stretches: normal traffic; one stretch of 5xx with exact 503; one stretch of slow requests above 5 and 30 s; a `reset` row after a restart marker; a `rollover` row; a stretch with `noTimeTaken` (counts, no times); a stretch with `layoutUnverified` (counts, no times); a stretch with `behind` bytes; a stretch with `unreadable` and no counts; real zero requests in one stretch; and one stretch of about 30 minutes with no `iisLog` group at all (the demo's "reading was off" stretch for REQ-027). The six flag words are `reset`, `rollover`, `noTimeTaken`, `layoutUnverified`, `behind`, `unreadable` (constants `IISLogFlagReset`, `IISLogFlagRollover`, `IISLogFlagNoTime`, `IISLogFlagUnverified`, `IISLogFlagBehind`, `IISLogFlagUnreadable`).
2. Add `http` queue rows for pools `DefaultAppPool`, `OrdersPool`, `api.example.com pool` (dots in a name): size 0 almost always, one stretch where `OrdersPool` queues 40 to 400 with an age of 3 to 20, a rejected burst, and an `applicationQueueRequests` of 0.
3. A comment above the block: "Demo numbers. Not a reading of any server."
4. Tests (created here): `TestDemoIISRows` asserts the three sites, each of the six flag words at least once, a real zero, a row with no counts and a stretch with no `iisLog` group; `TestDemoHTTPPoolRows` asserts the three pools, the queueing stretch and the rejected burst.

## Proof
Unit tests only; the e2e proof is P-12.

## Depends on
Nothing. No lane file (`blackbox_demo.go` is in no lane of SHARED-RULES R1).

## Eval
1. `go test ./internal/server -run 'TestDemoIISRows|TestDemoHTTPPoolRows' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 2 (both created here).
2. `go test ./internal/server -run 'TestDemoRecordingCarriesWhatHappened|TestSeriesChartsEveryGroupAndNeverInventsValues' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 2 (existing tests, `blackbox_series_test.go:253` and `:86`; the demo hosts they read are unchanged).
3. `grep -c "Demo numbers. Not a reading" internal/server/blackbox_demo.go` is at least 1 (it is 0 before this packet).
4. `gofmt -l internal/server` prints nothing.
5. `git diff --name-only $BASE..HEAD` lists only paths from `## Write scope` (`$BASE` is the commit the builder branched from, written as `Base: <sha>` in the first commit message; SHARED-RULES R3).

## Parity
- CLI: no: demo data for tests only, not a feature
- MCP: no: demo data for tests only
- Code mode: no: demo data for tests only
