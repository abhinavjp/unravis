# The finished factory: specification (draft for review, 2026-12-07)

Status: draft. Stops at the approval boundary: nothing here is built until the review and the prototype approval are recorded. Facts about today are in [GAP-ANALYSIS.md](GAP-ANALYSIS.md); order and dependencies in [ROADMAP.md](ROADMAP.md); the screen in `docs/prototypes/factory-board/`.

## 1. What the finished factory is

nachi gives direction, priorities, feedback and genuine decisions. The factory does everything else and tells him the truth about it on one screen.

Principles (each one removes a manual step seen in the gap analysis):

1. **Observe, do not ask.** A fact that git, GitHub, the hub or a log already holds is read, never typed. State is a projection of evidence.
2. **Deterministic spine, adaptive judgment.** One plain-code loop plans everything. Claude is called only for an action that needs judgment, once, with its inputs ready and its budget set. No recurring AI call exists.
3. **Two kinds of gate.** *Observed* gates are derived. *Attested* gates are written by the judging job together with the artifact it produced. Nobody types a gate.
4. **One inbox.** Everything that waits on nachi is one typed action list: decision rounds, prototype approvals, live checks that need his hands, direction. Nothing else may reach him.
5. **Honest blind spots.** What cannot be seen says "unknown, since <time>", on screen and in numbers.
6. **Reuse before new.** The conductor is the existing 10-minute scheduled task grown by one step. No new service, no database, no daemon.

## 2. Architecture: the conductor

```
OBSERVE ──> DERIVE ──> PLAN ──> ACT ──> RECORD
 git, gh,   per item:   typed    auto: run it      ledger, evidence files,
 hub, logs, facts,      action   claude: queue a   board snapshot,
 sessions,  stage,      list     request (guarded) activity log
 usage      gates                you: put on desk
                                 wait: say why and until when
```

Runs inside the existing scheduled task (`Unravis-FactoryWatchdog`, every 10 minutes) after the watchdog and the sweep. Level-triggered: each pass recomputes the whole picture, so a missed pass or a crash loses nothing. Dry-run is the default; the task passes `--act`. A file `%LOCALAPPDATA%\Unravis\factory\PAUSE` stops all acting at once (observing continues).

### 2.1 Data: three kinds, three owners

| Kind | Examples | Stored | Written by |
|---|---|---|---|
| **Facts** (derived) | branch head, PR state, check-runs at head, prepush result, hub job outcome, usage, session health | a local cache outside git (`observed.json`, rebuilt each pass); never committed | the conductor's readers (`observe.mjs`) |
| **Attestations** | goldfish-review, merge-sentinel, owner-approved, spec-complete, plan-complete, decisions | `.forge/<item>/state.json` (existing), each with `rev`, artifact path, author (job id or `owner`) | the job that judged, via `factory attest`; nachi's Approve button for `owner-approved` |
| **Intent** | links (branch, PR, thread, backlog ids), handoff, blockers, direction | `state.json` (existing) | `start`, `link`, `handoff`, `block` (existing) |

Consequences: `stage` is a projection (highest stage whose gates are all satisfied) written by one writer, the conductor; `advance` becomes a reconcile pass; bookkeeping commits fall to those that change an attestation or a link; a gate's `rev` is **enforced**: an attestation counts only if the product paths it covers are unchanged since `rev` (path set from the impact map), otherwise the item is invalidated from that stage automatically.

### 2.2 Gate derivation (the table the code must implement)

| Stage | Gate | Kind | Derived from |
|---|---|---|---|
| discover | goal-recorded | attested | the discovery job (`context.md` with a Goal) or `start --stage implement` for light work, recorded as `skipped` with the reason |
| prototype | goldfish-review | attested | review file at `docs/prototypes/reviews/<slug>-r*.md` with header `Reviewer model:` and zero open blockers |
| prototype | fidelity-gate | observed | `docs/prototypes/fidelity/<slug>.attest.json` with zero differences at head |
| prototype | owner-approved | attested | nachi's Approve on the desk, writes `rev` |
| clarify | decisions-recorded | observed | `R<n>.answers.json` valid for the latest revision, no unanswered question (not-sure counts as open) |
| spec, plan | spec-complete, plan-complete | attested + observed lint | the job's file plus a deterministic lint (acceptance criteria present, every task has a verify line) |
| implement | packets-verified, prepush | observed | completeness checker and structured pre-push result for head (section 2.3) |
| review | merge-sentinel | attested | review job result at head with reviewer model line; plus the required check-runs |
| merge | ci-green | observed | check-runs of `routing.json` `requiredChecks` on the head (or merge commit); PR state `merged` |
| done | | derived | merged and ci-green; ledger rows for the item's jobs have outcomes |

