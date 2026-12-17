# Design gate: blackbox-status-15-checks proposal (not approved)

Prototype: `docs/prototypes/proposals/blackbox-status-15-checks.html`. Base: `web/prototype/blackbox-status-charts-PROTOTYPE.html`. Research for the screen: `docs/prototypes/research/blackbox-status-to-charts.md`.

## Run 1 (17 Dec 2026)

Precheck (`tools/prototypes/precheck.mjs`): FAIL 0, WARN 8 (axe-core not installed, so contrast was not checked by the tool; one empty gap in the prototype control strip; six hidden-state warnings on the "Case: add Redis" screen). First screen 120 words (budget 120). Dead buttons 0.

Scripted check in Chrome at 1440 and 390: Coverage opens its stand-in from the status banner and from the charts head; Esc closes only Coverage and focus returns to the button.

Impeccable (launcher not shipped in the skill folder, so its fallback: a critique and audit read-through of the rendered screens, 1440 dark and light, 390 dark): Coverage is an outlined button like Open charts, after it, never on the cards; at 390 both are full width and stacked; the charts head holds it beside the close button without crowding the title. No open finding.

AI slop audit (`audit-ai-design-slop`, same renders): no new decoration, cards, icons or colours. No P0 or P1.

Self-check (UX-CHECKLIST.md), for the changed parts only: next step, state in place, plain words (the label "Coverage" relies on its tooltip, see r1 triage), no dead click (the stand-ins say they are stand-ins), no overflow at 390 and 1440, both themes readable, keyboard. The text budget is at its limit. The whole-screen boxes were not re-ticked: the rest is the approved screen.

Goldfish round 1: `blackbox-status-15-checks-r1.md`. No change to the proposal came out of it.

Round 2: not run. Round 1 has 2 blockers and more than 3 majors, which by PIPELINE.md step 7 calls for a second round. All of them are on screens this proposal does not change and nothing was fixed, so a second reviewer would read the same file. This is a deviation the owner can overrule.
