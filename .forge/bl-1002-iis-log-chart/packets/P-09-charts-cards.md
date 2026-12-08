# P-09 The IIS request log cards in Open charts

Wave W1b (after P-07). Release rc.85. Risk medium (edits the shared `BlackboxCharts.svelte`; BL-1003 edits it later in W1c). Build-fidelity gate applies.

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
3. Window words from `coverSec` (REQ-018). Percentile lines say "at most". The 5xx help line (REQ-016) and the time-taken help line (REQ-015) sit behind one "?" each (one in, one out).
4. The quick question and the picker entry use the plain names of P-07.
5. Builder works per `docs/prototypes/fidelity/PACKET-TEMPLATE.md` (hub job id in the ledger) and runs the build-fidelity gate.

## Proof
Node tests for the model (P-07), the e2e spec (P-12), the gate screenshots, and the live look (P-11).

## Depends on
Prototype BL-1011 approval. P-07, P-01, P-02.

## Eval
1. `cd web && npm run check` exits 0.
2. `cd web && node --test tests/*.test.cjs` exits 0.
3. `node tools/prototypes/fidelity-gate.mjs --gate blackbox-charts-iislog --built <local demo url> --out <dir> --check-verdicts` exits 0 (every state has a verdict; the demo server is the one `tools/e2e` starts).
4. `node tools/prototypes/test-fidelity-gate.mjs` exits 0.
5. `grep -c "BlackboxIisLogCards" web/src/components/BlackboxCharts.svelte` is at least 2.
6. `grep -c -E "status5xx|W3SVC|p95Ms" web/src/components/BlackboxIisLogCards.svelte` prints 0 (no raw key reaches a label).
7. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity
- CLI: `unravis blackbox series --group iisLog`
- MCP: `blackbox_get_series` (group `iisLog`)
- Code mode: `unravis.blackbox_get_series`
Eval: Eval 2 includes `bl1002.iislog.model.test.cjs` (drawn keys equal the fixture) and P-03's Go test reads the same fixture; the PR has its `## Parity` section (`.github/PULL_REQUEST_TEMPLATE.md`).
