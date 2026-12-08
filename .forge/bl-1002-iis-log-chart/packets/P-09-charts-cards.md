# P-09 The IIS request log cards in Open charts

Item folder: `.forge/bl-1002-iis-log-chart/` (context.md, decisions.md, spec.md, plan.md).

Wave W1 step 2 (after P-07). Release rc.85. Risk medium (edits the shared `BlackboxCharts.svelte`; BL-1003 P-08 edits it later, lane U). Build-fidelity gate applies.

## Outcome
Open charts shows the "IIS request logs" group as one card per site exactly as the approved prototype does: all states of the spec, plain reasons, gaps as gaps, a help line for time-taken and 5xx, a quick question, keyboard and 390 px.

## Write scope
- `web/src/components/BlackboxIisLogCards.svelte` (new)
- `web/src/components/BlackboxCharts.svelte` (one slot in the group area, no restyling)
- `web/src/lib/copy/blackboxChartsCopy.ts` (only the "not read" note and the quick-question line)
- `docs/prototypes/fidelity/blackbox-charts-iislog.packets.json` (ledger rows with hub job ids)

## Must not change
- The existing group strips, the unit strips, the Latest compared table, the What happened view, the tour; the lines drawn for other groups; the chart engine files (`web/src/lib/chart*`); `blackboxSeries.ts` and `blackboxCompare.ts` (P-07 owns them).

## Changes
1. Component reads `iisLogCards()` from P-07 and the answer's lines; draws with the existing chart engine; no new dependency.
2. A card for a site with a reason sentence and no line shows the sentence, not an empty chart (REQ-012, REQ-017).
3. Window words from `coverSec` (REQ-018). Percentile lines say "at most". The 5xx help line (REQ-016) and the time-taken help line (REQ-015) sit behind one "?" each, and the group help (what IIS and 5xx mean) behind a third (one in, one out: none of the three is first-screen text). A stretch with no `iisLog` group at all shows the REQ-027 sentence from P-07, not an empty card.
4. The quick question and the picker entry use the plain names of P-07.
5. Builder works per `docs/prototypes/fidelity/PACKET-TEMPLATE.md` (the hub job id is the id the Runner Hub gives the build job; write it in the ledger row) and runs the build-fidelity gate.

## Proof
Node tests for the model (P-07), the e2e spec (P-12), the gate screenshots, and the live look (P-11).

## Depends on
Prototype BL-1011 approval (Eval 0 shows it). P-07, P-01, P-02. Lane U (SHARED-RULES R1): BL-1002 is first in the lane for `web/src/components/BlackboxCharts.svelte`; BL-1003 P-08 waits for this packet to merge.

## Eval
0. Precondition, run before starting: `test -f docs/prototypes/contracts/blackbox-charts-iislog.md` exits 0 (P-07 wrote it) and `head -1 docs/prototypes/reviews/blackbox-charts-iislog-design-gate.md | grep -c '^Approved: [0-9]'` prints 1 (the owner approved the prototype in the BL-1011 round and the coordinator wrote the date). If it prints 0 the packet is not buildable yet: stop.
1. `cd web && npm run check` exits 0.
2. `cd web && node --test tests/*.test.cjs` exits 0.
3. `node tools/prototypes/fidelity-gate.mjs --gate blackbox-charts-iislog --built <local demo url> --out <dir> --check-verdicts` exits 0 (every state has a verdict; the demo server is the one `tools/e2e` starts).
4. `node tools/prototypes/test-fidelity-gate.mjs` exits 0.
5. `grep -c "BlackboxIisLogCards" web/src/components/BlackboxCharts.svelte` is at least 2.
6. `grep -c -E "status5xx|W3SVC|p95Ms" web/src/components/BlackboxIisLogCards.svelte` prints 0 (no raw key reaches a label).
7. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.
8. `git diff --name-only $BASE..HEAD` lists only paths from `## Write scope` (`$BASE` is the commit the builder branched from, written as `Base: <sha>` in the first commit message; SHARED-RULES R3).

## Parity
- CLI: `unravis blackbox series --group iisLog`
- MCP: `blackbox_get_series` (group `iisLog`)
- Code mode: `unravis.blackbox_get_series`
Eval: Eval 2 includes `bl1002.iislog.model.test.cjs` (drawn keys equal the fixture) and P-03's Go test reads the same fixture; the PR has its `## Parity` section (`.github/PULL_REQUEST_TEMPLATE.md`).
