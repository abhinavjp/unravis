# P-09 Browser test for the pool queue card

Item folder: `.forge/bl-1003-iis-queue-chart/` (context.md, decisions.md, spec.md, plan.md).

Wave W1 step 4 (waits for P-08, P-07, BL-1002 P-02 and BL-1002 P-12, whose spec file sits next to this one). Release rc.85. Risk low.

## Outcome
A browser test that opens Open charts from the home screen on the demo recording (three pools from BL-1002 P-02) and proves every state a person can reach.

## Write scope
- `tools/e2e/specs/bb-charts-httpqueue.spec.ts` (new)

## Must not change
- `tools/e2e/specs/bb-charts.spec.ts`, `bb-charts-iislog.spec.ts`, fixtures, the demo recording.

## Changes
1. Tests (titles read `BL-1003-<nn>: <text>`, for example `BL-1003-01: ...`, so `tools/e2e/run-e2e.ps1 -Only BL-1003-01` finds them; the runner matches an id followed by a colon): the group and the two cards are listed with plain names and no raw key; the queueing pool shows its size and oldest age; a pool at zero shows "Nothing was waiting" and the age caption; the HTTPERR help opens behind the "?"; a dotted pool name does not overflow at 390 px; Tab reaches every card control and Esc closes only the charts; the lane "Web requests queued" is reachable from the lane picker; the web quick question selects per-pool lines.
2. Every test starts at the home screen, never at a deep link.

## Proof
Runs under 90 seconds.

## Depends on
P-08, P-07; BL-1002 P-02 (demo rows) and BL-1002 P-12 (the sister spec file and its helpers). No lane file (the new spec is in no lane of SHARED-RULES R1).

## Eval
1. `cd tools/e2e && npx playwright test specs/bb-charts-httpqueue.spec.ts` passes in under 90 seconds.
2. `grep -c -E "'BL-1003-[0-9]+:" tools/e2e/specs/bb-charts-httpqueue.spec.ts` is at least 8.
3. `grep -c -E "goto\([^)]*/[a-z]" tools/e2e/specs/bb-charts-httpqueue.spec.ts` prints 0 (no deep link; every test starts at the home screen).
4. `cd tools/e2e && npx playwright test specs/bb-charts.spec.ts` still passes.
5. `git diff --name-only $BASE..HEAD` lists only paths from `## Write scope` (`$BASE` is the commit the builder branched from, written as `Base: <sha>` in the first commit message; SHARED-RULES R3).

## Parity
- CLI: `no: browser test only; the CLI door is proved by P-04's Go test`
- MCP: `no: browser test only; the MCP door is proved by P-04's Go test`
- Code mode: `no: browser test only; the Code mode door is proved by P-04's Go test`
Eval: parity is proved in P-04 and the PR section of P-08; this packet adds no field.
