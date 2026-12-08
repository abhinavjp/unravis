# P-06 "Top statements" view in the Blackbox charts

Wave W1.2 (UI, after P-05). Release: rc.85. Risk: medium. Model: Sonnet, medium effort, with Impeccable and the AI-slop check (owner rule: every UI task).

## Outcome

On the Blackbox chart screen a person can open "Top statements" for the range on screen and read, in plain words, the statements that used the most SQL Server time in that range, with the numbers the server computed, a "New plan seen" mark where the server says so, and an honest sentence for each no-data state. It looks like the approved prototype. Query text and object names are not shown (D-4 A, D-1 A).

## Write scope

- `web/src/components/BlackboxSqlTop.svelte` (new).
- `web/src/components/BlackboxCharts.svelte`: one import and one mount (a few lines; no other edit).
- `tools/e2e/specs/bl1004-sql-top-statements.spec.ts` (new).
- `docs/prototypes/reviews/bl-1004-sql-top-ui-r1.md` (new; the fresh reviewer's screenshot report, PIPELINE step 10).
- `docs/whatsnew/fragments/bl-1004-sql-top-statements.json` (new; read `docs/whatsnew/README.md` for the format).
- `docs/prototypes/contracts/bl-1004-sql-top.md` (new, from the approved prototype; PIPELINE step 9).

## Must not change

`web/src/lib/**` (P-05 owns it; a missing model function goes back to P-05), `internal/**`, other components, the other charts' behaviour, existing e2e specs. New UI goes in the new component so BL-1002 and BL-1003, which also edit `BlackboxCharts.svelte`, only conflict on the import line.

## Changes

1. Build exactly what the approved prototype shows (build-fidelity gate, `tools/prototypes/fidelity-gate.mjs`, rule 2026-12-05: never show a build that differs from its prototype; deviations are listed and approved).
2. States: loading (existing skeleton), error (existing series error), empty `none`, empty `not-recorded` (with the reason from the SQL card), `cut`, long names, 20 rows, keyboard (Tab to rows, Enter explains, Esc closes). 1440 and 390, dark and light.
3. Copy rules from `spec.md` REQ-042 and `docs/prototypes/KNOWN-CONFUSIONS.md`: one sentence of purpose at the top, jargon behind "?", sort named in the column header, no silent re-rank, never the same label twice.
4. The data is `answer.sql.topStatements` as parsed by P-05. The component recomputes nothing.
5. Click path from Home: Home > More > Blackbox > the host > Open charts > SQL group > Top statements. The spec starts at Home and follows it (PIPELINE step 11).
6. PR body: `## Parity` names the commands (below), `## Mock versus live data` says the spec answers its own routes with the golden answer (MOCK) and that nothing ran on a real SQL Server until P-08.

## Proof

Playwright spec with the golden answer served as the series reply; screenshot report read by a fresh reviewer; fidelity gate report.

## Depends on

Prototype BL-1011 approval (`Depends on: prototype BL-1011 approval`, not buildable before); P-05; P-02 (parity commands exist).

## Eval

1. `pwsh tools/e2e/run-e2e.ps1 -Only BL-1004` exits 0 in under 90 seconds; every test title in `tools/e2e/specs/bl1004-sql-top-statements.spec.ts` starts with `BL-1004`: `grep -c "test(" tools/e2e/specs/bl1004-sql-top-statements.spec.ts` equals `grep -c "test('BL-1004" tools/e2e/specs/bl1004-sql-top-statements.spec.ts`.
2. The spec covers the states: `grep -cE "empty|loading|error|long|many|keyboard" tools/e2e/specs/bl1004-sql-top-statements.spec.ts` is at least 6 and it runs at both widths: `grep -c "390" tools/e2e/specs/bl1004-sql-top-statements.spec.ts` is at least 1 and `grep -c "1440" ...` at least 1.
3. Reachable: the first navigation in the spec is the home page and no direct route to the panel is used: `grep -c "page.goto('/')\|page.goto(\"/\")" tools/e2e/specs/bl1004-sql-top-statements.spec.ts` is at least 1.
4. `node tools/prototypes/fidelity-gate.mjs` for the registered prototype `bl-1004-sql-top` (arguments as in `docs/prototypes/contracts/bl-1004-sql-top.md`) exits 0.
5. `cd web && npm run check` exits 0 and `cd web && node --test tests/*.test.cjs` exits 0.
6. `grep -cE "sql_text|query_plan|queryText|objectName" web/src/components/BlackboxSqlTop.svelte` prints 0 (no text and no object name in this release).
7. `grep -c "BlackboxSqlTop" web/src/components/BlackboxCharts.svelte` prints 2 (import and mount) and `git diff --stat origin/develop...HEAD -- web/src/components/BlackboxCharts.svelte | tail -1` shows at most 8 changed lines.
8. `test -f docs/prototypes/reviews/bl-1004-sql-top-ui-r1.md` exits 0 and `grep -ci "blocker" docs/prototypes/reviews/bl-1004-sql-top-ui-r1.md` shows every blocker line carries `fixed`: `grep -i "blocker" docs/prototypes/reviews/bl-1004-sql-top-ui-r1.md | grep -vci "fixed"` prints 0.
9. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0, and `node tools/ci/check-parity-answer.mjs --base origin/develop --pr-body-file <body.md>` exits 0 (the PR body has the `## Parity` section).

## Parity

- CLI: `unravis blackbox series --group sqlDmv.qhash` (prints the same TOP STATEMENTS rows; P-02)
- MCP: `blackbox_get_series` (returns the same `sql.topStatements`; P-02)
- Code mode: `blackbox_get_series` (the same tool)

Proof that the panel and the doors show the same numbers: `web/tests/blackbox.sqltop.model.test.cjs` (P-05) and `TestBL1004GoldenAnswer`, `TestBL1004MCPSeriesKeepsServerNumbers`, `TestBL1004CLISeriesPrintsServerNumbers` all read `internal/server/testdata/bl1004-series.golden.json`; the Eval of this packet re-runs the web one and the spec asserts the first row's hash and CPU text equal the golden.
