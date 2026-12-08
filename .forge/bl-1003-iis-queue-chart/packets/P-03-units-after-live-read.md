# P-03 Units of the queue lines, proven on UK-01

Wave W0b (waits for P-01's record). Release rc.84. Risk medium: if the live read shows seconds, every existing recording's age line changes its unit label (the values are not rewritten).

## Outcome
`maxQueueItemAge`, `arrivalRate` and `rejectedRequests` carry the unit the live read proved, in the series answer, on the screen and through the doors; labels say so in words ("seconds", "per second" or "running total"). If the live read shows the current labels are right, the packet only adds the tests that pin them, with the live numbers cited.

## Write scope
- `internal/server/blackbox_series.go` (`bbSeriesUnit` and the labels' unit words only)
- `internal/server/blackbox_series_http_units_test.go` (new)
- `internal/server/blackbox_series_test.go` (only the pinned unit expectation near line 245, if the unit changes)
- `internal/server/testdata/series-http-keys.json` (units added)

## Must not change
- Anything outside `bbSeriesUnit` and the http label words; the sampler (`internal/blackbox/http.go`) and its kinds (a kind change is a recorder change and needs its own item and footprint note).

## Changes
1. Read `docs/blackbox/LIVE-CHECK-IISQUEUE-2026-12.md` for the three answers. Set `bbSeriesUnit("maxQueueItemAge")` (expected `sec`), `arrivalRate` (`perSec` if per second) and `rejectedRequests` (`perSec` or `count`).
2. If the live read shows the recorder stores a running total for `rejectedRequests` or a value that is not what the label says, write that in the packet's PR and open a backlog item for the recorder; the series label tells the truth meanwhile (REQ-003).
3. If the empty-queue value is negative with a good status (engine passes it), open a backlog item for the recorder; the series answer must not draw it: until then drop negative `maxQueueItemAge` points in the series builder only if the live read shows them (UNVERIFIED now).

## Proof
Tests with the live read's values; the live read itself is P-01.

## Depends on
P-01, P-02.

## Eval
1. `go test ./internal/server -run 'TestHTTPQueueUnits' -count=1` passes.
2. `go test ./internal/server -run 'TestBBSeriesUnitMsNeedsCapitalMs|TestSeriesUnitsSkipsAndPartialCover' -count=1` passes (edit the pinned `maxQueueItemAge` expectation at `blackbox_series_test.go:245` only if the unit changes, and say so in the PR).
3. `grep -n "maxQueueItemAge" internal/server/blackbox_series.go | wc -l` is at least 1 and the unit string matches the line "Unit decided:" in `docs/blackbox/LIVE-CHECK-IISQUEUE-2026-12.md` (`grep -c "Unit decided:" docs/blackbox/LIVE-CHECK-IISQUEUE-2026-12.md` is at least 1).
4. `gofmt -l internal/server` prints nothing.

## Parity
- CLI: `unravis blackbox series --group http` (unit field in `-o json`)
- MCP: `blackbox_get_series` (group `http`, field `unit`)
- Code mode: `unravis.blackbox_get_series`
Eval: P-04's test asserts the same units through the tool.
