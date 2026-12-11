# P-03 Units of the queue lines, proven on UK-01

Item folder: `.forge/bl-1003-iis-queue-chart/` (context.md, decisions.md, spec.md, plan.md).

Wave W0 step 2 (waits for P-01's record). Release rc.84. Risk medium: if the live read shows seconds, every existing recording's age line changes its unit label (the values are not rewritten).

## Outcome
`maxQueueItemAge`, `arrivalRate` and `rejectedRequests` carry the unit the live read proved, in the series answer, on the screen and through the doors; labels say so in words ("seconds", "per second" or "running total"). If the live read shows the current labels are right, the packet only adds the test that pins them, with the live numbers cited. A unit the live read could not prove (`unknown` in the record) is left as it is and written as UNVERIFIED in the PR.

## Write scope
- `internal/server/blackbox_series.go` (`bbSeriesUnit` and the labels' unit words only)
- `internal/server/blackbox_series_http_units_test.go` (new)
- `internal/server/blackbox_series_test.go` (only the pinned unit expectation near line 245, if the unit changes)
- `internal/server/testdata/series-http-keys.json` (units added)
- `docs/mcp/contract-fragments/BL-1003-P-03.md` (new; only if a unit changes; SHARED-RULES R2)

## Must not change
- Anything outside `bbSeriesUnit` and the http label words; the sampler (`internal/blackbox/http.go`) and its kinds (a kind change is a recorder change and needs its own item and footprint note); `internal/mcp/contract.go` and `docs/mcp/CHANGELOG.md`.

## Changes
1. Read the three `Unit decided:` lines of `docs/blackbox/LIVE-CHECK-IISQUEUE-2026-12.md`. Set `bbSeriesUnit("maxQueueItemAge")` (`sec` or `ms`), `arrivalRate` (`perSec` if per second, else `count`) and `rejectedRequests` (`perSec` or `count`) to what each line says. A line that says `unknown` changes nothing for that counter.
2. If the live read shows the recorder stores a running total for `rejectedRequests` or a value that is not what the label says, write that in the packet's PR and open a backlog item for the recorder; the series label tells the truth meanwhile (REQ-003).
3. If the empty-queue value is negative with a good status (engine passes it, `internal/blackbox/engine.go:143-148`), open a backlog item for the recorder; the series answer must not draw it: until then drop negative `maxQueueItemAge` points in the series builder only if the live read shows them (UNVERIFIED now).
4. Test created here, `TestHTTPQueueUnits`: reads the three `Unit decided:` lines from `../../docs/blackbox/LIVE-CHECK-IISQUEUE-2026-12.md` and asserts `bbSeriesUnit` of each counter equals the decided unit (sec, ms, perSec; `total` and `count` both map to `count`), skips a counter whose line says `unknown` with `t.Log("UNVERIFIED: <name>")`, and asserts the label of each line names its unit in words.
5. Fragment (only if a unit changed): "group http: unit of <counter> is now <unit> (it was <old>); values are not rewritten."

## Proof
Tests with the live read's values; the live read itself is P-01.

## Depends on
P-01, P-02. Lane S (SHARED-RULES R1): after BL-1003 P-02 (the same file, `blackbox_series.go`), before BL-1004 P-01. Successor: BL-1009 P-17 folds this packet's contract fragment and merges after this packet (SHARED-RULES R2). (Only if a unit changes and a fragment is written.)

## Eval
1. `go test ./internal/server -run TestHTTPQueueUnits -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 1 (created here).
2. `go test ./internal/server -run 'TestBBSeriesUnitMsNeedsCapitalMs|TestSeriesUnitsSkipsAndPartialCover' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 2 (existing, `blackbox_series_test.go:171,203`; edit the pinned `maxQueueItemAge` expectation at line 245 only if the unit changes, and say so in the PR).
3. `grep -c '^Unit decided: ' docs/blackbox/LIVE-CHECK-IISQUEUE-2026-12.md` prints 3, and `grep -c '^Unit decided: .* = unknown$' docs/blackbox/LIVE-CHECK-IISQUEUE-2026-12.md` prints N, where N is the number of units still unproven; the PR names each of those N as UNVERIFIED.
4. `gofmt -l internal/server` prints nothing.
5. `git diff --name-only $BASE..HEAD` lists only paths from `## Write scope` (`$BASE` is the commit the builder branched from, written as `Base: <sha>` in the first commit message; SHARED-RULES R3).

## Parity
- CLI: `unravis blackbox series --group http` (unit field in `-o json`)
- MCP: `blackbox_get_series` (group `http`, field `unit`)
- Code mode: `unravis.blackbox_get_series`
Eval: P-04's test asserts the same units through the tool.
