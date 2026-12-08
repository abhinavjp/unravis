# P-08 coverage-ui-lib: the screen's data layer and words, no DOM

Item folder: `.forge/bl-1005-coverage-screen/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root (the web evals `cd web` first). `$BASE` is the commit this packet branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).

Wave W1 step 1. Release rc.85 (SHARED-RULES R6: needs the approved prototype). Needs the prototype approval of `decisions.md` (id `blackbox-coverage`): the builder reads the `Prototype approval` line first and stops if it says `open`. Risk: low. Builder: Sonnet, medium effort.

## Outcome
A TypeScript module that calls the coverage route, checks the shape of the answer, and turns each row into the words the screen shows (label, number text, tone). It holds the copy for every state of `spec.md`. All words come from `say` and `status` of the server; the module adds only labels and sentences around numbers.

## Write scope
- `web/src/lib/blackboxCoverage.ts` (new)
- `web/src/lib/copy/blackboxCoverageCopy.ts` (new)
- `web/src/lib/blackbox.ts` (add one method, `coverage`, to the existing `api` object beside `series`, `:573`)
- `web/tests/blackbox.coverage.model.test.cjs` (new)

## Must not change
`series` and every other method of `web/src/lib/blackbox.ts`; any component; `web/src/lib/blackboxSeries.ts`.

## Changes
1. `api.coverage(id, signal)` posts to `POST /api/blackbox/{id}/coverage` (P-04).
2. `checkCoverageShape(answer)`: refuses an answer missing `dataTypes`, a type outside the seven, or a status outside the seven words (`recording`, `behind`, `quiet`, `stopped`, `not-recorded`, `not-allowed`, `cannot-tell`); `copy` and `clockAhead` are optional; unknown extra fields are ignored (same style as the series shape check in `blackboxSeries.ts`).
3. `coverageRows(item)`: for each row `{label, state, first, last, lagText, gapsText, tone}`; times formatted in UTC with the zone named, using the shared `timeZone` helper if it can print UTC (`web/src/lib/timeZone.svelte.ts`), otherwise a fixed UTC formatter.
4. `headline(item)`: the one-line summary of the states table, including the saved-copy and clock-wrong headlines (REQ-016, REQ-017).
5. `retentionLine(item)` and `sqlLine(item)` per REQ-007 and REQ-008, every `limitedBy` value and every verdict has a sentence; `login-failed` and `permission` codes get plain words.
6. Copy file passes the copy lint (`web/src/lib/copy/copylint.ts`): no banned words from the spec.

## Proof
Model tests with the real snapshot saved by P-07 as a fixture (`web/tests/fixtures/blackbox-coverage-snapshot.json`; P-07 writes it, this packet only reads it).

## Depends on
- Prototype BL-1011 approval (`decisions.md`, Prototype approval block); P-04 merged (the route exists); P-07 merged (the fixture).
- Lane U (SHARED-RULES R1): this packet edits `web/src/lib/blackbox.ts` (one method); lane U is ordered by item, so it starts after every BL-1004 lane-U packet (P-05 to P-07) is merged to develop, and BL-1005 P-09 follows it.

## Eval
1. `cd web && node --test tests/blackbox.coverage.model.test.cjs 2>&1 | grep -c '^# fail 0$'` prints 1.
2. The test has one case per status word (7), per `limitedBy` value (4), per SQL verdict (7), plus the saved-copy and clock-wrong headlines: `cd web && node --test tests/blackbox.coverage.model.test.cjs 2>&1 | awk '/^# pass /{print ($3>=20)}'` prints 1.
3. `cd web && npm run check` exits 0 (svelte-check, types).
4. The copy file holds only user words and no identifier uses the banned ones: `grep -cE 'heartbeat|bucket|verdict' web/src/lib/copy/blackboxCoverageCopy.ts` prints 0, and `cd web && node --test tests/copylint.test.cjs tests/copy.screen.test.cjs 2>&1 | grep -c '^# fail 0$'` prints 1.
5. A shape test feeds the real JSON of `unravis blackbox coverage --host web -o json` (the snapshot fixture, no secrets) through the same `checkCoverageShape` the screen uses: `grep -c 'real snapshot' web/tests/blackbox.coverage.model.test.cjs` prints at least 1, and it passes under Eval 1.
6. Only the write scope changed: `git diff --name-only $BASE..HEAD | grep -vxF -e web/src/lib/blackboxCoverage.ts -e web/src/lib/copy/blackboxCoverageCopy.ts -e web/src/lib/blackbox.ts -e web/tests/blackbox.coverage.model.test.cjs | wc -l` prints 0.

## Parity
- CLI: `unravis blackbox coverage --host web` (exists).
- MCP: `blackbox_get_coverage` (exists).
- Code mode: `unravis.blackbox_get_coverage` (exists).
Parity eval: Eval 5 reads the CLI's JSON through the same shape check the screen uses; P-04 Eval 2 proves the route equals the MCP tool.
