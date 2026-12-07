# Factory board prototype: design gate

Prototype: `docs/prototypes/factory-board/factory-board-prototype.html` (standalone, real snapshot of the factory taken 2026-12-07 from nachi's PC; nothing is changed by the page).
Research: `docs/prototypes/research/factory-board.md`. Visual style: calm neutral surface, one verdict sentence as the focal point, flat rows instead of cards, state = drawn icon + word + colour, stage strip and speed bars instead of paragraphs, detail collapsed.

## Run 1 (after first build)

Precheck (`node tools/prototypes/precheck.mjs`): FAIL x9 first time.

| Finding | Action |
|---|---|
| first screen 224 words (budget 120); a hidden detail panel showed because `.detail{display:grid}` beat the `hidden` attribute | fixed: `[hidden]{display:none!important}`; By-hand section collapsed behind a one-line summary; side panels reduced to title plus count |
| h1 10 words | fixed: "Factory running. 1 needs you, 2 failing." |
| row buttons 20 to 25 words (full commit-style titles plus chips inside the button) | fixed: button holds only a 7-word title, full title in the opened row and as tooltip; chips sit outside the button |
| icon 332 to 550 px from its label (count pushed to the far right of a heading) | fixed: count sits next to its label |
| 2 summary clicks timed out | gone after the rebuild (summaries were behind an open detail panel) |

Result after fixes: precheck 0 FAIL, 1 WARN (axe-core not installed, so contrast checked separately below). Words on first screen: 116.

Contrast (own script, computed colours, light and dark, detail rows opened): every text run at least 4.5:1 (3:1 for 24px and larger). Dark mode screenshot read by eye.

Impeccable read-through (Operate mode; craft-floor "Refuse" list; the `detect` launcher is not installed, so no `detect` run):

- No card grid, no hero-metric tile, no eyebrow above a heading, no gradient text, no coloured side border, no hard offset shadow, no emoji or unicode icons (all icons are drawn SVG at one 2 px stroke). One shadow, on the "?" popover only.
- One type family (IBM Plex Sans, embedded), fixed scale, tabular numbers.
- States: hover, focus-visible, expanded, collapsed, open and closed groups, reduced motion handled. No loading or error states needed: the data is a frozen snapshot; the real build must add a "could not read" state per source (noted in the contract).
- Kept: the three attention colours (amber needs you, red failing, green fine) because each also has a shape and a word.

AI Slop Detector (`audit-ai-design-slop`, rendered page, text only, at 1440 and 390):

- P0: none. P1: none.
- Decorative stacking: none. Repetition: each group row repeats the same row pattern on purpose (the same thing looks the same). No invented metrics: every number comes from the snapshot (state files, gh runs, hub API, watchdog files, ledger).
- Quality: 390 wide stacks the row (title, dots, chip) without overflow (precheck overflow PASS at 390 and 1440).

Open after run 1: none.

## Run 2 (after round 1 fixes: shared stage columns, next-step lines, tool vs by hand per stage)

Precheck: 0 FAIL, 1 WARN (axe-core not installed). Words on first screen: 117 (previous round 116; the stage names now double as row headers, so the added words are the "Your live test pending" chip and the longer headline). 37 clicks, none dead.
Contrast (own script, light and dark, opened rows included): all text at least 4.5:1.
Impeccable read-through: still no card grid, eyebrow, gradient, side border or emoji. New element: the stage header as a table header (a real table pattern, one pattern for every row). The command snippets use IBM Plex Mono, which is for code, so it stays within the rule. Dark mode checked by eye.
AI Slop Detector (rendered, 1440 and 390): P0 none, P1 none. No invented numbers: the "9 by hand" and "0 moved" figures are computed from the state files and the ledger.
Open: none.

## Run 3 (final, after round 2 fixes: Copy buttons, "over" in words, link icons)

Precheck: 0 FAIL, 1 WARN (axe-core not installed), 71 clicks, none dead. Words on first screen: 118. Contrast own script: all text at least 4.5:1, light and dark. Impeccable and AI Slop read-through unchanged: nothing new decorative; the Copy button is a small outlined button, same as other controls. Open: none.

## Run 4 (v2: three groups by who acts, Run and Ask Claude buttons, side panel with request states)

Research note: `research/agent-action-board.md` (Planner agent, Writesonic agent tasks, Replit task board, queue and human-in-the-loop guides). Prototype is built from a fresh capture of the real factory (16 items, 5 open PRs, hubs reachable, usage 84% five hours / 96% week).

Precheck: first run FAIL x2 (239 words on the first screen; 390 px page 507 wide). Fixes: lanes lost their sub-lines and row captions (they live in the side panel and the "?" help), the Running lane shrank to requests plus three one-line rows (GitHub checks, hub jobs, watchdog), the item list starts collapsed, short group names; the lanes and the details grid lacked `min-width:0` and the 980 px media rule sat above the base rule, so phones got three columns. After fixes: 0 FAIL, 2 WARN (axe-core not installed; an empty band of the tall side panel). First screen 120 words (budget 120). Labels and sentences within budget, 12 clicks, none dead, no console errors.
Contrast (own script, computed colours, light and dark, with the side panel and all tabs opened): every text run at least 4.5:1.
Impeccable read-through: still no card grid, eyebrow, gradient text, coloured side border or emoji (drawn SVG only). The three lanes are plain columns separated by a rule, not cards. Hierarchy: one focal headline, then three lanes; one filled button style on the whole page (Ask Claude, the way back to Claude), outlined for Run, text-only for Cancel. Side panel is a non-modal dialog (Escape and the close button, focus returns to the button). Preview-only controls are labelled "Preview only" and sit at the bottom of the panel.
AI Slop Detector (rendered, 1440 and 390): P0 none. P1 none. No invented numbers or Claude answers: counts come from the snapshot; the result areas say what will appear instead of showing made-up text; the "Answer 1 / Answer 2" buttons are disabled placeholders.
Open: none.

## Run 5 (v3: control centre, three zones, verdict and vitals, item story, scenario switcher)

Research: reused `research/agent-action-board.md` and `research/factory-board.md`; no new pass. Built against `docs/factory/vision/PROTOTYPE-BRIEF.md`, then checked against SPEC section 3 (targets) and section 6 (zones, buttons, states, journeys) after merging the vision branch.

Spec alignment fixes: speed rows now measure the slowest 1 in 10 runs against 5 and 15 min (S1, S2; typical shown in the note); added "Evidence links that open" (R2, 14 of 56); "Routine human touches" now says unknown (no touch log exists yet, A6) instead of a proxy; cost row target "after 20" outcomes (E4); every proof drawer shows source and age (U4). "Handled, 24 h" counts are labelled sample unless real.

Precheck: first run FAIL x3 (126 words on first screen, two row labels over 8 words after the spec change). Fixes: "slowest" instead of "slowest 1 in 10" in the row name (the full phrase stays in the note). After fixes: 0 FAIL, 43 clicks, none dead, no console errors, first screen 120 words (budget 120), overflow PASS at 390 and 1440, layout collisions none. WARN: axe-core not installed; empty-gap warnings are the tall side panel.
Contrast (own script, computed colours, light and dark, every preview state, every detail tab, side panel opened on an item, a proof row and a request): 0 violations.
Impeccable read-through: flat rows and rules, no card grid, no hero-metric tile, no eyebrow, no gradient text, no coloured side border, no emoji (drawn SVG icons). One focal verdict sentence, then four vitals as a plain row. One filled button style (Ask Claude), outlined Run and Get help. Tabs panel closed by default; details are one click away. Reduced motion handled.
AI Slop Detector: P0 none, P1 none. No invented numbers: each comes from the snapshot or evidence.json, unmeasurable ones read "unknown" with a reason. No invented trend (single snapshot, said so). Scenario overlays are labelled "Preview, not happening now."
UX-CHECKLIST self-check: where am I (zone names), what happened (verdict), what next (buttons on every desk row), 5-second scan (verdict and four vitals), at most 7 rows per zone with "All n", states for every scenario in SPEC 6.4.
Open: none before the goldfish round.

### Run 5 after goldfish round 1 and SPEC rev 2

Precheck: 0 FAIL, 46 clicks none dead, first screen 120 words. Contrast own script: 0 violations (all previews, all tabs, panels). Fixes and triage: `factory-board-v3-r1.md`. Impeccable and AI Slop read-through unchanged; the new "what you can do" lines under a degraded verdict are plain text with one filled button each; the pause icon replaces a green tick so no colour contradicts a word. Round 2 follows (trigger fired).

### Run 5 final (after goldfish round 2)

Precheck: 0 FAIL, 44 clicks none dead, no console errors, first screen 120 words. Contrast own script: 0 violations (every preview state, every tab, panels). Round 2 findings and triage: `factory-board-v3-r2.md`. Stop rule reached: no third round. Open items are listed at the end of that file.

### Run 5 evaluator pass (final auto gate)

Evaluator R2 changes (12) applied: see `factory-board-v3-evaluator-fixes.md`. Precheck 0 FAIL, 43 clicks none dead, first screen 120 words; contrast 0 violations (13 states, 6 tabs, light and dark); every state loads with no page error. Impeccable and AI Slop read-through unchanged. No goldfish round 3.
