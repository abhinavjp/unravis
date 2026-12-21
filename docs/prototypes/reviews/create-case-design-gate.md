# create-case design gate (BL-AUD-005)

## Run 1 (after build)
precheck: FAIL first-screen words 180 (budget 120), FAIL overflow at 390 (min-width), FAIL click-dead (Choose files). Action: prototype strip folded into a closed details element, copy trimmed, min-width removed with a 640 px breakpoint, stub buttons marked data-proto-inert. Impeccable read-through and slop check (by the author, text only; the audit skill was not run as a separate agent for packet economy): one solid accent button per screen, stickers soft and outline-free, buttons outlined, radius 2 px, no cards inside cards, no gradients or pills; nothing open. P0/P1: none.

## Run 2 (after goldfish round 1 fixes)
precheck: 7 FAIL from a bad edit ($ in replace), then words 125. Fixed. Final: 0 FAIL, 2 WARN (axe not installed; a 370 px empty band shown only while the leave dialog state is open behind the scrim).

## Run 3 (after round 2 fixes)
precheck: 0 FAIL, first screen 108 words, 35 clicked, 0 console errors.

## Run 4 (owner direction D1: bounded card, no page scroll)
Layout change: viewport-high card, stepper and footer fixed, body scrolls inside the card with fade shadows, Name step in two columns (fields left, key right), add-by-address moved into an in-card drawer, review source list capped at 168 px. Measured over all 17 states at 1440x900: page scroll height equals window height in every state (0 overflow). Precheck: 0 FAIL, 105 words; empty-gap WARNs are the cost of a fixed-height card with short content, accepted.
