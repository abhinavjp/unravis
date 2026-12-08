# P-08 Cards in Open charts: waiting requests per pool

Wave W1c (waits for P-06 and for BL-1002 P-09, which owns `BlackboxCharts.svelte` first). Release rc.85. Risk medium.

## Outcome
Open charts shows the card "Waiting requests per pool" and the second card of machine-wide lines, exactly as the approved prototype, on live data, with every state of REQ-014.

## Write scope
- `web/src/components/BlackboxHttpPoolCards.svelte` (new)
- `web/src/components/BlackboxCharts.svelte` (one slot in the group area, no restyling)
- `web/src/lib/copy/blackboxChartsCopy.ts` (only the `http` "not read" note and the web quick-question line)
- `docs/prototypes/fidelity/blackbox-charts-iisqueue.packets.json` (ledger rows with hub job ids)

## Must not change
- BL-1002's `BlackboxIisLogCards.svelte`; the chart strips and scales of other groups; the keys.

## Changes
1. Build the component from the contract and the model of P-06, with the packet template `docs/prototypes/fidelity/PACKET-TEMPLATE.md` and its hub job id.
2. The oldest-age strip shows the D-3 caption instead of an empty chart when size is 0 for the whole range; the help "?" holds the 1000 limit and HTTPERR sentence.
3. Run the build-fidelity gate and record verdicts for every state.

## Proof
Build-fidelity gate and the P-09 browser test.

## Depends on
P-06; BL-1002 P-09; prototype BL-1011 approval.

## Eval
1. `cd web && npm run check` exits 0.
2. `cd web && node --test tests/*.test.cjs` exits 0.
3. `node tools/prototypes/fidelity-gate.mjs --gate blackbox-charts-iisqueue --built <local demo url> --out <dir> --check-verdicts` exits 0.
4. `node tools/prototypes/test-fidelity-gate.mjs` exits 0.
5. `grep -c "BlackboxHttpPoolCards" web/src/components/BlackboxCharts.svelte` is at least 2.
6. `grep -c -E "currentQueueSize|maxQueueItemAge|DefaultAppPool" web/src/components/BlackboxHttpPoolCards.svelte` prints 0 (no raw key or sample name in the component).
7. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity
- CLI: `unravis blackbox series --group http`
- MCP: `blackbox_get_series` (group `http`)
- Code mode: `unravis.blackbox_get_series`
Eval: item 2 includes `bl1003.httppools.model.test.cjs` (drawn keys equal the fixture), P-04's Go test reads the same fixture; the PR has its `## Parity` section (`.github/PULL_REQUEST_TEMPLATE.md`).
