# Research: how to make the factory control centre simple (2026-12-08)

Trigger: nachi, 8 Dec 04:15 UTC, on the approved prototype: "it's looking complicated now". One research pass; the searches were thin on named products (no usable results for Buildkite, Vercel, Argo CD, Copilot agents or Devin), so those are not claimed.

## What comparable screens do

| Source | Pattern | Use here |
|---|---|---|
| [Cursor agents window](https://forum.cursor.com/t/agents-approval-window/170388) | Agents grouped by status; one "Needs attention" section collects everything blocked on an approval, a question or unreviewed finished work. | One inbox for everything that needs the owner; nothing else on the first screen competes with it. |
| [Approval cards](https://docs.cubeo.ai/documentation/docs/dashboard/review-pending-human-tasks) and [human-in-the-loop guidance](https://developers.cloudflare.com/agents/concepts/agentic-patterns/human-in-the-loop/) | A pending item is a card naming what wants to happen, with approve, cancel and give-feedback; reads proceed automatically, only side effects wait. | One card, one primary button, the exact thing being approved shown in the card; auto items never reach the inbox. |
| [Open WebUI approvals](https://docs.openwebui.com/ecosystem/computer/use-cases/supervise-a-coding-agent) | Tiered permission: safe actions run by themselves. | Same as the factory autonomy ladder; show only what needs a person. |
| [Andon boards](https://www.projectmanager.com/blog/andon-board-manufacturing), [Vorne](https://vorne.com/learn/key-concepts/andon) | Green, yellow, red readable from across the room; the board signals normal as well as abnormal; a plant study asked for simpler displays, bigger type and fewer stations per board. | One big state with one sentence; at most a handful of stations; normal looks calm and empty. |
| [Datadog CI/CD monitoring](https://www.datadoghq.com/ja/blog/best-practices-for-ci-cd-monitoring/) | A quick-reference overview of the key components and where failures happen, then drill down. | One overview, everything else behind a click. |
| [Dashboard principles](https://ljkelly3141.github.io/bi-book/15.4-dashboard-design-principles.html), [UX Pilot](https://uxpilot.ai/blogs/dashboard-design-principles), [progressive disclosure](https://app.uxcel.com/courses/kpi-okr-for-products/progressive-disclosure-in-metric-systems-9584) | Top-level view of 4 to 6 numbers (practitioner heuristic, not measured research); important items top-left; rare or slow-changing information lower or on a second screen. | At most three numbers on the first screen; secondary pages not in the main navigation. |
| [HashiCorp on cognitive load](https://hashicorp.com/blog/3-ways-engineering-leaders-can-reduce-cognitive-load-and-process-friction) | High cognitive load raises errors; remove avoidable decisions and tools. | Remove screens and counters that need explaining. |

## Why v4 reads as complicated (our own audit of the approved build)

Eight top-level pages, a five-cell strip plus three columns plus header chips: about 30 numbers on the first screen, 6 different words for "needs you or blocked", a stage legend, internal names (conductor, gates, head revision, hub lanes) and 17 preview states shown as chips. Everything is correct and honest, and none of it is ordered by what the owner must do. The design goals "calm and polished without hiding important information" and "understand and control without inspecting threads" were met by adding, not by choosing.

## Rules for the simplified version

1. **One screen, three things in a fixed order**: (a) a single state line, green, amber or red, with one plain sentence; (b) **Needs you**, an inbox of cards, each with its one button, empty and calm when there is nothing; (c) **The work** as a four-column board (Planning, Building, Checking, Delivered), one line per item, items that are stuck marked in the line itself.
2. **Three numbers, not thirty**: Verified (n of m delivered items proven), Speed (slowest PR check and full CI against 5 and 15 minutes), Hands-off (share of moves the factory made by itself, or "not measured yet"). Each opens its detail.
3. **Everything else is "Details"** (one menu): Decisions, Evidence, Jobs, Health, Efficiency, Activity. Not primary navigation. Same pages as v4, trimmed, reachable from the card or number they explain.
4. **Plain words only on the first screen.** No gates, conductor, hub lanes, head revision, merge sentinel. Internal names only in Details and tooltips.
5. **Honesty kept, said once**: "13 marked merged, none proven" with one Why link, instead of five repeated qualifiers per row.
6. **One name per idea** and one count per idea: Needs you, Stuck, Delivered. The prototype state chips stay hidden under a "prototype only" control.
7. **No new capability is dropped**: every V1 to V13 criterion in SPEC 6A still has a place; only its first-screen weight changes.

## Addendum (8 Dec, nachi: "doesn't feel like a kanban board")

The 4-column work view was a text list in boxes. What makes a board feel like a board (sources: [Atlassian boards](https://www.atlassian.com/agile/kanban/boards), [Miro cards](https://miro.com/kanban/kanban-cards/), [Atlassian cards](https://www.atlassian.com/agile/kanban/cards), [ClickUp board examples](https://clickup.com/blog/kanban-project-management/), [Kanbantool card design](https://kanbantool.com/blog/perfecting-the-kanban-card-design)); searches did not return Linear, GitHub Projects or Trello specifics, so those are not claimed:
- Columns are full-height lanes of equal width, named for what is being done with the card now, with a count.
- Each work item is a physical card: verb-led short title (under about 50 characters), a visible blocked marker, an age cue, an owner, and nothing else on the face; detail lives on the back (the detail pane).
- Position is the status, so the card face does not repeat the stage; it shows only what the column cannot: blocked, unproven, who acts, how long.
- WIP limits and drag and drop are part of kanban; here dragging is deliberately absent because a card moves when its checks pass, and the board says so once instead of pretending.
Rules applied: lanes fill the width and height; cards with border, radius and elevation, a coloured left edge for needs-you, a segmented check bar, an owner chip, an age cue; Delivered shows real cards (latest five) with a proven or not-proven badge; empty lanes show a dashed placeholder; phone shows lanes with horizontal snap scrolling; both light and dark themes are designed and tested.
