# P-08 coverage-ui-lib: the screen's data layer and words, no DOM

Wave W1. Release rc.84 if the prototype is approved in time, else rc.85. Risk: low. Builder: Sonnet, medium effort.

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
2. `checkCoverageShape(answer)`: refuses an answer missing `dataTypes`, a type outside the seven, or a status outside the seven words; unknown extra fields are ignored (same style as the series shape check in `blackboxSeries.ts`).
3. `coverageRows(item)`: for each row `{label, state, first, last, lagText, gapsText, tone}`; times formatted in UTC with the zone named, using the shared `timeZone` helper if it can print UTC (`web/src/lib/timeZone.svelte`), otherwise a fixed UTC formatter.
4. `headline(item)`: the one-line summary of the states table.
5. `retentionLine(item)` and `sqlLine(item)` per REQ-007 and REQ-008, every `limitedBy` value and every verdict has a sentence; `login-failed` and `permission` codes get plain words.
6. Copy file passes the copy lint (`web/src/lib/copy/copylint.ts`): no banned words from the spec.

## Proof
Model tests with the real snapshot saved by P-07 as a fixture (`web/tests/fixtures/blackbox-coverage-snapshot.json`; add it to this packet's scope when the prototype's snapshot is reused).

## Depends on
prototype BL-1011 approval; P-04 (the route exists).

## Eval
1. `cd web && node --test tests/blackbox.coverage.model.test.cjs` exits 0.
2. The test includes one case per status word (7), per `limitedBy` value (4), per SQL verdict (7): `grep -c "^  test(\|^test(\|^  it(" web/tests/blackbox.coverage.model.test.cjs` is at least 18 (UNVERIFIED style: `grep -n "test(\|it(" web/tests/blackbox.charts.test.cjs | head -3` to match).
3. `cd web && npm run check` exits 0 (svelte-check, types).
4. `grep -c "heartbeat\|bucket\|verdict" web/src/lib/copy/blackboxCoverageCopy.ts` prints `0` in string literals shown to the user (the builder runs the copy lint: `cd web && node --test tests/copylint.test.cjs tests/copy.screen.test.cjs`).
5. A shape test feeds the real JSON of `unravis blackbox coverage --host web -o json` (captured, no secrets) and passes `checkCoverageShape`.

## Parity
- CLI: `unravis blackbox coverage [--id ID | --host NAME]` (exists).
- MCP: `blackbox_get_coverage` (exists).
- Code mode: `unravis.blackbox_get_coverage` (exists).
Parity eval: Eval 5 reads the CLI's JSON through the same shape check the screen uses; P-04 Eval 2 proves the route equals the MCP tool.
