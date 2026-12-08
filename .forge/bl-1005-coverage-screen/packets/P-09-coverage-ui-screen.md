# P-09 coverage-ui-screen: the coverage view

Item folder: `.forge/bl-1005-coverage-screen/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root (the web evals `cd web` first). `$BASE` is the commit this packet branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).

Wave W1 step 2. Release rc.85 (SHARED-RULES R6). Needs the prototype approval of `decisions.md` (id `blackbox-coverage`, line `Status: answered`): the builder reads it first and stops if it says `open`; the build never differs from the approved prototype (build-fidelity gate). Risk: medium. Builder: Sonnet, high effort for UI, then the fidelity comparison reviewer.

## Outcome
A view that matches the approved prototype state for state: headline, one table (a real table with headers), the retention line, the SQL line, "as of" time, a Refresh button, all states of `spec.md`.

## Write scope
- `web/src/components/BlackboxCoverage.svelte` (new)
- `web/src/components/blackboxCoverage/CoverageTable.svelte` (new)
- `web/src/components/blackboxCoverage/CoverageLines.svelte` (new; retention and SQL lines)
- `docs/prototypes/contracts/blackbox-coverage.md` (new: the build contract of PIPELINE step 9)
- `tools/e2e/specs/blackbox-coverage.spec.ts` (new, states, keyboard, refresh; the click path is P-10's spec; every test title starts with `BL-1005: ` because `run-e2e.ps1` matches the id followed by a colon)
- `docs/prototypes/registry.json` (the `blackbox-coverage` entry only: built paths and the fidelity attestation; if the registry is not the file the fidelity check reads, the builder names the file it reads in the PR)

## Must not change
`BlackboxCharts.svelte`, `BlackboxStatusDialog.svelte`, `BlackboxPanel.svelte` (P-10); the series code; the existing CoverageDrawer (audit sources).

## Changes
1. Reuse as prior art: the shared `Drawer.svelte` shell and close/focus-return rule of `CoverageDrawer.svelte:1-19`; the Blackbox status chip and tone classes; the "Recording health" wording of `blackboxHappened.ts:362`. Do not reuse `CoveragePanel.svelte` (audit source data).
2. Load with `api.coverage` (P-08), abort on close, one request in flight, no polling.
3. Table: columns Type, Status, First (last 24 h), Newest, Behind by, Gaps; each cell from `coverageRows`. Never-recorded rows fold into one line (D-2 A, if the prototype says so).
3b. Refresh (REQ-017 a, clumsy-user finding CLU-40): the button is disabled while a read runs and a second click sends no second read; on the server's too-frequent refusal the screen shows "Wait a minute and try again." and re-enables the button. Saved copy and clock-wrong headlines come from P-08 `headline(item)`; no new words are invented here.
4. Contract file lists every widget, state and selector (`data-state`, `data-act`) so the fidelity gate can compare.
5. Fidelity: `node tools/prototypes/fidelity.mjs --proto web/prototype/blackbox-coverage-PROTOTYPE.html --built <url> --state ...` at each state; fix to zero differences before showing the owner.

## Proof
The Playwright spec runs against the demo exe (demo data is allowed for states; the live proof is P-11).

## Depends on
- P-08 merged; prototype BL-1011 approval (`decisions.md`).
- Lane U (SHARED-RULES R1): new component files only, plus the registry entry; it starts after P-08 in the lane, and P-10 follows it.
- The registry `blackbox-status` entry has `builtGlobs` that trigger the fidelity attest (`tools/ci/check-fidelity-attest.mjs`) when `BlackboxStatusDialog.svelte` changes; this packet does not touch that file (P-10 does and carries the re-attest or a `Fidelity-Waiver:` line).

## Eval
1. `cd tools/e2e && npx playwright test specs/blackbox-coverage.spec.ts` exits 0 in under 90 seconds; every test title starts with `BL-1005: ` (`grep -c "test('BL-1005: " tools/e2e/specs/blackbox-coverage.spec.ts` is at least 14: one per state row of `spec.md` (12), one for keyboard and one for refresh).
2. `node tools/prototypes/fidelity.mjs --proto web/prototype/blackbox-coverage-PROTOTYPE.html --built <url> --state <each state of the contract>` exits 0 with zero differences at every state (the report path is written in the PR); `grep -c 'data-state=' docs/prototypes/contracts/blackbox-coverage.md` is at least 12.
3. A test in the spec reads the table through the page and compares first, newest, gaps and status of each row with the JSON of the route for the same Blackbox (`expect(rows).toEqual(routeRows)`): the screen shows what the CLI, MCP and Code mode return.
4. `cd web && npm run check` exits 0, and `cd web && npm test 2>&1 | grep -c '^# fail 0$'` prints 1.
5. `grep -c '<table' web/src/components/blackboxCoverage/CoverageTable.svelte` is at least 1 and `grep -c 'scope="col"' web/src/components/blackboxCoverage/CoverageTable.svelte` is at least 5.
6. The spec presses Tab through the view and Esc: focus returns to the opener (the assertion title is `BL-1005: keyboard ...`: `grep -c "test('BL-1005: keyboard" tools/e2e/specs/blackbox-coverage.spec.ts` prints 1).
7. Refresh (REQ-017 a): the spec clicks Refresh twice quickly and counts requests to `/api/blackbox/*/coverage` with `page.route`: exactly 1 (`grep -c "test('BL-1005: refresh sends one read" tools/e2e/specs/blackbox-coverage.spec.ts` prints 1); a second case answers 429 and expects the text `Wait a minute and try again.` and an enabled button.
8. Only the write scope changed: `git diff --name-only $BASE..HEAD | grep -vxF -e web/src/components/BlackboxCoverage.svelte -e web/src/components/blackboxCoverage/CoverageTable.svelte -e web/src/components/blackboxCoverage/CoverageLines.svelte -e docs/prototypes/contracts/blackbox-coverage.md -e tools/e2e/specs/blackbox-coverage.spec.ts -e docs/prototypes/registry.json | wc -l` prints 0.

## Parity
- CLI: `unravis blackbox coverage --host web` (exists).
- MCP: `blackbox_get_coverage` (exists).
- Code mode: `unravis.blackbox_get_coverage` (exists).
Eval 3 is the parity eval: the screen's rows equal the shared code's rows.
