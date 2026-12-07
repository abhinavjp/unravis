# Completion roadmap (2026-12-07)

Order and dependencies for [SPEC.md](SPEC.md). Nothing starts before the approvals in section 4. Implementation only through `delegate` and `hub-delegate` on nachi's PC, Sonnet by default, one builder per file set, one packet in flight per lane. Sizes: S under a day of delegated work, M one to two days.

## 1. Packets

| ID | Packet | Size | Depends on | Closes (criteria) | Model |
|---|---|---|---|---|---|
| **P0** | Routing enforcement safety: fast gate runs `auto-start` in memory before `check-routing`; or date moved. Not factory vision work, but it fails tomorrow | S | none | no red PRs from 8 Dec | Sonnet |
| **W1** | Structured gate results: `prepush.sh` writes `gate-result.json` (steps, seconds, failing step, tail); evidence refs resolve; `validate` rejects label refs | M | none | R1, R2, S3 (instrument) | Sonnet |
| **W2** | `observe.mjs`: readers for git, `gh`, hub, usage, sessions; each returns a value or `unknown` with a reason; offline fixtures | M | none | foundation for A1 to A5 | Sonnet |
| **W3** | Planner and reconcile: derived gates, stage projection, `rev` enforcement, orphan-PR items, mark done on merge, action list (pure function) with golden tests; shadow mode only | M | W1, W2 | A1, A2, A3, A4, R3, T2 | Sonnet; Opus review of rev rule |
| **W4** | Hub outcome derivation: `Hub-Job` trailer + commit-msg hook, matcher, `basis` field, daily batch action for PR-less jobs | S | W2 | A5 | Sonnet |
| **W5** | Decision inbox wiring: rounds appear as desk actions; answers produce the `decisions-recorded` observed gate; `factory attest` command for judging jobs; Approve writes `owner-approved` with `rev` | S | W2, W3 schema | A7 (part), U2 | Sonnet |
| **W6** | Request channel, action templates, dispatcher with usage guard, caps and one transport; `result.json` contract | M | W3 action schema, Q2, Q5 | A7, R6, E2 | Sonnet; Opus review of the launch path |
| **W7** | Board: collector library, local server, CLI twin, MCP read tool, from the approved prototype; build-fidelity gate, reachability test, every-button test | M | W3 snapshot shape, prototype approval | U1 to U4 | Sonnet (UI prototype-first rule) |
| **W8** | Touch log and Proof scorecard | S | W7 | A6, E4 | Sonnet |
| **W9** | Router: `route.mjs` reading policy table and ledger report; fix the contradictory doc line | S | W1 (ledger rows grow) | E4 | Sonnet |
| **W10** | Learning loop: failure classes on fails, weekly report, "propose a check" action | S | W1, W6 | fewer repeat failures (tracked, no target until data) | Sonnet |
| **W11** | Shadow week and the L1 switch-on, then L2 | M (mostly waiting) | W3, W6 | R5, T3, T4 | Sonnet; report review by Claude |
| **W12** | L3 merge guard (merge to develop) | M | W11, Q3 | merge autonomy | Opus review required |
| **W13** | L4 autopilot (pull next item) and L5 rc schedule | M | W12, Q3 | pull model | Opus review of the pull rule |
| **X1** | CI speed (external): the thread "Cut all test and review gates to 15 min" keeps S1, S2, S4; this roadmap consumes W1 timing for S3 | | W1 | S1 to S4 | owned elsewhere |

## 2. Graph

```
P0 ─────────────────────────────────────────────── (independent, do first)

W1 ──┐
     ├──> W3 ──┬──> W5 ──────────────┐
W2 ──┤         ├──> W6 ──> W10      ├──> W11 (shadow week) ──> W12 ──> W13
     │         └──> W7 ──> W8       │
     └──> W4 ───────────────────────┘
W1 ──> W9           W1 ──> X1 (S3 measured)
```

## 3. What runs in parallel

| Wave | Packets together | Why safe |
|---|---|---|
| 1 | P0, W1, W2 | different files (`prepush.sh` and `gate-result`, `observe.mjs`, CI yml) |
| 2 | W3 and W4 and W9 | W3 owns `tools/factory/lib` and planner; W4 owns sweep and hooks; W9 owns `route.mjs`; W4 and W9 start when W2 or W1 lands |
| 3 | W5, W6, W7 (after prototype approval), W10 | separate modules; W6 and W7 need the W3 schema frozen |
| 4 | W8, W11 | W11 is calendar time (7 days), W8 fills it |
| 5 | W12 then W13 | sequential: each needs the previous level proven |

Critical path: W1 or W2, W3, W11 (7 days), W12, W13. About 8 to 10 days of delegated work plus the shadow week, if every wave has a builder; fewer builders stretch it, they do not change the order.

## 4. What waits on nachi

| Wait | Needed by | Question |
|---|---|---|
| Spec review | everything | accept SPEC.md or send changes |
| Prototype approval | W7 | the control centre prototype |
| Q1 live checks | W6 (action class `live-check`) and the 127 items | may Claude run read-only live checks |
| Q2 transport | W6 | hub Claude lanes, headless on PC, or both |
| Q3 autonomy ceiling | W11, W12, W13 | L1 to L5 |
| Q4 interruption policy | W7 | notifications |
| Q5 usage reserve | W6 | reserve value |

Defaults if he does not answer are in SPEC section 8; none raises autonomy.

## 5. Risks to the schedule

Usage: the week is at 96% on 7 Dec; the weekly reset is 9 Dec 03:00 UTC, so wave 1 starts after it. W6 and W12 carry the only Opus reviews. The CI-speed thread may change `prepush.sh`; W1 must merge on top of it (same file, `gate-result.json` is additive).
