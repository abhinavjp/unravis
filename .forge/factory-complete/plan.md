# Plan: finish the autonomous software factory

Work item `factory-complete`. Mode: detailed. Source basis: `context.md` (Goal), `decisions.md`, `spec.md` (44 requirements), docs/factory/vision/SPEC.md rev 4 and ROADMAP.md rev 3 (approved by nachi 8 Dec 07:55 UTC, prototype sha256 11be2f48006a07d9a99631ae9604d8326bda84ae7ff878641c3695a1180f3d1e). Reality check: docs/factory/vision/RECONCILIATION.md.

commit_granularity: task (each task is one pull request; phases group and report, they are not landing units)
history_style: separate

## 0. Words used in this plan
- Work item: one unit of work tracked in .forge/<item>/ with a state.json. Stage: where it is (discover, prototype, clarify, spec, plan, implement, review, merge). Gate: a named check that must be met with evidence before the item may move on (for example prepush, ci, review).
- Prepush: the repository script tools/ci/prepush.sh that runs the fast checks before a push. Watchdog: the 10-minute scheduled task that watches the PC sessions. Hub / hub sweep: the remote Runner Hub that runs delegated jobs, and the job that reads its outcomes. Ledger: the record of every delegated job with cost and outcome.
- Conductor: the new program (factory conduct) that observes facts, derives gates, plans actions and records the result. Dry run: it plans but changes nothing. Shadow week: seven days of dry-run passes compared with what really happened.
- Autonomy levels: L0 observe and plan only; L1 may set gate statuses and advance stages; L2 may start Claude jobs; L3 may merge pull requests that pass the guard. The ceiling is L3. PAUSE: a file that stops all acting at once.
- Packet / task: one build assignment (TSK-nn.m) with a write scope and an eval block. Eval block: the machine-checkable acceptance test inside the task file. Release R1, R2: the two delivery steps of the roadmap.
- Desk: the owner's inbox on the control centre (decisions and actions only he can do). Decision round: a short numbered question page with recommendations whose answers are recorded.


## 1. Outcome, scope, exclusions
Outcome: the factory moves work through its stages from observed facts, proves its own claims, recovers from interruption without duplicating or losing work, and shows one trustworthy control centre. Nothing above autonomy L3 exists; higher levels switch on only when their evidence files exist.
Out of scope: the CI-speed work (thread "Cut all test and review gates to 15 min", X1) and the terminal-window fix (thread "Stop terminal windows popping up", branch claude/hidden-consoles). They are dependencies, not work here. L4, L5, transport D (cloud), a Claude-driven router. Transport A (hub) is TSK-10.4; transport B (headless PC session, read-only checks) is TSK-10.6 and waits for the windowless launcher.

## 2. Phases (19) and tasks (82)
| Phase | Packet | Release | Risk | Tasks |
|---|---|---|---|---|
| 00 Plan tools and housekeeping | W0 | R1 | low | 00.1, 00.2, 00.3 |
| 01 W1 Structured gate results and per-PR statuses | W1 | R1 | medium | 01.1, 01.2, 01.3, 01.4 |
| 02 W2 Observer | W2 | R1 | medium | 02.1, 02.2, 02.3, 02.4, 02.5, 02.6 |
| 03 W3 Planner, reconcile and executor (shadow only) | W3 | R1 | high | 03.1, 03.2, 03.3, 03.4, 03.5, 03.6, 03.7, 03.8 |
| 04 W4 Hub outcomes and Hub-Job trailer | W4 | R1 | medium | 04.1, 04.2, 04.3, 04.4 |
| 05 W12 Decision rounds reader and answer ingest | W12 | R1 | low | 05.1, 05.2, 05.3 |
| 06 W5 Liveness, touches and snapshots | W5 | R1 | medium | 06.1, 06.2, 06.3, 06.4, 06.5, 06.6, 06.7, 06.8 |
| 07 W6 Read-only control centre from the approved prototype | W6 | R1 | medium | 07.1, 07.2, 07.3, 07.4, 07.5, 07.6, 07.7, 07.8 |
| 08 W6b Shadow week and autonomy switch | W6b | R1 | high | 08.1, 08.2, 08.3 |
| 09 W7 Attestation path | W7 | R2 | high | 09.1, 09.2, 09.3 |
| 10 W8 Request store and dispatcher | W8 | R2 | high | 10.1, 10.2, 10.3, 10.4, 10.5, 10.6 |
| 11 W9 Implement and check actors | W9 | R2 | high | 11.1, 11.2, 11.3 |
| 12 W10 Judge jobs and L2 switch-on | W10 | R2 | medium | 12.1, 12.2, 12.3 |
| 13 W11 L3 merge guard (built and tested, switched on only with evidence) | W11 | R3 | high | 13.1, 13.2, 13.3 |
| 14 Learning, routing, resource and usage management | X2 | R1-R2 | medium | 14.1, 14.2, 14.3, 14.4, 14.5, 14.6 |
| 15 W15 Impact-scoped local run (conditional) | W15 | R1 | medium | 15.1 |
| 16 Proof of the whole and documentation | X3 | R1-R3 | medium | 16.1, 16.2, 16.3 |
| 17 Verification speed, impact and regression evidence | X4 | R1-R2 | medium | 17.1, 17.2 |
| 18 Integration wiring | X5 | R1-R2 | high | 18.1, 18.2, 18.3, 18.4, 18.5 |

