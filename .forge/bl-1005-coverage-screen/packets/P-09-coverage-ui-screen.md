# P-09 coverage-ui-screen: the coverage view

Wave W1. Release rc.84 or rc.85. Risk: medium (build-fidelity gate). Builder: Sonnet, high effort for UI, then the fidelity comparison reviewer.

## Outcome
A view that matches the approved prototype state for state: headline, one table (a real table with headers), the retention line, the SQL line, "as of" time, a Refresh button, all states of `spec.md`.

## Write scope
- `web/src/components/BlackboxCoverage.svelte` (new)
- `web/src/components/blackboxCoverage/CoverageTable.svelte` (new)
- `web/src/components/blackboxCoverage/CoverageLines.svelte` (new; retention and SQL lines)
- `docs/prototypes/contracts/blackbox-coverage.md` (new: the build contract of PIPELINE step 9)
- `tools/e2e/specs/blackbox-coverage.spec.ts` (new, states and keyboard; the click path is P-10's spec)

## Must not change
`BlackboxCharts.svelte`, `BlackboxStatusDialog.svelte`, `BlackboxPanel.svelte` (P-10); the series code; the existing CoverageDrawer (audit sources).

## Changes
1. Reuse as prior art: the shared `Drawer.svelte` shell and close/focus-return rule of `CoverageDrawer.svelte:1-19`; the Blackbox status chip and tone classes; the "Recording health" wording of `blackboxHappened.ts:362`. Do not reuse `CoveragePanel.svelte` (audit source data).
2. Load with `api.coverage` (P-08), abort on close, one request in flight, no polling.
3. Table: columns Type, Status, First (last 24 h), Newest, Behind by, Gaps; each cell from `coverageRows`. Never-recorded rows fold into one line (D-2 A, if the prototype says so).
4. Contract file lists every widget, state and selector (`data-state`, `data-act`) so the fidelity gate can compare.
5. Fidelity: `node tools/prototypes/fidelity.mjs --proto web/prototype/blackbox-coverage-PROTOTYPE.html --built <url> --state ...` at each state; fix to zero differences before showing the owner.

## Proof
The Playwright spec runs against the demo exe (demo data is allowed for states; the live proof is P-11).

## Depends on
P-08; prototype BL-1011 approval.

## Eval
1. `cd tools/e2e && npx playwright test specs/blackbox-coverage.spec.ts` exits 0 in under 90 seconds; every test title starts with `BL-1005` (`grep -c "test('BL-1005" tools/e2e/specs/blackbox-coverage.spec.ts` is at least 9, one per state).
2. `node tools/prototypes/fidelity.mjs` over the states of the contract exits 0 with zero differences (the report path is written in the PR).
3. A test in the spec reads the table through the page and compares first, newest, gaps and status of each row with the JSON of the route for the same Blackbox (`expect(rows).toEqual(routeRows)`): the screen shows what the CLI, MCP and Code mode return.
4. `cd web && npm run check` and `cd web && npm test` exit 0.
5. `grep -c "<table" web/src/components/blackboxCoverage/CoverageTable.svelte` is at least 1 and `grep -c "scope=\"col\"" web/src/components/blackboxCoverage/CoverageTable.svelte` is at least 5.
6. The spec presses Tab through the view and Esc: focus returns to the opener (assertion title contains `keyboard`).

## Parity
- CLI: `unravis blackbox coverage [--id ID | --host NAME]` (exists).
- MCP: `blackbox_get_coverage` (exists).
- Code mode: `unravis.blackbox_get_coverage` (exists).
Eval 3 is the parity eval: the screen's rows equal the shared code's rows.
