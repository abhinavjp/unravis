# P-12 Browser test for the IIS request log cards

Item folder: `.forge/bl-1002-iis-log-chart/` (context.md, decisions.md, spec.md, plan.md).

Wave W1 step 3 (after P-09, P-08, P-10). Release rc.85. Risk low.

## Outcome
A Playwright spec opens Open charts on the demo Blackbox `web-a` (P-02 data) from the home screen and checks every state of the spec that can be reached, with the BL id in each title. It is the "reachable" gate (PIPELINE.md step 11).

## Write scope
- `tools/e2e/specs/bb-charts-iislog.spec.ts` (new)

## Must not change
- `tools/e2e/specs/bb-charts.spec.ts`, `bb-open-charts.spec.ts`, `tools/e2e/support/*`.

## Changes
1. Tests (titles start with `BL-1002-<nn>:` with nn from 01, for example `BL-1002-01: the group and plain names are listed`): the group and plain names are listed in the picker and no raw key shows; one card per site with its name; 5xx stretch shows the exact 503 line and the HTTPERR help; no-times shows the sentence and no percentile; reset and rollover show a marker, not a zero; unreadable shows the sentence; a stretch with no `iisLog` group shows the REQ-027 sentence; unticking the check picker row shows "Earlier recordings are kept; no new IIS log numbers are recorded." (if D-2 is A); log scale hides zeros and says how many; long site name does not overflow at 390 px; Tab reaches every card control; Esc closes only the charts; a lane from the lane picker and the check picker row (if D-2 is A) are reachable by clicks from the home screen.
2. Each test starts at the home screen, never at a deep link.

## Proof
The spec itself, under 90 seconds.

## Depends on
P-09, P-08, P-10, P-02. Prototype BL-1011 approval (Eval 0 shows it). No lane file.

## Eval
0. Precondition, run before starting: `test -f docs/prototypes/contracts/blackbox-charts-iislog.md` exits 0 and `head -1 docs/prototypes/reviews/blackbox-charts-iislog-design-gate.md | grep -c '^Approved: [0-9]'` prints 1 (the owner approved the prototype in the BL-1011 round and the coordinator wrote the date). If it prints 0 the packet is not buildable yet: stop.
1. `cd tools/e2e && npx playwright test specs/bb-charts-iislog.spec.ts` passes in under 90 seconds.
2. `grep -c "BL-1002" tools/e2e/specs/bb-charts-iislog.spec.ts` is at least 8 (one in each test title).
3. `cd tools/e2e && npx playwright test specs/bb-charts.spec.ts specs/bb-open-charts.spec.ts` passes (nothing else moved).
4. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.
5. `git diff --name-only $BASE..HEAD` lists only paths from `## Write scope` (`$BASE` is the commit the builder branched from, written as `Base: <sha>` in the first commit message; SHARED-RULES R3).

## Parity
- CLI: no: a browser test adds no feature
- MCP: no: a browser test adds no feature.
- Code mode: no: a browser test adds no feature.
