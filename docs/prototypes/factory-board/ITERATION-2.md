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

## Round 3: response to the second independent review (`reviews/factory-board-v4-r2.md`)

Review result: 0 blockers, 12 majors, 18 minors. This is the last fix pass; no third independent review was requested, so this build is "not reviewed yet" on the approval page.

### Definitions added or changed (all in `model()` in `src/core.js`)

- **Merged with a pull request** means a pull request number and a merge date are recorded. **Marked merged in a report** means a status report says merged and no pull request is linked. The word "merged" is never used alone for the second kind, and the strip counts them apart ("3 merged with a pull request, 10 marked merged in a report").
- **Not passed** means every row that is not proven: failed, unproven (written down, cannot be tied to the code) and not recorded. "4 of 4 checks not passed (1 failed, 1 unproven, 2 not recorded)".
- **Blocked is unknown** when the watchdog is silent, a source is unreadable or cloud work cannot be seen. The strip, desk heading, board chip and nav show `?` (or `N+` when some are known) with "Cannot tell: ...".
- **Usage limited** is a note, not a stop: no dispatcher exists, so nothing is held.
- **Plain names**: hand-written display names for the 13 real items whose titles are commit subjects (`PLAIN` in `src/core.js`). The original title stays in the detail pane. This is a prototype aid, not a rule the real build can copy.

### What changed, by review finding

| Finding | Response |
|---|---|
| 1 | Button reads "Ask Claude to write the steps"; the dialog says "a draft request, nothing is sent". |
| 2 | Report-only merges say "Marked merged in a report, no pull request linked"; Delivered splits the two counts; the stage shows "Merge: marked merged, not confirmed" (dashed green ring). |
| 3 | Unproven counts as not passed in the strip, rows, item pane, Health and Evidence. |
| 4 | Blocked unknown in the source, watchdog, cloud, hub-down, several and disconnected previews; one test per preview. |
| 5 | The real state shows the Health badge and a note "4 items marked merged have a failed check, and 13 are not verified". The preview description matches. The separate "Merged with open checks" preview was removed because the real state is that state, so there are 17 preview states. |
| 6 | The approval page leads with one line for this build, then a table linking r1 and r2 with resolved and open counts; older reports are marked "older build, superseded"; the page's own count is labelled "Automatic checks run by the build (not a review)"; screenshots are regenerated by the build with "Taken by the build at ..."; the "uncommitt" cut is gone. |
| 7 | Approve opens an in-page confirm ("Approve revision <8 characters>?", Yes or Not yet). After approving: "Nothing starts by itself yet; you tell the factory to begin wave 1", plus a button that opens that request. |
| 8 | Every invented figure in a sample state carries a "sample" tag, including nav badges, strip units, chips and group headings. A figure is tagged when it differs from the real one. |
| 9 | "The automatic mover (the conductor)" on first mention, then "automatic mover"; "head revision" became "which version was checked"; code-like titles show their plain name. |
| 10 | Jobs defines "accepted" in one sentence and says a person links jobs by hand until the job trailer exists; job 105100 is reconciled in its item. |
| 11 | One "as of" per figure (snapshot, evidence report, work item files). Events newer than the capture say "recorded after the capture" or "recorded in this browser". "0 done in this browser". |
| 12 | A visible stage key above the board rows (Overview and Work) with hover text. |
| 13 | Bad-address messages say what is shown instead. |
| 14 | Grammar and truncation: "1 problem", "Reset and clear N things", words cut at word boundaries, strip text no longer ends in an ellipsis, usage chip stays on one or two lines. |
| 15 | Decisions and Needs you use the same wording ("Needs you 2 (1 decision, 1 live test)"). |
| 17 | Usage limited is a note and says nothing about being "held". The Health blind-spot line was reworded. |
| 19 | Evidence, Jobs, Decisions, Efficiency and Activity show a loading line in the loading state. |
| 22 | Repeated activity lines collapse to one with "(N times)". |
| 23 | The sample conductor table appears only in its own preview; the real state shows the real plan. |
| 24 | At 1024 and below the strip is a 3 plus 2 grid. |
| 26 | The side columns have no inner scroll and are sticky; the board scrolls in the page. Overview board groups are capped at 6 rows with "Show all N on the Work page". |
| 27 | No non-interactive tab stop; the small info marks are 24 px buttons with names and a tooltip on hover and focus. |
| 29 | Screenshots are regenerated at build; the age text states when they were taken. |

Also seen while looking at screens, and fixed: the header usage chip wrapped to seven lines in the "Several problems" preview; the help-button was pushed off the right edge at 1440; "Why 0 verified" printed under a sample that has verified items and under the empty first run; the phone layout cut row lines short.

### Tests added

