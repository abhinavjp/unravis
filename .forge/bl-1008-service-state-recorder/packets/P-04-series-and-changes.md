# P-04 Series group `services`, the change list and the notes in the shared server code

**Item folder** `.forge/bl-1008-service-state-recorder/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root. `$BASE` is the commit the builder branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).
**Wave** W0 step 2 (parallel with P-02). **Release** rc.84. **Risk** medium (changes the answer all three doors read). **Spec** REQ-002 (read side), REQ-004, REQ-011, REQ-012, REQ-015 (names in lines), REQ-026.

## Outcome

The dashboard's series route knows the group `services`. For a window it returns the two lines per service (state with the unit `state`, and restarts), with plain labels and gaps where nothing was recorded, the list of changes (`serviceChanges`) and the short notes (`serviceNotes`: names the owner added that were not found, names left out by the 16-row cap). Every door reads this one answer, so they cannot disagree.

## Write scope

- `internal/server/blackbox_series.go` (add `services` to `bbSeriesGroups`, a hook that feeds the new builder, the fields `ServiceChanges` and `ServiceNotes` on the answer)
- `internal/server/blackbox_series_services.go` (new: lines, labels, unit, gap rule, the change list, the notes, the line cap rule)
- `internal/server/blackbox_series_services_test.go` (new)
- `internal/server/blackbox_series_test.go` (only the group count assertion, if it needs the new number)

## Must not change

- The iisLog builder and its files.
- Any existing key, label or unit of another group.
- The manifest `Markers` rule (REQ-010: no manifest events for changes).
- The route's input body and its limits.

## Changes

1. `bbSeriesGroups` gains `services` after `events` so that the picker order and the cover counts include it. Cover counts (read, missing, slow, busy) are produced like every group.
2. A builder file in the pattern of `blackbox_series_iislog.go`: per service `services.<name>.state` (a missing round is absent, never 0; state 0 is "not installed", drawn as a value) and `services.<name>.restarts`; unit `state` for the first and `count` for the second; the label gives the plain word list and, for the default services, the fixed friendly name from a table in code (names only; no text from Windows). Keys are built from the recorded `name` only after the safe-name check of P-01 (letters, digits and `_ . $ - #`, 1 to 64 characters); a row that fails it is dropped and counted as `unreadable` in the group cover.
3. `serviceChanges`: from the samples of the window, each distinct (service, `changedAt`) pair gives one entry (`recordId`, `t`, `service`, `state`, `from`, `restart`, `exitCode`), sorted by time, at most 100, with `truncated`. The recordId has the same shape as other record ids (`<blackbox id>:<kind>:<UTC time>:<hash>`) and is stable between reads.
4. `serviceNotes`: `{notFound: [names], leftOut: [names]}` taken from the newest sample of the window that holds the block (REQ-026); names that fail the safe-name check are dropped from the lists and counted.
5. Line cap: with more lines than the answer allows, the restarts lines are dropped before any state line and `truncated` is set.
6. Privacy test inside this packet: the six markers `PLANTED_BINARY_PATH`, `PLANTED_CMDLINE`, `PLANTED_ACCOUNT`, `PLANTED_SID`, `PLANTED_DISPLAY`, `PLANTED_DESCRIPTION` planted in a recorded sample (as extra JSON fields and inside a name) are absent from the whole JSON answer.

## Proof

Evals below. Cross-check by hand once: build a window from a fake recording of three rounds (running, stopped, running) and read the answer: two changes, `restarts` 1, the lines carry gaps where no sample exists.

## Depends on

- P-01 (the `Sample.Services` type and the safe-name rule).
- Lane S (SHARED-RULES R1): edits `internal/server/blackbox_series.go` and `blackbox_series_test.go`; starts after BL-1004 P-01 and this item's P-01 are merged and rebases on develop first. The next packet in the lane is BL-1009 P-11 (it rewrites the walk), which starts after this one.

## Eval

1. `go test ./internal/server -run '^(TestBlackboxSeriesServices|TestBlackboxSeriesServicesGapIsNotStopped|TestBlackboxSeriesServicesLineCap|TestBlackboxSeriesServicesPrivacy|TestBlackboxSeriesServicesNotes|TestBlackboxServiceChanges)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 6 (all created here).
2. `go test ./internal/server -run 'TestBlackboxSeries' -count=1` exits 0 (existing series tests, for example `TestBlackboxSeriesBinaryMatchesM4JSON` in `blackbox_series_binary_test.go:89`; no other group changed).
3. `grep -c '"services"' internal/server/blackbox_series.go` is at least 1.
4. `grep -n -E "EventServiceChange|s\.event\(" internal/server/blackbox_series_services.go` prints nothing (grep exit 1: no manifest event is written or invented for changes).
5. `go vet ./internal/server` exits 0.
6. `go test ./internal/server -run 'TestBBRS3RoutesHaveParityEntry' -count=1` exits 0 (`parity_routes_test.go:91`; no new route was added; `internal/server/testdata/parity-routes.txt` needs no line).
7. Scope: `git diff --name-only $BASE..HEAD | grep -vxFf <(sed -n '/^## Write scope/,/^## Must not change/p' .forge/bl-1008-service-state-recorder/packets/P-04-series-and-changes.md | grep -o '`[^`]*`' | tr -d '`')` prints nothing.

## Parity

- CLI: `unravis blackbox series --group services` and `unravis blackbox events` (both commands exist; this packet puts the data they read in the shared answer; P-13 names the group in their help and proves the same answer).
- MCP: `blackbox_get_series` (group `services`) and `blackbox_get_events` (`serviceChanges`), completed by P-05.
- Code mode: `unravis.blackbox_get_series` and `unravis.blackbox_get_events`, completed by P-05 (typings regenerated there).
