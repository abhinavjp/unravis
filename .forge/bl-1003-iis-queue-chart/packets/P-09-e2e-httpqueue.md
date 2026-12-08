# P-09 Browser test for the pool queue card

Wave W1d (waits for P-08, P-07 and BL-1002 P-02 and P-12's spec file to exist). Release rc.85. Risk low.

## Outcome
A browser test that opens Open charts from the home screen on the demo recording (three pools from BL-1002 P-02) and proves every state a person can reach.

## Write scope
- `tools/e2e/specs/bb-charts-httpqueue.spec.ts` (new)

## Must not change
- `tools/e2e/specs/bb-charts.spec.ts`, `bb-charts-iislog.spec.ts`, fixtures, the demo recording.

## Changes
1. Tests (titles start with `BL-1003`): the group and the two cards are listed with plain names and no raw key; the queueing pool shows its size and oldest age; a pool at zero shows "Nothing was waiting" and the age caption; the HTTPERR help opens behind the "?"; a dotted pool name does not overflow at 390 px; Tab reaches every card control and Esc closes only the charts; the lane "Web requests queued" is reachable from the lane picker; the web quick question selects per-pool lines.
2. Every test starts at the home screen, never at a deep link.

## Proof
Runs under 90 seconds.

## Depends on
P-08, P-07; BL-1002 P-02 (demo rows).

## Eval
1. `cd tools/e2e && npx playwright test specs/bb-charts-httpqueue.spec.ts` passes in under 90 seconds.
2. `grep -c "BL-1003" tools/e2e/specs/bb-charts-httpqueue.spec.ts` is at least 8.
3. `grep -c -E "goto\([^)]*/[a-z]" tools/e2e/specs/bb-charts-httpqueue.spec.ts` prints 0 (no deep link; every test starts at the home screen).
4. `cd tools/e2e && npx playwright test specs/bb-charts.spec.ts` still passes.

## Parity
- CLI: `no: browser test only; the CLI door is proved by P-04's Go test`
- MCP: `no: browser test only; the MCP door is proved by P-04's Go test`
- Code mode: `no: browser test only; the Code mode door is proved by P-04's Go test`
Eval: parity is proved in P-04 and the PR section of P-08; this packet adds no field.