Sections 8b and 8c of `test-prototype.mjs` now cover fixes 1, 2, 3, 4, 5, 7, 8, 9, 10, 11, 12, 13, 14, 15, 19, 23, 24, 26 and 27: report-merged wording, the split Delivered parts adding up, unproven not passed, `?` or `N+` in every blind state, the real state showing the Health badge and note, the confirm step (hidden, names the revision, Not yet, double click records once, next-step text, begin button), sample marks against the real figures, one "as of", stage key present, no tab stop on non-interactive elements, named info buttons.

### Looked at as images this round

The Overview in all 17 preview states at 1440; the Overview in the real state at 1920, 1024 and 390; every route in the real state at 1440 (Overview, Work, Decisions, Jobs, Evidence, Health, Efficiency, Activity, Approve). Work, Jobs, Health, Activity and Approve were read as images; Decisions, Evidence and Efficiency at 1440 were rendered with no overflow but not read again. The last header and phone tweaks were re-checked on the Overview only.

### Not fixed, and why

- Minor 16, 18, 20, 21, 25, 28 and 30 were not fixed in this pass; they are low in effect and the review gave no wording to follow. The approval page says so (11 of 18 minors fixed).
- Item addresses still use internal ids (`#/work/<slug>`); changing that needs a second id scheme.
- Item titles on rows come from `PLAIN` names written by hand; titles of items added later would show their commit subject.
- Not looked at as images: dark mode, print, preview states of Efficiency, Activity and Approve.
- No new independent review of this round exists. The approval page says "not reviewed yet" for this build.

### Final run (round 3)

Full `test-prototype.mjs` (not `--quick`), run twice on the shipped file (the second run after the final `node build.mjs --no-shots` and `verify-hash.mjs`), build hash `f92dcafb0f5b428fd4ae1c018e94a44c41317e2062176602a7a1335d94b60e61` (MATCH). Both runs: all checks passed. No horizontal overflow 324 of 324; every button and link clicks 155 of 155; truthful status 389 of 389; approval 21 of 21; wording and honesty 490 of 490; consistent numbers across all 17 preview states 453 of 453; review fixes 115 of 115; accessibility structure 79 of 79; layout 12 of 12; contrast 148 of 148; build hash 1 of 1; screenshot matrix 3 of 3.

The embedded screenshots were taken by the build one source edit earlier (a full stop moved on the Evidence failures line); no screen shown in them is affected. The checks table on the approval page comes from the first full run (same source apart from that edit and the build record).

## Iteration 3: simplification (nachi: "too complicated", 8 Dec 2026)

nachi approved build `f92dcafb` on 8 Dec 04:11 UTC, then said it was too complicated and reopened the approval. This iteration follows the research note `docs/prototypes/research/factory-simplify.md` (six rules, quoted by number below). It starts from the existing prototype: the model, the data, the detail pages, the approval flow and the tests are kept. Only what the owner sees first changed. Nothing from V1 to V13 was dropped; each moved behind "Details" or into one line on Home.

The approval from `f92dcafb` is not carried over. The factory file `.forge/factory-complete/state.json` already holds an `owner-approved` gate that names `f92dcafb`; `model()` now reads a gate whose note names a different prototype hash as a prior approval, not as approval of this build. The approve card therefore stays in Needs you and the approval page says the earlier build was approved and that this simpler one needs approval again.

### Home now (rule 1 and 2)

| Order | What it is |
|---|---|
| 1 | One state line: icon, word (All clear, Needs you, Not proven, Cannot tell, Stuck, Loading) and one plain sentence, with at most one link. The same word is in a small chip in the top bar. |
| 2 | Needs you: a card for each thing only you can do, with the exact thing, one sentence of why, one primary button and the time in words. Calm and empty when nothing. The number in its heading equals the cards, in every state. |
| 3 | The work: four columns (Planning, Building, Checking, Delivered), one line per item, a short phrase in the line when it is stuck or waits ("Stuck: a check failed", "Waits for your approval"). Delivered is one line, "13 marked merged, none proven. Why?", with the rows one click away. The four counts add up to the items. |
| 4 | Three numbers: Verified (n of m), Speed (slowest pull request check and full CI, targets five and fifteen minutes), Hands-off ("not measured yet"). Each opens Evidence, Efficiency and Health. |

Numbers on Home are counted with `data-num`: real state 10, first run 7, most previews 10, the automatic-mover preview 12 (it adds the sample hands-off figure and a partly proven Delivered line). The test fails above 12, and fails on any digit outside those numbers and the item titles.

### Removed, moved, kept

