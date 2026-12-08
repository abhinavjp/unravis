# P-04 Series group `services` and the change list in the shared server code

**Wave** W0 step 2 (parallel with P-02, P-07, P-08, P-09). **Release** rc.84. **Risk** medium (changes the answer all three doors read). **Spec** REQ-002 (read side), REQ-004, REQ-011, REQ-012, REQ-015 (names in lines).

## Outcome

The dashboard's series route knows the group `services`. For a window it returns the two lines per service (state with the unit `state`, and restarts), with plain labels and gaps where nothing was recorded, and it returns the list of changes (`serviceChanges`). Every door reads this one answer, so they cannot disagree.

## Write scope

- `internal/server/blackbox_series.go` (add `services` to `bbSeriesGroups`, a hook that feeds the new builder, a field `ServiceChanges` on the answer)
- `internal/server/blackbox_series_services.go` (new: lines, labels, unit, gap rule, the change list, the line cap rule)
- `internal/server/blackbox_series_services_test.go` (new)
- `internal/server/blackbox_series_test.go` (only the group count assertion, if it needs the new number)

## Must not change

- The iisLog builder and its files.
- Any existing key, label or unit of another group.
- The manifest `Markers` rule (REQ-010: no manifest events for changes).
- The route's input body and its limits.

## Changes

1. `bbSeriesGroups` gains `services` after `events` so that the picker order and the cover counts include it. Cover counts (read, missing, slow, busy) are produced like every group.
2. A builder file in the pattern of `blackbox_series_iislog.go`: per service `services.<name>.state` (a missing round is absent, never 0; state 0 is "not installed", drawn as a value) and `services.<name>.restarts`; unit `state` for the first and `count` for the second; the label gives the plain word list and, for the default services, the fixed friendly name from a table in code (names only; no text from Windows). Keys are built from the recorded `name` only after the safe-name check of P-01; a row that fails it is dropped and counted as `unreadable` in the group cover.
3. `serviceChanges`: from the samples of the window, each distinct (service, `changedAt`) pair gives one entry (`recordId`, `t`, `service`, `state`, `from`, `restart`, `exitCode`), sorted by time, at most 100, with `truncated`. The recordId has the same shape as other record ids (`<blackbox id>:<kind>:<UTC time>:<hash>`) and is stable between reads.
4. Line cap: with more lines than the answer allows, the restarts lines are dropped before any state line and `truncated` is set.
5. Privacy test inside this packet: the six markers of P-01 planted in a recorded sample are absent from the whole JSON answer.

## Proof

Evals below. Cross-check by hand once: build a window from a fake recording of three rounds (running, stopped, running) and read the answer: two changes, `restarts` 1, the lines carry gaps where no sample exists.

## Depends on

P-01 (the `Sample.Services` type and the safe-name rule).

## Eval

1. `go test ./internal/server -run 'TestBlackboxSeriesServices|TestBlackboxServiceChanges' -count=1` exits 0 and lists these names: `TestBlackboxSeriesServices`, `TestBlackboxSeriesServicesGapIsNotStopped`, `TestBlackboxSeriesServicesLineCap`, `TestBlackboxSeriesServicesPrivacy`, `TestBlackboxServiceChanges`.
2. `go test ./internal/server -run 'TestBlackboxSeries' -count=1` exits 0 (no other group changed).
3. `grep -c '"services"' internal/server/blackbox_series.go` is at least 1.
4. `grep -n -E "EventServiceChange|s\.event\(" internal/server/blackbox_series_services.go` prints nothing (no manifest event is written or invented for changes).
5. `go vet ./internal/server` exits 0.
6. `go test ./internal/server -run 'TestBBRS3RoutesHaveParityEntry' -count=1` exits 0 (no new route was added; `internal/server/testdata/parity-routes.txt` needs no line).

## Parity

- CLI: `unravis blackbox series --group services` and `unravis blackbox events` (both commands exist; this packet puts the data they read in the shared answer; P-05 names the group in their help and proves the same answer).
- MCP: `blackbox_get_series` (group `services`) and `blackbox_get_events` (`serviceChanges`), completed by P-05.
- Code mode: `unravis.blackbox_get_series` and `unravis.blackbox_get_events`, completed by P-05 (typings) and P-10 (regeneration).
