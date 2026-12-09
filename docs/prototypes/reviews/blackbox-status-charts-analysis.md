# Analysis: no way to open charts from Blackbox "Open status" (7 Dec 2026)

Report (nachi, rc.80 and develop after PR 693): the Open status pop-up has no way to open the charts; the only way is to expand a row, and that expansion is very complicated.

## What the code and history show

| Where | Charts reachable how | Source |
|---|---|---|
| rc.79 status pop-up (before the rebuild) | One click: an "Open charts" button with a one-line hint sat inside the status pop-up | `BlackboxPanel.svelte` at tag v0.1.0-rc.79, lines 672-676 |
| Approved prototype (4 Dec) | Not in the pop-up. The only "Charts" is an inert button in the list row's "More about this recorder" | `web/prototype/blackbox-status-PROTOTYPE.html` renderList |
| Built app today (develop) | Open Blackbox, find the row, open "More about this recorder", scroll a long panel (facts, next line, why line, connection legend, chips, connections, database cards, up to a dozen buttons) to "Open charts". Two clicks from the open drawer plus a long scroll. The pop-up itself has zero chart references (`grep -i chart BlackboxStatus*.svelte` finds only one sentence of copy) | `BlackboxPanel.svelte` `more` snippet, line 579 |
| Backlog | BL-145 asked for "Open charts" "from a Blackbox's status screen" | `docs/BACKLOG.md` |

## Cause

The rebuild matched the approved prototype, and the prototype dropped a working feature of the status pop-up. The fidelity gate compared build to prototype, so it passed; nothing compared the new pop-up to the one it replaced. The prototype pipeline has no "everything the old screen did" check. That is a parity gap in the process, not a build slip. The charts button was demoted to a tool in an expander, and the expander is the legacy panel the owner already called complicated.

## Options (from the research note, `docs/prototypes/research/blackbox-status-to-charts.md`)

| Option | Good | Bad |
|---|---|---|
| A. "Open charts" button in the headline banner of the pop-up | The summary is the doorway (Dynatrace strip, Elastic overlay). Always visible, one focal place, no new area | Overview screen only |
| B. Same button in the list row, next to "Open status" | Reaches charts without opening the pop-up or the expander | One more button in the row |
| C. A chart link on every card | Context-specific | Eight repeats of one destination, a wall of buttons |
| D. Only restore it inside "More" | No change | Today's problem |

Recommendation: **A + B**, one label ("Open charts"), one icon, one destination. Not C (repeats), not D. The charts open over the pop-up; closing returns to the same status screen. With no reading recorded yet the button stays visible and disabled with a reason, so it never reads as missing. The "More about this recorder" list loses its Charts entry (one in, one out) and stays otherwise as it is; its complexity is a separate backlog item (the list is far richer than the prototype's flat tool list).

## Scope held back

- A chart link inside detail screens that deep-links to the matching counters (disk, SQL). Needs a chart-preset feature; backlog, not built.
- Redesign of the "More about this recorder" panel. Backlog item, separate prototype.

## Parity (UI rule)

The charts data already has an MCP twin (`blackbox_get_series`, `blackbox_get_events`, `blackbox_get_coverage`). Opening a pop-up is navigation and has no CLI or MCP equivalent; the reason goes in the PR "## Parity" section. The `blackbox_get_status` description should point at `blackbox_get_series` (one sentence, same PR).
