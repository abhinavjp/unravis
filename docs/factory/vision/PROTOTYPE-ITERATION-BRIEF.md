# Control centre prototype, iteration 2: validated findings and build brief (2026-12-07)

Starting point: `docs/prototypes/factory-board/` (v3). Keep its data model (`build(sc)` derived state, the `ACT` action registry, `classify`, the captured real snapshot, `evidence.json`, the standalone build). Redesign the layout and the sections named below. Do not restart from scratch.

## 1. Findings validated against v3 (rendered at 1920, 1440, 1024, 390 wide, and in code)

| # | nachi's finding | Verdict | Evidence in v3 |
|---|---|---|---|
| F1 | Unused desktop space, oversized summary, navigation far down | **Confirmed** | Content is capped near 1184 px and centred at 1920 (about 40% of the width is empty). Verdict headline plus a 4-tile row use 230 px before any content. Detail tabs start at y=690 and show "Choose a tab." until clicked. |
| F2 | Work items, evidence, actions hidden behind tabs and collapsed groups | **Confirmed** | All 19 items sit in 5 collapsed `<details>`; the home page shows no item name except 3 desk rows; evidence is a separate tab of bare counts. |
| F3 | Merged item can say "All checks passed" with failed or missing gates | **Confirmed in code** | `classify()`: `pr.state==='MERGED' \|\| unmet.length===0` becomes group `done` even when a gate failed; the chip and the "What happens next" text say "All checks passed". Only items found in `evidence.json` get the "merged, checks open" group. "Passed" is also computed from the gate's own record, never compared with the head revision. |
| F4 | Hub usage presented as Claude quota and used to predict execution | **Confirmed** | Header shows "5 h 84%, week 96%"; drawer says "This request would start at once" / "starts at reset"; proof row "Claude usage left". It is the hub's own Claude-runner usage, a proxy. |
| F5 | No conductor; stage advancement, job acceptance, failure diagnosis manual | **Confirmed** | v3 only shows "Run advance" buttons. The target (SPEC section 4) is not visible anywhere. |
| F6 | Approval lacks direct access to exact prototype revision and review evidence | **Confirmed** | Approve drawer says "Look at the prototype first" with no link, revision, build hash, review reports or fidelity result. |
| F7 | Approval updates some counters only | **Confirmed in code** | `APPROVED` is filtered in `renderDesk` only. The vitals tile ("Needs you"), verdict, work-item group, activity log, Stuck count and the item's gate list do not change. |
| F8 | Decision wizard integration incomplete | **Confirmed** | Desk row "5 decisions" opens a static drawer with a hard-coded list; the round R1 was answered at 18:22 UTC but v3 still shows it pending; "Claude asks you something" has a disabled button; no round history, no answers, no status. |
| F9 | Requests, approvals and recovery simulated, not persistent | **Confirmed** | `REQ` and `APPROVED` are in-memory arrays; a reload loses them. |
| F10 | Delegated jobs not traceable to work items | **Confirmed** | Jobs tab and job drawer both say "Unknown". Cause: `jobToEntry` writes `item: null`. |
| F11 | Evidence lacks failure diagnostics, screenshot coverage, revision-aware verification | **Confirmed** | Evidence tab is 8 counters. 12 failed gates have no reason; no screenshots anywhere; gate `rev` never compared with the PR head. |
| F12 | Thread health, recovery, efficiency, learning not observable | **Confirmed** | Health tab shows sources and the watchdog counts only; no thread list, no recovery history, no trend, no learning. |

Extra gaps found independently:

