# P-04 Series and doors carry the left-out numbers (only if D-1 is option A)

Item folder: `.forge/bl-1002-iis-log-chart/` (context.md, decisions.md, spec.md, plan.md).

Wave W0 step 3 (after P-01, P-03 and P-14). Release rc.84. Risk medium (shared series file). If D-1 is answered B this packet and P-14 are dropped, the lane skips to BL-1003 P-02 and REQ-011 uses the fixed sentence. If D-1 is still open when the packet starts, build A and say so in the PR.

## Outcome
The series answer carries the left-out numbers as group lines, so the screen and the three doors read why sites are missing: `iisLog.leftOutNotDaily`, `iisLog.leftOutOff`, `iisLog.leftOutCentral`. A test proves the doors return them.

## Write scope
- `internal/server/blackbox_series_iislog.go` (group lines for the new numbers; P-01 must be merged first)
- `internal/server/blackbox_series_iislog_leftout_test.go` (new)
- `internal/server/testdata/series-iislog-keys.json` (add the three suffixes to `groupKeys`; the only edit to this file after P-01)
- `internal/mcp/blackbox_iislog_leftout_test.go` (new)
- `docs/mcp/contract-fragments/BL-1002-P-04.md` (new; SHARED-RULES R2)

## Must not change
- `internal/blackbox/*` (P-14 owns the recorder side, and `sample.go` is not part of this item); `internal/mcp/blackbox.go` and `internal/clicore/cmdtree/blackbox_reads.go` (P-03 owns door text; the group lines come through the group selector with no change there).

## Changes
1. Series: group lines `iisLog.leftOutNotDaily`, `iisLog.leftOutOff`, `iisLog.leftOutCentral` (a point only when the count is above zero; a reading with no `LeftOut` adds no point, never a zero), with plain labels ("IIS sites left out: log not daily", "IIS sites left out: logging off", "IIS sites left out: one central log").
2. Fixture: the three suffixes are added to `groupKeys`.
3. Tests created here: `TestIISLogSeriesLeftOutLines` (server; a host where every site is left out answers the group lines and no site lines) and `TestBBIISLogLeftOutThroughTheTool` (MCP, real server handler: seeds a recording whose samples carry `LeftOut`, calls `blackbox_get_series` with `["iisLog"]` and `["iisLog.W3SVC1"]`, asserts every `groupKeys` entry of the fixture is returned, and re-runs the assertions of P-03's `TestBBIISLogKeysThroughTheTool` against the extended fixture).
4. Fragment `docs/mcp/contract-fragments/BL-1002-P-04.md`: "group iisLog also answers leftOutNotDaily, leftOutOff, leftOutCentral; additive."

## Proof
Go tests. Live: P-11 after the owner updates UK-01's recorder with his own typed message.

## Depends on
P-01 (series file and fixture), P-03 (the test it re-runs), P-14 (the recorder field). Lane S (SHARED-RULES R1): after BL-1002 P-01 and P-03, before BL-1003 P-02; BL-1003 P-02 rebases on develop after this packet merges. Successor: BL-1009 P-17 folds this packet's contract fragment and merges after this packet (SHARED-RULES R2). P-04 is in lane S, not in lane D, so R1's fixed list for P-17 does not name it yet: the coordinator adds it (see the triage).

## Eval
1. `go test ./internal/server -run TestIISLogSeriesLeftOutLines -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 1 (created here).
2. `go test ./internal/mcp -run 'TestBBIISLogLeftOutThroughTheTool|TestBBIISLogKeysThroughTheTool' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 2 (the first created here, the second created by P-03 and run again against the extended fixture).
3. `go test ./internal/server -run 'TestIISLogSeries' -count=1` exits 0 (all the group's series tests, with the new lines).
4. `node -e "const k=require('./internal/server/testdata/series-iislog-keys.json');process.exit(k.groupKeys.length===5&&k.groupKeys.includes('leftOutOff')?0:1)"` exits 0.
5. `gofmt -l internal/server internal/mcp` prints nothing.
6. `git diff --name-only $BASE..HEAD` lists only paths from `## Write scope` (`$BASE` is the commit the builder branched from, written as `Base: <sha>` in the first commit message; SHARED-RULES R3).
7. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity
- CLI: `unravis blackbox series --group iisLog` returns the three group lines
- MCP: `blackbox_get_series` (group `iisLog`)
- Code mode: `unravis.blackbox_get_series`
Eval: Eval 2 is the proof that the tool returns the same group lines as the series answer; the CLI runs the same tool (P-03 `TestBlackboxSeriesCLIRunsTheTool`).
