# P-10 coverage-ui-entrypoints: reach it from the status pop-up and the charts page

Wave W1, after P-09. Release rc.84 or rc.85. Risk: medium (touches the large charts file; the Open charts merge freeze must be over). Builder: Sonnet, medium effort.

## Outcome
A "Coverage" button in the Blackbox status pop-up and a "Coverage" link on the charts page open the same view for the same Blackbox. The existing "Open charts" doorway stays. Reached by clicks from Home by a test.

## Write scope
- `web/src/components/BlackboxStatusDialog.svelte`
- `web/src/components/BlackboxCharts.svelte` (one link and one prop; no other change)
- `web/src/components/BlackboxPanel.svelte` (state `coverageFor`, like `chartsFor`, `:809`)
- `tools/e2e/specs/blackbox-coverage-entry.spec.ts` (new: Home to coverage by both paths)
- `docs/ui/entrypoints.json` (the UI text for the route row added in P-04)
- `docs/prototypes/registry.json` (UNVERIFIED: only if the contract needs a registry row; the file is shared by every UI item of this release, so serialise with the other packets that edit it)

## Must not change
The "Open charts" button and its contract (`docs/prototypes/contracts/blackbox-status-charts.md`), the charts drawing code, any other pop-up screen.

## Changes
1. Add the button in the pop-up where the prototype puts it; disabled with the same dashed-border rule as "Open charts" until the first reading exists, with its one-line caption.
2. Add the link on the charts page in the place the prototype shows.
3. Both open `BlackboxCoverage.svelte` (P-09) above the pop-up; Esc closes only the coverage view and returns focus to the opener.
4. Entry rows in `docs/ui/entrypoints.json`: `Home > More > Blackbox > Open status > Coverage` and `Home > More > Blackbox > Open charts > Coverage` (UNVERIFIED exact breadcrumb: take it from an existing Blackbox row of that file).

## Proof
The reachability spec; the live click is P-11.

## Depends on
P-09; prototype BL-1011 approval; the first merge of the Open charts work (freeze), to avoid conflicts in `BlackboxCharts.svelte`.

## Eval
1. `cd tools/e2e && npx playwright test specs/blackbox-coverage-entry.spec.ts` exits 0 in under 90 seconds; titles start with `BL-1005`; one test per path (status pop-up, charts page).
2. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0 (rule R1: entry point, click path, named test containing BL-1005).
3. `grep -c "Open charts" web/src/components/BlackboxStatusDialog.svelte` prints the same count as on `origin/develop` (`git show origin/develop:web/src/components/BlackboxStatusDialog.svelte | grep -c "Open charts"`): the old doorway is not removed.
4. `cd tools/e2e && npx playwright test specs/blackbox-status-flows.spec.ts specs/blackbox-card-help.spec.ts` exit 0 (existing pop-up specs still pass).
5. `cd web && npm run check && npm test` exit 0.
6. Entry-point fidelity (KNOWN-CONFUSIONS 2026-12-07): `node tools/prototypes/fidelity.mjs --proto web/prototype/blackbox-coverage-PROTOTYPE.html --built <url> --state "pop-up=[data-act=open-coverage][data-where=row]" --state "charts-link=[data-act=open-coverage][data-where=charts]" --out <dir>` exits 0 with zero differences (selectors UNVERIFIED until the contract of P-09 names them).

## Parity
- CLI: `unravis blackbox coverage [--id ID | --host NAME]` (exists).
- MCP: `blackbox_get_coverage` (exists).
- Code mode: `unravis.blackbox_get_coverage` (exists).
Opening a view is navigation; the data parity is P-09 Eval 3.