- G1 The scenario selector is a bare dropdown in the header; a reader cannot tell which states exist or that they are samples. Loading, disconnected (server down, data stale, actions disabled) and recovery-underway states do not exist.
- G2 Per-item story is split over a drawer that hides the board while open. Related prototype, decision round, jobs, tests and activity are never shown together.
- G3 "Tell the factory" and "Ask Claude" are two entry points with different drawers; the home page has two ways to ask.
- G4 Verdict level ("Needs attention. 6 merged with open checks.") mixes problem classes; it does not say what the factory is doing, what it delivered or what is next.
- G5 Efficiency has no trend, no "avoided human touches" and no learning; one snapshot only, which the page says but then still shows a "behind" tile.
- G6 No skip link, no landmarks beyond `main`, tabs are `role=tab` buttons that toggle (not exclusive), the drawer is not modal yet takes focus, targets under 24 px (stage nodes, copy buttons).
- G7 Page does not scroll at desktop sizes but clips on 1024 (821 px content in a 768 viewport) with no internal scrolling cue.

## 2. Target design (what to build)

Principle: one overview screen answers five questions without scrolling at 1440x900; every other page is one click away in a persistent top navigation; selecting any thing opens a detail pane beside the list (split view) so context stays visible.

### 2.1 Frame
- Slim top bar (about 56 px): brand, primary navigation as real links with counts (Overview, Work, Decisions, Jobs, Evidence, Health, Efficiency, Activity; hash routes `#/work` etc., `aria-current="page"`), usage chip (relabelled, see 2.7), "Ask Claude" button.
- Prototype controls move to a clearly labelled collapsible strip "Prototype only: preview a state" (chips, not a dropdown): Real now, Healthy, Needs you, Gate failed, Usage limited, Hub down, Source unreadable, Watchdog silent, Claude asks, Merged with open gates, Optional check red, Cloud blind, Several problems, First run, Loading, Disconnected, Recovery underway, **Conductor on (spec preview)**. Each preview state shows the sample banner already used in v3.
- Layout uses the full width: fluid grid up to 1840 px; at 1920 no more than 12% empty margin; at 1024 two columns; at 390 one column with the nav as a horizontally scrollable bar. Skip link, landmarks (`header`, `nav`, `main`, `aside`), focus order follows reading order, visible focus ring, 24 px minimum targets, reduced-motion respected, colour never the only signal.

### 2.2 Overview (answers the five questions)
Top strip (one row, max 96 px) with five cells, each a link into its page:
1. **Needs you** n, the first item's reason in words.
2. **Doing now** n (running jobs, CI, sessions) and "Next: ...".
3. **Delivered, last 7 days** merged PRs, with "verified n of m" (verified means every required gate passed and its evidence is for the merged revision).
4. **Blocked** n, with the top reason and recovery state ("watchdog restarts at 20:30", "waiting for you", "no recovery exists").
5. **Getting better?** faster / cheaper / more autonomous, three tiny indicators; each says `no trend yet` when there is one snapshot. Never a made-up arrow.

Below, three columns that fill the viewport:
- **Your desk** (left, every item visible, never collapsed): decision rounds, prototype and spec approvals, live tests, Claude questions. Each row: what, why it matters, how long, the one button. A row for the factory vision: "Approve the spec and prototype", opens the approval page (2.4).
- **Work board** (centre): all items listed (compact rows, grouped by problem class but groups expanded by default), each with stage dots, one-line truth ("Merged, 2 of 6 gates unmet"), and open the split-view detail on click. Filter chips: Needs you, Blocked, Merged unverified, In progress, All. This replaces the hidden "Work items" tab.
- **Proof and health** (right): speed against targets (PR check, full CI, local run), "Truth of done" (see 2.3), thread and conductor health summary, 3 lines max each.

### 2.3 Truthful status (fixes F3, F11)
Replace the single `g` classification with a derived `truth` per item: `verified` (all required gates pass, every evidence ref resolves, every gate revision equals the item head/merge revision), `merged-unverified` (merged, list of unmet or failed gates by name), `failing`, `waiting-you`, `in-progress`, `stale` (a gate passed on an older revision than head). The words "All checks passed" must never appear unless `verified`. Merged items always show the unmet list. Add a unit-style check in `capture`/build (or a Node test) that no merged item with an unmet or failed gate renders "passed". The gate list in the detail pane shows per gate: result, kind (observed, attested, owner), revision, whether it matches head (`current` / `older revision`), evidence kind (log, screenshot, report, label only) and a link if one resolves, else `no evidence to open`.

