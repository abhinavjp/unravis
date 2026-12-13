# Design gate: Blackbox doctor ("Check this PC"), BL-1101

File: `docs/prototypes/blackbox-doctor/index.html` (standalone, no network). Research: `docs/prototypes/research/blackbox-doctor.md`.

## Run 1 (after build, before the goldfish)

Auto gate
- `precheck.mjs`: first-screen words 120 (budget 120; the prototype toolbar is about 24 of them), label length PASS, sentence length PASS, overflow 390 and 1440 PASS, click-dead PASS (all clicked, none dead), layout PASS, console errors none. Also run with `--route "#sc=<state>"` for all six other states: PASS. Contrast: axe-core not installed (WARN); read by hand: body and muted text against panel at least 7:1 dark, at least 5:1 light.
- Fixed during the loop: 156 words on first screen (cut the "reads only" line, the count chips that repeated the fold titles, the footer Close, long labels; skipped list collapsed); icon-far FAIL on the "Right now" rows (state word now sits next to its name, only shown when not fine); the shield icon in the "As administrator" tag had no size; toolbar buttons were unreachable behind a modal (the pop-up is now a plain overlay under the toolbar).
- Own click sweep (Playwright, all states): Copy puts the command on the clipboard and the button says "Copied"; Check again answers in place; Esc goes Doctor to Status to closed; focus returns to the opener; Back works; no console errors.

Impeccable (critique and audit read-through; `detect` has no launcher, not run)
- Hierarchy: one focal point (verdict banner), then one problem card with its numbered steps. Healthy checks, skipped checks and optional checks are collapsed. PASS.
- Information design: verdict word, state icon shape plus word plus colour for every state (tick, cross, triangle, question mark, dashed circle). PASS.
- Consistency: same tokens, outlined buttons and panel as the approved Blackbox status prototype. PASS.
- Fixed: duplicate "Check this PC" heading and button on the status doorway (heading removed).

AI Slop Detector (`audit-ai-design-slop`, read-only, 1440 desktop; 390 not the target)
- Quality defects: none open. Slop patterns: card treatment is used for problem cards and the three folds only (each has its own job); no gradients, glow, glass, fake proof or motion. One transition (fold arrow) respects reduced motion.
- P0/P1 open: none.

## Data honesty (what is real, what is sample)
- Real: every `say` sentence and `fix` step, check ids, state and reason words, and the JSON shape, copied from `doctorReasonRegistry` in `internal/blackbox/doctor.go` (commit 766288d3c) and DOCTOR.md.
- Sample: the seven payloads (which checks are in which state, timestamps, counts such as 5760 samples) are modelled on the code paths of `RunDoctor`; no live recorder was queried. The UI-only parts are named in the contract: plain check titles, the headline sentence per verdict, the "Right now" strip, the grouping of skipped checks, the copy command for the "elevated prompt" step (`unravis-blackbox doctor`, from DOCTOR.md).
- Not verified on live data: all of it (no recorder was run).

## Self-check (UX-CHECKLIST, boxes not marked [auto])
- [x] Next step: every state has a visible next action (steps with Copy, or "Nothing needs you" when all fine); finished state says nothing is needed.
- [x] Flow continuity: no save or connect in this screen (read-only); Check again answers in place with 0 extra clicks.
- [x] Nothing the old screen did is lost: this adds a doorway ("Check this PC") to the status pop-up; the existing status cards are untouched (stub only).
- [x] No dead ends: every failed state shows steps; a step without a command (the SQL grant) is plain text because the real step has none. Wide rights: "No action is required".
- [x] State shown in place, with words and icon shape. Verdict visible in a few seconds.
- [x] Plain words: check titles are plain; the real sentences keep a few product words (SQL, grant); reason words only behind Details.
- [x] Everything connects: Back and Esc return to the status pop-up; titles match between the card, the right-hand list and the folds.
- [x] Real data and look: real sentences; no "demo" wording except the toolbar label.
- [x] Light and dark both read (checked in screenshots).
- [x] Text budget: headings, icons and numbers carry the screen; details collapsed.
- [x] Parity line is in the file header (CLI, MCP, Code Mode).

## Open question for the coordinator (not a gate finding)
- "Settings damaged and running on last-known-good" is not a doctor state yet: last-known-good settings are slice S4, and the registry has only `invalid` ("The settings file is not valid."). The prototype shows the real `invalid` content and does not claim a fallback.

## Run 2 (after goldfish round 1 fixes)
- `precheck.mjs` default state plus `--route` for notadmin, nofolder, mostskipped: first-screen words 114 (was 120), FAIL 0, WARN 1 (axe-core missing, contrast read by hand). No console errors; Playwright check of the State list, "?" help notes, Copy, Esc, Back and theme toggle: all work.
- Impeccable and slop read-through of the changed parts: the new side box has one answer word plus three rows; the "?" notes are collapsed; no new decoration. No open P0 or P1.
- Late edits (final gate): see Run 3 below.

## Run 3 (final gate, step 8)
- `precheck.mjs` on all seven states (default plus `--route` for the other six): FAIL 0, first-screen words 114, no dead buttons, no console errors. Nothing was edited after Run 2.
