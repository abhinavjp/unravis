# P-05 Web model: read the new fields, name the lines, make deadlock markers happen-items

Wave W1.1 (UI). Release: rc.85. Risk: medium. Model: Sonnet, medium effort. Pure TypeScript (no DOM), tested with `node --test`.

## Outcome

The web code can turn the series answer's new fields into what the screen shows, with the final words from the approved prototype: a typed `topStatements` list with plain labels and state sentences, `deadlock` and `deadlock-seen` markers as "What happened" items (not "Recorder note: deadlock"), and plain names for the `sqlDmv.qhash.*` lines that today have none. No recomputation of ranks or sums.

## Write scope

- `web/src/lib/blackboxSqlTop.ts` (new): types, parser for `sql.topStatements`, state sentences, short hash label, the "new plan seen" sentence, the sort-name sentence.
- `web/src/lib/blackboxSqlNames.ts`: extend `SeriesSql` with the new optional fields; add names and one-sentence meanings for the qhash lines (`qCpuUs`, `qElapsedUs`, `qReads`, `qExecs` and the four cumulative ones) so `sqlDmvLine()` returns them for five-part keys; keep own-property lookups.
- `web/src/lib/blackboxSeries.ts`: parse `sql` into the answer (one line near line 75; types only).
- `web/src/lib/blackboxHappened.ts`: `noteItem` handles the kinds `deadlock` and `deadlock-seen` (title, detail, tone `warn`); `happenedItems` keeps them in the list and in `drawn` (new key `deadlocks`, capped by `MAX_DRAWN`).
- `web/tests/blackbox.sqltop.model.test.cjs` (new).

## Must not change

Any `.svelte` file, any server or Go file, existing exported names and their behaviour (add only). Clash risk: BL-1002 and BL-1003 may also edit `blackboxSeries.ts` and `blackboxHappened.ts`; the coordinator serialises these packets (see `plan.md`, risks).

## Changes

1. Read `internal/server/testdata/bl1004-series.golden.json` in the test with `fs.readFileSync`, as `web/tests/blackbox.checks.model.test.cjs` reads `catalog.json`.
2. Words come from the prototype round (BL-1011); until then use the drafts in `spec.md` REQ-040 to REQ-043. Rules: first-time investigator, no "plan handle", "fingerprint" alone, "qhash", "delta", "DMV" on a first screen; one sort name in the column header; two statements never get the same label (the label is `Statement` plus the first 6 hex digits, lengthened if two collide).
3. `deadlock-seen` copy says the time is approximate.
4. Every string from the answer is shown through the existing safe-text helpers (`safeText`); a hash that does not match `^0x[0-9A-Fa-f]{16}$` is dropped and counted.

## Proof

Model tests on the golden answer. The rendered screen is P-06 and P-07.

## Depends on

Prototype BL-1011 approval (words and states); P-01 merged (golden file); P-02 merged (the doors, so Parity lines are true).

## Eval

1. `cd web && node --test tests/blackbox.sqltop.model.test.cjs` exits 0 and `node --test tests/blackbox.sqltop.model.test.cjs | grep -cE '^# pass ([89]|[1-9][0-9])'` prints 1 (at least 8 pass); test titles carry `BL-1004` (`grep -c "BL-1004" web/tests/blackbox.sqltop.model.test.cjs` is at least 8).
2. The model reads the shared golden: `grep -c "bl1004-series.golden.json" web/tests/blackbox.sqltop.model.test.cjs` prints 1; the test asserts the first row's `qHash`, `rank`, `cpuUs` and `planSeen` equal the golden's.
3. `cd web && node --test tests/blackbox.charts.happened.test.cjs tests/blackbox.happened.held.test.cjs tests/blackbox.series.labels.test.cjs` exits 0.
4. `cd web && node --test tests/*.test.cjs` exits 0.
5. `cd web && npm run check` exits 0 (svelte-check, no new type error).
6. `grep -n "Recorder note" web/src/lib/blackboxHappened.ts` still finds the fallback, and a new test proves `noteItem({kind:'deadlock'...})` does not use it.
7. No text can come through: `grep -cE "sql_text|query_plan|queryText" web/src/lib/blackboxSqlTop.ts` prints 0.
8. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0.

## Parity

- CLI: `unravis blackbox series --group sqlDmv.qhash` (prints the same rows; P-02)
- MCP: `blackbox_get_series` (returns the same `sql` object; P-02)
- Code mode: `blackbox_get_series` (same tool)
