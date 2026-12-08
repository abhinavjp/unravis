# P-04 Recorder writes why sites are left out (only if D-1 is option A)

Wave W0b (starts after P-01, same wave, no shared path with P-03). Release rc.84 only if the owner picks D-1 A before the rc.84 cut, else rc.85. Risk medium: this is the only recorder change in BL-1002; it needs a new recorder build on each server before the reason shows there. If D-1 is B this packet is dropped and REQ-011 uses the fixed sentence.

## Outcome
The recording says, per reading, how many IIS sites with logging on were left out and why: not a daily W3C log, logging off, or one central log. A host where every site is left out still shows the group, with the reasons, instead of going silent. The series answer carries the numbers as group lines so the screen and the doors read them.

## Write scope
- `internal/blackbox/iislog.go`
- `internal/blackbox/sample.go` (only the `IISLogGroup` struct, one new optional field)
- `internal/blackbox/iislog_leftout_test.go` (new)
- `internal/server/blackbox_series_iislog.go` (group lines for the new numbers; P-01 must be merged first)
- `internal/server/blackbox_series_iislog_leftout_test.go` (new)
- `internal/server/testdata/series-iislog-keys.json` (add the three group keys to `groupKeys`)
- `docs/blackbox/IIS-REQUEST-LOG-FOOTPRINT.md` (budget and measured numbers)

## Must not change
- Sample readers of older recordings (the field is optional, `omitempty`); the 15 s cadence; the fair-share byte cap; `internal/mcp/*`, `internal/clicore/*` (P-03 owns door text, which already says "left-out numbers" if D-1 is A: coordinate the sentence in the PR, do not edit those files here).

## Changes
1. `IISLogDiscovery` returns the counts it already computes (`off`, `other`, central) next to `Sites`.
2. `IISLogGroup` gets `LeftOut *IISLogLeftOut` (`notDaily`, `off`, `central` as small numbers or a bool), `omitempty`.
3. When no site is readable but IIS is present, the group keeps running and writes `LeftOut` with no `Sites`, instead of reporting "not applicable". The not-applicable path stays for "no IIS here at all".
4. Series: group lines `iisLog.leftOutNotDaily`, `iisLog.leftOutOff`, `iisLog.leftOutCentral` (a point only when above zero).
5. Footprint: at most 64 added bytes per sample, zero new allocations on the steady path; state the budget and the measured numbers in the footprint doc; the `throttled` marker behaviour is unchanged.

## Proof
Go tests with a fake discovery. Live: on UK-01 after a recorder update by the owner's own typed message (P-11).

## Depends on
P-01. Decision D-1 = A.

## Eval
1. `go test ./internal/blackbox -run 'TestIISLogLeftOut' -count=1` passes (mixed host, all left out, central log, none left out writes no field).
2. `go test ./internal/blackbox -run 'IISLog' -count=1` passes (existing group tests, including the not-applicable case for "no IIS").
3. `go test ./internal/blackbox -run TestPerGroupFootprintBudget -count=1` passes, and the measured bytes for `iisLog` are at most 21,958 + 64 (record in the doc).
4. `go test ./internal/server -run 'TestIISLogSeries' -count=1` passes with the new group lines.
5. `grep -c "leftOut" docs/blackbox/IIS-REQUEST-LOG-FOOTPRINT.md` is at least 2.
6. `grep -c "throttled" docs/blackbox/IIS-REQUEST-LOG-FOOTPRINT.md` is at least 1 (marker rule restated).
7. `gofmt -l internal/blackbox internal/server` prints nothing.

## Parity
- CLI: `unravis blackbox series --group iisLog` returns the three group lines
- MCP: `blackbox_get_series` (group `iisLog`)
- Code mode: `unravis.blackbox_get_series`
Eval: `go test ./internal/mcp -run TestBBIISLogKeysThroughTheTool -count=1` (P-03) reads the fixture, which this packet extends with the three group keys in `internal/server/testdata/series-iislog-keys.json` (the only packet allowed to edit it after P-01, run in W0b after P-01 merges; P-03 reads, does not write).
