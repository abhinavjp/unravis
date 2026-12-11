# Design gate: blackbox-status-charts prototype

Prototype: `web/prototype/blackbox-status-charts-PROTOTYPE.html` (copy of the approved status prototype plus the Open charts doorway). Research: `docs/prototypes/research/blackbox-status-to-charts.md`. Analysis: `blackbox-status-charts-analysis.md`.

## Run 1 (7 Dec 2026, after the hub build, before any fix)

Precheck (`tools/prototypes/precheck.mjs`): FAIL 0, WARN 7 (axe-core not installed; five hidden-state warnings and one empty gap, all on the app shell and the base prototype, not on the new buttons). First screen 107 words (budget 120). Dead buttons 0. Console errors none. Overflow none at 390 and 1440.

Impeccable read-through (critique and audit of rendered 1440 and 390, dark and light dialog): hierarchy holds, one outlined button per place, icon plus words, focus returns to the opener, Esc closes only the charts, 44px target at 390, caption 12px matches existing hint size. No open finding.

AI Slop audit (`audit-ai-design-slop`, rendered 1440 and 390, states: has readings, None yet, charts stand-in):

| Priority | Class | Finding | Action |
|---|---|---|---|
| P1 | Quality defect | In "None yet" the row and headline still said "Last reading 3 Dec, 16:14" and the card said "Last read ...", while the button said charts wait for the first reading: contradicting facts | Fixed: the three strings read "No reading yet" in that state |
| P2 | Quality defect | Stand-in charts drawn at 460px in a 600px dialog, ragged right edge | Fixed: charts fill the dialog width |
| P3 | Slop pattern | None: no gradients, glows, extra cards or icons; the stand-in is flat, labelled, and uses existing tokens | none |

Unknowns: light-theme headline banner at 390 not screenshotted (same tokens as dark); the real charts pop-up is not drawn.

## Run 2 (after goldfish round 1 fixes) and Run 3 (final, after round 2 fixes)
Precheck: FAIL 0, WARN 7 (same shell warnings), first screen 107 words. Re-ran the slop read on the changed parts: disabled button (dashed, 45% opacity, caption in full text colour, also the tooltip), the charts note (now the prototype's own yellow marker), chart titles in plain words, axis end "Latest", charts fill the dialog at 1440 and 390. Esc, backdrop click and focus return tested in Chromium: only the charts close, the status pop-up stays. No open P0 or P1.

## BL-1089 run 1 (SQL on This PC starts on the recorder's Windows account; Save this connection)
Precheck: FAIL 0, WARN 7 (same shell warnings), first screen 107 words, console errors none. Impeccable read-through at 1440 (Operate mode, no new visual layer: one checkbox row and one script block reused from the guided step). AI slop read: no new cards, gradients or icons; the Windows block reuses the guided step's script, buttons and wording instead of a second copy (P3 none).

## BL-1089 goldfish round 1 triage (reply saved unchanged in blackbox-sql-default-r1.md)
Fixed (job 106808): 1 (result strip says kept or not kept), 3 (Save row moves into the pinned foot, so it is seen before Start recording), 4 (server hint for this computer), 5 (own-PC note only in the Windows state). One in, one out: the long unticked hint is replaced by one short line.
Rejected, with reasons: 2 (cards show the saved server and kept label: the picker is the place, a card line is a separate item, BL-1089 follow-up), 6 (pre-existing, judgment DEV-9 in docs/prototypes/fidelity/blackbox-status.judgments.md), 7, 8, 9, 11-20 (existing screens outside this change, the prototype's stand-ins and sample entries are labelled; 9 is the prototype's 400 ms double-click guard, G12), 10 (the script and version choice are what nachi asked to show on the form; a collapsed version is a possible follow-up).

## BL-1089 goldfish round 2 triage (reply in blackbox-sql-default-r2.md; no third round without asking)
Fixed in one last pass: 1 (footer text now follows the box: ticked "It will be in your saved list next time." / unticked "Not ticked: used now, not kept."), 2 (banner words "Kept in your saved list." / "Not added to your saved list.", no "Saved ... Not kept" clash), 7 (one line before the script: "Run this script only if Test only says it cannot read the health numbers.").
Rejected: 3 and 15 and 16 and 8 (existing screens or a follow-up: card marker and a collapsed What to record are separate items, parked in BL-1089 notes), 4, 5, 6, 9-14, 17-19 (pre-existing or prototype stand-ins, desktop only per the owner rule, 17 is 390 px).
