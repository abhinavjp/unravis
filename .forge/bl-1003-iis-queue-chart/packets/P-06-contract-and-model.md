# P-06 Contract, plain names and the pool card model

Item folder: `.forge/bl-1003-iis-queue-chart/` (context.md, decisions.md, spec.md, plan.md).

Wave W1 step 2 (waits for prototype approval BL-1011 and for BL-1002 P-07, which owns the same web lib files first). Release rc.85. Risk low.

## Outcome
The approved prototype is written down as a contract with a state list; the web model names every `http` field and group in plain words, splits the per-pool lines from the machine-wide lines, orders pools busiest first, drops the pool lines from the "not drawn by default" pile, and the quick question picks per pool. No raw key reaches a label.

## Write scope
- `docs/prototypes/contracts/blackbox-charts-iisqueue.md` (new)
- `docs/prototypes/registry.json` (one added entry; append-only, R1b)
- `docs/prototypes/fidelity/blackbox-charts-iisqueue.packets.json` (new)
- `web/src/lib/blackboxSeries.ts` (the `http` group title and `FIELD_NAMES` entries for the four counters only)
- `web/src/lib/blackboxCompare.ts` (the web quick question only)
- `web/src/lib/blackboxHttpPools.ts` (new, the card model: pool split on first and last dot, busiest first, caption choice)
- `web/src/lib/copy/blackboxHttpPoolsCopy.ts` (new, all card words)
- `web/tests/bl1003.httppools.model.test.cjs` (new)

## Must not change
- BL-1002's files `blackboxIisLog.ts`, `blackboxIisLogCopy.ts`; any component; the three machine-total names.

## Changes
1. Contract file from the approved prototype: states (REQ-014), captions, words; registry entry with the prototype path and hash.
2. `blackboxHttpPools.ts`: from series lines build `{pool, size, age, rejected, arriving}` per pool, busiest first (highest peak size, then oldest age), pool names with control characters removed, a function for the D-3 caption (size 0 at that time means "Nothing was waiting").
3. The test reads `internal/server/testdata/series-http-keys.json` (from P-02) and asserts the card model draws every pool key of the fixture and no label contains a raw key or "Integrated".

## Proof
Node tests only; the visual proof is P-08 and P-09.

## Depends on
Prototype BL-1011 approval (Eval 0 shows it); P-02 (the fixture). Lane U (SHARED-RULES R1): after BL-1002 P-07 for `web/src/lib/blackboxSeries.ts`; `blackboxCompare.ts` is in no lane but BL-1002 P-07 edits it first; `docs/prototypes/registry.json` is append-only (SHARED-RULES R1b), so its one entry does not wait for BL-1002's. Next in lane U: BL-1004 P-05.

## Eval
0. Precondition, run before starting: `head -1 docs/prototypes/reviews/blackbox-charts-iisqueue-design-gate.md | grep -c '^Approved: [0-9]'` prints 1 (the owner approved the prototype in the BL-1011 round and the coordinator wrote the date). If it prints 0 the packet is not buildable yet: stop.
1. `cd web && node --test tests/bl1003.httppools.model.test.cjs` exits 0 and its test titles start with `BL-1003`.
2. `cd web && node --test tests/*.test.cjs` exits 0.
3. `cd web && npm run check` exits 0.
4. `grep -c "series-http-keys.json" web/tests/bl1003.httppools.model.test.cjs` is at least 1.
5. `grep -c -i "Integrated" web/src/lib/copy/blackboxHttpPoolsCopy.ts` prints 0.
6. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.
7. `git diff --name-only $BASE..HEAD` lists only paths from `## Write scope` (`$BASE` is the commit the builder branched from, written as `Base: <sha>` in the first commit message; SHARED-RULES R3).

## Parity
- CLI: `unravis blackbox series --group http`
- MCP: `blackbox_get_series` (group `http`)
- Code mode: `unravis.blackbox_get_series`
Eval: item 4 reads the same fixture that P-02 and P-04 assert, so the screen, the server and the tool share one key list.
