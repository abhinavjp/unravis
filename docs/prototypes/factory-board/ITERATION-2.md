# Factory control centre prototype, iteration 2: keep, merge, remove

Spec: `docs/factory/vision/PROTOTYPE-ITERATION-BRIEF.md`. Section 2.11 asks for one decision per v3 component.
Every v3 part is listed once. "Where it went" names the route or file in this build.

## Decisions per v3 component

| v3 component | Decision | Where it went and why |
|---|---|---|
| Verdict hero (big icon, one sentence, to-do list) | Remove | Replaced by the five-cell answer strip at the top of Overview. The hero said one thing in large type and pushed the work below the fold. The five cells answer needs you, doing now, delivered, blocked, getting better. |
| 4-tile "vitals" row | Remove | Replaced by the strip. The tiles repeated numbers that the strip and the groups already show. |
| Zone "Your desk" | Keep | First column of Overview. Rows now link to the full approval page or the decision pane instead of opening a drawer. |
| Zone "Factory floor" (stage pipe with counts) | Merge | The stage pipe and the item list become the work board: all 21 items visible, grouped by truth (Needs you, Blocked, Merged not verified, In progress, Absorbed), all groups expanded. The Work route shows the same list with a split-view detail pane. |
| Zone "Proof" | Keep, rename | Third column "Proof and health" on Overview. Speed against targets, truth of done, health. Full detail moved to Evidence, Health and Efficiency. |
| "Running now" list | Keep | "Doing now" under the desk. Facts only: what is running, waiting, what is next. No prediction of when anything starts. |
| "Your requests" list | Merge | Requests appear in Activity and on the desk when they need you. They are events in the single store, not a separate widget. |
| "Handled, 24 h" counters (gates, advanced, ...) | Remove | Brief 2.11 says move to Efficiency. The counters could not be backed by the data (only events a tool recorded, and none exist per day yet). Efficiency has the honest slot "AI operations avoided: unknown" and names the spec packets (A6, W5). A made-up count would be fake proof. |
| "Can be handled now" box | Merge | Folded into Health, recovery section: the 2-action allow-list is shown there, with the log and an acknowledge action. |
| "Tell the factory" form | Merge | One composer (dialog) with a type selector: direction, question, feedback. Opened from the desk and from the header. |
| "Ask Claude" button and drawer | Merge | Same composer. The header button "Ask Claude" and the desk button "Tell the factory or ask Claude" open the same dialog. |
| Scenario dropdown | Remove | Replaced by state chips inside a collapsed "Prototype only: preview a state" panel. State is in the URL (`?pv=`), so a reviewer can link to it. |
| "Preview" legend duplicates (who, flow, states, stages, dots, words) | Remove | Six legend blocks said the same things as the labels. The labels now carry the meaning. One short help popover remains. |
| Help popover | Keep, shorten | From six legends to a short list: what the page is, what sample means, where the truth words come from. |
| Preview bar ("Preview, not happening now") | Keep, merge | Becomes the sample banner under the header. Every non-real state shows it and the test checks it. |
| Detail tabs (Work items, Jobs, Evidence, Health, Usage, Log) | Merge | Tabs become routes: Work, Jobs, Evidence, Health, Efficiency, Activity, plus Decisions. Usage is folded into Efficiency and the header chip. Back, forward and reload work. |
| Drawer (item, job, proof, decision, action, request views) | Remove | Hid the page behind it. Item, job and decision details are split-view panes on their own routes. The action preview and the composer are native dialogs. |
| Usage chip "5 h 84%, week 96%" | Keep, relabel | "Hub lanes 84% / 96% (not your quota)". It is hub lane load, a proxy. Every execution prediction ("would start at reset") is removed. Your own Claude quota is shown as not readable. |
| Gate dots per item | Keep | Eight stage dots on each row. Unmet gates are named in the line ("Merged, 3 of 4 gates unmet, 1 failed"). |
| Item status "All its checks passed" | Remove, replace | The phrase appears only when every required gate passed, the evidence opens and the gate revision equals head. Head is not captured in the real data, so no real item can show it. The test enforces this. |
| Approval drawer | Replace | Full approval page: exact prototype revision (commit, SHA-256 of the file, absolute and relative path, open link), review evidence, embedded screenshots, what approving records, Approve and Request changes. |
| Demo "answer file" simulation | Keep, move | Still in the prototype-only panel, labelled as a simulation. |
| Reset | Keep, make visible | Footer line "Saved in this browser only" plus Reset prototype state. |
| Snapshot, `build(sc)`, ACT registry, evidence.json, standalone one-file build | Keep | The data model is unchanged. `build(sc)` became `model(sc)` in `src/core.js` and is recomputed from the real data plus the event log on every render. |

## New in this iteration (not in v3)

- Hash router with eight pages, counts and `aria-current`.
- Single event-log store (`commit(event)`), saved in localStorage.
- Conductor plan table (Today against "Conductor on (spec preview)") with the autonomy ladder. Marked as a design preview.
- Jobs page with a Work item column ("not linked" because the ledger has no item field) and a labelled Hub-Job trailer design preview.
- Evidence page: per gate record revision state, failure diagnostics (all "not recorded"), screens by viewports by states coverage matrix with screenshots made by Playwright at build time.
- Health page: threads as counts only (names are not captured), recovery log, sources.
- Efficiency page: honest empty trend slots, accept rate per lane read from the ledger files.
- New preview states: Loading, Disconnected, Recovery underway, Conductor on.
- `build.mjs` computes the SHA-256 and writes it into the page. `verify-hash.mjs` re-checks it.

## Known limits, stated plainly

- No head revision is captured, so the real data can never show "Verified". It shows "Merged, not verified".
- 4 failed gate records have no recorded reason. The page says so.
- The commit shown on the approval page is the parent commit at build time with a dirty flag, because a file cannot contain its own commit.
- Screenshots in the matrix cover 100 of 324 screen, state and viewport combinations. Uncovered cells say "not covered".
- The Impeccable context launcher did not run. See `docs/prototypes/reviews/factory-board-v4-design-gate.md`.
