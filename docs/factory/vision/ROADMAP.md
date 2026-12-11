# Completion roadmap (revision 3, 2026-12-08)

Order and dependencies for [SPEC.md](SPEC.md). Nothing starts before the approvals in section 5. Implementation only through `delegate` and `hub-delegate` on nachi's PC, Sonnet by default, one builder per file set, one packet in flight per lane. Sizes: S under a day of delegated work, M one to two days.

Not in this roadmap: the routing deadline (fails from 8 Dec 00:00 UTC). It cannot wait for wave 1, so it was handed to the coordinator on 7 Dec as an immediate one-line change outside the factory vision work.

## 1. Three releases

| Release | Outcome | Packets | Autonomy |
|---|---|---|---|
| **1. See the truth, move the stages** | stuck items 7 to 0, merged PR to done, ci-green derived, hub outcomes derived, failure reasons, off-PC liveness, read-only board and one desk | W1 to W6 | L0 then L1 after a shadow week |
| **2. Act and dispatch** | requests, dispatcher, implement and check jobs, attestations by the dispatcher | W7 to W10 | L2 |
| **3. Merge** | merge to develop by the guard | W11 | L3 |

L4 (pull next item) and L5 (rc on a schedule), the router and the learning loop's Claude action are listed in section 4 as future and are not scheduled until data from release 1 and 2 exists.

## 2. Packets

| ID | Packet | Size | Depends on | Closes | Model |
|---|---|---|---|---|---|
| **W1** | Structured gate results: `prepush.sh` writes `gate-result.json` (steps, seconds, failing step, tail, failure class); passes only when every step is `ok`; evidence refs must resolve for new records (cutover date, old records grandfathered); statuses writer for per-PR gates | M | none | R1, R2, S3 instrument | Sonnet |
| **W2** | `observe.mjs`: bounded, paged readers for git, `gh` (PRs, check-runs, statuses, non-required workflows), hub (paged past 60 jobs), usage, sessions; each returns a value or `unknown` with a reason; reads state files from origin/develop and open PR heads; fixtures | M | none | foundation for A1 to A5 | Sonnet |
| **W3** | Planner and reconcile: derived gates, stage projection, done on merge with unmet list, `validateStage` change (`closedBy`), executor for auto actions (allow-list, per-action log, PAUSE, commit rules), action list as a pure function with golden tests; shadow mode only | M | W1, W2 | A1 to A3, R3, T2 | Sonnet; Opus review of the status writer |
| **W4** | Hub outcomes: move the `hub-job` script into the repo, add the `Hub-Job` trailer and CI trailer check, matcher with `basis`, paging, batched judge action for PR-less jobs | S | W2 | A5 | Sonnet |
| **W5** | Liveness and touches: `factory/conductor` status each pass, scheduled GitHub workflow that alerts after 2 h, installer hash check, task-time budget; touch log (CLI) and the retrospective baseline job | S | W3 | R4, E3, A6 instrument | Sonnet |
| **W6** | Read-only board (revision 3 scope above): collector library, local server, CLI twin, `factory_board` MCP tool, from the approved prototype; decision rounds as desk items; build-fidelity gate, reachability and every-button tests | M | W3 snapshot shape, prototype approval | U1 to U4 | Sonnet (prototype-first rule) |
| **W6b** | One-week shadow run, report, switch on L1 | calendar | W3 to W5 | R5, T3, T4 | Claude reads the report |
| **W7** | Attestation path: `factory attest`, request-bound `result.json` schema, dispatcher-written statuses, injection rules (no write tools, no network, no secrets for judging jobs) | S | W3, Q2 | B3, A7 part | Sonnet; Opus review |
| **W8** | Request channel and dispatcher: templates, usage guard (proxy, labelled), per-key cooldown and caps, one transport per Q2 | M | W7, Q2, Q5 | A7, R6, E1, E2 | Sonnet; Opus review of the launch path |
| **W9** | Implement and check actors: headless session recipe (worktree, delegate or hub-delegate, prepush, push, PR), verifier request, live read-only check runner | M | W8, Q1, Q2 | B2, live-check pile | Sonnet |
| **W10** | Judge jobs: spec, plan, review, diagnosis templates; decision-round preparation; L2 switch-on after dispatcher tests | S | W8 | A7 | Sonnet |
| **W11** | L3 merge guard with the exclusion list; 10 correct plans in shadow; merge through the PR API only | M | W6b, W10, Q3 | merge autonomy | Opus review required |
| **W15** | Impact-scoped local dev run (only if the CI-speed thread has not delivered it by the end of release 1) | M | W1 timing | S3 | Sonnet |
| X1 | CI speed (external): S1, S2, S4 stay with the thread "Cut all test and review gates to 15 min"; `prepush.sh` is edited by both: W1 merges on top, and `gate-result.json` is additive | | | S1, S2, S4 | owned elsewhere |

