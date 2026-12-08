# P-07 Deadlock markers on the Blackbox timeline

Wave W1.3 (UI, after P-06: both edit `BlackboxCharts.svelte`). Release: rc.85. Risk: medium. Model: Sonnet, medium effort, Impeccable and AI-slop check.

## Outcome

A deadlock shows on the time axis of the charts, like a dump or restart marker: exact (`deadlock`) or approximate (`deadlock-seen`, drawn lighter), with a plain explanation on hover and focus, and in the "What happened" list. Clicking a marker's "see statements" link opens the Top statements view around that time (P-06). When the range has no deadlock file read and no counter, the screen says "deadlocks are not recorded for this range" with the reason, not an empty chart.

## Write scope

- `web/src/components/BlackboxCharts.svelte`: add the deadlock entries to `markerLines` (line ~370) and the legend; no other edit.
- `web/src/components/BlackboxDeadlockNote.svelte` (new): the hover and focus explanation, so the main component only gets a mount.
- `tools/e2e/specs/bl1004-deadlock-markers.spec.ts` (new).
- `docs/prototypes/reviews/bl-1004-deadlock-markers-ui-r1.md` (new).
- `docs/whatsnew/fragments/bl-1004-deadlock-markers.json` (new).

## Must not change

`web/src/lib/**` (P-05), other markers' look and tests, the existing dump and restart behaviour (`blackbox.charts.happened.test.cjs` must still pass), any Go file.

## Changes

1. Marker data comes from `happened.drawn.deadlocks` (P-05); the component draws it, nothing is re-derived.
2. Words: "A deadlock happened here. SQL Server stopped one of two sessions that were waiting on each other. Exact time: <UTC>." and "SQL Server counted a deadlock in this reading. The time is approximate." Details of who lost are not recorded: the panel says so in one sentence behind "?".
3. 390 px: the markers collapse to a count chip with the same text on tap; keyboard: markers are focusable in time order.
4. "No data" reasons use `deadlocksState` from the server: `none` means "No deadlock in this range. SQL Server was read."; `counter-only` means "Counted by SQL Server, exact times are not recorded on this setting."; `not-recorded` means "Deadlocks are not recorded for this range."

## Proof

Playwright spec on the golden answer (MOCK), fresh-reviewer screenshot report, fidelity gate. Real data only in P-08.

## Depends on

Prototype BL-1011 approval; P-05; P-06 (same component file, run after it).

## Eval

1. `pwsh tools/e2e/run-e2e.ps1 -Only BL-1004` exits 0 in under 90 seconds; every title starts with `BL-1004`: `grep -c "test(" tools/e2e/specs/bl1004-deadlock-markers.spec.ts` equals `grep -c "test('BL-1004" tools/e2e/specs/bl1004-deadlock-markers.spec.ts`.
2. The spec checks both kinds and the three states: `grep -c "deadlock-seen" tools/e2e/specs/bl1004-deadlock-markers.spec.ts` is at least 1; `grep -cE "none|counter-only|not-recorded" ...` is at least 3.
3. `cd web && node --test tests/blackbox.charts.happened.test.cjs tests/blackbox.sqltop.model.test.cjs` exits 0.
4. `cd web && npm run check` exits 0.
5. `grep -rl "Recorder note: deadlock" web/src | wc -l` prints 0.
6. `node tools/prototypes/fidelity-gate.mjs` for the registered prototype exits 0.
7. Review file: `grep -i "blocker" docs/prototypes/reviews/bl-1004-deadlock-markers-ui-r1.md | grep -vci "fixed"` prints 0.
8. `node tools/completeness/check.mjs --mode pr --base origin/develop --head HEAD` exits 0 and `node tools/ci/check-parity-answer.mjs --base origin/develop --pr-body-file <body.md>` exits 0.

## Parity

- CLI: `unravis blackbox events` (lists the same `deadlock` and `deadlock-seen` markers; P-02)
- MCP: `blackbox_get_events` (the same markers; P-02)
- Code mode: `blackbox_get_events` (the same tool)

Proof of equal numbers: `TestBL1004GoldenAnswer`, `TestBL1004MCPEventsListsDeadlockMarkers`, `TestBL1004CLIEventsPrintsDeadlockMarkers` and the web model test read the same golden file; the spec asserts the marker count on screen equals the golden's marker count.
