# Factory control centre prototype, iteration 2: keep, merge, remove

Spec: `docs/factory/vision/PROTOTYPE-ITERATION-BRIEF.md`. Section 2.11 asks for one decision per v3 component.
Every v3 part is listed once. "Where it went" names the route or file in this build.

## Decisions per v3 component

| v3 component | Decision | Where it went and why |
|---|---|---|
| Verdict hero (big icon, one sentence, to-do list) | Remove | Replaced by the five-cell answer strip at the top of Overview. The hero said one thing in large type and pushed the work below the fold. The five cells answer needs you, doing now, delivered, blocked, getting better. |
| 4-tile "vitals" row | Remove | Replaced by the strip. The tiles repeated numbers that the strip and the groups already show. |
| Zone "Your desk" | Keep, rename "Needs you" | First column of Overview. After the first review it is called Needs you everywhere, with a Blocked section under it. Rows now link to the full approval page or the decision pane instead of opening a drawer. |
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
| Usage chip "5 h 84%, week 96%" | Keep, relabel | "Hub lanes 5 h 84% / 7 d 96% (not your quota)". It is hub lane load, a proxy. Every execution prediction ("would start at reset") is removed. Your own Claude quota is shown as not readable. |
| Gate dots per item | Keep | Eight stage dots on each row. Checks not passed are named in the line ("Merged, 3 of 4 checks not passed, 1 failed"). |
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

## Round 2: response to the independent first-time-user review

Review: `docs/prototypes/reviews/factory-board-v4-r1.md` (PASS WITH CHANGES, 0 blockers, 15 majors, 20 minors). Fixed: all 15 majors and minors 16, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28 (partly), 29, 30, 32, 33.

### Definitions now used on every screen (one function, `model()` in `src/core.js`)

- **Needs you**: only you can do it. Decision rounds, prototype approvals, live tests. The first row says "Start here". Each row shows "Time needed".
- **Blocked**: stopped and cannot go on by itself. Failing items (no retry exists) and problems that stop work (hub down, usage limit, recovery underway, disconnected). Waiting on you is not Blocked. Blind spots (GitHub unreadable, watchdog silent, cloud threads) and notes (optional check red, merged items with failed checks) are on Health and are not counted as Blocked.
- **Merged, not verified** and **In progress** (plus Stale) are the remaining groups. Every row on the work board sits in exactly one group. Strip, desk, filter chips, group headings, work heading and nav badges are computed from those rows, so an item is never counted twice.
- Names: Needs you, Blocked, Checks (not "gates"), Work item, Tests before push. The help popover defines them.

### What changed, by review finding