| Part | What happened | Rule |
|---|---|---|
| Eight-item nav with count badges | Removed. One "Details" menu: Decisions, Evidence, Jobs, Health, Efficiency, Activity, and Approval only while it waits. No counts. Work is reached from "See as a list" and from any item. | 3 |
| Header usage chip | Removed from the header. Hub load is on Health under "Hub lane load (proxy)" with "not your Claude quota" unchanged. | 3, 7 |
| Five-cell strip (Needs you, Blocked, Doing, Delivered, Verified) | Removed. Needs you is the inbox, Blocked is Stuck in the state line and in the item lines, Delivered and Verified are the group line and the Verified number. Doing was dropped from Home (Jobs and Health still show runs and hub jobs). | 1, 2 |
| Three-column Overview (board, desk, proof/health) | Replaced by Needs you (left, about 30%) and the work (right, about 70%) on desktop, stacked on a phone. | 1 |
| Proof and health column (speed rows, hub load, watch rows) | Speed is one of the three numbers; the rest is on Health and Efficiency. | 2, 3 |
| Stage legend on Home | Removed from Home. Still above the list on Work. | 4 |
| Grouped board with filter chips on Home | Replaced by the four columns. The grouped list with its filters is the Work page. | 1 |
| Seventeen preview chips | Unchanged, still behind "Prototype only: preview a state". Every state gives a correct state line, inbox and consistent counts. | 6 |
| Words conductor, gate, head revision, hub lanes, merge sentinel, pre-push, W and S codes, SDDL | Gone from Home text, including the preview banners. The test scans the banner and the page in all 17 states. They remain on Details pages, where they are explained. | 4 |
| Names Blocked, Verified items, Your desk | One name per idea on Home: Needs you, Stuck, Delivered. Old Blocked is now Stuck. | 6 |
| Detail pages | Each opens with one sentence: what it is for and what to do. Secondary tables are behind "Show more": the roadmap on Decisions, the design preview on Jobs, the screens and states matrix on Evidence, recovery, the automatic mover, threads and open pull requests on Health, accept rate, learning and trends on Efficiency. The Health "Show more" is open in the automatic-mover preview. Sample marking is unchanged. | 3 |
| Item click | Unchanged: the split view with the item story. | 1 |
| Approval page and confirm step | Unchanged apart from the prior-approval line. Its card is in Needs you. | 1 |
| Build hash, verify-hash, "saved in this browser only", skip link, landmarks, 24 px targets, contrast | Kept and tested. | 7 |

### Where each capability lives now (V1 to V13, `docs/factory/vision/SPEC.md` section 6A)

| V | Place now |
|---|---|
| V1 truthful status | Home: Delivered line and the phrase in each item line; "Why?" explains marked merged against proven; Work and the item pane list every unmet check. |
| V2 approval with the exact revision | Home: the approve card; Details > Approval while it waits. |
| V3 one state store | Home reads the same model as every page; the tests compare the state line, chip, inbox, columns and footer in 17 states. |
| V4 durable requests | Ask Claude in the top bar and the card buttons; Details > Activity lists them. |
| V5 decision wizard | Needs you cards; Details > Decisions. |
| V6 job to item traceability | Details > Jobs; the item pane. |
| V7 evidence with diagnostics | Details > Evidence; "Why it failed" in the item pane. |
| V8 screenshot and state coverage | Details > Evidence > Show more (matrix); the build. |
| V9 automatic mover visible | Details > Health > Show more (ladder, plan table, preview); the Hands-off number. |
| V10 thread and session health | Details > Health > Show more (threads, recovery log). |
| V11 efficiency and learning | Speed and Hands-off on Home; Details > Efficiency. |
| V12 honest usage | Details > Health, "Hub lane load (proxy)", not your Claude quota; nothing in the header. |
| V13 accessible, compact layout | Unchanged tests: overflow, contrast, keyboard, skip link, 24 px targets. New: Details menu by keyboard (Enter opens, Tab reaches each page, Escape closes and returns to Details). |

### Tests changed

Removed assertions for the strip, the nav and its badges, the header chip, the desk and proof columns, `#tell`, the stage legend and filter chips on Home, the "top of each group" cap and the strip wrap at 1024. Added: state line present and agreeing with the top-bar chip in every state; at most 12 `data-num` numbers and no stray digits; forbidden words absent in the banner and page of every state; the four columns add up to the items and each heading equals its rows; the inbox card count equals the Needs you number (and the Decisions note); blind states are never green; sample figures are marked; Home layout order; the three numbers open Evidence, Efficiency and Health; Details menu by keyboard, Escape and outside click; Approval only while it waits; the Why dialog; at 1440x900 and 1920x1080 the state line, the inbox and the board header are visible without scrolling in the real, needs, several and conductor states. A new group "Simple Home" holds the page-level ones.

### Looked at as images

