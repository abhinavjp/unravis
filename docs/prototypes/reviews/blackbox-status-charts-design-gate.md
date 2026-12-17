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

## BL-1089 wizard answers (nachi 2026-12-11): Windows default on another server, account block, calm What to record

Changes: Windows account default on both This PC and Another server (note: the Another server status screen only offers "Copy a request", so that form is not reachable there); account block (name, what it is, what it can do); Q3 restart rule (in the screen-branch prototype); What to record folded (starting-point cards, one line, closed "Pick items one by one" with closed groups and "N of M on").
Auto gate: precheck FAIL 0, WARN 7 (same shell warnings), first screen 107 words (budget 120). Slop read-through: no new decoration, no cards inside cards (groups are plain bordered rows), no new colours.
Goldfish round 1: `docs/prototypes/reviews/blackbox-sql-default-r3.md`.
Triage (fixed = one in, one out):
- #8 too much text in the SQL form: FIXED. Account block cut to two lines; the permission script is folded under "If Test only cannot read the health numbers: copy the permission script". (out: the always-visible script block)
- #6 banner says "Recommended" but the card says "Standard": FIXED. The banner uses the picked set's real name.
- #5 and balance, definitions hidden in the folded list: FIXED. The one-sentence glossary is visible under the starting points; the count chip on the folded row is removed (it repeated the line above).
- #1, #2, #20, #28 home card and status rows (open path, clickable rows, "Old gaps", state words): REJECTED, not part of this change; existing approved screens.
- #3, #4 stale "Now: Standard" chip and save wording while editing: REJECTED, existing approved behaviour (Now = what is saved).
- #7 "Your SQL Server version" question: REJECTED here, own item (existing step).
- #9 Encrypt / Trust server certificate: REJECTED here, existing fields.
- #10 "blackbox_reader" versus the script's account: REJECTED, known judgment DEV-9.
- #11 Same-problem loop, #15 refused login text, #16 test result size, #21 to #26 prototype-only buttons and other screens, #18 #19 demo data: REJECTED, not part of this change or prototype stand-ins.
- #12 "this computer" hint, #13 demo saved connections, #14 two switches: REJECTED. #12 was added after round 1 of the earlier review; #13 is demo data; #14 the two switches answer different questions and each has a hint.
- #17 phone footer, #29 dark small text: REJECTED, desktop only (owner rule).
Round 2: skipped. Fixes were small (text and folding, under a third of the screen), no blocker, 0 new majors raised by the changes beyond those fixed.