### 2.4 Approval page (fixes F6, F7, F8, F9)
Approving the factory spec and prototype opens a full approval view, not a bare drawer:
- **The exact revision**: repo path of the prototype file, git commit of this revision, build hash (SHA-256 of the built HTML, computed at build time and embedded), build time, `Open this prototype` link (relative file link plus the absolute Windows path), and the same for SPEC, GAP-ANALYSIS, ROADMAP (path, commit, lines).
- **Review evidence**: independent evaluator reports, goldfish reviews, fidelity result, design gate, screenshot set at 1920, 1440, 1024, 390 (embed thumbnails produced at build time with Playwright; click opens full size), deterministic checks (every-button, contrast, reachability) with pass counts. Each links to its file.
- **What approving records**: item, revision hash, who, when, the gate `owner-approved`, and what unblocks (W6 etc.).
- Approve and Request changes. Request changes asks for a reason and creates a request.
- All counters derive from one store (`state`): approving removes the desk row, lowers "Needs you", updates the verdict, moves the item's gate to passed (kind owner, revision = the hash approved), adds an Activity entry, updates "Unblocked" list, and updates the roadmap panel. One `commit(event)` function; render derives everything from state plus events.
- **Persistence**: the store (requests, approvals, answered rounds, recovery acknowledgements) is saved to `localStorage` with a visible "Saved in this browser only. The real build writes `.forge/<item>/` files and the decision file." line and a "Reset prototype state" button. A reload keeps it.

### 2.5 Decisions page (fixes F8)
List of decision rounds for all items: round id, item, status (pending, answered, superseded), questions with the chosen answer and who answered when (real data: R1 of `factory-complete` answered 2026-12-07 18:22 UTC, Q1 read-only, Q2 hub and PC, Q3 ceiling L3, Q4 minimal interruptions, Q5 reserve 10%; read `.forge/factory-complete/decisions/R1.answers.json` and `R1.round.json`). Pending round: deep link to the decision page with the round id; after the answer file appears the desk row disappears (prototype: a "Simulate answer arriving" control inside the prototype strip, labelled). "Claude asks you something" becomes a real round type with a working Answer view (options, free text) that writes to the store. State: the real `Blackbox wizard` item still has a live test; the earlier "5 decisions" desk row is removed from the real scenario because those answers exist; in sample scenarios it can return.

### 2.6 Jobs page (fixes F10)
Table of recent hub jobs with a **Work item** column. Real data has none: show `not linked` in a distinct, honest style with a one-line cause, and add a clear **design preview** panel (labelled "Spec W4, not built") showing how a `Hub-Job: <id>` commit trailer plus request id links job to item, with a sample row. Filter chips: Not accepted, Accepted, Redone, No item. Detail pane: lane, model, tokens, took, outcome, patch summary slot, "which work item" slot, the actions (Ask Claude to check).

### 2.7 Usage and quota honesty (fixes F4)
Rename everywhere: **Hub lane load** (proxy). Show it only in Health and Efficiency and as a small chip tooltip in the top bar labelled "hub lanes 84% / 96% (not your quota)". Add a row "Your own Claude quota: not readable" with the reason. Delete every sentence that predicts execution ("would start at once", "starts at reset"). Replace with a neutral queue statement: "Queued. The dispatcher decides when it runs; it holds requests while the hub lanes are above 90% (spec E1)". The reserve rule (Q5) is described as a rule, not a prediction.

### 2.8 Conductor and autonomy (fixes F5)
- Health page and Overview "Doing now" show the conductor: **Today** (real): not built, so every move is manual; list of exactly what the conductor would do now ("Advance 7 finished items", "Record 6 merged PRs", "Judge 17 hub jobs") as a plan table with action kind (auto, claude, you, wait) and the autonomy level that allows it (L1 auto, L2 claude, L3 merge).
- **Conductor on (spec preview)** state: the same plan table with rows shown as done/queued/waiting and counters changing consistently (stuck 13 to near 0, "Needs you" only true decisions). Marked as sample.
- Autonomy ladder strip L0 to L5 with current level and ceiling L3 (Q3).

