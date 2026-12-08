# P-07 Contract, plain names and the card model

Wave W1a (waits for the owner's approval of the prototype, BL-1011). Release rc.85. Risk low. This packet owns `web/src/lib/blackboxSeries.ts` and `web/src/lib/blackboxCompare.ts` for BL-1002; BL-1003 edits them later in W1b.

## Outcome
The approved prototype is written down as a contract and registered for the fidelity gate. The web library names every iisLog line in plain words, titles the group, builds one card per site from the series answer, and turns flags into the reason sentences. No screen yet.

## Write scope
- `docs/prototypes/contracts/blackbox-charts-iislog.md` (new)
- `docs/prototypes/registry.json`
- `docs/prototypes/fidelity/blackbox-charts-iislog.packets.json` (new)
- `web/src/lib/blackboxSeries.ts`
- `web/src/lib/blackboxCompare.ts`
- `web/src/lib/blackboxIisLog.ts` (new)
- `web/src/lib/copy/blackboxIisLogCopy.ts` (new)
- `web/tests/bl1002.iislog.model.test.cjs` (new)

## Must not change
- `web/src/components/*`; any existing key's name or unit; `GROUP_ORDER` of other groups; BL-1003's `http` names (W1b).

## Changes
1. Contract per `docs/prototypes/contracts/blackbox-status-charts.md` format: components, selectors, states, "Parity", "Deviations: none".
2. `GROUP_TITLES.iisLog = 'IIS request logs'`, placed after `iis`. `FIELD_NAMES` or an iisLog-only name table (so `requests` and `timed` are not renamed elsewhere) for the 19 fields and 6 flags, plain name first, log field in brackets (REQ-013). `split()` handles `iisLog.W3SVC1.status5xx` and `iisLog.coverSec`.
3. `blackboxIisLog.ts`: `iisLogCards(lines)` (site id, name from the label, lines by role), `iisLogReasons(flags)` (REQ-010 sentences), `windowWords(coverSec)` (REQ-018), the quick question (REQ-019). Pure functions, no DOM.
4. Test reads `internal/server/testdata/series-iislog-keys.json` and asserts every `siteKeys` and `flagKeys` entry has a plain name that is not the raw key, a unit, and that the drawn keys of `iisLogCards` equal the fixture (the third place of REQ-023).

## Proof
`node --test`. Live: P-11.

## Depends on
Prototype BL-1011 approval. P-01 (fixture).

## Eval
1. `cd web && node --test tests/bl1002.iislog.model.test.cjs` exits 0.
2. `cd web && node --test tests/blackbox.charts.test.cjs tests/blackbox.charts.happened.test.cjs tests/blackbox.charts.sql.test.cjs` exits 0 (nothing else broke).
3. `cd web && npm run check` exits 0.
4. `node tools/prototypes/test-consistency.mjs` exits 0.
5. `grep -c "iisLog" web/src/lib/blackboxSeries.ts` is at least 2.
6. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity
- CLI: `unravis blackbox series --group iisLog` (same keys, asserted by Eval 1 against the fixture)
- MCP: `blackbox_get_series` (group `iisLog`)
- Code mode: `unravis.blackbox_get_series`
Eval: `go test ./internal/mcp -run TestBBIISLogKeysThroughTheTool -count=1` (P-03) and Eval 1 read the same fixture file.