Home in 14 of the 17 preview states at 1440 (real, healthy, needs, gate, limit, hub, source, answer, several, first, loading, disconnected, recovery, conductor; all 17 are rendered by the tests, and dog, advisory and cloud use the same layout as source and limit, so they were not read as images), Home in the real state at 1920, 1024 and 390 (and the needs state at 1920), and Decisions, Jobs, Evidence, Health, Efficiency, Activity, Work and Approve at 1440 in the real state.

### Not done, and why

- No independent first-time-user review of this build exists. The approval page says "not reviewed yet" for this build; the earlier reports are marked as older builds.
- The "Doing" count (runs and hub jobs in flight) is no longer on Home. It is on Health ("Running now", under Show more) and in Jobs.
- Hands-off is "not measured yet" because nothing records what the factory did by itself.
- Dark mode and print were not looked at as images (contrast is tested in dark).

### Final run (iteration 3)

Full `test-prototype.mjs` (not `--quick`), run twice: once on the build with screenshots, and again on the shipped file after `node build.mjs --no-shots` and `verify-hash.mjs`. Build hash of the shipped file `0d9c79d49703f8235aedc774ae5cc89cdfdad3b029ef7b473e574689f64097fd` (MATCH). Both runs: all checks passed. No horizontal overflow 324 of 324; Every button and link clicks without an error 155 of 155; Truthful status 389 of 389; Approval updates everything and survives a reload 24 of 24; Wording and honesty 354 of 354; Consistent numbers 390 of 390; Review fixes 116 of 116; Accessibility structure 80 of 80; Layout 17 of 17; Simple Home 43 of 43; Contrast 152 of 152; Build hash 1 of 1; Screenshot matrix 3 of 3.

The checks table on the approval page comes from the first run (same source; the shipped file differs from it only by the build record and that table).

## Iteration 3, round 2: fixes after the independent review v5-r1 (8 Dec 2026)

Review: `docs/prototypes/reviews/factory-board-v5-r1.md`, of build `0d9c79d49703`: pass with changes, complexity 3 of 5 (Home about 2.5), 0 blockers, 7 majors, 14 minors. This was the last fix pass: there is no second independent review, so the fixes were checked by the tests and by looking at the screens. `capture/review-status.json` now lists v5-r1 with its counts (7 of 7 majors fixed, 8 of 14 minors fixed or partly fixed), so the approval page says so, and still says that this exact build has not been reviewed.

### Lowering complexity (the priority)

| Ask | What was done |
|---|---|
| One line of chrome | The frozen-copy paragraph and the prototype bar are now one line: "Frozen copy of real data from 7 Dec 16:53 UTC. Nothing is sent." with "About this copy" and "Preview a state" on the right. The full text (the time of each source, what is real and what is invented) is in the popover behind "About this copy". A preview shows "Sample preview, not happening now." and one sentence, with "Back to real data". The test checks the bar is under 120 characters and 44 px high. |
| "Needs you" four times | It is now the state word only (top-bar chip and state line). The inbox heading is "To do". The state sentence gives the count in words and does not repeat the cards ("Two things wait for you. Nothing is stuck, but four delivered items have a failed check and cloud work cannot be seen from this PC."). |
| One vocabulary | Home says "delivered" for the column and "proven" for checks: "13 delivered, none proven. Why?", the number "Proven 0 of 13". "Marked merged", "merged" and "verified" are gone from Home and from every preview note; they remain on item detail, Work and Health. The test scans the banner and Home in five states. |
| Approval page | Opens with a five-line plain summary (what the factory does, what you already answered in round R1, what it will not do, what this build is, what you decide), then the verdict for this build. The exact build, screenshots and automatic checks are folded under "Evidence: the exact build, screenshots and automatic checks"; the review table is folded too. |
| Evidence page | One row per work item with a count of checks and one status chip (failed, none proven, all proven), each opening to its checks. Failures are a short list below. |

### The seven majors

| Finding | Fix |
|---|---|
| F1 state line said "nothing is stuck" while checks failed and sources were blind | The sentence names both: "Nothing is stuck, but four delivered items have a failed check and cloud work cannot be seen from this PC", with a link to the failed checks. Tested in the real state, and the number word is compared with the To do count in all 17 states. |
| F2 "Building 6" implied activity | The column opens with "Not running. Nothing moves these by itself yet; you start each step." It disappears in the sample automatic-mover preview. |
| F3 Activity showed approval and review passes for this build | Entries of those gates for an item whose approval belongs to the earlier build carry "(for the earlier build f92dcafb, not this one)". Tested. |
| F4 stale red banner and no next step after approving | The banner about the earlier approval is gone after approving; Home gets a To do card "Tell the factory to begin the first build wave", which opens a request about wave 1; the page scrolls to the top after approving. |
| F5 Health said "reachable" and "nothing unreadable" where nothing was read | In the healthy, first-run, loading and disconnected states every source reads "unknown" with the reason. Tested in those four states. |
| F6 approval page had no plain summary | See above. |
| F7 Evidence was 39 near-identical rows | See above. |

