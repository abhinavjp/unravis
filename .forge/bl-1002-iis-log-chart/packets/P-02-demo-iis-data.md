# P-02 Demo recording carries IIS request-log and pool-queue rows

Wave W0a. Release rc.84. Risk low. This packet owns `internal/server/blackbox_demo.go` for BL-1002 and BL-1003 (BL-1003 depends on it).

## Outcome
The demo Blackbox `web-a` (used by the e2e specs) records `iisLog` rows for three sites and `http` queue rows for three pools, so every state of both chart groups can be opened in a browser test. The rows are marked in the file as demo numbers, never as readings.

## Write scope
- `internal/server/blackbox_demo.go`
- `internal/server/blackbox_demo_iis_test.go` (new)

## Must not change
- Existing demo hosts, their names, CPU curves, dumps, events and markers (`bb-charts.spec.ts` and `bb-open-charts.spec.ts` read them); `internal/blackbox/*`.

## Changes
1. Add an option `IIS bool` to `simRec` (like `SQL bool`) and, when set for `web-a`, add to every sample: an `IISLog` group with sites `W3SVC1` ("Default Web Site"), `W3SVC2` ("Orders API"), `W3SVC12` (no name), covering: normal traffic; one stretch of 5xx with exact 503; one stretch of slow requests above 5 and 30 s; a `reset` row after a restart marker; a `rollover` row; one site with `noTimeTaken` (counts, no times); one with `behind` bytes; one with `unreadable` and no counts; real zero requests in one stretch.
2. Add `http` queue rows for pools `DefaultAppPool`, `OrdersPool`, `api.example.com pool` (dots in a name): size 0 almost always, one stretch where `OrdersPool` queues 40 to 400 with an age of 3 to 20, a rejected burst, and an `applicationQueueRequests` of 0.
3. A comment above the block: "Demo numbers. Not a reading of any server."

## Proof
Unit test only; the e2e proof is P-12.

## Depends on
Nothing.

## Eval
1. `go test ./internal/server -run TestDemoIISRows -count=1` passes (asserts the three sites, the six flags appear at least once, the pools, a real zero and a row with no counts).
2. `go test ./internal/server -run 'TestBlackbox|TestBBDemo' -count=1` passes (existing demo tests unchanged).
3. `grep -c "Demo numbers. Not a reading" internal/server/blackbox_demo.go` is at least 1.
4. `gofmt -l internal/server` prints nothing.

## Parity
- CLI: no: demo data for tests only, not a feature (longer than 12 characters).
- MCP: no: demo data for tests only.
- Code mode: no: demo data for tests only.
