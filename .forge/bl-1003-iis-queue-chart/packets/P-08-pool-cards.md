# P-08 Cards in Open charts: waiting requests per pool

Item folder: `.forge/bl-1003-iis-queue-chart/` (context.md, decisions.md, spec.md, plan.md).

Wave W1 step 3 (waits for P-06 and for BL-1002 P-09, which owns `BlackboxCharts.svelte` first). Release rc.85. Risk medium. Build-fidelity gate applies; follow `docs/prototypes/fidelity/PACKET-TEMPLATE.md` (the "hub job id" is the id the Runner Hub gives the build job; it goes in the ledger row).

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
P-06; prototype BL-1011 approval (Eval 0 shows it). Lane U (SHARED-RULES R1): after BL-1002 P-09 for `web/src/components/BlackboxCharts.svelte`; next in the lane is BL-1004 P-06.

## Eval
0. Precondition, run before starting: `head -1 docs/prototypes/reviews/blackbox-charts-iisqueue-design-gate.md | grep -c '^Approved: [0-9]'` prints 1 (the owner approved the prototype in the BL-1011 round and the coordinator wrote the date). If it prints 0 the packet is not buildable yet: stop.
1. `cd web && npm run check` exits 0.
2. `cd web && node --test tests/*.test.cjs` exits 0.
3. `node tools/prototypes/fidelity-gate.mjs --gate blackbox-charts-iisqueue --built <local demo url> --out <dir> --check-verdicts` exits 0.
4. `node tools/prototypes/test-fidelity-gate.mjs` exits 0.
5. `grep -c "BlackboxHttpPoolCards" web/src/components/BlackboxCharts.svelte` is at least 2.
6. `grep -c -E "currentQueueSize|maxQueueItemAge|DefaultAppPool" web/src/components/BlackboxHttpPoolCards.svelte` prints 0 (no raw key or sample name in the component).
7. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.
8. `git diff --name-only $BASE..HEAD` lists only paths from `## Write scope` (`$BASE` is the commit the builder branched from, written as `Base: <sha>` in the first commit message; SHARED-RULES R3).

## Parity
- CLI: `unravis blackbox series --group http`
- MCP: `blackbox_get_series` (group `http`)
- Code mode: `unravis.blackbox_get_series`
Eval: item 2 includes `bl1003.httppools.model.test.cjs` (drawn keys equal the fixture), P-04's Go test reads the same fixture; the PR has its `## Parity` section (`.github/PULL_REQUEST_TEMPLATE.md`).
