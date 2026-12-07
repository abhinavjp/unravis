# The finished factory: specification (revision 3, 2026-12-08)

Status: draft for review, revised after the independent evaluator ([reviews/evaluator-r1.md](reviews/evaluator-r1.md): 4 blockers, 16 majors; all addressed below, see section 10). Stops at the approval boundary: nothing here is built until the review and the prototype approval are recorded. Facts about today: [GAP-ANALYSIS.md](GAP-ANALYSIS.md). Order and dependencies: [ROADMAP.md](ROADMAP.md). The screen: `docs/prototypes/factory-board/`.

## 1. What the finished factory is

nachi gives direction, priorities, feedback and genuine decisions. The factory does everything else and tells him the truth about it on one screen.

1. **Observe, do not ask.** A fact that git, GitHub, the hub or a log already holds is read, never typed.
2. **Deterministic spine, adaptive judgment.** One plain-code loop plans everything. Claude is called only for an action that needs judgment, once, with its inputs ready and its budget set. Nothing calls Claude on a timer.
3. **Two kinds of gate.** *Observed* gates are derived from facts. *Attested* gates are written only by the dispatcher from a result bound to the request that produced it. Nobody, and no file inside a pull request, can type a gate (hand records need `--manual` and are shown as such).
4. **One inbox.** Everything that waits on nachi is one typed action list. Nothing else may reach him.
5. **Honest blind spots.** What cannot be seen says "unknown, since <time>".
6. **Reuse before new.** The conductor is the existing 10-minute scheduled task grown by one step. No new service, database or daemon.
7. **Smallest release first.** Release 1 only sees the truth and moves stages. Acting, dispatching and merging come after one week of measured shadow data (ROADMAP).

## 2. Architecture: the conductor

```
OBSERVE ──> DERIVE ──> PLAN ──> ACT ──> RECORD
 git, gh,   per item:   typed    auto: run it      statuses, ledger, evidence,
 hub, logs, facts,      action   claude: queue a   board snapshot, activity log
 sessions,  stage,      list     request (guarded)
 usage      gates                you: put on desk
                                 wait: say why and until when
```

Runs inside the existing scheduled task (every 10 minutes) after the watchdog and the sweep. Level-triggered: each pass recomputes the picture, so a missed pass loses nothing. Dry-run is the default; the task passes `--act`. A `PAUSE` file stops all acting at once. A pass caches expensive derivations by head SHA (the completeness check over a diff is cached per SHA) and pages every list it reads (hub jobs, PRs).

### 2.1 Where each kind of state lives (one rule per kind, one writer)

