# P-07 Contract, plain names and the card model

Item folder: `.forge/bl-1002-iis-log-chart/` (context.md, decisions.md, spec.md, plan.md).

Wave W1 step 1 (waits for the owner's approval of the prototype, BL-1011). Release rc.85. Risk low. This packet owns `web/src/lib/blackboxSeries.ts` and `web/src/lib/blackboxCompare.ts` for BL-1002; BL-1003 P-06 edits them later (lane U).

## Outcome
The approved prototype is written down as a contract and registered for the fidelity gate. The web library names every iisLog line in plain words, titles the group, builds one card per site from the series answer, and turns flags into the reason sentences. No screen yet.

## Write scope
- `docs/prototypes/contracts/blackbox-charts-iislog.md` (new)
- `docs/prototypes/registry.json`
- `docs/prototypes/fidelity/blackbox-charts-iislog.packets.json` (new)
- `web/src/lib/blackboxSeries.ts`
- `web/src/lib/blackboxCompare.ts`
- `web/src/lib/blackboxIisLog.ts` (new)
- `web/src/lib/copy/blackboxIisLogCopy.ts` (new)
- `web/tests/bl1002.iislog.model.test.cjs` (new)

## Must not change
- `web/src/components/*`; any existing key's name or unit; `GROUP_ORDER` of other groups; BL-1003's `http` names (BL-1003 P-06).

## Changes
1. Contract per `docs/prototypes/contracts/blackbox-status-charts.md` format: components, selectors, states, "Parity", "Deviations: none".
2. `GROUP_TITLES.iisLog = 'IIS request logs'`, placed after `iis`. `FIELD_NAMES` or an iisLog-only name table (so `requests` and `timed` are not renamed elsewhere) for the 19 fields and 6 flags, plain name first and a short plain explanation in brackets (REQ-013): for example "Requests (counted in each reading of about N seconds)", "Slowest 1 in 100 requests (the time taken was at most this long)", "Server errors (HTTP 5xx)". Log field names such as `time-taken` appear only in the help text. `split()` handles `iisLog.W3SVC1.status5xx` and `iisLog.coverSec`.
3. `blackboxIisLog.ts`: `iisLogCards(lines)` (site id, name from the label, lines by role), `iisLogReasons(flags)` (REQ-010 sentences), `windowWords(coverSec)` (REQ-018), the quick question (REQ-019), `iisLogNotRecordedSentence()` (REQ-027: "No IIS request log numbers in this stretch. The reading may have been switched off, or this server has no daily IIS logs.") and the group help ("IIS is the Windows web server that runs websites. 5xx means the server answered with an error."). Pure functions, no DOM.
4. Test reads `internal/server/testdata/series-iislog-keys.json` and asserts every `siteKeys` and `flagKeys` entry has a plain name that is not the raw key, a unit, and that the drawn keys of `iisLogCards` equal the fixture (the third place of REQ-023), that no name contains the word percentile, and that the two sentences above are returned as written.

## Proof
`node --test`. Live: P-11.

## Depends on
Prototype BL-1011 approval (Eval 0 shows it). P-01 (fixture). Lane U (SHARED-RULES R1): BL-1002 is first in the lane for `web/src/lib/blackboxSeries.ts`; BL-1003 P-06 waits for this packet to merge because of that file and `blackboxCompare.ts`. `docs/prototypes/registry.json` is append-only (SHARED-RULES R1b): this packet adds its one entry and nobody waits for it. `web/src/lib/blackboxCompare.ts` is in no lane; BL-1003 P-06 edits it after this packet.

## Eval
0. Precondition, run before starting: `head -1 docs/prototypes/reviews/blackbox-charts-iislog-design-gate.md | grep -c '^Approved: [0-9]'` prints 1 (the owner approved the prototype in the BL-1011 round and the coordinator wrote the date). If it prints 0 the packet is not buildable yet: stop.
1. `cd web && node --test tests/bl1002.iislog.model.test.cjs` exits 0 and its test titles start with `BL-1002`.
2. `cd web && node --test tests/blackbox.charts.test.cjs tests/blackbox.charts.happened.test.cjs tests/blackbox.charts.sql.test.cjs` exits 0 (nothing else broke).
3. `cd web && npm run check` exits 0.
4. `node tools/prototypes/test-consistency.mjs` exits 0.
5. `grep -c "iisLog" web/src/lib/blackboxSeries.ts` is at least 2.
6. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.
7. `git diff --name-only $BASE..HEAD` lists only paths from `## Write scope` (`$BASE` is the commit the builder branched from, written as `Base: <sha>` in the first commit message; SHARED-RULES R3).

## Parity
- CLI: `unravis blackbox series --group iisLog` (same keys, asserted by Eval 1 against the fixture)
- MCP: `blackbox_get_series` (group `iisLog`)
- Code mode: `unravis.blackbox_get_series`
Eval: `go test ./internal/mcp -run TestBBIISLogKeysThroughTheTool -count=1` (P-03) and Eval 1 read the same fixture file.
