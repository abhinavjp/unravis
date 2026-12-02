# blackbox-check design gate

Prototype: `web/prototype/blackbox-check.html`. Research: `docs/prototypes/research/connection-check.md`.

## Run 1 (after build)

Auto gate (`node tools/prototypes/precheck.mjs`):

| Finding | Action |
|---|---|
| FAIL first-screen-words: 124 words (budget 120); the yellow prototype bar note was the densest block | Fixed: note cut to one short line. Now 109 words. |
| WARN empty-gap inside the scrim and the drawer (blank band under the last row) | Kept. The drawer fills the window height as the real one does; the band is the unused bottom of a side panel, not a hole between items. |
| WARN contrast skipped (axe-core not installed) | Colours are the repo tokens (same pairs as `recorder-connect.html`); the sticker and note pairs were looked at in the dark and light screenshots. |

Impeccable read-through (done by reading the page and screenshots at 1440 and 390, dark and light; the `detect` launcher is not installed):

| Finding | Action |
|---|---|
| "What was checked" text said "Connected to the server" even on a row that could not connect | Fixed: the lines now depend on the answer (works, login refused, cannot reach, not set up). |
| The help footer began with the bare code ("ok, 0.4 seconds") | Fixed: "Technical code ok. Took 0.4 seconds. Version 16.0 (SQL Server 2022)." |
| Theme switch showed "Dark" pressed while the page followed the computer's light setting | Fixed: the page starts with `data-theme="dark"` so the switch and the page agree. |
| On a phone the yellow prototype bar took about 40 percent of the height | Fixed: the bar starts collapsed under 700 px. |
| Quiet "Check again" was a short touch target | Fixed: min height 32 px. The "?" is 24 px, which is the WCAG 2.5.8 minimum; kept because it sits next to a 32 px button. |
| Panel did not keep Tab inside | Fixed: Tab and Shift+Tab wrap inside the panel; Esc closes and returns focus to the Blackbox header button (checked with a script: no console errors). |

AI-slop audit (`audit-ai-design-slop`, text only, on the rendered page at 1440 and 390, dark and light, all five "check finds" states):

- P0: none.
- P1: none. No decorative stacking (no gradients, glow, glass, shadows other than the real drawer shadow), no card shell per row (rows are separated by one hairline), no invented numbers (names and ports are the repo's own: BG-SRV-UK-01, SQL 1655, Redis 6379, Mongo 27017), motion is state only (a hatched "waiting" bar, a drawer slide) and stops under reduced motion.
- P2 noted, kept: the sticker word and the plain sentence overlap a little ("Login refused" and "was reached, but it refused the sign-in"). The sticker is the five-second answer and the sentence is the reason; removing the sentence would lose the reason, removing the sticker would lose the scan.

Both pretend limits are stated once, in the yellow bar outside the app window: real server and ports, pretend answers.

## UX-CHECKLIST self-check (boxes not marked [auto])

- Next step: every state has one visible next step. Works: "Check again". Login refused: "Enter the password again" or "Change the saved sign-in". Cannot reach: "Check the server and port". Not set up: "Set it up". Nothing is generic.
- State in place: sticker with a word and a shape (tick, cross, exclamation, dash) beside the name; the answer opens inside its own row. "Everything fine?" is answered by the three stickers at the top of the list.
- Plain words: no internal names in primary text. "Technical code" and the check steps sit behind the "?" button. Times carry units.
- Everything connects: the panel title is "Blackbox", the close button and Esc return to the header button, the same source name is used in the row, the sentence and the destination note.
- Real data: server name and ports are real. The pretend answers are labelled outside the app window only.
- Layout and states: every control was clicked at 1440 and 390: both "This computer" cases, all five "check finds" answers, both themes, "Check all three", each "Check connection" and "Check again", the "?" in each state, the Redis password field (this computer has no recorder), each next-step button (a yellow note says where it would open), close, Esc, reopen. Tab stays inside the panel.
- Section review: "Recorders" repeats what Blackbox status shows, so it is one row (name, state, how to open) and not a copy of the status screen. A side panel is right because the checks are read-only and have no consequence.
- Text budget: first screen 109 words (budget 120), no label over 8 words, no sentence over 20 words. Technical detail is collapsed behind "?".
- Visual: one focal point (the list of three stickers), "Check all three" is the only filled button, everything else is outlined or quiet.

Open assumption for nachi (not decided by this prototype): where the Redis host and port come from for a source that has no saved record. The prototype shows them from the recorder's server entry (BG-SRV-UK-01, 6379). The endpoint takes host and port as input and never reads the recorder's sealed Redis password.

## Open findings

None after run 1. Goldfish round 1 is in `blackbox-check-r1.md`, triage in `blackbox-check-triage-r1.md`.

## Run 2 (after goldfish round 1 fixes)

- Auto gate: 0 FAIL, first screen 117 words (budget 120), no label over 8 words, no sentence over 20, no overflow at 390 or 1440, no console errors, Tab/Esc/focus return checked by script.
- Impeccable read-through and slop audit on the changed parts (summary line, "What was checked" text button, address line, recorder explainer): no P0 or P1. The summary line is one bold line, not a banner; the "?" circle was removed, so there is one less ornamental control.
- Open findings: none from the gate. Goldfish blocker 3 (prototype next-step buttons open nothing) is inherent to a prototype and is carried to the BACKLOG item for the real UI.

## Run 3 (after goldfish round 2 fixes)

- Auto gate: 0 FAIL, first screen 117 words, no console errors, Tab/Esc/focus return checked by script.
- Impeccable and slop audit on the changes (lock-out warning line, summary wording, circle glyph): no P0 or P1. The warning is one plain sentence in the same note style, shown only in the refused state.
- Open findings: none from the gate. Round 2 findings that were rejected are in `blackbox-check-triage-r2.md`. No round 3 without nachi's go.
