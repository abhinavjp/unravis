# P-07 Lane picker wording for the queue lanes

Wave W1b (waits for prototype approval and BL-1002 P-08, which owns `bbLanes.ts` first). Release rc.85. Risk low.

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
Prototype BL-1011 approval; P-03 (the unit); BL-1002 P-08.

## Eval
1. `cd web && node --test tests/blackbox.lanes.httpqueue.test.cjs` exits 0.
2. `cd web && node --test tests/*.test.cjs` exits 0.
3. `grep -c "Integrated" web/tests/blackbox.lanes.httpqueue.test.cjs` is at least 1 (the test asserts the `hq` and `rej` copy does not contain the word).
4. `cd web && npm run check` exits 0.
5. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity
- CLI: `unravis ops case series` (the lane's numbers from the case store)
- MCP: `no: the lane picker reads the case store; MCP has no case series door in this matrix`
- Code mode: `no: the lane picker reads the case store; Code mode has no case series door in this matrix`
Eval: the doors for the same numbers (`blackbox_get_series`) are proved in P-04; this packet changes words only.