### 2.9 Evidence page (fixes F11)
Three sections: (1) **Gates** table with per-gate revision awareness (see 2.3); (2) **Failures** with failing step, class, last lines, time, and `not recorded` where true (12 of 12 today; sample scenario "Gate failed" shows a recorded one); (3) **Screens and states** coverage matrix for this prototype: screens (Overview, Work, Decisions, Jobs, Evidence, Health, Efficiency, Activity, Approval) by viewports (1920, 1440, 1024, 390) by states (normal, empty, loading, degraded, disconnected, usage-limited, blocked, decision-pending, recovery). Generate the real matrix and screenshot thumbnails at build time (Playwright is in `tools/e2e/node_modules`), embed as small JPEG/PNG data URIs, and show covered / not covered. Spec criteria for the production product are described in SPEC, not shown as done.

### 2.10 Health, efficiency, learning (fixes F12)
- **Health**: sources and blind spots (keep), **threads and sessions** table (name, where it runs, last activity, state: working, idle on purpose, silent, recovered), **recovery log** (what the watchdog/conductor did, when, outcome; only 2 allow-listed actions today), unhealthy rows first with the one recovery action each.
- **Efficiency** (new page): speed (PR check, full CI, local run, with sample count), cost items (hub tokens recorded; Claude session cost not recorded), **human touches** (unknown, no log yet), **AI operations avoided** (unknown until the conductor records them), hub accept rate per lane from the real ledger, and a learning panel: "routing suggestions need 5 ledger rows per task type; lanes with enough data: n". No fabricated trends; empty trend slots say what will fill them and when (after the first 7 daily snapshots).
- Add "snapshot history" slot design: daily JSON snapshots, sparkline appears at 3 or more points.

### 2.11 Remove or consolidate
Evaluate each v3 component and record the decision in `docs/prototypes/factory-board/ITERATION-2.md`: keep, merge or remove. Expected: merge "Tell the factory" and "Ask Claude" into one composer with a type selector; remove the 4-tile "vitals" row in favour of the five-cell strip; remove "Handled, 24 h" counters from the overview (move to Efficiency); remove the dropdown and Preview legend duplicates; keep the help popover but shorten it.

## 3. Honesty rules (unchanged and enforced)
Real, sample and unavailable data must be visibly different. Sample data carries the word "sample" and a banner. Nothing says "live" unless it was read from the captured real snapshot, and then it says the capture time. Never display a number the data cannot support. Every claim about a capability the repo lacks says `not built` and names the spec packet.

## 4. Definition of done for the builder
1. `node build.mjs` rebuilds `factory-board-prototype.html` (standalone, one file, no network).
2. A Node test (`docs/prototypes/factory-board/test-prototype.mjs`) using Playwright: loads each route at 4 viewports; asserts no horizontal overflow; clicks every button and link in every route and scenario without a JS error; asserts that no merged item with an unmet gate renders "All checks passed"; asserts approval updates the vitals strip, desk, work board, activity log, and survives a reload; asserts the usage chip says "not your quota"; asserts no text matching `would start|starts at reset|start at once`.
3. Contrast check: all text 4.5:1 minimum, UI components 3:1 (script computing from computed styles).
4. Screenshots of all routes at 4 viewports in `C:\Users\Abhinav\AppData\Local\Temp\claude\s\660158681616\scratchpad\shots2\` (not committed).
5. Impeccable and AI-slop pass recorded in `docs/prototypes/reviews/factory-board-v4-design-gate.md`.
6. Commit on branch `claude/project-thread-f4aaqt` (do not push; the lead pushes). Do not touch files outside `docs/prototypes/factory-board/` and the review notes.
