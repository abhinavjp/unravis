# P-06 "Top statements" view in the Blackbox charts

Item folder: `.forge/bl-1004-sql-deadlocks-top-statements/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root (lines starting `pwsh` excepted). `$BASE` is the commit this packet branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).

Wave W1 step 2 (UI, after P-05). Release: rc.85. Risk: medium. Model: Sonnet, medium effort, with Impeccable and the AI-slop check (owner rule: every UI task).

## Outcome

On the Blackbox chart screen a person can open "Top statements" for the range on screen and read, in plain words, the statements that used the most SQL Server time in that range, with the numbers the server computed, a "New plan seen" mark where the server says so, and an honest sentence for each no-data state. It looks like the approved prototype. Query text and object names are not shown (D-4 A, D-1 A).

## Write scope

- `web/src/components/BlackboxSqlTop.svelte` (new).
- `web/src/components/BlackboxCharts.svelte`: one import and one mount (a few lines; no other edit).
- `tools/e2e/specs/bl1004-sql-top-statements.spec.ts` (new).
- `docs/prototypes/reviews/bl-1004-sql-top-ui-r1.md` (new; the fresh reviewer's screenshot report, PIPELINE step 10).
- `docs/whatsnew/fragments/bl-1004-sql-top-statements.json` (new; read `docs/whatsnew/README.md` for the format).
- `docs/prototypes/contracts/bl-1004-sql-top.md` (new, from the approved prototype; PIPELINE step 9; it lists the Top statements panel and also the deadlock marker widgets, legend and note that P-07 builds).
- `docs/prototypes/fidelity/blackbox-status.attest.json` (only when Changes 7 says re-attest).

## Must not change

`web/src/lib/**` (P-05 owns it; a missing model function goes back to P-05), `internal/**`, other components, the other charts' behaviour, existing e2e specs. New UI goes in the new component so BL-1002 and BL-1003, which also edit `BlackboxCharts.svelte`, only conflict on the import line.

## Changes

1. Build exactly what the approved prototype shows (build-fidelity gate, `tools/prototypes/fidelity-gate.mjs`, rule 2026-12-05: never show a build that differs from its prototype; deviations are listed and approved).
2. States: loading (existing skeleton), error (existing series error), empty `none`, empty `not-recorded` (with the reason from the SQL card), `cut`, long names, 20 rows, keyboard (Tab to rows, Enter explains, Esc closes). 1440 and 390, dark and light.
3. Copy rules from `spec.md` REQ-042 and `docs/prototypes/KNOWN-CONFUSIONS.md`: one sentence of purpose at the top, jargon behind "?", sort named in the column header, no silent re-rank, never the same label twice.
4. The data is `answer.sql.topStatements` as parsed by P-05. The component recomputes nothing.
5. Click path from Home: Home > More > Blackbox > the host > Open charts > SQL group > Top statements. The spec starts at Home and follows it (PIPELINE step 11).
6. PR body: `## Parity` names the commands (below), `## Mock versus live data` says the spec answers its own routes with the golden answer (MOCK) and that nothing ran on a real SQL Server until P-08.
7. Fidelity registration: the new component files match `builtGlobs` of the registry screen `blackbox-status` (`docs/prototypes/registry.json`), so `tools/ci/check-fidelity-attest.mjs` needs a clean re-attestation (`node tools/prototypes/attest.mjs --slug blackbox-status --report-dir <dir>`, a full gate run takes about 50 minutes) or a `Fidelity-Waiver: blackbox-status <reason>` line in the PR body that the owner approved. The BL-1011 round decides whether the BL-1004 prototype (id `bl-1004-sql-top`) joins that gate or gets its own slug under `tools/prototypes/gates/`; the builder follows that decision (UNVERIFIED which: `ls tools/prototypes/gates` shows only `blackbox-status` today).

## Proof

Playwright spec with the golden answer served as the series reply; screenshot report read by a fresh reviewer; fidelity gate report.

## Depends on

- Prototype approval (BL-1011): `decisions.md`, "Prototype approval", says `Status: answered` (Forge clarify records your chat answer and its time). If it says `open`, stop; this packet is not buildable.
- P-05 merged; P-02 merged (parity commands exist).
- Lane U (SHARED-RULES R1): after P-05, and after the last BL-1003 lane-U packet is merged to develop; P-07 follows this packet; BL-1005 P-08 starts after BL-1004 P-07. It edits `web/src/components/BlackboxCharts.svelte` (a few lines).
- Fidelity (SHARED-RULES R9): this packet touches files matched by `builtGlobs` of the registry screen `blackbox-status`; it carries the re-attest step (about 50 minutes, P-06 Changes 7) or a `Fidelity-Waiver:` line from the owner, written here when he gives it.

## Eval

1. `cd tools/e2e && npx playwright test specs/bl1004-sql-top-statements.spec.ts` exits 0 in under 90 seconds. Every test title has the form `BL-1004: <text>` (the runner matches a title that starts with the id and a colon, `tools/e2e/run-e2e.ps1:31`, so `pwsh tools/e2e/run-e2e.ps1 -Only BL-1004` finds them): `grep -c "test(" tools/e2e/specs/bl1004-sql-top-statements.spec.ts` equals `grep -c "test('BL-1004: " tools/e2e/specs/bl1004-sql-top-statements.spec.ts`.
2. The spec covers the states: `grep -cE "empty|loading|error|long|many|keyboard" tools/e2e/specs/bl1004-sql-top-statements.spec.ts` is at least 6 and it runs at both widths: `grep -c "390" tools/e2e/specs/bl1004-sql-top-statements.spec.ts` is at least 1 and `grep -c "1440" ...` at least 1.
3. Reachable: the first navigation in the spec is the home page and no direct route to the panel is used: `grep -c "page.goto('/')\|page.goto(\"/\")" tools/e2e/specs/bl1004-sql-top-statements.spec.ts` is at least 1.
4. The fidelity attestation check passes: `node tools/ci/check-fidelity-attest.mjs --base $BASE --head HEAD --pr-body-file <body.md>` exits 0 (clean attestation of the gate the BL-1011 round chose, or an owner-approved waiver line in the body; see Changes 7).
5. `cd web && npm run check` exits 0 and `cd web && node --test tests/*.test.cjs` exits 0.
6. `grep -cE "sql_text|query_plan|queryText|objectName" web/src/components/BlackboxSqlTop.svelte` prints 0 (no text and no object name in this release).
7. `grep -c "BlackboxSqlTop" web/src/components/BlackboxCharts.svelte` prints 2 (import and mount) and `git diff --stat $BASE..HEAD -- web/src/components/BlackboxCharts.svelte | tail -1` shows at most 8 changed lines.
8. `test -f docs/prototypes/reviews/bl-1004-sql-top-ui-r1.md` exits 0 and `grep -ci "blocker" docs/prototypes/reviews/bl-1004-sql-top-ui-r1.md` shows every blocker line carries `fixed`: `grep -i "blocker" docs/prototypes/reviews/bl-1004-sql-top-ui-r1.md | grep -vci "fixed"` prints 0.
9. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0, and `node tools/ci/check-parity-answer.mjs --base $BASE --pr-body-file <body.md>` exits 0 (the PR body has the `## Parity` section). Only the write scope changed: `git diff --name-only $BASE..HEAD | grep -vxF -e web/src/components/BlackboxSqlTop.svelte -e web/src/components/BlackboxCharts.svelte -e tools/e2e/specs/bl1004-sql-top-statements.spec.ts -e docs/prototypes/reviews/bl-1004-sql-top-ui-r1.md -e docs/whatsnew/fragments/bl-1004-sql-top-statements.json -e docs/prototypes/contracts/bl-1004-sql-top.md -e docs/prototypes/fidelity/blackbox-status.attest.json | wc -l` prints 0 (the attestation file only when Changes 7 says re-attest).

## Parity

- CLI: `unravis blackbox series --group sqlDmv.qhash` (prints the same TOP STATEMENTS rows; P-02)
- MCP: `blackbox_get_series` (returns the same `sql.topStatements`; P-02)
- Code mode: `blackbox_get_series` (the same tool)

Proof that the panel and the doors show the same numbers: `web/tests/blackbox.sqltop.model.test.cjs` (P-05) and `TestBL1004GoldenAnswer`, `TestBL1004MCPSeriesKeepsServerNumbers`, `TestBL1004CLISeriesPrintsServerNumbers` all read `internal/server/testdata/bl1004-series.golden.json`; the Eval of this packet re-runs the web one and the spec asserts the first row's hash and CPU text equal the golden.