### Minors

Fixed: F9 (the preview is named "Real data (frozen copy)"), F10 (needs-you repetition, see above), F14 (the Details menu closes when focus leaves it, on Escape and on a route change), F15 (the menu says "Helper jobs").
Fixed in part: F12 (one vocabulary on Home and the approval page; Work and Health still say "marked merged"), F13 (Home text is 13 to 14 px, other pages unchanged), F17 (Escape closes the inline approve confirm and returns to Approve; Back while it is open still drops it), F18 (the approval page and Home use plain words; the Health, Efficiency and Jobs pages still carry conductor, dispatcher and L0 to L5, where they are explained).
Not fixed: F8 (Disconnected is still called Stuck, because the state line has no word for "cannot reach the server"; a new word would be a new concept), F11 (Home and Work count the same items with different group names; each page names its own groups), F16 (Activity still lists internal events; filtering them needs a new concept), F19 (the loading skeleton is a plain bar), F20 (the greyed "Simulate the answer file arriving" chip is unchanged; the repeated sentence in the preview bar is removed), F21 (the Check-failed preview still calls one failed check "Stuck"; the real data's four failed checks are shown as failed, not stuck, by design).
One thing noticed while fixing F5: the real state still shows the hub lane load at 96% for the last 7 days on Health. It is labelled as a proxy and not your Claude quota; left as it was.

### Tests changed

Wording ("13 delivered, none proven", the Why dialog title "Delivered is not the same as proven"), the approval flow (after approving, Home shows the live test and the go-ahead card, the earlier-build warning is gone), folded evidence on the approval page (the tests open the folds before reading the hash), the review table now has three rows, the banner text is read from the popover, and the contrast test now also opens the popovers and every fold on the approval and Evidence pages. New checks (Simple Home 43 to 68): the one-line bar, the To do heading, Not running note, the number word against the To do count in all 17 states, the honest real state sentence, one vocabulary in five states, Activity earlier-build marks, Health unknown in four states, the five-line approval summary with folded evidence, Evidence grouped by item.

### Looked at as images

Home at 1440 in all 17 preview states (viewport shots), Home at 1920, 1024 and 390 in the real state, the approval page, Evidence, Health and Activity at 1440 in the real state. Not looked at again as images: dark mode and print; Evidence, approval and Activity at 1920, 1024 and 390 (the overflow test covers them).

### Final run (iteration 3, round 2)

Full `test-prototype.mjs` (not `--quick`), run twice: on the build with screenshots, then on the shipped file after `node build.mjs --no-shots` and `verify-hash.mjs`. Build hash of the shipped file `fa040f12c836cdfccd91a457730642f79dcddee2c55ecd3b74205896ad20a7b5` (MATCH). Both runs: all checks passed. No horizontal overflow 324 of 324; Every button and link clicks without an error 155 of 155; Truthful status 389 of 389; Approval updates everything and survives a reload 25 of 25; Wording and honesty 354 of 354; Consistent numbers 390 of 390; Review fixes 116 of 116; Accessibility structure 80 of 80; Layout 17 of 17; Simple Home 68 of 68; Contrast 156 of 156; Build hash 1 of 1; Screenshot matrix 3 of 3.

The checks table on the approval page comes from the first run (same source; the shipped file differs from it only by the build record and that table).

## Iteration 3, round 3: a real kanban board (nachi, 8 Dec 2026: "it doesn't feel like a kanban board")

Only "The work" on Home changed, plus the To do row that now sits above it and the card titles on the Work list. The state line, the three numbers, the chrome and every Details page are as in round 2. Research: the addendum in `docs/prototypes/research/factory-simplify.md`.

| Ask | What was done |
|---|---|
| Layout | The To do cards are a row above the board (auto-fit columns of about 300 px), so the board is full width under them: four equal lanes at 1280 px and wider. Each lane has a tinted background that is neither the page nor the card colour, a rounded border, a 4 px coloured accent bar (blue Planning, amber Building, purple Checking, green Delivered) and a header with the stage name, the count and a one-line hint ("being drawn and agreed", "being built", "tests and review", "merged into the code"). Lane height is set from the window: each lane reaches the bottom of the window even when it holds one card (`fitBoard` in `app.js`, set again on resize). |
| Cards | Every work item is a whole-card link that opens the existing split detail. Face: a verb-led title of at most 50 characters (new `KTITLE` map in `core.js`, the same title is used on the Work list), a badge with icon and label when it waits for you, is stuck or is not proven, a segmented bar of checks passed out of required (aria-label "3 of 10 required checks passed"; for delivered items "proven"), an owner chip, an age cue and a PR chip when a pull request is linked. A left edge in amber (waits for you), red (stuck), grey (not proven) or green (proven). Border, radius, a soft shadow, a lift on hover and a 3 px focus ring. The card never repeats the stage: the lane is the status. |
| Owner chip | Only what is true today: "You" when it waits for your approval or live test; "Factory by hand" when the factory has recorded checks or a branch for it (people run the factory steps by hand); "Nobody yet" otherwise and when a check failed (nothing retries it). No chip on delivered cards. |
| Age cue | "29 h in this stage" from the item's stage update time, or its last event, counted to the capture (the same rule as every other time on the page); delivered cards say "last change 2 h ago"; "age unknown" when neither exists. |
| Order | Cards that wait for you come first in each lane, then stuck, then not proven, then the rest, newest first. |
| Delivered | A note line ("13 delivered, none proven. Why?"), the latest five items as cards, each with a Proven or Not proven badge, and "Show all 13". |
| Folded | The folded item is not a card: "Show 1 folded" under Planning. It is still counted in the lane, so the four lane counts add up to the items. |
| Empty lane | A dashed placeholder, "Nothing here". |
| Not running | The honest note is now the footer of the Building lane, not a card. |
| Caption | One line under the board: "Cards move when their checks pass, not by dragging." |
| Narrow screens | At 1279 px and below the lanes scroll sideways with scroll snap, two lanes visible on a tablet, one lane with the next peeking on a phone; the lane headers sit in each lane so they stay visible; the caption adds "Scroll sideways for the other lanes." |
| Themes | Light and dark were both designed: lane, card and page are three different surfaces in each, text and badges use the existing colour pairs. The contrast test covers dark; a new check asserts the three surfaces differ in dark in three states. |
| Loading | Four lane frames with skeleton cards instead of a line of text. |

### Numbers budget

The limit on Home is now 14 counted numbers (was 12): the real state has 12 (Show all 13 and Show 1 folded add two), the automatic-mover preview 14. The age, the pull request number and the segments of the check bar are card detail: the age and PR chip carry the classes `.age` and `.prn` and are left out of the count and of the loose-digit scan, like item titles; the segments carry no digits and the bar has an aria-label with the figures.

### Tests

Layout: To do row above a full-width board, four equal lanes, tinted, rounded and accented; lanes reach the bottom of the window at 1440; two lanes visible with snap at 1024; one lane at a time at 390 with headers visible. Simple Home (new, in the real, needs and several states): cards are bordered, rounded and raised, focusable, named, 50 characters or fewer and open the item; no stage word on a card; every card has a bar, an owner chip (none on delivered cards) and an age cue; delivered cards carry a badge and only five show; needs-you cards come first in their lane; the caption, the lane hints, the Not running footer, the folded line, the dashed placeholder and the PR chip; focus ring and hover lift; lane counts add up to the cards; lanes, cards and page are distinct in dark.

### Looked at as images

Home at 1440, in light and in dark, in the real, needs, several, first, hub, conductor and loading states (light and dark each); Home in the real state at 1920, 1024 and 390. Not looked at as images: the Work list after the title change (the tests cover its rows), and dark mode at 1920, 1024 and 390.

### Not done

- Drag and drop and WIP limits: deliberately absent, the caption says so.
- The Work list is still a grouped list, not a board; it now uses the same card titles. It has no owner chip or check bar.
- The owner chip cannot say who is working a card: nothing records that. "Factory by hand" means the factory has recorded something for it, not that someone is working on it now.

### Final run (iteration 3, round 3)

Full `test-prototype.mjs` (not `--quick`), run twice: on the build with screenshots, then on the shipped file after `node build.mjs --no-shots` and `verify-hash.mjs`. Build hash of the shipped file `bbe6145a1494049c4132e5e6541b7ff83895a9def9425d3f260c0b5c3008962a` (MATCH). Both runs: all checks passed. No horizontal overflow 324 of 324; Every button and link clicks without an error 155 of 155; Truthful status 389 of 389; Approval updates everything and survives a reload 25 of 25; Wording and honesty 354 of 354; Consistent numbers 390 of 390; Review fixes 116 of 116; Accessibility structure 80 of 80; Layout 19 of 19; Simple Home 113 of 113; Contrast 156 of 156; Build hash 1 of 1; Screenshot matrix 3 of 3.

## Iteration 3, round 4: fixes after review v5-r2 (the kanban board)

Review: `docs/prototypes/reviews/factory-board-v5-r2.md` (PASS WITH CHANGES, "feels like kanban: yes mostly", complexity 3 of 5; 0 blockers, 6 majors, 16 minors). It judged the round-3 build (hash prefix bbe6145a1494). This is the last pass; no further review.

### The six majors

| # | Finding | Fix |
|---|---------|-----|
| 1 | Unproven checks look the same as proven ones on cards, bars, tooltips and detail | The card bar has four segment kinds with four shapes: solid green = proven (evidence can be opened); hollow outline = recorded, not proven; red with diagonal stripes and a red outline = failed; pale dashed = not recorded yet. The tooltip and aria-label use the same words ("3 of 7 required checks proven, 2 recorded but not proven, 1 failed"). The detail pane says "Proven" where it said "Passed"; the Evidence chips, the state sentences and the "checks not passed" lines now say proven. Green on a card or a bar means evidence a reader can open, nothing else. |
| 2 | Invented "Proven" cards and the Delivered note have no sample mark | Every card derived from sample data (a sample Proven, a sample failure, a sample needs-you card) carries a small "sample" tag next to its title; the Delivered note line carries the tag whenever any delivered card is sample-derived, also in Automatic mover on. In the real state there is none. |
| 3 | The owner chip uses jargon, "PR 289" is unexplained, no legend | Owner chips read "Waits for you", "You start this" or "Nobody yet" ("Factory starts this" only in the automatic-mover preview, whose Building footer says it is a sample). "Factory by hand" is gone. The pull request is its own link under the card, "Pull request 289", opening GitHub. A one-line legend under the board bar says what the bar blocks, the left edge colour and the chip mean, without hovering. |
| 4 | Failed cards hide behind Show all | Failed cards sort to the top of Delivered, with a red lane marker ("Failed checks first") and a red card edge and "Check failed" badge. "See the failed checks" opens Evidence with the Failed filter already selected. Evidence and its failures list use the same titles as the cards. |
| 5 | No answer to a drag | The note moved into the board header line ("Cards move when their checks pass, not by dragging.", 13 px, same row as "The work"). Cards show a pointer cursor, are not draggable (`draggable="false"`, no text selection), and a drag attempt does nothing. |
| 6 | Card to detail breaks vocabulary and leaves no way back | A card opens the same item detail the list shows in a panel beside the board (a drawer; full width on a phone), with a "Back to the board" button, "Open in the list", Escape and a click outside to close. Focus moves into the panel and is trapped there; closing puts the scroll position and the focus back on the card. The panel title is the card title, the phrase badge is the card badge, and the full name sits under it. Folded and failed cards open the same panel. |

### Minors

Fixed: 1 (the lane count is visible cards plus the folded chip, and the chip is a visible "Show 1 folded" at the top of the lane, so count and content agree); 2 (Show all turns into Show fewer; lanes have an equal minimum height but are no longer stretched to one height); 3 (the minimum lane height is 34% of the window, between 280 and 380 px, not the whole window); 4 (the empty segment has a dashed outline, the four segments differ by shape as well as colour, and the legend says it without a tooltip); 7 (the Building footer says it is a sample in the automatic-mover preview and is not drawn on an empty lane); 8 (returning lands where you were, because the board never goes away: the panel restores the scroll position); 9 (scroll padding of 100 px so a focused card is not under the sticky header); 10 (44 px touch targets at 390 for Show 1 folded, Why?, See as a list, the details summaries, Reset prototype state, Show all and the pull request link); 11 (the "Scroll sideways" cue with an arrow shows at 1279 px and below, in the legend line); 12 (first run has a "Tell the factory what to build" button that opens the request form); 13 (Disconnected on Home: the hero sentence is the one message, the red strip shows only on the other pages); 15 (the To do cards are sized from 290 up to 420 px, so the cards do not widen and wrap on a large screen, so the board starts at about 500 px of 1080 at 1920); 16 (the header chip is hidden on Home, so "Needs you" appears once there; it stays on every other page).

Not fixed: 5 (12 px meta text: the card meta line, chips and lane subtitles stay at 12 px; the title is 14 px and the dragging note and legend are 13 px; making all of it larger would cost the density the review also praised); 6 (the ages are still counted from the capture, not from now; the tooltip and the page strip say so, and no live clock exists in a frozen copy); 14 (Usage limited, Optional check red and Cloud blind still look like real data on the board; the sample banner says so, and a per-card tag needs a model of which cards each preview invents, which only the sample-derived tags of major 2 cover).

### Tests

New, in Review fixes and Layout: the four segment shapes differ (computed style of the legend segments), bar labels say proven and recorded but not proven and never passed, real data shows hollow and failed segments and no solid green, the detail panel says Recorded, unproven; sample tags on every Proven card in six states and on the Delivered note; owner words in real and in the preview; the pull request link; the legend is visible and complete and the sideways cue is hidden at 1440 and visible at 1024 and 390; failed cards come first, the lane marker is red, the state link opens Evidence on Failed with the same titles; the dragging note sits in the header row; pointer cursor and a drag attempt leave nothing selected or open; the panel opens with the card title and phrase, has Back, traps Tab, closes with Escape, Back and a click outside and restores focus and scroll, for a failed card and a folded one too; Show all and Show fewer; the folded chip and the lane count; the Building footer in six states; scroll padding; one message when disconnected; "Needs you" once on Home; 1920 board position; 44 px targets at 390; the panel at 390; the first-run button. Changed: tests that looked at the card link now look at the card wrapper for border, shadow, hover and surface; the item-opens-detail test opens the panel; "checks not passed" became "checks not proven"; the lane-bottom test became lanes with an equal minimum height that are not forced equal.

### Looked at as images

Home at 1440 in light and dark in the real, needs, conductor, disconnected and loading states, and healthy in light and dark; Home in the real state at 1920, 1024 and 390; the panel open at 1440 (light, on a Building card; dark, on a failed Delivered card) and at 390; Evidence on the Failed filter in dark. Not looked at as images: the first-run button (covered by tests), the panel at 1024.

### Final run (iteration 3, round 4)

Full `test-prototype.mjs` (not `--quick`), run on the build with screenshots, then again on the shipped file after `node build.mjs --no-shots` and `verify-hash.mjs` (the second run found one stale count in an old test, the number of rows in the approval page's review table, now 4; fixed and re-run). Last run: all checks passed. No horizontal overflow 324 of 324; Every button and link clicks without an error 155 of 155; Truthful status 337 of 337; Approval updates everything and survives a reload 25 of 25; Wording and honesty 354 of 354; Consistent numbers 390 of 390; Review fixes 170 of 170; Accessibility structure 80 of 80; Layout 26 of 26; Simple Home 113 of 113; Contrast 156 of 156; Build hash 1 of 1; Screenshot matrix 3 of 3. Build hash of the shipped file `4c2ec22e13ef5e4f8eb4722175de1e143dea150d8d4c5e67997b6fdff03725e2` (MATCH). The hash changes on every build because the build time is inside the file; the shipped file is the one committed with this note.

## Iteration 3, round 5: stage tags (nachi approved the kanban board and the stage recommendation)

No new independent review of this small change: it was checked by the automatic tests and by the builder looking at the screens only. The four lanes stay.

- Every card in Planning, Building and Checking has a small muted stage tag on its meta row, before the owner chip, from the item's real stage in plain words: Discover, Prototype, Clarify, Spec, Plan, Implement, Review, or "Merge: waiting for the pull request" for an item at merge. A delivered card carries no tag (its lane says it); a folded item says "Folded". The tags carry no digits, so the number budget (14) is unchanged.
- The lane hints list their stages: Planning "discover, prototype, clarify, spec, plan", Building "implement", Checking "review, merge", Delivered "merged".
- The detail panel header shows the same tag before the phrase badge.
- Tests (Review fixes, "round 5"): in the real, needs, several and conductor states every non-delivered card has a tag that belongs to its lane, sits before the owner chip and has no digit, no delivered card has one, the panel header repeats the card's tag and agrees with the stage the detail marks as current, a folded item says Folded, the lane hints list their stages, and the tag has at least 4.5:1 contrast in light and dark. Changed: the "a card repeats its stage" check ignores the tag; the one-vocabulary check ignores the lane hints (the Delivered hint is "merged"). Two tests that closed the dialog and opened the next page straight away now wait for the dialog's asynchronous history step (they were racing it).
- Looked at as images: Home at 1440 in light and dark (real, needs) and at 390 (real).

### Final run (iteration 3, round 5)

Full `test-prototype.mjs` (not `--quick`), run on the build with screenshots and again on the shipped file after `node build.mjs --no-shots` and `verify-hash.mjs`. Both: all checks passed. No horizontal overflow 324 of 324; Every button and link clicks without an error 155 of 155; Truthful status 337 of 337; Approval updates everything and survives a reload 25 of 25; Wording and honesty 354 of 354; Consistent numbers 390 of 390; Review fixes 213 of 213; Accessibility structure 80 of 80; Layout 26 of 26; Simple Home 113 of 113; Contrast 156 of 156; Build hash 1 of 1; Screenshot matrix 3 of 3. Build hash of the shipped file `11be2f48006a07d9a99631ae9604d8326bda84ae7ff878641c3695a1180f3d1e` (MATCH).