## 3. Dependency graph and waves
Waves are computed from the task edges (wave n starts when its dependencies' waves are accepted). A task marked * also waits on an external event.

| Wave | Tasks that can run in parallel |
|---|---|
| 1 | TSK-00.1, TSK-00.2, TSK-00.3, TSK-01.1, TSK-01.2, TSK-02.1, TSK-04.1, TSK-14.1 |
| 2 | TSK-01.3, TSK-02.2, TSK-02.3, TSK-02.4, TSK-02.5, TSK-04.2, TSK-06.8, TSK-10.1, TSK-14.4 |
| 3 | TSK-01.4, TSK-02.6, TSK-04.3, TSK-05.1, TSK-06.6, TSK-10.3, TSK-14.2, TSK-17.1, TSK-17.2 |
| 4 | TSK-03.1, TSK-03.2, TSK-05.2, TSK-05.3, TSK-15.1 |
| 5 | TSK-03.3 |
| 6 | TSK-03.4, TSK-03.8, TSK-04.4, TSK-14.3 |
| 7 | TSK-03.5, TSK-08.2 |
| 8 | TSK-03.6, TSK-03.7, TSK-06.1, TSK-06.4, TSK-06.5, TSK-08.1, TSK-09.1, TSK-14.5 |
| 9 | TSK-06.2, TSK-06.3*, TSK-06.7, TSK-09.2, TSK-09.3, TSK-13.1 |
| 10 | TSK-07.1, TSK-10.2, TSK-13.2, TSK-18.1 |
| 11 | TSK-07.2, TSK-10.4, TSK-13.3, TSK-18.2 |
| 12 | TSK-07.4, TSK-07.8, TSK-10.5, TSK-10.6*, TSK-12.1, TSK-12.2, TSK-14.6, TSK-18.3* |
| 13 | TSK-07.3, TSK-11.1, TSK-11.3, TSK-12.3 |
| 14 | TSK-07.5, TSK-07.6, TSK-08.3, TSK-11.2 |
| 15 | TSK-07.7, TSK-18.4 |
| 16 | TSK-18.5 |
| 17 | TSK-16.1 |
| 18 | TSK-16.2 |
| 19 | TSK-16.3 |

Executable frontier now (no dependencies, none externally blocked): TSK-00.1, TSK-00.2, TSK-00.3, TSK-01.1, TSK-01.2, TSK-02.1, TSK-04.1, TSK-14.1.
Longest chain: TSK-01.1 -> TSK-01.3 -> TSK-01.4 -> TSK-03.1 -> TSK-03.3 -> TSK-03.4 -> TSK-03.5 -> TSK-09.1 -> TSK-09.2 -> TSK-10.2 -> TSK-10.4 -> TSK-10.5 -> TSK-11.1 -> TSK-11.2 -> TSK-18.4 -> TSK-18.5 -> TSK-16.1 -> TSK-16.2 -> TSK-16.3.

```mermaid
graph LR
    TSK_01_1 --> TSK_01_3
    TSK_01_1 & TSK_01_3 --> TSK_01_4
    TSK_02_1 --> TSK_02_2
    TSK_02_1 --> TSK_02_3
    TSK_02_1 --> TSK_02_4
    TSK_02_1 --> TSK_02_5
    TSK_02_2 & TSK_02_3 & TSK_02_4 & TSK_02_5 --> TSK_02_6
    TSK_01_4 & TSK_02_6 & TSK_05_1 & TSK_17_1 --> TSK_03_1
    TSK_01_4 --> TSK_03_2
    TSK_03_1 & TSK_03_2 & TSK_02_6 --> TSK_03_3
    TSK_03_3 & TSK_01_2 --> TSK_03_4
    TSK_03_3 & TSK_03_4 & TSK_00_3 --> TSK_03_5
    TSK_03_5 --> TSK_03_6
    TSK_03_5 --> TSK_03_7
    TSK_03_3 & TSK_02_5 --> TSK_03_8
    TSK_04_1 --> TSK_04_2
    TSK_02_4 & TSK_00_3 & TSK_14_1 & TSK_04_2 --> TSK_04_3
    TSK_03_3 & TSK_04_3 --> TSK_04_4
    TSK_02_2 --> TSK_05_1
    TSK_05_1 & TSK_00_3 --> TSK_05_2
    TSK_05_1 --> TSK_05_3
    TSK_03_5 & TSK_01_2 & TSK_02_5 --> TSK_06_1
    TSK_06_1 --> TSK_06_2
    TSK_06_1 --> TSK_06_3
    TSK_03_5 & TSK_00_3 --> TSK_06_4
    TSK_03_5 --> TSK_06_5
    TSK_02_5 & TSK_06_8 --> TSK_06_6
    TSK_06_4 --> TSK_06_7
    TSK_00_3 --> TSK_06_8
    TSK_03_5 & TSK_05_2 & TSK_09_3 & TSK_06_5 --> TSK_07_1
    TSK_07_1 & TSK_00_3 --> TSK_07_2
    TSK_07_2 & TSK_07_8 --> TSK_07_3
    TSK_07_1 & TSK_00_3 & TSK_07_2 --> TSK_07_4
    TSK_07_3 --> TSK_07_5
    TSK_07_3 & TSK_07_4 & TSK_07_8 --> TSK_07_6
    TSK_07_6 & TSK_07_5 --> TSK_07_7
    TSK_07_2 & TSK_05_2 & TSK_09_3 & TSK_03_4 & TSK_10_1 & TSK_06_4 & TSK_09_1 --> TSK_07_8
    TSK_03_5 --> TSK_08_1
    TSK_03_4 & TSK_01_2 & TSK_10_1 --> TSK_08_2
    TSK_08_1 & TSK_08_2 & TSK_06_1 & TSK_07_3 & TSK_18_2 & TSK_18_3 --> TSK_08_3
    TSK_03_5 & TSK_01_2 & TSK_00_3 & TSK_10_1 --> TSK_09_1
    TSK_09_1 --> TSK_09_2
    TSK_09_1 & TSK_03_2 --> TSK_09_3
    TSK_00_3 --> TSK_10_1
    TSK_09_2 & TSK_00_1 --> TSK_10_2
    TSK_02_5 & TSK_10_1 --> TSK_10_3
    TSK_10_1 & TSK_10_2 & TSK_10_3 & TSK_00_3 & TSK_01_2 & TSK_08_2 & TSK_09_2 --> TSK_10_4
    TSK_10_4 & TSK_02_4 --> TSK_10_5
    TSK_10_4 & TSK_09_2 --> TSK_10_6
    TSK_10_4 & TSK_01_3 & TSK_10_5 --> TSK_11_1
    TSK_10_2 & TSK_11_1 --> TSK_11_2
    TSK_10_4 & TSK_10_6 --> TSK_11_3
    TSK_10_4 & TSK_00_1 --> TSK_12_1
    TSK_10_4 --> TSK_12_2
    TSK_12_1 & TSK_08_2 & TSK_00_3 & TSK_10_5 --> TSK_12_3
    TSK_03_3 & TSK_09_1 --> TSK_13_1
    TSK_13_1 & TSK_08_1 --> TSK_13_2
    TSK_13_2 & TSK_08_2 --> TSK_13_3
    TSK_01_1 & TSK_01_3 --> TSK_14_2
    TSK_14_2 & TSK_03_3 --> TSK_14_3
    TSK_14_1 --> TSK_14_4
    TSK_03_5 --> TSK_14_5
    TSK_10_1 & TSK_03_3 & TSK_10_4 --> TSK_14_6
    TSK_01_3 & TSK_17_1 & TSK_01_4 --> TSK_15_1
    TSK_03_7 & TSK_08_3 & TSK_18_4 & TSK_09_1 & TSK_10_4 & TSK_13_2 & TSK_10_6 & TSK_11_3 & TSK_12_2 & TSK_18_5 --> TSK_16_1
    TSK_16_1 & TSK_14_5 & TSK_06_4 & TSK_07_6 & TSK_06_7 & TSK_17_1 & TSK_17_2 & TSK_15_1 & TSK_10_5 & TSK_11_2 & TSK_13_3 & TSK_09_3 & TSK_10_6 & TSK_11_3 & TSK_12_2 & TSK_18_5 --> TSK_16_2
    TSK_16_2 & TSK_04_1 --> TSK_16_3
    TSK_01_3 --> TSK_17_1
    TSK_01_1 & TSK_01_3 --> TSK_17_2
    TSK_09_1 & TSK_09_3 & TSK_03_8 & TSK_03_5 & TSK_17_1 & TSK_03_1 --> TSK_18_1
    TSK_18_1 & TSK_08_1 & TSK_06_1 & TSK_06_5 & TSK_14_5 & TSK_06_4 --> TSK_18_2
    TSK_18_2 & TSK_06_3 --> TSK_18_3
    TSK_18_2 & TSK_10_5 & TSK_11_2 & TSK_04_4 & TSK_14_3 & TSK_12_3 & TSK_11_1 & TSK_10_6 & TSK_11_3 & TSK_12_1 & TSK_12_2 --> TSK_18_4
    TSK_18_4 & TSK_13_3 & TSK_13_2 --> TSK_18_5
```

External edges: X1 CI speed (thread "Cut all test and review gates to 15 min"; edits tools/ci/prepush.sh, so TSK-01.3 and TSK-15.1 rebase on its merged state); the PR on branch claude/hidden-consoles gates TSK-06.3, TSK-10.6 and TSK-18.3 only; the 7-day shadow week is calendar time in TSK-08.3.

What the external PR blocks: TSK-06.3 directly, and through it TSK-18.3 (scheduled conductor), TSK-08.3 (shadow week and L1), TSK-16.1, 16.2 and 16.3; TSK-10.6 and through it TSK-11.3 and TSK-18.4. Everything else (observer, planner, board, attest, store, dispatcher hub transport, merge guard, learning) can be built and proven without it. If the PR never merges, the factory is complete up to a fully tested conductor that is run by hand or by the existing scheduled task, but the shadow week, level 1 and the final proof do not start.

Calendar: the build waves are working time; the shadow week (TSK-08.3) is 7 calendar days of real passes and cannot be shortened; levels 1, 2 and 3 are switched on one at a time by the owner (decision round) after their evidence validates, so the end-to-end calendar is the build time of the longest chain plus at least 7 days.

## 4. Requirement traceability
| Requirement | Tasks |
|---|---|
| REQ-001 | TSK-01.1, TSK-01.3 |
| REQ-002 | TSK-01.4 |
| REQ-003 | TSK-01.1, TSK-01.4 |
| REQ-004 | TSK-01.1, TSK-01.3 |
| REQ-005 | TSK-01.2 |
| REQ-006 | TSK-02.1, TSK-02.3, TSK-02.4, TSK-02.6 |
| REQ-007 | TSK-02.2, TSK-02.6 |
| REQ-008 | TSK-02.3 |
| REQ-009 | TSK-02.5 |
| REQ-010 | TSK-03.1, TSK-18.1 |
| REQ-011 | TSK-03.2 |
| REQ-012 | TSK-03.3, TSK-03.5, TSK-03.8, TSK-18.1 |
| REQ-013 | TSK-03.4, TSK-13.3 |
| REQ-014 | TSK-03.5, TSK-03.6, TSK-16.1 |
| REQ-015 | TSK-03.3, TSK-03.7, TSK-16.1 |
| REQ-016 | TSK-04.1, TSK-04.2, TSK-04.3, TSK-04.4 |
| REQ-017 | TSK-06.1, TSK-06.2, TSK-06.3, TSK-14.5, TSK-18.2, TSK-18.3 |
| REQ-018 | TSK-06.4, TSK-06.5, TSK-06.7, TSK-16.2, TSK-18.2 |
| REQ-019 | TSK-05.1, TSK-05.2, TSK-05.3 |
| REQ-020 | TSK-07.3, TSK-07.5, TSK-07.7, TSK-07.8 |
| REQ-021 | TSK-07.1, TSK-07.2, TSK-07.4 |
| REQ-022 | TSK-07.1, TSK-07.3, TSK-07.6, TSK-07.7 |
| REQ-023 | TSK-07.6, TSK-07.8 |
| REQ-024 | TSK-07.8, TSK-09.1, TSK-09.3, TSK-18.1 |
| REQ-025 | TSK-09.2 |
| REQ-026 | TSK-10.3, TSK-10.4, TSK-10.6, TSK-18.4 |
| REQ-027 | TSK-10.1, TSK-10.4, TSK-10.5 |
| REQ-028 | TSK-11.1, TSK-11.2 |
| REQ-029 | TSK-10.6, TSK-11.3 |
| REQ-030 | TSK-10.2, TSK-11.2, TSK-12.1, TSK-12.2, TSK-12.3 |
| REQ-031 | TSK-13.1, TSK-13.2, TSK-13.3, TSK-18.5 |
| REQ-032 | TSK-08.2, TSK-08.3, TSK-12.3, TSK-13.2, TSK-18.5 |
| REQ-033 | TSK-08.1, TSK-08.3, TSK-18.2, TSK-18.5 |
| REQ-034 | TSK-14.2, TSK-14.3 |
| REQ-035 | TSK-00.2, TSK-14.1, TSK-16.2 |
| REQ-036 | TSK-15.1, TSK-16.2 |
| REQ-037 | TSK-14.4 |
| REQ-038 | TSK-02.5, TSK-03.6, TSK-03.8, TSK-10.5, TSK-10.6, TSK-18.4 |
| REQ-039 | TSK-03.3, TSK-10.3, TSK-14.6, TSK-18.4 |
| REQ-040 | TSK-06.3, TSK-18.3 |
| REQ-041 | TSK-00.1, TSK-00.3, TSK-16.3 |
| REQ-042 | TSK-17.1 |
| REQ-043 | TSK-06.6, TSK-06.8 |
| REQ-044 | TSK-17.2 |

## 5. Parallel execution rules
1. One builder per write scope. Tasks whose write scopes overlap are always ordered by an edge; the lint proves it. Shared append-only files (tools/ci/tool-tests.txt, tools/factory/factory.mjs, tools/factory/README.md, docs/BACKLOG.md) may gain lines in any task and must never lose or reorder any.
2. One packet in flight per lane; at most 3 delegate or hub jobs in parallel; each builder works in its own worktree or on a hub bundle.
3. Builders get the task file, the files it names and its "Read first" list (SPEC, requirement text, upstream modules). They never see other tasks' files beyond that, secrets, credentials or the live hub token.
4. The verifier is never the builder: the whole diff is read, the eval block is re-run by the verifier, write scope is compared with `git diff --name-only`, then the review in the task file runs. Review loops are capped at two rounds per task; a failing eval is not "reviewed away".
5. Model policy (docs/ci/MODEL-EFFORT-POLICY.md): Sonnet default; Opus only where the task file says so (authority boundaries, GitHub writes, launch path, merge); raise effort before the model; a hub lane is re-probed before use.
6. Resume, not restart: progress.md per phase records each task; a phase with a failing or blocked task blocks its dependants only.
7. Authority at the boundary: every module that acts imports lib/control.mjs (TSK-01.2): PAUSE stops all acting, level 0 allows only the `factory/conductor` heartbeat, level 1 gate statuses and state advances, level 2 Claude jobs, level 3 merge. Evidence files for a level bind to the tree hash of the paths they authorise (TSK-08.2) and go stale on change.
8. Integration is a task, not a hope: phase 18 edits the already-built conduct, planner and dispatch entry points and proves the wiring on the real entry points. A module whose consumer is not wired is not delivered.
9. One pull request per task, branched from develop after its dependencies landed (so the merge-base already contains them and the eval diff holds only this task). A task is accepted when its pull request is merged and its progress.md line is ticked in that same pull request. After any rebase the eval runs again. Whichever of this plan, the CI-speed thread and the hidden-consoles branch edits tools/ci/prepush.sh first lands first; the others rebase and re-run their evals.
10. Pacing: nothing starts a Claude job on a timer; heavy builds respect the usage reserve (10% free) and the reset schedule.

## 6. Eval block (the deterministic acceptance contract)
Each task file holds one fenced `json eval` block: `commands[]` ({run, exit, tapCases[]}), `filesExist[]`, `filesAbsent[]`, `jsonChecks[]`, `contentChecks[]`, `globCount[]`, `freshBase` and `scope` ({write[], sharedAppendOnly[]}). TSK-00.1 builds `node tools/factory/plan/eval.mjs <TSK-id> [--base <rev>]`. It runs the commands; each tapCase must appear as an exact ok line (ok N - case) with no SKIP or TODO directive and no not-ok line; it checks the file, JSON, content and glob assertions; it compares the changed files (committed diff against the recorded start, merge-base HEAD origin/develop, plus untracked files) with the scope; shared files may only gain lines; freshBase requires origin/develop inside HEAD; every dependency must be accepted (progress.md ticked, its files present); the result line prints HEAD, base and sha256 of the evidence files. A task's proof never invokes eval.mjs and a file that merely exists is never proof. New tests use `node:test` with the listed case names so eval is exact, not fuzzy. Judgement (review, goldfish, design) is separate, listed under Review, and never replaces an eval.

## 7. Integration points
- lib/control.mjs (TSK-01.2) is the one definition of PAUSE and the autonomy level for statuses, executor, attest, dispatcher, actors and merge.
- Phase 18 wires attest, liveness, shadow, snapshot, measure, escalation, batch and preventive actions into the conductor, the scheduled task and the dispatcher.
- W1 gate-result.json feeds W2-based derivation (TSK-03.1), the learning report (TSK-14.2) and diagnosis jobs (TSK-12.2).
- The observer (phase 02) is the only reader of git, gh, hub, usage and sessions; every later phase imports it.
- The planner action vocabulary (TSK-03.3) is the only interface between conductor, board, dispatcher and merge guard.
- Statuses writer (TSK-01.2) is the only code that writes `factory/<gate>` statuses; attest (TSK-09.1) and liveness (TSK-06.1) call it.
- The board snapshot (TSK-07.1) is the only data source for UI, CLI and MCP.

## 8. Cross-phase proof
1. Real read-only observer run and real dry-run plan on develop (TSK-02.6, TSK-03.7).
2. Chaos suite on the real conduct entry point (TSK-03.6).
3. Seven-day shadow report with 0 false advances (TSK-08.3) before L1.
4. Playwright journeys with evidence screenshots and the fidelity attestation (TSK-07.5, TSK-07.6).
5. Rehearsals on one merged and one open PR (TSK-16.1) and the scorecard of every criterion (TSK-16.2).

## 9. Final acceptance (observable)
- A1: items with all gates met and unadvanced after one pass: 0 (today 9 by queue), read together with A2 (done on merge within one pass) and R5 (0 false advances).
- No gate is recorded pass without its evidence at the right revision; prepush is pass only when every step is ok.
- A recovery test exists for PC disconnect, session death, CI failure, usage exhaustion and an interrupted job, each ending in no duplicate and no lost work.
- Control centre equals the approved prototype (fidelity attestation) and every journey and exceptional state has a passing Playwright test with screenshots.
- Impacted verification at most 5 min and full release verification at most 15 min with the coverage ratchet and diff-cover not regressing, or the constraint and the strongest alternative written in SCORECARD.md.
- Every Claude job traces to an owner-visible cause and an action id; unknown cost is shown unknown.

## 10. Conditional controls
- Rollback: every task is an additive PR; autonomy.json lowering and the PAUSE file stop acting at once (TSK-08.2).
- Idempotency: action keys, request keys, single-flight lock (TSK-03.3, 03.5, 10.1).
- Observability: conductor.json, per-action log, liveness status, scorecard.
- Compatibility: state schema changes are additive; old committed state files must keep validating (eval in TSK-01.4, 03.2, 09.3).
- Security (second reviewer required): TSK-01.2, 03.4, 06.2, 07.8, 08.2, 09.1, 09.2, 10.3, 10.4, 10.6, 11.1, 11.3, 13.1 to 13.3 and phase 18 (18.1 to 18.5).
- Live proof: observer and rehearsals use real data read-only; before level 1 evidence exists nothing writes to GitHub except the `factory/conductor` heartbeat status.

## 11. What still needs the owner
Nothing blocks the executable frontier. Owner-only: the signing passphrase or UAC if an installer step needs them, and a decision round if a product behaviour question appears (none open now). L2 and L3 switch-on are recorded against evidence and are not requested here.