Revision 3 adds scope inside existing packets rather than new packets (SPEC 6A): W1 also writes the failure diagnostics and revision-aware evidence (V7); W3 also derives the truth status and the plan table data (V1, V9); W4 adds the job trailer and item link (V6); W5 adds per-session records, the touch log, daily snapshots (V10, V11); W6 builds the approval page, one state store, Decisions page, Evidence coverage, Efficiency page from the prototype (V2, V3, V5, V8, V12, V13); W7 and W8 own the durable request store (V4) and the "Claude asks" round type (V5). Only one packet is new:

| ID | Packet | Size | Depends on | Closes | Model |
|---|---|---|---|---|---|
| **W12** | Decision rounds reader and answer ingest: list rounds of every item (pending, answered, superseded), read `R*.answers.json`, desk rows, deep link, "Claude asks" as a round type (builds on `tools/decisions`) | S | W2 | V5 | Sonnet |

`factory.mjs` is a hot spot: W3, W6, W7 each add command modules in separate files (`board`, `actions`, `attest`) and only register them in `factory.mjs`.

## 3. Graph

```
W1 ──┐
     ├──> W3 ──┬──> W5 ─────────────┐
W2 ──┤         ├──> W6 (needs prototype approval; W12 feeds it) ──> W6b (shadow week, L1)
     └──> W4 ──┘                                         │
                                  Q2, Q5 ──> W7 ──> W8 ──┤
                                                 ├──> W9 (Q1, Q2)
                                                 └──> W10 ──> L2
                                       W6b + W10 + Q3 ──> W11 (L3)
W1 timing ──> W15 (conditional)      X1 external
```

## 4. Parallel waves and future work

| Wave | Together | Why safe |
|---|---|---|
| 1 | W1, W2 | different files (`prepush.sh` and gate result; `observe.mjs`) |
| 2 | W3, W4 | W3 owns lib and planner; W4 owns sweep and hooks |
| 3 | W5, W6 (after approval), W12 | liveness, board and rounds reader are separate modules |
| 4 | W6b (7 days) with W7 prepared in parallel | calendar time |
| 5 | W8, then W9 and W10 together | W9 and W10 are separate templates and recipes |
| 6 | W11 | needs the shadow numbers |

Critical path: W1 or W2, W3, W6b (7 days), W7, W8, W10, W11. Roughly 6 to 8 days of delegated work plus the shadow week, if each wave has a builder.

Future (not scheduled): L4 pull the next item from "Planned now", L5 rc schedule, the router (needs 5 ledger rows per task type), the Claude half of the learning loop (the deterministic report is in W1 and W5), transport D (GitHub workflow), a hosted heartbeat beyond the status check.

## 5. What waits on nachi

Update 7 Dec 18:22 UTC: Q1 to Q5 are answered (SPEC section 8): W7, W8, W9 and W11 are unblocked on decisions. Still waiting: spec review and prototype approval (W6).

| Wait | Needed by | Question |
|---|---|---|
| Spec review | all | accept SPEC.md or send changes |
| Prototype approval | W6 | the control centre |
| Q1 live checks | W9 | may Claude run read-only live checks |
| Q2 funding and transport | W7, W8, W9 | A, B, D |
| Q3 ceiling | W11 | L2 or L3 (90% needs L3) |
| Q4 interruption | W6 | notifications |
| Q5 usage reserve | W8 | reserve value |

Release 1 needs only the spec review and the prototype approval (the approval page of the prototype shows the exact revision). Defaults if unanswered are in SPEC section 8; none raises autonomy.

## 6. Risks to the schedule

Usage: the hub's Claude lanes read 84% (5 h) and 96% (7 d) on 7 Dec (a proxy, not nachi's own quota); wave 1 should start after the 9 Dec 03:00 UTC reset. W7, W8 and W11 carry the Opus reviews. The CI-speed thread edits `prepush.sh` too: W1 rebases on whatever lands first.
