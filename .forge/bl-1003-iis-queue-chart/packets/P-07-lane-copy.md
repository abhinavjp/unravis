# P-07 Lane picker wording for the queue lanes

Item folder: `.forge/bl-1003-iis-queue-chart/` (context.md, decisions.md, spec.md, plan.md).

Wave W1 step 2 (waits for prototype approval and BL-1002 P-08, which owns `bbLanes.ts` first). Release rc.85. Risk low.

## Outcome
The lane "Web requests queued" says which pool it shows (D-4 A), no lane copy says "Integrated", and the "turned away" lane says "running total" or "per second" as P-03 proved.

## Write scope
- `web/src/lib/tracing/bbLanes.ts` (the `hq` and `rej` entries only)
- `web/src/lib/copy/bbLanesCopy.ts` (the two entries' words only)
- `web/tests/blackbox.lanes.httpqueue.test.cjs` (new)

## Must not change
- BL-1002's lane entries; `internal/importer/bbsource/*` (the importer already emits one event per pool with the pool as instance; UNVERIFIED that the pool name reaches the lane tooltip: grep `bbLanes.ts` for `instance` and record the result in the PR); lane count limit of 10.

## Changes
1. `hq` tooltip names the busiest pool when the case store gives it; if the lane code cannot know it, the tooltip says "the busiest pool, named in the details" and the details row shows the instance. Decide from the grep in Must not change.
2. `rej` copy follows the unit from the live-read record `docs/blackbox/LIVE-CHECK-IISQUEUE-2026-12.md`.
3. Remove "Integrated" from both entries.

## Proof
Node test plus the P-09 browser test.

## Depends on
Prototype BL-1011 approval (Eval 0 shows it); P-03 (the unit). Lane U (SHARED-RULES R1): after BL-1002 P-08 for `web/src/lib/tracing/bbLanes.ts` and `web/src/lib/copy/bbLanesCopy.ts`; next in the lane is any later item that edits them (none planned).

## Eval
0. Precondition, run before starting: `head -1 docs/prototypes/reviews/blackbox-charts-iisqueue-design-gate.md | grep -c '^Approved: [0-9]'` prints 1 (the owner approved the prototype in the BL-1011 round and the coordinator wrote the date). If it prints 0 the packet is not buildable yet: stop.
1. `cd web && node --test tests/blackbox.lanes.httpqueue.test.cjs` exits 0.
2. `cd web && node --test tests/*.test.cjs` exits 0.
3. `grep -c "Integrated" web/tests/blackbox.lanes.httpqueue.test.cjs` is at least 1 (the test asserts the `hq` and `rej` copy does not contain the word).
4. `cd web && npm run check` exits 0.
5. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.
6. `git diff --name-only $BASE..HEAD` lists only paths from `## Write scope` (`$BASE` is the commit the builder branched from, written as `Base: <sha>` in the first commit message; SHARED-RULES R3).

## Parity
- CLI: `unravis ops case series` (the lane's numbers from the case store)
- MCP: `no: the lane picker reads the case store; MCP has no case series door in this matrix`
- Code mode: `no: the lane picker reads the case store; Code mode has no case series door in this matrix`
Eval: the doors for the same numbers (`blackbox_get_series`) are proved in P-04; this packet changes words only.
