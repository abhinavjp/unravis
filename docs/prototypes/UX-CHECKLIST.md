# UX checklist for the prototype author

Run before the goldfish review (pipeline step 4). Boxes marked [auto] are checked by `tools/prototypes/precheck.mjs`; do not re-check them by hand. Tick each other box in the review file. Fix, then tick. If a box cannot be ticked, say why.

Test it by looking at the screen with the explanations hidden: cover the title, forget the context.

## Next step
- [ ] Every screen and every state has one clear next action, visible without scrolling or guessing.
- [ ] In a failed or blocked state the next action is about the failure (see the error, retry, fix), not generic.
- [ ] In a finished, all-green state the screen says it is finished and what comes after (or that nothing is needed).
- [ ] [auto] Nothing that looks clickable does nothing. [ ] Nothing important is reachable only by guessing.
- [ ] **Flow continuity** (owner finding 2026-12-04): after any save, connect or change, the very next screen shows what happens next and lets the person finish right there, without going back to a list or card screen. Count the clicks: from "Saved" to the next choice is 0 extra clicks, to finished is 1. First-time setup of any area includes its next choice (for Blackbox: what to record) as the step after connect, with the recommended answer already picked and one click to accept.
- [ ] **Nothing the old screen did is lost** (owner finding 2026-12-07): when a prototype replaces or rebuilds a screen, list every action and link of the screen it replaces (read the old code or the last installed build) and show where each one lives in the prototype, or record that it is dropped on purpose. A feature missing from the prototype is missing from the build, and the fidelity gate cannot see it.
- [ ] **No dead ends, whole connection** (owner finding 2026-12-04): every failed, refused or no-answer state of a connection (SQL, Redis, MongoDB, any new one) shows the targeted fix AND "Change the whole connection" (same words, same place), opens the full form in the same pop-up, and carries the line "This could also be the wrong address or port." Every state of every card has a way forward (fix, whole connection, check, help, or a plain "nothing to do"), and Back lands on the card. A Playwright sweep over all cards and states proves it.

## State shown in place
- [ ] The state (passed, failed, running, waiting) is shown where I am looking, with words and an icon shape, not color alone.
- [ ] [auto] A click shows its result inside the viewport (hidden-state warning is clear). [ ] A change of state shows next to what changed, not only in a banner far away.
- [ ] The failing step and its first error are visible without opening anything else, and the failure's place is one click from the top.
- [ ] "Is everything fine?" can be answered in a few seconds from the top of the screen.

## Plain words
- [ ] Every label and status is a word a new person knows. If a technical term is needed, its explanation sits behind a "?" next to it, not inline.
- [ ] No internal names, abbreviations, ids or branch names in primary text. If shown, they are secondary and explained.
- [ ] Button text says what will happen ("Retry failed step"), not just a verb ("Run").
- [ ] Numbers carry their unit and meaning ("3 of 8 steps done", not "3/8").

## Everything connects
- [ ] I can tell where I am: which page, which thing it belongs to, how to go back.
- [ ] The story reads in order: what this is, what happened, where the problem is, the steps, what to do. A person can follow it top to bottom.
- [ ] The same thing has the same name everywhere. A name on the list page matches the title on the detail page.
- [ ] Every item in a list leads to the place that explains it.

## Real data and look
- [ ] The prototype uses a real snapshot (project rule: live data), not invented rows.
- [ ] Impeccable and AI Slop Detector were run after the build and after each fix round, findings are in the design-gate file, none open.
- [ ] [auto] No horizontal overflow at phone and desktop width, no console errors, contrast checked. [ ] Light and dark both readable.
- [ ] Nothing in the prototype says it is a demo in a way that hides what the real screen would show.

## Layout and states (the sweep must have looked)
- [ ] [auto] No two text runs overlap or touch (project name and repo, label and value). Name and detail sit on separate lines or have a visible gap.
- [ ] [auto] An icon sits next to its label, not at the far end of a row (no space-between on a head with one item).
- [ ] [auto] No big empty gap inside a card, dialog or expanded panel; check the collapsed and the expanded state.
- [ ] Every action was clicked and its result looked at: dialogs, dropdowns, expand and collapse, each state of the state switcher, at 390 and 1440.
- [ ] Keyboard: Esc closes a dialog, Tab stays inside it, focus returns to the button that opened it.
- [ ] A state label comes from the cause, not a side effect (a pause plus full slots is not shown as Paused unless that is what the user did).

## Section review (ask for every section)
- [ ] Is it relevant on this page? If it duplicates another page, link to it instead.
- [ ] Must it always show, or only in some states?
- [ ] Is this the right way to show it (inline, dialog, link, nothing)? A dialog for a choice with consequences, not a drawer.

## Text budget (can I scan this in 5 seconds?)
- [ ] [auto] First screen has at most 120 visible words.
- [ ] A stranger gets the main point from headings, numbers and icons alone in 5 seconds.
- [ ] [auto] No label over 8 words; no sentence over 20 words.
- [ ] Anything explainable by an icon, number, short chip or status colour plus shape is not a sentence.
- [ ] Jargon help is behind a "?", not inline.
- [ ] Detail (full logs, long reasons, step lists) is collapsed by default, one click away.
- [ ] No text repeats what the layout already shows (counts shown twice, a banner that restates the cards).

## Visual style (scans, does not read)
- [ ] One clear focal point on the first screen.
- [ ] At most 3 things compete for attention.
- [ ] State uses icon shape plus colour, never colour alone.
- [ ] Progress and order shown as bar or flow, not a paragraph.
- [ ] Numbers or chips instead of sentences where possible.
- [ ] Content is chunked into cards with space, not one long block.
- [ ] Detail is collapsed by default.
- [ ] Same pattern for the same thing everywhere.
- [ ] Squint test: with the text blurred, the layout still shows what matters.

## Responsiveness and evidence (spec-check enforces these; PIPELINE.md Step 14)
- [ ] [auto] Every state ran at 1920x1080, 1536x864, 1366x768 and 1280x720 in dark and light (`viewport-run.mjs`). Windows scaling 125% and 150% are the 1536x864 and 1280x720 runs.
- [ ] [auto] No sideways page scroll, at most one contained scroll area, nothing clipped, primary action and navigation visible without scrolling, focus ring visible, AA contrast, no console errors, no jump on expand/collapse.
- [ ] [auto] Keyboard record: tab order lists every control; focus returns to the opener when a dialog closes.
- [ ] Resize mid-flow and with long content: typed data is kept. (Looked at by hand; the runner cannot judge this.)
- [ ] Three review files exist (first-time, adversarial, polish and accessibility) with no open item except a reasoned "Accepted residual".
- [ ] SPEC.md has "Simulated vs Verified" and one acceptance line per state; BEFORE-AFTER.md exists if an existing screen changes.

## After the real UI is built

- [ ] Prototype and build compared in the same state (see PIPELINE.md step 9); every difference has a reason; the build was fixed, not the prototype.

- [ ] **BUILD-FIDELITY GATE (PIPELINE.md step 13).** Every flow, hidden area and expandable area of the approved prototype was enumerated (`fidelity-gate.mjs --enumerate-only`, no uncovered control), run on the built app with a screenshot and a pass/fail per state, and the builder opened every screenshot pair, wrote a verdict, fixed and re-ran to zero unexplained differences BEFORE the owner was shown the build. A "Deviations" line that explains a missing or extra block is not a pass.
