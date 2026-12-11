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

Accepted by nachi on 10 Dec 2026 (DEV-1, DEV-2) and 11 Dec 2026 (DEV-3). The gate treats each one as a masked region (the deviation's `mask` selectors are hidden on both sides, identically, for text, controls and picture); nothing else is accepted, and every difference outside the masks still fails. See `tools/prototypes/gates/factory-board/deviations.mjs` (DEV-1, DEV-2, DEV-3).

1. **DEV-1, live wording.** Date: 10 Dec 2026. The live board must say what is true: no "prototype" badge next to the brand name, no "Frozen copy ... Nothing is sent" snapshot banner (the header reads "Live, read \<time\> UTC"), no "Preview a state" control, and a truthful read-only footer ("Factory observations are read-only. Requests and action records are saved in the request store at %LOCALAPPDATA%/Unravis/factory/requests; Tell also records a touch in touches.jsonl. The decision page saves answers in the work item files.") replaces the prototype's "Saved in this browser only. Reset prototype state" footer. Quoted owner decision: "live (Say what is true)".
2. **DEV-2, buttons connected to the action backend.** Date: 10 Dec 2026. The pane action row shows the current plan's live actions (Ask Claude / Run / Answer, POSTing to the local board action server at /api/actions/*) instead of the prototype's browser-local save buttons, and the buttons are enabled, not disabled. Quoted owner decision: "It should be connected with Claude automatically".
3. **DEV-3, headline figures the collector cannot establish.** Date: 11 Dec 2026 (question FAC-A3). The collector reports the lane counts, the Proven figure and Hands-off as `unknown` for the frozen capture (no git/GitHub observation of the items, delivered items with checks that were never recorded, no conductor action log). The overview draws the prototype's own board and numbers row but prints `unknown` where the collector is unknown (lane counts, "Delivered checks: unknown.", Proven, Hands-off), and the state line carries the collector's sentence ("Something needs you; other conditions are unknown.") instead of the prototype's own count-based sentence. The prototype shows 6/0/13 cards, "0 of 13" and "not measured yet" there. Quoted owner decision: "FAC-A3: unknown" (keep `unknown`, never a number). Masked regions (overview route only, both sides): `[data-testid^="col-n-"]` (lane counts), `[data-testid="delivered-line"]` ("Delivered checks"), `[data-testid="three-verified"] .big` (Proven), `[data-testid="three-hands"] .big` (Hands-off), `[data-testid="state-sentence"]` (state-line sentence), `.drows [data-showall]` (the "Show all N" button, whose N is the Delivered lane count).

Deviations not listed here are not accepted. The gate failures that remain after the 11 Dec 2026 rebuild are recorded in `docs/factory/vision/evidence/board-fidelity-run-8.md` (earlier: `board-fidelity-run-7.json`, measured in a scratch copy without the real decision-round files) and stay open until the owner decides them or the prototype is updated.

## Deviations proposed (not accepted)

Written 11 Dec 2026 for the owner (nachi) to rule on. None of these is masked by the gate and none is accepted; the gate treats them as ordinary differences. Where an item says "differs in the gate" the built screen currently fails the comparison for that reason; where it says "same as the prototype" the live board repeats the approved wording although it is not literally true live, so the gate passes and the owner should decide whether the wording must change.

1. **P-2, time hints (same as the prototype in the gate, unknown live).** The card hint ("about ten minutes") is shown only when the conductor's action or the round file carries `estimateMinutes`; otherwise the card says "time unknown" (decisions list: "Time needed: unknown"). The production conductor does not emit the field yet, so live cards say unknown. The gate's stubbed plan carries the prototype's own time rules (10 min approval, 20 min live test) so the gate compares the same words.
3. **P-3, live-test "Ask Claude to write the steps" (same as the prototype in the gate).** The conductor plans no Claude action for a live test, so the button is drawn as in the prototype but answers "Unavailable: this control has no action in the current plan" until such an action exists (a planned Claude action for the same item turns it into the wired Ask button).
4. **P-4, Request changes (same as the prototype in the gate).** The control is drawn as in the prototype; the board has no backend action for it, so it answers "Unavailable". Either wire it or remove it from the live board.
5. **P-5, prototype wording that is not literally true live (same as the prototype in the gate).** The approval page's last line "Saved in this browser only." (approval is recorded in the request store, not the browser); the answered-round fold's "Open the decision page (a local file, not in git)" link to `../../factory/vision/decisions/factory-decisions-round.html`, which the board server does not serve; the review-report links on the approval page (relative `../../../docs/...` paths) and the "Absolute file link" (the builder's Windows path). Proposed replacements: "Recorded in the request store.", the wired Answer action, links through `/api/approval-evidence`, and no absolute path.
6. **P-6, live-only blocks that appear only when the snapshot carries the data (not in the gate fixture).** "Recorded checks for this build" (the goldfish-review and fidelity-gate records with their evidence links) inside the approval page's evidence fold; "Planned actions you can start" at the end of Health for planned Claude/Run actions that belong to no item; the "Your requests" list shows this tab's action responses in the prototype's own pane. They are the existing wired actions and links kept; the prototype has no equivalent text for them.
7. **P-7, recorded answers on the Decisions page (differs in the gate: decisions, 2 of 346 comparisons).** The prototype's answered round lists the labels of the recommended options ("Yes, read-only paths only (recommended)"); the live page shows what the owner actually recorded in the round's answers file, including the free-text note ("READ-ONLY (note: nachi 2026-12-07 18:22 UTC answered ...)"), which wraps to a second line. The live text is the truthful one. Proposed ruling: accept live answers as recorded (a masked answer line on the Decisions route). Not accepted, not masked.
7. **P-7, production still draws the conservative pages.** The production snapshot has no `context` (repo, evidence, build record), so the board can only draw the prototype's own views where a snapshot carries them (the gate's does). Without them the live renderers draw the pages with every unknown shown. The prototype's roadmap fold, review history, automatic-check table and screenshots come from that build-time context and have no live source.
