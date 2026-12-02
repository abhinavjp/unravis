# Design gate: copy-progress prototype (Servers step 6)

File: web/prototype/servers-copy-progress-PROTOTYPE.html

## Run 1 (2026-11-28, after build + second pass)

**precheck** (`PRECHECK_NODE_MODULES=tools/screens/node_modules`): first screen 99 words (budget 120), labels and sentences within budget, no overflow at 390 or 1440, 24 clicks all changed the page, no console errors. FAIL 0. WARN 1: axe-core not installed (contrast checked separately in-browser by the builder, both themes, pass).

**Impeccable read-through** (Operate mode; one focal point = the overall card; chips limited to three; status by icon + word):
- Hierarchy fine: percent and bar lead, one status line, rows below, actions pinned at the bottom.
- Fixed: byte figures now derived from snapshot sizes (state 1 shows 58.8 of 98.5 MB, 60%).
- Fixed: "last sample 28 Nov 11:32 UTC" had an invented minute; the real data only has the hour, so it now reads "28 Nov, hour 11 UTC".

**audit-ai-design-slop** (screenshots at 1440 and 390, all six states):
- P2 Slop pattern: the Done and Problem states repeated the skipped SQL line (summary list and row). Removed from "What you got"; the row keeps it.
- No gradient, glow, glass, icon-heading tiles, fake proof, or motion theatre found. Reduced motion respected.
- Open: none at P0/P1.

Unknowns: contrast measured by builder only (axe not installed); simulated speeds, ages and the "connection dropped" reason are labelled as simulated in the file.

## Run 2 (after goldfish round 1 fixes) and Run 3 (final, after round 2 fixes)

- Precheck run 2: FAIL 0, WARN 1 (axe-core not installed), first screen 98 of 120 words.
- Precheck run 3 (final): FAIL 0, WARN 1 (axe-core), first screen 89 of 120 words, 31 clicks all changed the UI, no overflow at 390 or 1440, no console errors.
- Slop read (1440 and 390, all states): no gradient text, glow, glass, or icon tiles; one focal point (overall card); status carries icon plus word; no P0 or P1. P2 left: the full green bar with a "1 file not copied" line (rejected in triage r2, item 7, because the amber status sits directly under it).
- Impeccable read-through: hierarchy follows the task (progress, status, rows, actions); amber and red used only for state, never alone; copy kept short with detail behind "?" and "Show files". Nothing open.
- Self-check (UX-CHECKLIST, non-auto boxes): where am I, what happened, next action visible in every state: pass. Stop now changes the screen. Text budget pass.