| # | Fix |
|---|---|
| 1 | "Start here" card, real time estimates, ranked approvals, decisions, live tests. |
| 2, 3, 4, 5 | Counting rules above. Decisions heading counts what waits for you (approvals included) and lists those cards first. Jobs chips count the whole ledger from the snapshot summary (29: 9 accepted, 17 not accepted, 3 redone or dropped); the list says it is the latest 12 of 29. Nav badges carry a tooltip saying what they count. Test: strip vs desk vs board chips vs group headings vs nav badges vs page headings in all 18 preview states. |
| 6 | Green "Passed" only for evidence that opens and a matching commit. Others: dashed "Recorded, unproven" chip, hollow dot, and the reason. The real data shows no green until you approve (the owner-approval check turns green after approving). |
| 7 | Failed GitHub: unknown, last known with age (strip, run list, speed rows, PR count). Failed hub: header chip, Jobs heading and badge, Health bars show unknown with last known and age. |
| 8 | Check failed preview: named in the strip, Blocked card with "Ask Claude to look into it", counted in the strip, chips, board and the Evidence badge. |
| 9, 10 | No "Queued" before saving. The dialog says nothing is sent or run. The confirmation appears inside the dialog after saving. Disconnected: header Ask Claude is off with a reason, and so are the other action buttons. |
| 11 | Plain words first. Packet codes (W1, S1, spec 2.7) sit behind a small "i" mark with a tooltip. A test greps the strip, desk and proof column for codes in every state. |
| 12, 13 | "Still open: ..." rows. Two-line titles, PR number and merge date (or "No pull request linked, merge date not recorded"). Merged items grouped by next action: find why a check failed, run the tests that were never recorded, record the missing checks. |
| 14 | Healthy preview: every item merged and verified (sample), speed figures inside their limits (sample), no In progress, no red rows. |
| 15 | Health has "Problems now" and an "If it stops" panel: what the factory is, what stopped looks like, who restarts what (only the two allowed watchdog actions restart anything), what you do. No command is invented. |
| 16 | Reset opens a confirmation that says how many things it clears; it is a small quiet button. |
| 18 | Opening a dialog adds a history entry; Back closes it and stays on the page. |
| 19 | Text length limits (2000, 1000, 500, 4000) and a visible banner when the browser blocks saving. |
| 20 | A visible note for every bad address and unknown preview state. |
| 21 | Work preselects its first item at 900 px and wider. |
| 22 | The page is the only scroll at 1440 x 900 and no side column is stretched (test measures both at 1440 and 1920). Side columns are sticky from 1100 px. |
| 23 | One name per concept. |
| 24 | "(sample)" only on the invented part. |
| 25 | First run: nothing running, nothing delivered, no PR count, no speed figures, Jobs 0. |
| 26 | Blocked filter and Blocked group use the same rows. |
| 27 | Header chip: "5 h 84% / 7 d 96%". |
| 28 | The machine note on Decisions is hidden; the answer file path is under "Where the answer is stored". |
| 29 | Fixed the stray full stop. |
| 30 | The banner shows the absolute capture date and time and its age counted from when the page was opened. Row times stay relative to the capture, and the banner says so. |
| 32 | Conductor preview jobs show a sample work item. |
| 33 | Strip numbers carry a noun ("things", "running", "merged items", "stopped"). |

### Layout change

The Overview no longer has a fixed height with scroll regions inside the columns. Three columns (Needs you, Work board, Proof and health) size to their content and the page scrolls once. The side columns are `position: sticky` from 1100 px wide.

### Not fixed, and why

- Item addresses still use internal ids (`#/work/ci-fix-ops-acl-1796600000`). They come from the work item file names; changing them means a second id scheme (minor 28, second half).
- Minor 17 (approval page length, verdict wording, repeated "Saved in this browser only") was not on the list; the checks table note on the approval page now says plainly that this build was made after the tested one.
- Minor 31 (13 px body text), 34 (text typed in an open dialog is lost on reload), 35 (Evidence is one long table of repository paths) were not on the list.
- Item titles on the work board come from real data and can contain internal words (SDDL, goroutine). Only the strip, desk and proof column are guaranteed free of codes.
- Not looked at as images: Efficiency, Activity and Approve at 1440 in preview states, dark mode, print. Every preview state Overview at 1440 was read, and the Overview in the real state at 1920, 1024 and 390.
- At 1920 wide the Work board is taller than the side columns, so a full-page capture shows empty space under them. In use they are sticky and stay in view while the board scrolls; I did not balance them further.
- A second independent review of this round has not happened.

### Final run (round 2)

Full `test-prototype.mjs` (not `--quick`) on the shipped file, build hash `3e02c7566d6774b6b9f9a22afa2a9cdae67cc94f67f403ea0336d0b80fd1355b` (`verify-hash.mjs`: MATCH). Result: all checks passed. No horizontal overflow 342 of 342; every button and link clicks 164 of 164; truthful status 453 of 453; approval 14 of 14; wording and honesty 519 of 519; consistent numbers across all 18 preview states 320 of 320; review fixes 15 of 15; accessibility structure 79 of 79; layout 12 of 12; contrast 148 of 148; build hash 1 of 1; screenshot matrix 3 of 3.

The checks table on the approval page comes from the run just before this one (same source, same results).
