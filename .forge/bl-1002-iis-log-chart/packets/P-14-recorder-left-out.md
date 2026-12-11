# P-14 Recorder writes why sites are left out (only if D-1 is option A)

Item folder: `.forge/bl-1002-iis-log-chart/` (context.md, decisions.md, spec.md, plan.md).

Wave W0 step 1 (no shared path with P-01, P-02, P-05). Release rc.84. Risk medium: this is the only recorder change in BL-1002; it needs a new recorder build on each server before the reason shows there. Needs `decisions.md` D-1 Status answered; if it is still open when the packet starts, build A (the recommendation) and say so in the PR. If D-1 is answered B this packet and P-04 are dropped and REQ-011 uses the fixed sentence.

## Outcome
The recording says, per reading, how many IIS sites with logging on were left out and why: not a daily W3C log, logging off, or one central log. A host where every site is left out still shows the group, with the reasons, instead of going silent. (P-04 then puts the numbers into the series answer.)

## Write scope
- `internal/blackbox/iislog.go` (`IISLogGroup` is at line 83 of this file, not in `sample.go`: `grep -n "type IISLogGroup" internal/blackbox/*.go`; `sample.go` is not touched)
- `internal/blackbox/iislog_test.go` (only the assertions of `TestIISLogGroupAbsentOrNotLogging` that this packet changes: "logging off for every site" and "central log" no longer end the group; the "no IIS at all" case stays not applicable)
- `internal/blackbox/iislog_leftout_test.go` (new)
- `docs/blackbox/IIS-REQUEST-LOG-FOOTPRINT.md` (budget and measured numbers, new heading "Left-out numbers (BL-1002)")

## Must not change
- Sample readers of older recordings (the field is optional, `omitempty`); the 15 s cadence; the fair-share byte cap; `internal/mcp/*`, `internal/clicore/*` (P-03 owns door text), `internal/server/*` (P-04 owns the series lines).

## Changes
1. `IISLogDiscovery` returns the counts it already computes next to `Sites`: sites with logging off (`off`), sites that are not daily W3C (`other`), and, for a central log, the number of sites it covers (`internal/blackbox/iislog.go:159-190`).
2. `IISLogGroup` gets `LeftOut *IISLogLeftOut` with three integer fields counting sites: `NotDaily`, `Off`, `Central` (JSON `notDaily`, `off`, `central`), `omitempty`; the pointer is nil when nothing was left out.
3. When no site is readable but IIS is present, the group keeps running and writes `LeftOut` with no `Sites`, instead of reporting "not applicable". The not-applicable path stays for "no IIS here at all" and for "the settings could not be read just now" (`Failed`).
4. Footprint: at most 64 added bytes per sample (marshalled size of a sample with `LeftOut` minus the same sample without it) and no new allocation on the steady path where nothing is left out; state the budget and the measured numbers under the new heading in the footprint doc, together with the sentence "the `throttled` marker behaviour is unchanged". Base numbers: the `iisLog` row of `TestPerGroupFootprintBudget` printed 21,946 B and 139 allocs per round on 8 Dec 2026 (the comment at `internal/blackbox/budget_pergroup_test.go:142` and the doc say 21,958 B and 140 allocs; the figure moves by a few bytes between runs). The builder runs the test at `$BASE` first and writes both measured lines (base and after) under the new heading. The ceiling in Eval 3 is the base plus 10 percent (24,200 B and 154 allocs): a correct build stays under it and a real regression does not. The standing budget of 44,000 B and 290 allocs stays as it is.
5. Tests created in `iislog_leftout_test.go`: `TestIISLogLeftOutCounts` (mixed host, all left out, central log, none left out writes no field) and `TestIISLogLeftOutSampleBytes` (the 64-byte rule).

## Proof
Go tests with a fake discovery. Live: on UK-01 after a recorder update by the owner's own typed message (P-11).

## Depends on
Decision D-1 = A (or build A while D-1 is open, see above). No lane file of SHARED-RULES R1 (`internal/blackbox/iislog.go` is in no lane). P-04 waits for this packet. `internal/blackbox/sample.go` is not touched (it belongs to BL-1008 P-01, SHARED-RULES R1b).

## Eval
1. `go test ./internal/blackbox -run 'TestIISLogLeftOutCounts|TestIISLogLeftOutSampleBytes' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 2 (created here).
2. `go test ./internal/blackbox -run 'TestIISLogGroup|TestDiscoverIISLogSites|TestIISLogReadCapMarkerIsThrottledNotAFailure' -count=1` exits 0 (existing group tests, `iislog_test.go:110-624` and `:373`, including the no-IIS not-applicable case).
3. `go test ./internal/blackbox -run TestPerGroupFootprintBudget -count=1 -v 2>&1 | awk '$2=="iisLog" && $4=="bytes/round" {found=1; if ($3>24200 || $5>154) bad=1} END {exit !(found && !bad)}'` exits 0 (the measured `iisLog` line is at most 24,200 bytes and 154 allocs per round: base 21,946 B and 139 allocs plus 10 percent; the 64-byte rule itself is `TestIISLogLeftOutSampleBytes`).
4. `grep -c "leftOut" docs/blackbox/IIS-REQUEST-LOG-FOOTPRINT.md` is at least 2 (it is 0 before this packet).
5. `awk '/^## Left-out numbers \(BL-1002\)/{f=1} f' docs/blackbox/IIS-REQUEST-LOG-FOOTPRINT.md | grep -c "throttled"` is at least 1 (marker rule restated under the new heading; the whole file already says it twice, so the heading is what makes this check able to fail).
6. `gofmt -l internal/blackbox` prints nothing.
7. `git diff --name-only $BASE..HEAD` lists only paths from `## Write scope` (`$BASE` is the commit the builder branched from, written as `Base: <sha>` in the first commit message; SHARED-RULES R3).

## Parity
- CLI: no: recorder-side field only; the series lines that carry it are added by P-04 (`unravis blackbox series --group iisLog`)
- MCP: no: recorder-side field only; P-04 carries it into `blackbox_get_series`
- Code mode: no: recorder-side field only; P-04 carries it into `unravis.blackbox_get_series`
Eval: the door-equals-recording proof is `TestBBIISLogLeftOutThroughTheTool` in P-04 (next packet, wave step 3).
