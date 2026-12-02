# Design gate: servers-skip-copied prototype (Servers step 6, skip already copied files)

File: docs/prototypes/servers-skip-copied/servers-skip-copied-prototype.html
Research note reused: docs/prototypes/research/copy-progress-screen.md (2026-11-28, under 30 days).

## Run 1 (2026-12-02, after delegate build)

**precheck** (`PRECHECK_NODE_MODULES=tools/e2e/node_modules`): first screen 92 words (budget 120), labels within 8 words, sentences within 20 words, no overflow at 390 or 1440, 10 clicks all changed the page, layout clean after every click, no console errors. WARN 1: axe-core not installed (contrast not measured).

**Impeccable read-through** (Operate mode; one focal point = the percent and bar card):
- Hierarchy follows the task: percent and bar, one status line, file rows, actions pinned at the bottom.
- "Get again" sits beside Continue as a secondary button with its one-line help under the row; it does not compete with Continue.
- Reused rows carry icon plus words ("Already on this PC, unchanged"), never colour alone; newly copied rows keep the existing "Copied" label.
- Fixed: the headline stat read "Reused 95.8 MB" (word "reused" is developer language for a first-time investigator). Now "Already here 95.8 MB, copied now 2.7 MB".

**audit-ai-design-slop** (screenshots at 1440 and 390, states First copy, Second copy, Nothing new, Get again, Show files open):
- No gradient text, glow, glass, icon-heading tiles, fake proof or motion theatre found.
- P2 Slop pattern (accepted): in the Second copy state, 49 identical "Already on this PC, unchanged" rows repeat inside Show files. They are real data, collapsed by default, and the summary line carries the same fact, so the first screen stays short. Kept.
- Open at P0/P1: none.

Unknowns: contrast measured by builder only (axe not installed); transfer speed in the Get again state is simulated and labelled as such in the file.

## Self-check (UX-CHECKLIST, non-auto boxes)

Where am I: "Step 6 of 7" and the title. What happened: one sentence under the bar ("49 of 52 files were already on this PC and unchanged, so they were not read from the server. 3 copied now."). Next action: Continue, with Review copied files and Get again beside it. Text budget: first screen 92 of 120 words. KNOWN-CONFUSIONS: no jargon on the first screen; no floating labels; state set covered by this run (First copy, Second copy, Get again, Nothing new).

## Run 2 (after goldfish round 1 fixes)

- Precheck: PASS, 0 failures, 1 warn (axe-core not installed, contrast skipped). First screen 99 words, no sentence over 20 words, no overflow at 390 or 1440, click-dead 11 clicked / 10 changed / 1 inert (data-proto-inert), layout clean, no console errors.
- Impeccable read-through (1440 and 390, second copy and Get again): hierarchy now reads 100% bar, one outcome sentence, then the table. Copied-now files sort first, so the 3 new files are visible without scrolling. Continue is the single primary action in finished states. Demo bar is labelled "Demo states:".
- AI-slop audit (1440 and 390): no P0 or P1. Same accepted P2 as run 1 (muted mono file names in a list, which is the real content). The demo bar wraps to two lines at 390; accepted, it is not part of the app.
- Open: none.

## Run 3 (final gate, 2026-12-02, after round 2 fixes)

- Precheck: PASS, 0 FAIL, 1 WARN (axe-core not installed). First screen 102 words (budget 120); no sentence over 20 words; no overflow at 1440 or 390; no console errors.
- Impeccable read-through at 1440 and 390 (Second copy, Nothing new, Get again): hierarchy intact, one primary action, row labels consistent ("Already on this PC"), "Nothing new" title now "Already up to date".
- audit-ai-design-slop: no P0 or P1. Open P2s accepted as before (flat single-card layout kept from the app's own pattern).
- Result: nothing open.
