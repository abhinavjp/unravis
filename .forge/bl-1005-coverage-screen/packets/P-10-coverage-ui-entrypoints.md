# P-10 coverage-ui-entrypoints: reach it from the status pop-up and the charts page

Item folder: `.forge/bl-1005-coverage-screen/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root (the web evals `cd web` first). `$BASE` is the commit this packet branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).

Wave W1 step 3 (after P-09). Release rc.85 (SHARED-RULES R6). Needs the prototype approval of `decisions.md` (id `blackbox-coverage`, `Status: answered`); the builder stops if it says `open`. Risk: medium (touches the large charts file; the Open charts merge freeze must be over). Builder: Sonnet, medium effort.

## Outcome
A "Coverage" button in the Blackbox status pop-up and a "Coverage" link on the charts page open the same view for the same Blackbox. The existing "Open charts" doorway stays. Reached by clicks from Home by a test.

## Write scope
- `web/src/components/BlackboxStatusDialog.svelte`
- `web/src/components/BlackboxCharts.svelte` (one link and one prop; no other change)
- `web/src/components/BlackboxPanel.svelte` (state `coverageFor`, like `chartsFor`, `:809`)
- `tools/e2e/specs/blackbox-coverage-entry.spec.ts` (new: Home to coverage by both paths)
- `docs/ui/entrypoints.json` (turn the `backendOnly` row that P-04 added for the route into a `ui` row)
- `docs/ui/BACKEND-ONLY.md` (remove the line P-04 added for the same gap; `TestBackendOnlyDocListsEveryGap` needs both)
- `docs/prototypes/registry.json` (UNVERIFIED: only if the contract needs a registry row; the file is append-only (SHARED-RULES R1b): add the one entry, rebase on develop and keep both sides on a conflict)

## Must not change
The "Open charts" button and its contract (`docs/prototypes/contracts/blackbox-status-charts.md`), the charts drawing code, any other pop-up screen.

## Changes
1. Add the button in the pop-up where the prototype puts it; disabled with the same dashed-border rule as "Open charts" until the first reading exists, with its one-line caption.
2. Add the link on the charts page in the place the prototype shows.
3. Both open `BlackboxCoverage.svelte` (P-09) above the pop-up; Esc closes only the coverage view and returns focus to the opener.
4. Entry row in `docs/ui/entrypoints.json` (replaces the P-04 `backendOnly` row; the route has one row): `Home > More > Blackbox > Open status > Coverage` and `Home > More > Blackbox > Open charts > Coverage` (UNVERIFIED exact breadcrumb: take it from an existing Blackbox row of that file).

## Proof
The reachability spec; the live click is P-11.

## Depends on
- P-09 merged; prototype BL-1011 approval; the first merge of the Open charts work (freeze), to avoid conflicts in `BlackboxCharts.svelte`.
- Lane U (SHARED-RULES R1): after every BL-1004 lane-U packet and after BL-1005 P-09; it edits `BlackboxStatusDialog.svelte`, `BlackboxCharts.svelte`, `BlackboxPanel.svelte` and `docs/ui/entrypoints.json`. BL-1006 and later items start after it.
- Fidelity (`tools/ci/check-fidelity-attest.mjs`): `BlackboxStatusDialog.svelte` matches the `builtGlobs` of the registry screen `blackbox-status`, so this packet needs a clean re-attestation (`node tools/prototypes/attest.mjs --slug blackbox-status --report-dir <dir>`, about 50 minutes) or a `Fidelity-Waiver: blackbox-status <reason>` line in the PR body that the owner approved.

## Eval
1. `cd tools/e2e && npx playwright test specs/blackbox-coverage-entry.spec.ts` exits 0 in under 90 seconds; every title starts with `BL-1005: ` and `grep -c "test('BL-1005: " tools/e2e/specs/blackbox-coverage-entry.spec.ts` is at least 2 (one per path: status pop-up, charts page).
2. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0 (rule R1: entry point, click path, named test containing BL-1005).
3. `grep -c 'Open charts' web/src/components/BlackboxStatusDialog.svelte` prints the same number as `git show $BASE:web/src/components/BlackboxStatusDialog.svelte | grep -c 'Open charts'`: the old doorway is not removed (the builder writes both numbers in the PR).
4. `cd tools/e2e && npx playwright test specs/blackbox-status-flows.spec.ts specs/blackbox-card-help.spec.ts` exits 0 (existing pop-up specs still pass).
5. `cd web && npm run check` exits 0, and `cd web && npm test 2>&1 | grep -c '^# fail 0$'` prints 1.
7. `grep -c 'backendOnly' docs/ui/entrypoints.json` is one lower than at `$BASE` for the route row: `git show $BASE:docs/ui/entrypoints.json | grep -c 'api/blackbox/{id}/coverage.*backendOnly'` prints 1 and `grep -c 'api/blackbox/{id}/coverage.*backendOnly' docs/ui/entrypoints.json` prints 0; `go test ./internal/server -run 'TestEntrypointsCoverEverything|TestBackendOnlyDocListsEveryGap' -count=1` exits 0.
8. Only the write scope changed: `git diff --name-only $BASE..HEAD | grep -vxF -e web/src/components/BlackboxStatusDialog.svelte -e web/src/components/BlackboxCharts.svelte -e web/src/components/BlackboxPanel.svelte -e tools/e2e/specs/blackbox-coverage-entry.spec.ts -e docs/ui/entrypoints.json -e docs/ui/BACKEND-ONLY.md -e docs/prototypes/registry.json | wc -l` prints 0.
6. Entry-point fidelity (KNOWN-CONFUSIONS 2026-12-07): `node tools/prototypes/fidelity.mjs --proto web/prototype/blackbox-coverage-PROTOTYPE.html --built <url> --state "pop-up=[data-act=open-coverage][data-where=row]" --state "charts-link=[data-act=open-coverage][data-where=charts]" --out <dir>` exits 0 with zero differences (selectors UNVERIFIED until the contract of P-09 names them).

## Parity
- CLI: `unravis blackbox coverage --host web` (exists).
- MCP: `blackbox_get_coverage` (exists).
- Code mode: `unravis.blackbox_get_coverage` (exists).
Opening a view is navigation; the data parity is P-09 Eval 3.
