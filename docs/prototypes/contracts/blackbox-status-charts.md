# Contract: blackbox-status-charts

Prototype file: `web/prototype/blackbox-status-charts-PROTOTYPE.html`  
Approved by nachi: 7 Dec 2026 09:19 UTC (typed "Approved" with the file link)  
Research, analysis, gate and reviews: `docs/prototypes/research/blackbox-status-to-charts.md`, `docs/prototypes/reviews/blackbox-status-charts-analysis.md`, `-design-gate.md`, `-r1.md`, `-r2.md`

This contract adds one doorway to the approved `blackbox-status` screen (contract `blackbox-status.md` still holds for everything else). Container, regions and every other widget are unchanged.

| Component | Widget type | Notes |
|---|---|---|
| List row button | Outlined `.btn` beside "Open status", chart icon plus words "Open charts" | `data-act="open-charts" data-where="row"`, `aria-label="Open charts: <name>"`. Wraps under "Open status" on narrow screens. |
| Headline banner button | Same outlined button, right side of the headline banner of the overview screen only | `data-where="banner"`. At 600 px and below it sits under the headline text, full width, 44 px high. Never on a card, detail screen or sub screen. |
| Charts pop-up | The existing charts pop-up (`BlackboxCharts`), opened above the status pop-up | Not redrawn. Esc, the close button or a click on the dim background close only the charts; the status pop-up stays on its screen, scroll and focus target. |
| Disabled state | Same button with the real `disabled` attribute, dashed border, 45% opacity, tooltip and a one-line caption | Caption under the button: "Charts appear after the first reading, within about N s." N is the recorder's reading interval; without one the caption is "Charts appear after the first reading." |
| More about this recorder | The old "Open charts" tool entry and its hint line are removed (one in, one out) | Everything else in the expander stays as built. |

Key states (selectors in the built app):

| State | Selector |
|---|---|
| row-enabled | `[data-act="open-charts"][data-where="row"]` |
| row-disabled | same, `disabled` |
| banner-enabled | `dialog.bb-status-pop [data-act="open-charts"][data-where="banner"]` |
| banner-disabled | same, `disabled` |
| charts-over-status | `dialog.bbc[open]` while `dialog.bb-status-pop[open]` |

Primary buttons added: Open charts (row), Open charts (banner).

Data: enabled when the recorder has a first reading (`item.facts.lastSample`). The charts pop-up and its data are unchanged. Parity: the same data has MCP tools (`blackbox_get_series`, `blackbox_get_events`, `blackbox_get_coverage`); opening a pop-up is navigation and has no CLI or MCP twin.

Deviations: none approved. Not built (backlog): chart links on detail screens that open the matching counters; a redesign of "More about this recorder".
