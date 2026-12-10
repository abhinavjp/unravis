# Contract: factory-board

Prototype file: `docs/prototypes/factory-board/factory-board-prototype.html`
Approved by nachi: 7 Dec 2026 (build 11be2f48006a, the v5 board and its approval page)
Gate module: `tools/prototypes/gates/factory-board/` (slug `factory-board`)

Container: full page (hash routes), with a right-side panel dialog on the board and modal dialogs for questions. No drawer.

Layout regions: skip link, top bar (brand, Ask Claude, Details, live line), snapshot banner, main page per route, footer line and data source line.

| Component | Widget type | Notes |
|---|---|---|
| Top bar | Brand link, buttons, disclosure | Ask Claude opens the question composer; Details holds the data sources. |
| Snapshot banner | Status line | Truthful read state of the live snapshot. |
| Board (overview) | Four-column card grid with filters | Cards move when their checks pass, not by dragging. |
| Work list | Filter chips, item list, detail pane | One pane per item; the pane action row holds the item's actions. |
| Decisions / Jobs / Evidence / Health / Efficiency / Activity | Table or list plus pane | Detail pane per row or item. |
| Approval page | Headings, evidence folds, confirm input, Approve | Reached from a To-do card. |
| Panel (overview card) | Modal dialog over the board | Same pane as the work list; Back returns to the board. |
| Footer | Read-only wording plus data source line | See DEV-1 below. |

Key states: every route (overview, work/<item>, decisions, jobs, evidence, health, efficiency, activity, approve/factory-complete) in every preview state the prototype's toolbar offers, plus the panel dialog on the overview and the work-board filters. `tools/prototypes/gates/factory-board/index.mjs` enumerates them as gate fixtures.

Primary buttons: Ask Claude, Review and approve, Answer, the pane action buttons, Tell, Run, Approve.
Reuse allowed: the production collector's board schema (`tools/factory/board/collect.mjs`); the prototype's own `core.js`/`views.js` render the RAW_READY pages.

## Deviations accepted by the owner

Accepted by nachi on 10 Dec 2026. The gate treats each one as a masked region (the deviation's `mask` selectors are hidden on both sides, identically, for text, controls and picture); nothing else is accepted, and every difference outside the masks still fails. See `tools/prototypes/gates/factory-board/deviations.mjs` (DEV-1, DEV-2).

1. **DEV-1, live wording.** Date: 10 Dec 2026. The live board must say what is true: no "prototype" badge next to the brand name, no "Frozen copy ... Nothing is sent" snapshot banner (the header reads "Live, read \<time\> UTC"), no "Preview a state" control, and a truthful read-only footer ("Factory observations are read-only. Requests and action records are saved in the request store at %LOCALAPPDATA%/Unravis/factory/requests; Tell also records a touch in touches.jsonl. The decision page saves answers in the work item files.") replaces the prototype's "Saved in this browser only. Reset prototype state" footer. Quoted owner decision: "live (Say what is true)".
2. **DEV-2, buttons connected to the action backend.** Date: 10 Dec 2026. The pane action row shows the current plan's live actions (Ask Claude / Run / Answer, POSTing to the local board action server at /api/actions/*) instead of the prototype's browser-local save buttons, and the buttons are enabled, not disabled. Quoted owner decision: "It should be connected with Claude automatically".

Deviations not listed here are not accepted: the remaining gate failures (the live To-do, decisions, health, activity and approval views that the frozen fixture capture cannot populate) are recorded in `docs/factory/vision/evidence/board-fidelity-run-5.json` and stay open until the owner decides them or the prototype is updated.