Orphan work: a merged product-code PR with no item creates an item at `done` with derived gates and `links.pr`, so coverage is a fact (target A4). A branch with product code and no item gets one from `auto-start`, and the conductor does the same in CI-less cases (section 2.7).

### 2.3 Evidence that explains itself

- `tools/ci/prepush.sh` writes one `gate-result.json` per run: ordered steps `{id, status, secs, logFile}`, the failing step, its last 40 log lines, the head and base. Evidence refs point at that file; the state keeps only `{failedStep, tail3}`. Per-step seconds are the instrument for the 5 and 15 minute targets.
- CI evidence is the check-run URL and conclusion per required check.
- Every `<kind>:<sha7>` label disappears; `factory validate` fails on an evidence ref that does not resolve to a file or URL.

### 2.4 Actions: the only vocabulary between the factory and the board

An action is `{id, key, kind, item, why, since, command|requestTemplate, guard, evidence}`. `key` is the idempotency key (same key, same action, never duplicated). The planner is a pure function of (facts, state, ledger, requests, usage); the board, the CLI and the dispatcher all read its output.

| Kind | Meaning | Examples | Who runs it |
|---|---|---|---|
| **auto** | allow-listed deterministic command | link PR to item, record observed gate, advance stage, mark done on merge, create item for an orphan PR, derive hub job outcome, re-run a failed workflow once (flaky policy), merge develop into a stale PR branch, restart a housekeeping task | the conductor, logged |
| **claude** | judgment needed | write spec or plan, review a PR, diagnose a failed gate from its reason file, review the batch of hub jobs older than 24 h, prepare a decision round, run a read-only live check, triage a direction | the dispatcher (2.5) |
| **you** | only nachi can | decision round, prototype approval, a live check that needs his hands, direction input | the desk |
| **wait** | nothing to do yet | usage limit until reset, CI running (with ETA from history), hub unreachable, cloud thread unseen | shown with the reason and the time it will be re-checked |

### 2.5 Back channel: requests and dispatcher

