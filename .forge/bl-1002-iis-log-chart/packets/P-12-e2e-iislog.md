# P-12 Browser test for the IIS request log cards

Wave W1c (after P-09, P-08, P-10). Release rc.85. Risk low.

## Outcome
A Playwright spec opens Open charts on the demo Blackbox `web-a` (P-02 data) from the home screen and checks every state of the spec that can be reached, with the BL id in each title. It is the "reachable" gate (PIPELINE.md step 11).

## Write scope
- `tools/e2e/specs/bb-charts-iislog.spec.ts` (new)

## Must not change
- `tools/e2e/specs/bb-charts.spec.ts`, `bb-open-charts.spec.ts`, `tools/e2e/support/*`.

## Changes
1. Tests (titles start with `BL-1002`): the group and plain names are listed in the picker and no raw key shows; one card per site with its name; 5xx stretch shows the exact 503 line and the HTTPERR help; no-times shows the sentence and no percentile; reset and rollover show a marker, not a zero; unreadable shows the sentence; log scale hides zeros and says how many; long site name does not overflow at 390 px; Tab reaches every card control; Esc closes only the charts; a lane from the lane picker and the check picker row (if D-2 is A) are reachable by clicks from the home screen.
2. Each test starts at the home screen, never at a deep link.

## Proof
The spec itself, under 90 seconds.

## Depends on
P-09, P-08, P-10, P-02.

## Eval
1. `cd tools/e2e && npx playwright test specs/bb-charts-iislog.spec.ts` passes in under 90 seconds.
2. `grep -c "BL-1002" tools/e2e/specs/bb-charts-iislog.spec.ts` is at least 8 (one in each test title).
3. `cd tools/e2e && npx playwright test specs/bb-charts.spec.ts specs/bb-open-charts.spec.ts` passes (nothing else moved).
4. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity
- CLI: no: a browser test adds no feature (longer than 12 characters).
- MCP: no: a browser test adds no feature.
- Code mode: no: a browser test adds no feature.
