# Contract: Let the AI agent read this (BL-1007)

Prototype file: docs/prototypes/ai-readable-mark/ai-readable-mark-PROTOTYPE.html

(approved 28 Dec 2026, round `2026-12-28-unravis-bl1007-ai-switch-v2`).

- Container: a page (not a drawer), one centred column of 800px. Reached from AI access; the saved list of Connections carries the mark (no e2e test: the demo cannot open that list).
- Regions: heading with "?", banner, summary card (number, bar, one action), search and filters (7 rows or more), one card per connection, "What can the agent read?".
- Widgets: a `switch` per MongoDB connection; a modal dialog with three steps; database checkboxes with find, tick all shown, clear, show ticked, paste names; question checkboxes in two groups.
- States: off, on, partly, mixed, many, stale, orphan, denied, down, unreadable, old, nokeeper, full, busy, none, demo; dialog pick (loading, list failed), ask, take, waiting, cancelled, failed, unknown, done.

Built differences, not yet approved by the owner:

- A "Close" link above the heading (the prototype has no way back inside the app).
- A card says "N databases", not "N of M databases": the list does not ask every server for its databases.
- The app's own header replaces the prototype's header; its "Open sources" list carries no marks (they are on the saved list of Connections).
- The administrator's helper shows its own Yes/No box with the saved link and the full database list after the Windows box (BUILD-PLAN property, PR 4).
- A change refused because the saved connection or the choices changed meanwhile says so in the "Not saved" step.