| Kind | Examples | Home | Writer |
|---|---|---|---|
| **Per-PR facts and attestations** | prepush result, completeness, CI conclusion, review attestation, merge-guard decision | **GitHub commit statuses** `factory/<gate>` on the head SHA: state, a reason of at most 140 characters, `target_url` to the evidence file or check-run | observed gates: the conductor; attested gates: the dispatcher. Never a builder |
| **Intent and pre-PR attestations** | links (branch, PR, thread, backlog ids), handoff, blockers, spec/plan/prototype/decision attestations, owner approval | `.forge/<item>/state.json` (existing schema), committed with the item's own branch like any other work | `factory` CLI under the existing lock; the conductor never commits to develop and never to a branch a builder is working on |
| **Local observation cache** | merged-PR coverage, first-seen times, requests, touch log, `conductor.json` | `%LOCALAPPDATA%\Unravis\factory\` (not in git) | the conductor |

Why statuses for per-PR gates: a new push produces a new SHA with no status, so rev-binding is automatic and needs no custom path rule; no bookkeeping commits reach PR branches or protected develop; cloud threads can read them with `gh`. When the only change since an attestation is under `docs/` or `.forge/`, the conductor carries the status forward to the new SHA (`carried-from` in the description); any other change requires a new attestation.

Consequences, all required work (ROADMAP W3): `validateStage` accepts a passed stage that records `closedBy: {pr, mergeSha}` instead of copied gates; the reader takes state files from origin/develop **and** open PR heads, so items on unmerged branches are visible; orphan merged PRs are counted in the local cache and are not committed.

### 2.2 Gate derivation (the table the code implements)

| Stage | Gate | Kind | Derived from |
|---|---|---|---|
| discover | goal-recorded | attested | the discovery job's `result.json`; light work starts at implement and records discover, spec and plan as `skipped` with a reason |
| prototype | goldfish-review | attested | dispatcher result of the reviewer job (reviewer model recorded from transport metadata, not read from a file in the branch) |
| prototype | fidelity-gate | observed | `docs/prototypes/fidelity/<slug>.attest.json` with zero differences at head, produced by the existing gate script run by the conductor |
| prototype | owner-approved | attested | nachi's Approve on the desk, with the build SHA |
| clarify | decisions-recorded | observed | `R<n>.answers.json` valid for the latest revision with no unanswered or not-sure question |
| spec, plan | spec-complete, plan-complete | attested + observed lint | job result bound to its request, plus a deterministic lint (acceptance criteria present, every task has a verify line) |
| implement | packets-verified | observed | completeness checker at head (cached per SHA) |
| implement | prepush | observed | structured `gate-result.json` (2.3) at head; **passes only when every step is `ok`**; a skipped or ended-early run is `uncertain`. For a PR with no local result (a cloud thread), the required check-runs on head stand in |
| review | merge-sentinel | attested | dispatcher result of a review job on head, plus required check-runs |
| merge | ci-green | observed | check-runs of `routing.json` `requiredChecks` on the **PR head** (so a squash merge works); merged state |
| done | | derived | merged and ci-green |

**Done on merge.** A merged PR becomes `done` even if a gate was never satisfied (6 of 13 merged items today have a failed or missing prepush): the closing record lists which gates were unmet, and the board shows "merged with unmet gates" as a health finding. Merging is a fact; gating happened (or failed to happen) before it.

### 2.3 Evidence that explains itself

- `tools/ci/prepush.sh` writes one `gate-result.json` per run: ordered steps `{id, status, secs, logFile}`, the failing step, its last 40 lines, head and base, and the failure class (flaky, stale branch, Windows lock, assertion, lint, timeout, other, by deterministic match). Its path is the evidence of the status; the state keeps the failing step id and three lines. Per-step seconds are the instrument for the 5 and 15 minute targets.
- CI evidence is the check-run URL and conclusion per required check.
- Evidence references must resolve to a file or URL. Existing label references (`prepush:80b5a90`, 42 of 54) are grandfathered by date: the rule applies to gate records written after the cutover, so no committed state file breaks.

### 2.4 Actions: the only vocabulary between the factory and the board

An action is `{id, key, kind, item, why, since, command|requestTemplate, guard, evidence}`. The key identifies the action for idempotency: for diagnosis it is `item + gate + failure class`, not the head SHA, so a failing gate cannot create a new request on every push. Per item and day, at most 2 Claude actions per gate class. The planner is a pure function of (facts, state, ledger, requests, usage); board, CLI and dispatcher read its output.

| Kind | Meaning | Examples | Runs |
|---|---|---|---|
| **auto** | allow-listed deterministic command, executed by the conductor's executor (allow-list, per-action log, PAUSE) | link a PR to an item, record observed gates, advance stage, close on merge, derive hub job outcome, re-run a failed workflow once (flaky policy), merge develop into a stale PR branch, restart a housekeeping task | the conductor |
| **claude: judge** | reasoning on evidence | write spec or plan, review a PR, diagnose a failed gate from its reason file, prepare a decision round, triage a direction, review hub jobs older than 24 h (only when 5 or more wait) | dispatcher, transport A or D |
| **claude: implement** | build a packet | packet spec from the plan in, PR out | dispatcher, transport B only (section 2.5) |
| **claude: check** | a live read-only check | run it, attach the output, tick the backlog item with evidence | dispatcher, transport B |
| **you** | only nachi can | decision round, prototype approval, a live check that needs his hands, direction input | the desk |
| **wait** | nothing to do yet | usage limit until reset, CI running (ETA from history), hub unreachable, cloud thread unseen | shown with reason and re-check time |

### 2.5 Back channel, dispatcher and the implementation actor

- Requests are JSON files under `%LOCALAPPDATA%\Unravis\factory\requests\`: `{id, actionKey, kind, title, promptRef, context, createdAt, status, result}`. Status words everywhere: Waiting for usage, Queued, Working, Needs you, Done, Failed. Loss of the folder loses only queue state; the planner re-derives every action on the next pass.
- Prompts come from templates (`tools/factory/actions/<kind>.md`) filled from facts. Free text exists only in direction.
- **Implementation.** `delegate` and `hub-delegate` are skills that a Claude session runs, so a plain-code loop cannot call them. An `implement` action therefore starts a headless Claude session on nachi's PC (transport B). That session, in a fresh worktree on `claude/<item>-<packet>`, picks the lane by policy, delegates, reads the whole diff, runs prepush, pushes, opens the pull request under the project PR rules, and returns `result.json {pr, rev}`. A separate, fresh review job attests. **If transport B is not funded (Q2), autonomy ends at planning and implementation stays in threads**; the spec says so rather than hide it.
- **Dispatcher.** Takes the oldest eligible request when: the usage proxy is under the guard (Q5), fewer than N jobs run (default 3, one per item, per-file-set worktree lock reused), the transport is reachable, caps are not exceeded. A job ends in `result.json` `{status: done|needs|failed, attests[], artifacts[]}`; it never waits on a question; `needs` becomes a desk item.
- **Injection and trust rules for every job that reads untrusted text** (PR titles, hub output, logs): result must match a JSON schema; an attestation is accepted only for the gate named in that request, for the rev in that request; judging jobs get no write tools, no network and no secrets in their bundle; untrusted text is inserted as quoted data. Transport B implementation jobs get write tools in their own worktree only and never merge.
- **Transports** (Q2 is a funding choice):

| Option | Fit | Known | Unknown |
|---|---|---|---|
| A. Hub Claude lanes | judging jobs on a bundle | already used and measured; no PC tools | whether the hub's Claude quota is separate from nachi's own |
| B. Headless Claude on the PC | implementation, live checks | needs local tools and skills; per vendor docs it cannot ask questions and bills from a separate monthly Agent SDK credit on subscription plans from 15 Jun 2026 (not verified for this account) | actual cost on this account |
| D. GitHub workflow on pull request events (claude-code-action) | judging, runs when the PC is off, sees cloud-thread PRs | official action exists; billed to an API key and Actions minutes | cost, key custody |
| C. Standing session that watches a folder | none | polling is a recurring AI call | rejected |

  Recommendation: A for judging now, B for implementation and live checks, D as a later option once its cost is known. Never C.

### 2.6 Autonomy ladder

| Level | The conductor may | Proof needed | Release |
|---|---|---|---|
| L0 | observe and plan | exists as dry-run | 1 |
| L1 | record observed gates, advance, link, close on merge, derive hub outcomes | one week of shadow mode, 0 false advances | 1 |
| L2 | act in a worktree, queue Claude requests, run implement and check jobs | L1 plus dispatcher tests | 2 |
| L3 | merge a PR into develop through the PR merge API when every gate status is satisfied at head | 10 correct merge plans in shadow mode; Opus review of the guard | 3 |
| L4, L5 | pull the next item; cut rc on a schedule | future, separate approvals | none |

**L3 merge guard (exclusions are part of the spec).** Never merge: a PR touching `tools/factory/**`, `.github/**`, `tools/ci/**`, `routing.json`, `docs/prototypes/fidelity/**`, `tools/prototypes/**` (the judges themselves); a PR touching the risky list of `docs/ci/MODEL-EFFORT-POLICY.md` (auth, deletion, installers, per-minute collectors) unless an Opus review attestation exists at head; a PR whose author is not the owner or the factory (dependabot, forks); a PR with a `hold` label or an open blocker; any PR where a gate status at head is not `success`. Only the merge API, never a push to a protected branch (develop requires `fast-build` but not approvals and does not enforce on admins, so the credentials the conductor uses are part of the review). Releases to users stay where the existing rules put them. Nothing here weakens a permission, a security boundary or a quality gate.

### 2.7 Closing the holes found in the audit

| Hole | Fix |
|---|---|
| Routing fails from 8 Dec for PRs with no item | Done outside this spec (coordinator told 7 Dec 16:47 UTC: bump `enforceFrom` or add `no-factory:` lines). Design decision: once the conductor creates items for work it sees, the CI routing check becomes a warning and then is removed; a CI-side auto-start would make the check unable to fail, so it is not added |
| Gate `rev` never compared; `--skip-tests` recorded as pass | statuses keyed by SHA; prepush passes only when every step is `ok` (2.2) |
| Hub job to PR link missing | `Hub-Job: <id>` trailer written by the `hub-delegate` result step, with the script **moved into the repo** so cloud threads and CI see it; a commit-msg check (also in CI) accepts the trailer or the old "hub job N" text. Outcome derived: patch lines present in the merge diff = accepted (unchanged = first pass, edited = reworked), PR closed unmerged = rejected, no merge within 7 days and branch gone = abandoned, each with `basis: derived`; the sweep pages past 60 jobs |
| Hub jobs without a PR | one batched judge action when 5 or more are older than 24 h, not one call per job |
| Cloud threads unseen | a Claude session **on the PC** that calls `list_threads` also writes `thread-census.json` (cloud sessions cannot write to the PC); the board shows "cloud threads seen <time ago>" or "not seen". No scheduled AI call exists to look at threads |
| Watchdog escalation needs a reader | the planner reads `escalation.json`; open episodes become actions |
| Nobody watches the conductor | each pass sets a commit status `factory/conductor` on develop head; a scheduled GitHub workflow (no AI) fails when it is older than 2 hours, so a sleeping or logged-off PC is visible off the PC; the watchdog compares the installed copy's hash with the repo and flags drift |
| Advisory-red checks are invisible (UI audit red since 26 Nov, nightly e2e) | the observer reads the latest run of every non-required workflow and raises a health finding |
| Items on open PR branches invisible | the reader includes open PR heads (2.1) |
| Items with no links | linked by branch name and PR head; unlinked items are a health finding |
| Learning | the failure class is stored on every failed gate result; a deterministic weekly report ranks classes by lost minutes; a class seen 3 times in 14 days raises one judge action "propose a check", landing as a normal PR |
| Router | deferred until the ledger has at least 5 rows per task type (today 12 hand-made rows); until then the model policy table decides |

## 3. Measurable acceptance criteria

"Today" is from GAP-ANALYSIS section 2 (`evidence.json`, re-run 7 Dec). A target counts only when verified as stated.

| ID | Measure | Today | Target | Verified by |
|---|---|---|---|---|
| **Autonomy** | | | | |
| A1 | Items with all required gates observed true that stay unadvanced after one pass. Always read together with A2, because 0 is also reached by never observing a gate | 7 | 0 | `evidence.mjs` plus the planner log |
| A2 | Merged PR to `done` within one pass (with unmet gates listed, 2.2) | 0 of 13 | 100% | last 30 merged PRs |
| A3 | `ci-green` present without a human step | 0 | 100% of merged items | statuses |
| A4 | Prospective routing: merged product-code PRs whose item existed before the merge | 13 of 30 (43%), all 13 created before merge | 100% | `evidence.mjs` (product filter = `isProductFile`) |
| A5 | Hub jobs older than 24 h with no outcome, **and** the share of outcomes that are `claude-verified` rather than `derived` | 17; share 0 | 0 waiting; derived outcomes audited by a sample of 5 per week | sweep status plus sample report |
| A6 | Routine asks to nachi per week: desk items outside the four allowed kinds, plus chat nudges and routine approvals | unobservable | at most 10% of the baseline (method in section 4) | touch log plus the retrospective baseline |
| A7 | Judgment actions with a ready prompt that waited for a human to launch them | all | 0 at L2 and above | request log |
| **Reliability** | | | | |
| R1 | Failed gates that name the failing step and reason | 0 of 12 | 100% | `validate` |
| R2 | Evidence refs that resolve to a file or URL (new records) | 12 of 54 | 100% of records after cutover | `validate` |
| R3 | Attestations counted for a SHA other than head without a carry-forward note | unknown | 0 | planner fixtures and live count |
| R4 | Conductor liveness: seconds since the last `factory/conductor` status | not measured | baseline measured over 14 days first, then a target; the off-PC workflow alerts after 2 hours | workflow log |
| R5 | False advances (derivation error, not owner invalidation) | n/a | 0 in shadow week and after | shadow report |
| R6 | Dispatcher starts a job above the usage guard or above N parallel | n/a | 0 | tests and log |
| **Usability** | | | | |
| U1 | A first-time reviewer completes the 8 journeys from the screen alone | v2: n/a | 8 of 8, no blocker | Goldfish review file |
| U2 | Clicks from home to the action for any desk item | n/a | at most 2 | e2e test starting at home |
| U3 | Built screen vs approved prototype | n/a | zero differences | build-fidelity attestation |
| U4 | Every number carries source and age; unknown shows as unknown; the usage guard is labelled as a proxy | n/a | 100% | unit test over render data |
| **Efficiency** | | | | |
| E1 | Claude jobs per week not caused by an owner-visible event (a request he made, a decision, a failed gate, a PR) | n/a | 0 time-triggered jobs; per-key cooldown; at most 2 per item per day per gate class | request log |
| E2 | Every Claude job traceable to an action id with tokens in the ledger | no | 100% | ledger validate |
| E3 | One whole task run (watchdog, sweep, conductor) | watchdog 3 to 8 s idle, self-stop 150 s, task limit 5 min | at most 120 s idle and 100 MB, inside the 5 min limit, GitHub reads rate-capped | log |
| E4 | Tokens and minutes per merged outcome, by lane | unobservable | measured; no target until 20 outcomes | ledger report |
| **Speed** (measured here; improvement owned by "Cut all test and review gates to 15 min") | | | | |
| S1 | PR fast gate p90 | 400 s (BASELINE n=4); 432 s (GATE-SPEEDS n=100); 100-run figure is the baseline | at most 300 s | `gate-times.mjs` |
| S2 | Full CI p90 | 929 s | at most 900 s | same |
| S3 | Local impact-scoped dev run | 8 to 10 min for the full pre-push (no scoped run exists) | at most 300 s | per-step seconds in `gate-result.json`. The scoped run is that thread's deliverable; if it is not delivered by wave 3 a packet is added here (ROADMAP W15) |
| S4 | Promote to verified release | 38 to 56 min | tracked; target set by that thread | `RELEASE-TRAIN.md` |
| **Coverage** | | | | |
| T1 | Every new tool has an offline test in pre-push and the fast gate | yes | yes | CI |
| T2 | Planner fixture matrix: one case per action kind and per degraded state of 6.4 | n/a | complete | test list |
| T3 | Shadow week: every plan compared with what happened | n/a | no missed obvious move; a move is "obvious" if all its gate statuses are satisfied and a human later did it | report |
| T4 | One real rehearsal on a merged PR, then one on an open PR | n/a | pass | evidence files |
| T5 | No loss of coverage: matrix ratchet and diff-cover results do not regress; advisory-red workflows are shown, not hidden | ratchet exists | no regression | existing gates plus the health finding |

**On 90%.** Not measurable today and not reachable on every setting. It needs three things together: the touch instrument and a retrospective baseline (section 4), the implement actor funded (Q2), and an autonomy ceiling of at least L3 (Q3). At L1 and L2 the factory removes the bookkeeping, hub acceptance and failure triage, but merging stays manual. The spec claims 90% only against the measured baseline and only at L3.

## 4. Instruments for what is unobservable today

| Unobservable | Instrument | When |
|---|---|---|
| Routine touches, baseline | one-off retrospective: a Claude job classifies the last 14 days of nachi's project chat and thread messages into direction, feedback, decision, routine nudge, routine approval, with the rule list published; counts only, no storage of text | release 1, before anything is automated |
| Routine touches, forward | `touches.jsonl`: every desk item opened or answered and every Tell-the-factory entry with a chip (Direction, Feedback, Nudge); CLI first, board later | release 1 |
| First-prototype acceptance, feedback rounds | prototype approvals and rejections as attestations with the round number | release 1 |
| Claude verify minutes and tokens | the verifying job's result copied to the ledger row | release 2 |
| Idea to merge | item creation commit time to PR merge time, both from git and GitHub | release 1 |
| Hub cost | tokens times a dated price table, labelled estimate | release 2 |
| Cloud thread stalls | thread census age | release 1 |

## 5. Verification strategy

1. **Replay tests.** Real facts (git, gh, hub JSON, logs) recorded as fixtures; the planner is pure, so golden tests cover every action kind and degraded state. In pre-push and the fast gate.
2. **Shadow mode.** The conductor plans and logs for 7 days without acting; report compares plans with what happened (T3). L1 turns on only at 0 false advances.
3. **Kill switch and dry-run default**, as the watchdog already does.
4. **Real rehearsals** (T4) on a merged PR first.
5. **Existing gates unchanged.** No test, review or fidelity check is removed or relaxed. Speed work is owned by the CI-speed thread.
6. **UI.** Prototype pipeline, then build-fidelity gate, reachability test and every-button gate from `PIPELINE.md`; CLI and MCP twin because of the parity rule.
7. **Review.** Opus review only for the L3 merge guard, the dispatcher launch path and the status writer; Sonnet elsewhere.

## 6. Operator experience: the control centre

Prototype (iteration 2): `docs/prototypes/factory-board/factory-board-prototype.html`; keep, merge, remove table: `docs/prototypes/factory-board/ITERATION-2.md`.

### 6.1 Layout (revision 3; replaces the three zones under a big verdict)

A slim top bar with persistent navigation (Overview, Work, Decisions, Jobs, Evidence, Health, Efficiency, Activity; counts on each), then pages. The **Overview** answers six questions without scrolling at 1440x900 and uses the full width (at most 12% empty margin at 1920):

| Cell or column | Answers | Content |
|---|---|---|
| Needs you | what needs me and why | desk count and the first reason in words |
| Doing now | what is it doing, what next | running CI, hub jobs, sessions; next planned step |
| Delivered | what was delivered, is it verified | merged items; "verified n of m" where verified means every required gate passed, evidence resolves, gate revision equals head |
| Blocked | why, what recovery is underway | top blocker and its recovery state (watchdog, conductor, waiting for you, none exists) |
| Getting better | faster, cheaper, more autonomous | three indicators; "no trend yet" until 3 daily snapshots exist |
| **Your desk** (column) | only you | decision rounds, approvals, live tests, Claude questions; never collapsed |
| **Work board** (column) | all items | every item visible, groups expanded, one honest line each, filter chips; click opens a split-view detail pane |
| **Proof and health** (column) | on demand | speed against targets, truth of done, conductor and thread health |

### 6.2 Progressive disclosure

Nothing that needs a decision or shows a failure is behind a tab or a collapsed group. A row opens a detail pane beside the list (context stays): stage, gates with revision awareness, PR and checks, linked prototype revision and review evidence, linked decision rounds, linked jobs, requests, failure reason, next action. Pages: Work (full table, filters), Decisions (rounds and answers), Jobs, Evidence (gates, failures, screens coverage), Health (sources, threads, recovery log, conductor plan), Efficiency (speed, cost, touches, learning), Activity.

### 6.3 Buttons

Run (outlined): allow-listed auto action, runs now, result and command shown, logged. Ask Claude (filled): shows the exact request first, then queues. Answer: opens the reusable decision round page (`tools/decisions`). Approve: writes the `owner-approved` attestation with the build SHA. Tell the factory: free text with a chip. CLI twin (`node tools/factory/factory.mjs board|actions|ask|answer|attest`, one command module each) and a read-only MCP tool `factory_board` returning the same snapshot, because of the UI-parity rule.

### 6.4 States that must be designed and tested

Healthy and idle; loading; disconnected (data stale, actions disabled, age shown); recovery underway; conductor on; decision pending; needs you; gate failed with reason; usage limit; hub unreachable; a source unreadable (unknown, never zero); conductor or watchdog stale; cloud blind spot; request needs your answer; first run; merged with unmet gates; advisory workflow red; several at once (one verdict, ordered by what needs him first).

### 6.5 Journeys (Goldfish tasks)

1 Is it OK and how do I know. 2 Does anything need me; answer it. 3 Item X has not moved, why. 4 A check failed, find the reason and ask Claude. 5 Tell the factory something new. 6 Is it efficient and meeting 5 and 15 minutes. 7 It says degraded: what, and what can I do. 8 What did a delegated job do and was it accepted. 9 Approve the prototype: open the exact revision and its review evidence, approve, see every counter change. 10 Find where an earlier decision is recorded and answer a pending round. 11 Which work item does this delegated job belong to. 12 The factory stopped or a thread went silent: what is happening, who restarts it, what do I do. Experienced and clumsy-user passes (keyboard only, double clicks, reload mid-approval, bad URL) run on top of the newbie journeys.

## 6A. Capabilities added in revision 3 (from nachi's review of 7 Dec 18:48 UTC)

Each row says what exists today, what is new infrastructure, the acceptance criterion and how the running product is checked against the approved prototype. Prototype state means the behaviour is demonstrated in `factory-board-prototype.html` (revision named on its approval page); production state is not built until approval.

| ID | Capability | Today | New infrastructure | Observable acceptance criterion | Verified by |
|---|---|---|---|---|---|
| V1 | Truthful per-item status: `verified` only when every required gate passed, every evidence ref resolves and every gate revision equals head; otherwise `merged-unverified` listing unmet gates, `failing`, `stale` | gate records exist, revisions are stored but never compared | planner `deriveTruth` (part of W3), statuses per SHA (W1) | No merged item with an unmet or failed gate renders "passed", "done" or "verified"; 0 violations over the planner fixtures and the live board | unit test over render data; every-button test; build-fidelity gate |
| V2 | Approval page with the exact revision: path, commit, SHA-256 of the built file, review evidence (evaluator, first-time-user reviews, fidelity, screenshots), what approval unblocks | prototype pipeline and attest tool exist; no page links them | `board approve` view reading the attestation inputs (W6) | An approval records the hash shown on screen; the hash recomputed from the file at the recorded commit matches | `verify-hash` style check in the build; test that approval writes `owner-approved` with that hash |
| V3 | One state store: approving, answering or cancelling changes the desk, the strip, the board, the activity log and the item's gates together | counters computed separately per widget | a single `commit(event)` path and derived render (W6) | After any action every counter that depends on it changes in the same render; 0 disagreeing counters in the consistency test | Playwright consistency test over strip, desk, board, log |
| V4 | Durable requests, approvals, recovery acknowledgements | in-memory in the prototype; request files designed (PLAN.md) | request store `%LOCALAPPDATA%\Unravis\factory\requests\` with schema, dispatcher (W7, W8) | A reload or restart keeps every request and its state; a request is never lost or run twice | dispatcher tests (idempotency key); restart test |
| V5 | Decision wizard inside the board: rounds listed with status and answers, deep link to the shared page, answers ingested, Claude questions as a round type | decision app exists (`tools/decisions`), board only links a static page | rounds reader for desk and Decisions page; ingest of `R*.answers.json` (W6); "Claude asks" request type (W8) | A pending round shows as one desk row; after its answer file appears it disappears from the desk and shows with its answers within one observe pass | fixture test with a recorded round; live check on R1 |
| V6 | Job to work-item traceability | `item` is null by construction; 0 of 29 jobs linked | `Hub-Job:` commit trailer and request-id link (W4) | New hub jobs carry a work item or are labelled `unlinked` with a reason; 100% of jobs from the dispatcher linked | CI trailer check; ledger validate |
| V7 | Evidence with diagnostics: failing step, class, last lines, seconds; evidence kind (log, screenshot, report, label only); revision-aware | 0 of 12 failed gates have a reason; refs are labels | `gate-result.json` (W1) | Every new failed gate has step, class and tail; every evidence ref resolves after the cutover date | `validate`; evidence report |
| V8 | Screenshot and state coverage of the operator screens, per viewport | none | build step that renders every route by state and viewport with Playwright, writes a coverage matrix and thumbnails (extends the fidelity gate) | Coverage matrix is generated by the build, lists covered and uncovered cells; the build fails if a required cell (routes x 1440 and 390 x normal, degraded, empty) is uncovered | `capture/checks.json`; CI step |
| V9 | Conductor visible: plan table (kind, level, what it would do), autonomy ladder with ceiling L3, shadow-week state | not built | W3 plan output feeds the page (W6) | The plan table equals the planner output for the same snapshot (no hand-typed rows) | golden test comparing page data with planner output |
| V10 | Thread and session health with recovery log | watchdog sees PC sessions only; counts, no names | watchdog writes a per-session record; census of cloud threads (W5) | Every session shows last activity and state (working, idle on purpose, silent, recovered); every recovery action appears in the log with outcome | watchdog log test; board data test |
| V11 | Efficiency and learning: speed, tokens, human touches, AI operations avoided, accept rate per lane, routing suggestions | speed and ledger counts exist; touches and avoided operations unobservable | `touches.jsonl` (W5), conductor action log (W3), daily snapshots (W5) | Each number shows source, age and sample size; a trend appears only with at least 3 daily snapshots; routing suggestions only for lanes with at least 5 ledger rows | unit test over render data; snapshot test |
| V12 | Honest usage: hub lane load labelled as a proxy, never as your quota, never used to say when a job runs | header chip and drawers claimed start times | guard still applies the Q5 reserve rule inside the dispatcher (W8); display shows load only | No screen text predicts execution time; every usage figure carries "not your quota" and the source | text assertion test in the board test suite |
| V13 | Accessible, space-efficient layout | not tested | none | No horizontal overflow at 1920, 1440, 1024, 390; contrast 4.5:1 text and 3:1 components; keyboard reaches every action; skip link; one landmark each | Playwright test with contrast script (exists in the prototype) |

Distinction for the reader: V1, V3, V9, V12, V13 need only the existing conductor/board work (W3, W6). V2, V5 and V8 need small new board code plus the existing tools. V4, V6, V7, V10, V11 need new infrastructure (store, trailers, gate results, snapshots) and are in the roadmap as W1, W4, W5, W7, W8.

**Verification of the running product against the approved prototype (U3 detail).** The approval page records the prototype file hash and commit. The build-fidelity gate compares routes, states and element roles of the built board with the prototype at 4 viewports; any difference is listed on the board's own Evidence page and blocks promote unless justified in the drift log. The first-time-user review and the every-button test run against the built board with the same tasks as the prototype review.

## 7. What is removed or simplified

Hand-run `advance`, `sync --ci`, `ledger-hub --outcome` for deterministic cases; label evidence refs; typed prompts for routine Claude work; six places to look for "what is waiting"; the routing check as a blocker once items are created from facts. Non-goals: a new server, database or bus; an AI watching AI on a timer; cloud-side control of the PC; changes to branch protection; weakening any gate to hit a speed target.

## 8. Decisions (decision wizard round R1, answered by nachi 2026-12-07 18:22 UTC; all five took the recommendation)

Recorded: Q1 read-only live checks by Claude, ticking with evidence (FAC-Q1 READ-ONLY). Q2 hub for judging plus headless on the PC for implementation and live checks, capped per job and per month (HUB-AND-PC). Q3 autonomy ceiling L3 (L4 and L5 stay later questions). Q4 interrupt only for decisions and an unhealthy factory, plus a daily summary (MINIMAL). Q5 keep 10% free, guard on the hub usage proxy (RESERVE-10). Evidence: `.forge/factory-complete/decisions/R1.answers.json`. The original question text follows for reference.


Q1 may Claude run read-only live checks and tick items with evidence. Q2 how Ask Claude and implementation are funded (A hub, B headless on the PC, D GitHub workflow). Q3 autonomy ceiling: L2 or L3 (90% needs L3), L4 later. Q4 when the board interrupts. Q5 usage reserve, applied to the hub's Claude usage as a proxy. Defaults if unanswered: Q1 read-only only, Q2 A for judging, implementation stays in threads, Q3 L2, Q4 decisions and health only, Q5 keep 10% free. No default raises autonomy beyond today.

## 9. Risks

| Risk | Handling |
|---|---|
| A derivation bug advances or merges wrongly | shadow week, SHA-keyed statuses, L3 only after 10 correct merge plans, Opus review of the guard, PAUSE file |
| Prompt injection into judging jobs | schema-checked results, attestation only for the named gate and rev, no write tools, no network, no secrets, quoted data |
| Usage burn by the factory | guard (a proxy: interactive burn is invisible to it), per-job caps, no timer-triggered AI, cooldown per key |
| The board shows a comfortable lie | U4, unknown-not-zero, blind-spot panel, shadow-week comparison, off-PC conductor watch |
| Scope creep | release 1 is W1 to W5 only; every packet ends at a measurable criterion |

## 10. Evaluator findings and where they went

B1 routing timing: 2.7 and ROADMAP (P0 removed, handled outside). B2 implementation actor: 2.4, 2.5. B3 attestation provenance and merge guard: 1.3, 2.2, 2.5, 2.6. B4 state home: 2.1, 2.3. M1 to M13: 2.2 (done on merge, skip-tests), 2.4 (cooldown), 2.5 (injection), 2.7 (conductor watch, census, advisory red), 3 (A1, A4, A5, A6, E1, R4, T5, S3), 4 (baseline), and the ROADMAP packets. Verified claims and corrected numbers are in GAP-ANALYSIS (merged-PR window bounded, product-only baseline 13 of 30, bookkeeping commits 27 to 29).
