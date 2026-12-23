# Design gate: blackbox-doctor-collections

## Run 1, 2026-12-23 (cloud)
- precheck: 5 FAIL (first screen 200 words, two long labels, two long sentences). Fixed; then 0 FAIL, 1 WARN (contrast skipped, axe-core not installed).
- Impeccable and AI Slop Detector: not run yet; they are on the owner's PC.

## Run 2, after review rounds 1 and 2 (cloud)
- precheck: see the delivery note. Impeccable and AI Slop Detector: still owed.

## Run 3, 2026-12-23: Impeccable audit (reference/audit.md, read from the owner's PC, applied in the cloud)
The bundled detector (`scripts/impeccable detect`) was not run. Measured in Chromium, both themes, 1440 and 390, all three states.

| Dimension | Score | Finding |
|---|---|---|
| Accessibility | 3 | No text under 4.5:1; buttons are real buttons with `aria-expanded` on tiles. P2 fixed: "How to fix" rows were 19 px high, now 24. |
| Performance | 4 | No animation, images or network. |
| Theming | 4 | Colours are the app's tokens; light and dark both checked. |
| Responsive | 3 | No sideways scroll at 390. P3 open: buttons are 36 px, under the 44 px touch guidance (desktop app). |
| Implementation integrity | 3 | Reuses the approved dialog, verdict banner and tokens. |

Total 17/20, no P0 or P1. AI Slop Detector (`audit-ai-design-slop`): NOT run, it is in a folder this session cannot open.