- A request is one JSON file under `%LOCALAPPDATA%\Unravis\factory\requests\` (outside the repo): `{id, actionKey, kind, title, promptRef, context, createdAt, status, result}`. Status words everywhere: Waiting for usage, Queued, Working, Needs you, Done, Failed.
- Prompts come from templates (`tools/factory/actions/<kind>.md`) filled by the planner from facts; nobody types them. Free text exists only in direction. Untrusted content (PR titles, hub output, logs) is inserted as quoted data.
- The dispatcher takes the oldest eligible request when: usage is under the guard (decision Q5), fewer than N jobs are running (default 3, one per item), the transport is reachable. It never starts a job above its token or minute cap; a job ends in `result.json` `{status: done|needs|failed, attests[], artifacts[]}`, never in a question it waits on. `needs` becomes a desk item.
- Transport (decision Q2). Options, with what is known:

| Option | Fit | Known | Unknown |
|---|---|---|---|
| A. Hub Claude lanes (`hub-delegate`) | read-only reasoning on a bundle of evidence: spec, plan, review, diagnosis; already used and measured (`sweep` sees them) | no tools on the PC, cannot run live checks or a browser; the bundle must hold everything | whether hub Claude quota is separate from nachi's own |
| B. Headless `claude -p` on the PC | jobs that need local tools: live read-only checks, prototype work | per vendor docs it cannot ask questions and bills from a separate monthly Agent SDK credit from 15 Jun 2026 on subscription plans (not verified for this account) | actual price per job on this account |
| C. A standing interactive session that watches the folder | none | polling would be a recurring AI call, rejected | |

  Recommendation: A for reasoning jobs, B for jobs that need the PC, with a per-job and a monthly cap; never C.
- Implementation stays on `delegate` and `hub-delegate` in isolated worktrees, one writer per file set, as the project rule requires; the dispatcher launches them as packets, Claude verifies, the ledger records.

### 2.6 Autonomy ladder (decision Q3 sets the ceiling)

| Level | The conductor may | Proof needed before it is on |
|---|---|---|
| L0 | observe and plan, write nothing | exists as dry-run |
| L1 | record observed gates, advance stages, link, create items, derive hub outcomes | one week of shadow mode with 0 false advances |
| L2 | act in a worktree: rebase, rerun a check once, queue Claude requests | L1 plus dispatcher tests |
| L3 | merge a PR into develop when every gate is satisfied at head, no blocker, no `hold` label | L2 plus 10 consecutive correct merge plans in shadow mode, Opus review of the merge guard |
| L4 | start the next item from "Planned now" when capacity and usage allow | L3 plus the backlog priority rule frozen |
| L5 | cut an rc (`Promote-Develop`, `Release.ps1 -Yes`) on a schedule or threshold | a clean week at L4; existing blanket approval covers rc, not the schedule |

Releases to users stay where the existing rules put them. Nothing in this spec weakens a permission, a security boundary or a quality gate.

### 2.7 Closing the holes found in the audit

| Hole | Fix |
|---|---|
| CI has no `auto-start`; routing fails from 8 Dec for PRs that skip local pre-push | fast gate runs `auto-start` in memory (no commit) before `check-routing`; until then `routing.json` date moves (coordinator informed 7 Dec) |
| Hub job to PR link missing | `Hub-Job: <id>` trailer added by the `hub-delegate` result script and a commit-msg hook; sweep matches trailers and the existing "hub job N" text; outcome derived: patch lines present in the merge diff = accepted (unchanged = first pass, edited = reworked), PR closed unmerged = rejected, no merge in 7 days and branch gone = abandoned; each with `basis: derived` vs `claude-verified` |
| Hub jobs without a PR (reviews, analysis) | one batched `claude` action per day for jobs older than 24 h, not one call per job |
| Cloud threads unseen | any awake Claude session that calls `list_threads` also writes `thread-census.json`; the board shows "cloud threads seen <time ago>" and nothing guessed; no scheduled AI call |
| Watchdog escalation needs a reader | the planner reads `escalation.json`; open episodes become `claude` or `you` actions |
| Items with no links | `auto-start` and the conductor link by branch name and PR head; unlinked items are shown as a health finding |
| State churn | derived facts are never committed; target at most one conductor commit per hour, batched |
| Learning | failure class (regex over `gate-result.json` reason: flaky, stale branch, windows lock, assertion, lint, timeout, other) stored on each fail; weekly deterministic report; a class seen 3 times in 14 days raises one `claude` action "propose a check", landing as a normal PR |
| Router | `tools/factory/route.mjs` reads the model policy table and the ledger report and proposes lane, model and effort per task type: cheapest tier with first-pass acceptance at or above 70% over at least 5 rows, else the policy default, escalate on the second failure; Claude may override and the override is logged |

## 3. Measurable acceptance criteria

"Today" is from GAP-ANALYSIS section 2. A target counts only when verified the way the last column says.

| ID | Measure | Today | Target | Verified by |
|---|---|---|---|---|
| **Autonomy** | | | | |
| A1 | Items with all required gates observed and stage not advanced after one pass | 7 | 0 | `evidence.mjs` rule, run by the board and CI check |
| A2 | Merged PR to item `done` within one pass | 0 of 13 | 100% | same, on the last 30 merged PRs |
| A3 | `ci-green` recorded with no human step | 0 | 100% of merged items | derived gate present at merge |
| A4 | Merged product-code PRs that have an item | 17% of all merged PRs (13 of 78), product-only not measured | 100% | `evidence.mjs` after a product-path filter is added |
| A5 | Hub jobs older than 24 h with no outcome | 17 | 0 | sweep status |
| A6 | Routine asks to nachi (any desk item or message outside the four allowed kinds, or a Tell-the-factory entry he marks "Nudge") per week | unobservable | at most 10% of the first measured week | touch log (section 4) |
| A7 | Judgment actions with a ready prompt that waited for a human to launch them | all | 0 above L2 | request log |
| **Reliability** | | | | |
| R1 | Failed gates that name the failing step and reason | 0 of 12 | 100% | `validate` |
| R2 | Evidence refs that resolve to a file or URL | 14 of 56 | 100% | `validate` |
| R3 | Attestations counted for a `rev` whose covered paths changed | unknown | 0 | planner fixture + live count |
| R4 | Conductor pass completed in the last 20 minutes | not measured | at least 99% of the time over 14 days | watchdog check of `conductor.json` |
| R5 | False advances (advanced, later invalidated by a derivation error) | n/a | 0 in shadow week, 0 after | shadow report |
| R6 | Dispatcher starts a job above the usage guard or above N parallel | n/a | 0 | tests and log |
| **Usability** | | | | |
| U1 | First-time reviewer completes the 8 journeys from the screen alone | v2: n/a | 8 of 8 with no blocker | Goldfish review file |
| U2 | Clicks from home to the action for any desk item | n/a | at most 2 | e2e test that starts at home |
| U3 | Built screen vs approved prototype | n/a | zero differences | build-fidelity attestation |
| U4 | Every number on screen carries source and age; unknown shows as unknown | n/a | 100% | unit test over the render data |
| **Efficiency** | | | | |
| E1 | Scheduled recurring AI calls | 0 | 0 | scan of scheduled tasks and triggers |
| E2 | Every Claude job traceable to an action id with tokens in the ledger | no | 100% | ledger validate |
| E3 | Conductor pass footprint | watchdog: 3 to 8 s idle, 65 MB | at most 60 s idle, 100 MB, network only to GitHub (rate-capped) and the hub | log |
| E4 | Tokens and minutes per merged outcome, by lane | unobservable | measured; no target until 20 outcomes exist | ledger report |
| **Speed** (owned by "Cut all test and review gates to 15 min"; measured here) | | | | |
| S1 | PR fast gate p90 | 400 s | at most 300 s | `gate-times.mjs` |
| S2 | Full CI p90 | 929 s | at most 900 s | same |
| S3 | Local scoped dev run | 8 to 10 min with Go steps | at most 300 s for an impact-scoped run | per-step timing in `gate-result.json` |
| S4 | Promote to verified release | 38 to 56 min | tracked, owned by that thread | `RELEASE-TRAIN.md` |
| **Coverage** | | | | |
| T1 | Every new tool has an offline test in pre-push and the fast gate | yes for existing tools | yes | CI |
| T2 | Planner fixture matrix: one case per action kind and per degraded scenario in section 6.4 | n/a | complete | test list |
| T3 | Shadow week: planned actions vs what actually happened | n/a | no missed obvious move, 0 false advance | report |
| T4 | One real rehearsal on a merged PR, then one on an open PR | n/a | pass | evidence files |

## 4. Instruments for what is unobservable today

| Unobservable | Instrument | Where |
|---|---|---|
| Routine touches | desk log: every desk item opened or answered, every Tell-the-factory entry with a chip (Direction, Feedback, Nudge), time to attention | `%LOCALAPPDATA%\Unravis\factory\touches.jsonl`, shown on Proof |
| First-prototype acceptance, feedback rounds | prototype approvals and rejections as attestations with the round number | `state.json` |
| Claude verify minutes and tokens | the verifying job's `result.json` tokens and elapsed copied to the ledger row | ledger |
| Idea to merge | stage timestamps derived from first observation of each gate | `state.json` history |
| Hub cost | tokens times a dated price table, labelled estimate | ledger `costBasis` |
| Cloud thread stalls | thread census age | board |

## 5. Verification strategy

1. **Replay tests.** Record real facts (git, gh, hub JSON, logs) as fixtures; the planner is a pure function, so golden-file tests cover every action kind and every degraded state. Included in pre-push and the fast gate.
2. **Shadow mode.** Conductor plans and logs for 7 days without acting; a report compares plans with what happened (T3). L1 turns on only at zero false advances.
3. **Kill switch and dry-run default**, as the watchdog already does.
4. **Real rehearsals** (T4): the first live run is on an already merged PR whose result is known.
5. **Existing gates unchanged.** No test, review or fidelity check is removed or relaxed. Speed work is owned by the CI-speed thread; this spec only adds measurement.
6. **UI.** Prototype pipeline, then build-fidelity gate, reachability test and every-button-clicked gate from `PIPELINE.md`; UI parity (CLI and MCP twin) below.
7. **Review.** Opus review only for the merge guard (L3), the dispatcher's launch path and the evidence-ref resolver; everything else Sonnet.

## 6. Operator experience: the control centre

Prototype: `docs/prototypes/factory-board/factory-board-prototype.html`. Journeys and states below are what the prototype must show and a first-time user must complete.

### 6.1 Zones (clear bifurcation, never mixed)

| Zone | Who holds it | Content |
|---|---|---|
| Top strip | the 5-second answer | one-sentence verdict derived from data, four vitals: Needs you, Moving, Stuck or unhealthy, Efficiency |
| **Your desk** | nachi | decision rounds, prototype approvals, live checks needing hands, Tell the factory. Empty most days and says so |
| **Factory floor** | the factory | stages with counts, Running now, Handled for you (last 24 h of automatic moves) |
| **Proof** | on demand | scorecard of section 3 against target, with source and age |

### 6.2 Progressive disclosure

Home shows at most 7 rows per zone. A row opens the **item story** (stage, gates with evidence links, PR and checks, jobs, failure reason, next action and when, buttons). Detail tabs: Work items, Delegated jobs, Evidence, Health (watchdog, hub, sources and their blind spots), Cost and usage, Activity log (every Run and request).

### 6.3 Buttons

Run (outlined): allow-listed auto action, runs now, result and command shown, logged. Ask Claude (filled): shows the exact request first, then queues. Answer: opens the reusable decision round page (`tools/decisions`), not a new form. Approve: writes the `owner-approved` attestation with the build `rev`. Tell the factory: free text with a chip. Every action has a CLI twin (`node tools/factory/factory.mjs board|actions|ask|answer`) and a read-only MCP tool `factory_board` that returns the same snapshot; both because of the UI-parity rule.

### 6.4 States that must be designed and tested

Healthy and idle; needs you; gate failed with reason; usage limit (jobs wait, reset time shown); hub unreachable; a source unreadable (shows unknown, never zero); watchdog or conductor stale; cloud blind spot; request needs your answer; first run (empty); degraded with several at once (one verdict, ordered by what needs him first).

### 6.5 Journeys (Goldfish tasks)

1 Is it OK and how do I know. 2 Does anything need me; answer it. 3 Item X has not moved, why. 4 A check failed, find the reason and ask Claude. 5 Tell the factory something new. 6 Is it efficient and meeting 5 and 15 minutes. 7 It says degraded: what, and what can I do. 8 What did a delegated job do and was it accepted.

## 7. What is removed or simplified

| Removed | Because |
|---|---|
| Hand-run `advance`, `sync --ci`, `ledger-hub --outcome` for deterministic cases | derived |
| Label evidence refs | resolvable artifacts |
| Typed prompts for routine Claude work | templates filled from facts |
| Six places where nachi looks for "what is waiting" | one desk |
| The second, conflicting model rule in `docs/pipeline/README.md` | one policy, enforced by the router |

Non-goals: a new server, a database, a message bus, an AI watching AI on a timer, cloud-side control of the PC, automatic changes to branch protection, any weakening of a gate to reach a speed target.

## 8. Decisions for nachi (via the decision wizard, 5 questions)

Q1 Live checks: may Claude run read-only live verification itself and tick backlog items with evidence. Q2 Transport for Ask Claude. Q3 Autonomy ceiling (L-level). Q4 When the board interrupts him. Q5 Usage reserve. Defaults used if unanswered: Q1 read-only only, Q2 A then B, Q3 L2, Q4 decisions and health only, Q5 keep 10% of the five-hour window free. Defaults never raise autonomy beyond what exists today.

## 9. Risks

| Risk | Handling |
|---|---|
| A derivation bug advances or merges wrongly | shadow week, enforced `rev`, L3 only after 10 correct merge plans, Opus review of the merge guard, PAUSE file |
| Prompt injection through PR text or hub output reaching a Claude job | untrusted text inserted as quoted data; jobs run with an allow-listed toolset; no secrets in bundles; hub banned lanes list respected |
| Usage burn by the factory itself | usage guard, per-job cap, no recurring AI call, router prefers the cheapest accepted tier |
| The board shows a comfortable lie | U4, unknown-not-zero rule, blind-spot panel, shadow-week comparison |
| Scope: "endless factory project" | every packet in ROADMAP ends at a measurable criterion; cut items return to the gap list |
