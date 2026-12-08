# P-07 Deadlock markers on the Blackbox timeline

Item folder: `.forge/bl-1004-sql-deadlocks-top-statements/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root (lines starting `pwsh` excepted). `$BASE` is the commit this packet branched from; the builder writes `Base: <sha>` in the first commit message (SHARED-RULES R3).

Wave W1 step 3 (UI, after P-06: both edit `BlackboxCharts.svelte`). Release: rc.85. Risk: medium. Model: Sonnet, medium effort, Impeccable and AI-slop check.

## Outcome

A deadlock shows on the time axis of the charts, like a dump or restart marker: exact (`deadlock`) or approximate (`deadlock-seen`, drawn lighter), with a plain explanation on hover and focus, and in the "What happened" list. Clicking a marker's "see statements" link opens the Top statements view around that time (P-06). When the range has no deadlock file read and no counter, the screen says "deadlocks are not recorded for this range" with the reason, not an empty chart.

## Write scope

- `web/src/components/BlackboxCharts.svelte`: add the deadlock entries to `markerLines` (line ~370) and the legend; no other edit.
- `web/src/components/BlackboxDeadlockNote.svelte` (new): the hover and focus explanation, so the main component only gets a mount.
- `tools/e2e/specs/bl1004-deadlock-markers.spec.ts` (new).
- `docs/prototypes/reviews/bl-1004-deadlock-markers-ui-r1.md` (new).
- `docs/whatsnew/fragments/bl-1004-deadlock-markers.json` (new).
- `docs/prototypes/fidelity/blackbox-status.attest.json` (only when P-06 Changes 7 says re-attest).

## Must not change

`web/src/lib/**` (P-05), other markers' look and tests, the existing dump and restart behaviour (`blackbox.charts.happened.test.cjs` must still pass), any Go file.

## Changes

1. Marker data comes from `happened.drawn.deadlocks` (P-05); the component draws it, nothing is re-derived.
2. Words: "A deadlock happened here. SQL Server stopped one of two sessions that were waiting on each other. Exact time: <UTC>." and "SQL Server counted a deadlock in this reading. The time is approximate." Details of who lost are not recorded: the panel says so in one sentence behind "?".
3. 390 px: the markers collapse to a count chip with the same text on tap; keyboard: markers are focusable in time order.
4. When the server cut the list (`deadlocksCut` above 0) the legend says "Showing the newest 50 of N deadlocks" (N is `deadlocksTotal`, REQ-045; the sentence comes from the P-05 function).
5. "No data" reasons use `deadlocksState` from the server: `none` means "No deadlock in this range. SQL Server was read."; `counter-only` means "Counted by SQL Server, exact times are not recorded on this setting."; `not-recorded` means "Deadlocks are not recorded for this range."

## Proof

Playwright spec on the golden answer (MOCK), fresh-reviewer screenshot report, fidelity gate. Real data only in P-08.

## Depends on

- Prototype approval (BL-1011): `decisions.md`, "Prototype approval", says `Status: answered` (Forge clarify records your chat answer and its time). If it says `open`, stop. The markers are part of the one prototype `bl-1004-sql-top`; its contract file `docs/prototypes/contracts/bl-1004-sql-top.md` (written by P-06) lists the marker widgets, legend and note too.
- P-05 merged; P-06 merged (same component file, run after it).
- Lane U (SHARED-RULES R1): the last BL-1004 lane-U packet. BL-1005 P-08 starts after this packet is merged to develop.
- Fidelity (SHARED-RULES R9): this packet touches files matched by `builtGlobs` of the registry screen `blackbox-status`; it carries the re-attest step (about 50 minutes, P-06 Changes 7; a re-attest done in P-06 covers this packet's files only if it ran after them, otherwise re-run it) or a `Fidelity-Waiver:` line from the owner, written here when he gives it.

## Eval

1. `cd tools/e2e && npx playwright test specs/bl1004-deadlock-markers.spec.ts` exits 0 in under 90 seconds; every title has the form `BL-1004: <text>` (the runner matches a title that starts with the id and a colon, so `pwsh tools/e2e/run-e2e.ps1 -Only BL-1004` finds them): `grep -c "test(" tools/e2e/specs/bl1004-deadlock-markers.spec.ts` equals `grep -c "test('BL-1004: " tools/e2e/specs/bl1004-deadlock-markers.spec.ts`.
2. The spec checks both kinds and the three states: `grep -c "deadlock-seen" tools/e2e/specs/bl1004-deadlock-markers.spec.ts` is at least 1; `grep -cE "none|counter-only|not-recorded" ...` is at least 3.
3. `cd web && node --test tests/blackbox.charts.happened.test.cjs tests/blackbox.sqltop.model.test.cjs` exits 0.
4. `cd web && npm run check` exits 0.
5. The deadlock items never use the fallback "Recorder note" wording: the spec asserts it (`grep -c "not.toContainText('Recorder note" tools/e2e/specs/bl1004-deadlock-markers.spec.ts` is at least 1; the fallback text is built from the kind in `web/src/lib/blackboxHappened.ts:203-214`, so a grep for the literal string in the source cannot show it) and the model test of P-05 (`noteItem({kind:'deadlock'...})`) passes in Eval 3.
6. The fidelity attestation check passes: `node tools/ci/check-fidelity-attest.mjs --base $BASE --head HEAD --pr-body-file <body.md>` exits 0 (see P-06 Changes 7).
7. Review file: `grep -i "blocker" docs/prototypes/reviews/bl-1004-deadlock-markers-ui-r1.md | grep -vci "fixed"` prints 0.
8. `node tools/completeness/check.mjs --mode pr --base $BASE --head HEAD` exits 0 and `node tools/ci/check-parity-answer.mjs --base $BASE --pr-body-file <body.md>` exits 0. Only the write scope changed: `git diff --name-only $BASE..HEAD | grep -vxF -e web/src/components/BlackboxCharts.svelte -e web/src/components/BlackboxDeadlockNote.svelte -e tools/e2e/specs/bl1004-deadlock-markers.spec.ts -e docs/prototypes/reviews/bl-1004-deadlock-markers-ui-r1.md -e docs/whatsnew/fragments/bl-1004-deadlock-markers.json -e docs/prototypes/fidelity/blackbox-status.attest.json | wc -l` prints 0.

## Parity

- CLI: `unravis blackbox events` (lists the same `deadlock` and `deadlock-seen` markers; P-02)
- MCP: `blackbox_get_events` (the same markers; P-02)
- Code mode: `blackbox_get_events` (the same tool)

Proof of equal numbers: `TestBL1004GoldenAnswer`, `TestBL1004MCPEventsListsDeadlockMarkers`, `TestBL1004CLIEventsPrintsDeadlockMarkers` and the web model test read the same golden file; the spec asserts the marker count on screen equals the golden's marker count.
