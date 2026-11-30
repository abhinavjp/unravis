# Design gate: scheduled-cadence prototype

File: `web/prototype/scheduled-cadence.html`. Gate = `tools/prototypes/precheck.mjs`, Impeccable read-through (critique/audit), `audit-ai-design-slop` (read-only, rendered page at 1440 and 390).

## Run 1 (2026-11-30)
- precheck: FAIL 0 after fixes (h1 and day-picker label length: tag moved out of the h1, class renamed from `pills` to `days`). WARN: contrast only (axe-core not installed).
- Impeccable read-through: one focal point (the list); hierarchy is title, chip, help, time; icon plus tone plus words (never colour alone); by-design notes grey and collapsed, held-back notes visible rows. Open: at 390 the icon sat alone on a line when a long title wrapped (row 3). Fixed: title takes the free width (`flex:1 1 120px`).
- Slop pass (1440 and 390): no gradient text, glass, icon-in-tile grid, hero metric, side-stripe-as-decoration (the left stripe carries the tone: warn or info, with icon and words), no decorative emoji. Open P1: none. Open P2: the `⏸` glyph is a text glyph; acceptable for a wording prototype.
- Bug found by the first-screen shot: the by-design list showed expanded because `display:grid` overrode `hidden`. Fixed (`.quiet ul[hidden]`). First screen is now 70 words.

## Run 2 (after fixes)
- precheck: FAIL 0, WARN 1 (contrast, axe not installed), 7 clicks all changed, no console errors, layout PASS at both sizes.
- Slop: nothing open.

## Run 3 (after goldfish round 1 fixes, 2026-11-30)
- precheck: FAIL 0, WARN 1 (contrast, axe not installed). First screen 70 words. A bar label of 11 words failed the label-length check; shortened to "Normal gaps, by design".
- Impeccable read-through: the by-design bar is one quiet line with a count chip and an explicit "nothing to do" sentence when opened; "Example day:" label makes the demo switches obvious. Open: none.
- Slop pass (1440 and 390): no new patterns introduced; the changed bar is plain text with a chevron. Open P0/P1: none.
- UX-CHECKLIST non-auto boxes: one focal point (the list), reassurance visible without a click on the first line of the bar, every help text ends with what to do, wording uses catalogue titles, no jargon words "throttled" or "cadence" on screen.

## Run 4 (after goldfish round 2 fixes, 2026-11-30)
- precheck: FAIL 0, WARN 1 (contrast, axe not installed). First screen 97 words (budget 120). Layout PASS at 1440 and 390; screenshots read.
- Impeccable read-through: each row now carries a plain verdict ("No action needed" / "Retries by itself") next to the chip; the by-design bar names its parts in a grey second line. Open: none.
- Slop pass: nothing new (plain text, no decoration added). Open P0/P1: none.
- Round 3 not run (rule: no third round without asking). Remaining round 2 items are the rejected ones in the triage file.

## Run 5 (in-app rebuild: real window, Blackbox button to the timeline, 2026-11-30)
- precheck (re-run by me): FAIL 0, WARN 3 (axe-core not installed; two empty-gap notes on the drawer and its scrim, which are the dimmed screen behind the panel). First screen 98 words (budget 120). Console clean. Builder also ran each layer by route (#panel, #status, #charts, #happened, #gap, #busy, #failing, #odd): FAIL 0, no horizontal scroll at 390 or 1440.
- Impeccable read-through (1440 and 390 screenshots): the reach path is the real one (header Blackbox, panel host card Open status, status pop-up Open charts, View What happened). One focal point per layer; the by-design line stays one dashed quiet bar, held-back notes are rows with icon, chip, verdict and "?". Open: none.
- Slop pass (rendered, text only): no gradient text, glass, glow or icon-tile grids; no invented proof (the PROTOTYPE bar says sample notes, no live data). Open P0/P1: none. P2 only: the Crash dumps and No recording tracks are empty bands (as in the real chart, kept for fidelity).
- Known gaps vs the real app, listed by the builder: charts canvas is a static SVG; status pop-up omits StatusCards, CaseUse, Diagnostics, ReadKey, SqlCollect; Ready wording and the Partly ready chip are samples. Stated in the delivery note.

## Run 6 (after in-app goldfish round 1 fixes, 2026-11-30)
- precheck: FAIL 0, WARN 3 (axe-core not installed; two empty-gap notes on the dimmed drawer). First screen 110 words (budget 120). Gap-day status text checked with Playwright: no page errors.
- Slop and Impeccable: only text changed (status line, prototype bar); nothing decorative added. Open P0/P1: none.
