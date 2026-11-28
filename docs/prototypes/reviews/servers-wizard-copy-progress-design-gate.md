# Design gate: servers-wizard-copy-progress

## Run 1 (2026-11-28, after build)
- Precheck: 0 FAIL, 7 WARN (axe-core missing; 5 click timeouts on preview-bar buttons that sit under the bottom bar when clicked by script; one hidden-state note on "Close"). First screen 112 words (budget 120). No overflow at 390 or 1440. No console errors. 58 clicked, 53 changed, 0 inert.
- Impeccable read-through (Operate mode): one focal point per step (step 6 big percent and bar), stepper kept from approved v5, preview controls separated. No change needed.
- AI-slop read-through (1440 and 390, text only): no gradient text, glow, nested card shells or fake proof. Status uses icon plus word. One P3: step 7 "ERRORLOG · – Left out" showed a stray dot and dash.
- Action: fixed the P3 (colon instead of dot in the step 7 row). Open: none.

## Run 2 (2026-11-28, after round 1 fixes)
- Precheck: 0 FAIL, 4 WARN (axe-core missing; two stale-element clicks on Back; one hidden-state note on "Close"). First screen 112 words. No overflow at 390 or 1440. No console errors. 59 clicked, 57 changed, 0 inert.
- Playwright walk of all copy states (Slow, Quiet, Stuck, Limited, Stopped, Done, SQL left out, Retry file) at 1440 and 390: correct titles, tags, footers, 44 px buttons on phone, no horizontal scroll, timeline view visible after "Open the timeline".
- Impeccable and AI-slop read-through: no change from run 1; status keeps icon plus word. Open: none.

## Run 3 (2026-11-28, after round 2 fixes, final gate)
- Precheck: 0 FAIL, 3 WARN (axe-core missing; one stale-element click on Back; one hidden-state note on "Close"). First screen 112 words. No overflow at 390 or 1440. No console errors. 59 clicked, 58 changed, 0 inert.
- Playwright walk of all copy states at 1440 and 390: new tags and notes show ("Done. One log was left out.", "Stopped", "N files are still to copy, then step 7"), Quiet now has Resume, 44 px buttons on phone, no horizontal scroll.
- Impeccable and AI-slop read-through: no change; status keeps icon plus word. Open: none.
