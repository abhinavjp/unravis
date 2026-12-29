# Contract: blackbox-charts-services

Prototype file: `web/prototype/blackbox-charts-services-PROTOTYPE.html` (as at commit a50ca50de, sha256 `127fd3d2dc30b32aae8c4019b0373f0951e865d52e070e0f7ccbfc17ae730e3a`); specification `docs/prototypes/blackbox-charts-services/SPEC.md`
Approved by nachi: 27 Dec 2026 (cmsg_01DwkXosespyiK2P96Piv7XHEtX6h8byKgMfGriH57seVx, decision page ws3 round 6): "BL-1008.prototype: APPROVE: build the Windows services chart (BL-1008) as the prototype draws it, at a50ca50de". Lane look A approved 25 Dec 2026 (cmsg_01DwkXosespyiK2P96Piv7XHJ5tRLr5enQohmrZZdF2XET). Backlog: BL-1008, packet P-11.

Container: the existing Blackbox Charts pop-up (`dialog.bbc`, `web/src/components/BlackboxCharts.svelte`), header "Charts: <server>", close button and "Close charts" in the footer. The lane is one card, "Windows services", in its scrolling body. The "Choose lanes" part is the Investigation timeline's own picker (`BlackboxLanes.svelte`), not a new pop-up.
Layout regions: pop-up header; tools row (range, "Only changed services", and while zoomed "Zoomed to ... to ..." with "Back to the wider range"); card head ("Windows services" and "?"); three count chips; status line; time axis; one row per service (name on the left, bar on the right, marks in a gutter above the bar); notes; legend; "All changes (N)" fold; "Use it from the command line" fold; pop-up footer.

| Component | Widget type | Notes |
|---|---|---|
| Range | Three chip buttons with `aria-pressed`: Last hour, 6 hours, 24 hours | The prototype stands in for the pop-up's own range control. |
| Only changed services | Toggle button (`aria-pressed`) | On: an answer line "Showing N of M services: the ones that changed." and "Show all services". |
| Help | "?" button (`aria-expanded`) opening a popover box (absolutely positioned, placed after its opener in the page order) | Three lines, then a `details` "More", then "Got it". |
| Counts | Three chips: "N watched", "M changed", "K stopped now" | The full sentence is the chips' `aria-label`. |
| Status line | Tone box (good, warn, bad, idle) with icon, h4 headline, one sentence, action button | e.g. "Windows events near 13:02", "Open Blackbox status". Stop code with its own "?" button. |
| Service row | Name button (`aria-pressed`, opens details) and a bar `role="group"` | Cut in the middle for long names, full name in `title` and details. |
| State piece | Filled segment with fill, pattern and the state word | Nine words: running, stopped, starting, stopping, pausing, paused, resuming, not installed, could not be read; a gap is an empty hatched band ("no reading"), never stopped. A piece under 3 px is drawn 3 px wide. |
| Marks | Buttons in a 14 px gutter above the 18 px bar, joined by a tick | Change: diamond. Restart: teal turn arrow. Grouped: pill with a count (marks closer than 24 px). Never drawn over a state. |
| Details | Popover box (`role="group"`, "Details", close button), absolutely positioned and placed after what opened it in the page order | Time in the chosen zone plus UTC, stop code, "Zoom to ..." for a group. |
| Legend | Buttons, one per state, mark shape and "grouped" that appear | Each opens its meaning in Details. |
| Notes | Note lines | "Added to the watch list, but not on this server: ..."; "Left out because more than 16 matched: ..."; the gap note. |
| All changes | `details` with a real `table` | Columns: Time (zone), Service, Change, Restart, Stop code. |
| Command line | `details` with one row per door and a Copy button | "Copied", or "Not copied: text selected". |
| Empty, not recorded, loading, error | Card with idle or bad status box | "How to add a service" (shows the server command), "Open Blackbox status", skeleton, "Try again". |

Key states (one screenshot each; folder `docs/prototypes/reviews/blackbox-charts-services-precheck/`). Selectors are the prototype toolbar's `[data-state="..."]` buttons:
1. Stopped and back (opens here), `stopped-back`: `first-screen-1440.png`, `states/05-button-Open-charts-.png`, `extra/01-stopped-and-back-marker-1440.png`, `extra/14-stopped-and-back-390.png`, `first-screen-390.png`; light: `states/02-button-Light-.png`
2. All running, `normal`: no saved screenshot (take it in the fidelity run)
3. Stopped now, `stopped-now`: `extra/02-stopped-now-1440.png`
4. Paused, `paused`: `extra/03-paused-1440.png`; zoomed: `extra/11-paused-zoomed-1440.png`
5. Many restarts, `flapping`: `extra/04-many-restarts-last-hour-1440.png`
6. Gap and unreadable, `gaps`: `extra/05-gap-and-unreadable-1440.png`
7. Not installed, `not-installed`: `extra/06-not-installed-light-1440.png`
8. 16 services, `many`: `extra/07-16-services-1440.png`
9. Long names, `long-names`: `extra/08-long-names-390.png`
10. None installed, `empty`: `extra/09-none-installed-1440.png`
11. Not recorded, Loading, Error (`not-recorded`, `loading`, `error`): no saved screenshot (take them in the fidelity run)
12. Timeline lanes and Choose lanes, `lane-picker`: `extra/13-timeline-lanes-1440.png`, `extra/10-lane-picker-1440.png`
13. Times in India (zone select): `extra/12-india-time-1440.png`
14. Changes list, Command line, Keyboard (`changes`, `command-line`, `keyboard`): no saved screenshot (take them in the fidelity run)
15. Entry from the Blackbox list ("Open charts"): `states/04-button-.png`
16. 390 px (`narrow-390`): no sideways scroll, the tools move into the body: `first-screen-390.png`, `extra/14-stopped-and-back-390.png`

Both themes, 1440 and 390. The prototype's yellow bar and its "?" note are prototype chrome, not part of the build.

Primary buttons: "Try again" (error), "Done" (Choose lanes).
Reuse allowed: the Charts pop-up (`BlackboxCharts.svelte`) and its range and zone controls; the Investigation timeline's lane picker (`BlackboxLanes.svelte`, `web/src/lib/copy/bbLanesCopy.ts`); the app's status box, chip and button styles.
Deviations: none so far (the builder lists any in the PR under "Deviations").
