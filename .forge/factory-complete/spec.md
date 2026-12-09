# Specification: finish the autonomous software factory

Behavioural contract for work item `factory-complete`. The architecture, actions, gate table, autonomy ladder and prototype are specified in docs/factory/vision/SPEC.md revision 4 (approved by nachi 8 Dec 2026 07:55 UTC); this file turns the parts still to be built into testable requirements and does not restate the design. Where the two differ, SPEC.md rev 4 governs and the difference is a blocker for forge-clarify.

## Goal, scope and non-goals
Goal and Done-when: see context.md. In scope: observer, structured gate evidence, planner and executor in shadow then acting, hub outcomes, rounds reader, liveness, read-only control centre, shadow week, attestations, dispatcher with recovery, implement and check actors, judge jobs, merge guard (built, off), learning, routing advice, resource and usage measurement. Non-goals: CI speed work itself (thread X1), the terminal launcher itself (hidden-consoles), autonomy above L3, any activation without its evidence.

## Binding constraints
- Authority: ceiling L3; L1 after a clean shadow week, L2 after dispatcher tests, L3 after 10 correct merge plans and an Opus review; PAUSE overrides all (SPEC 2.6, decision Q3).
- Read-only live checks only (Q1); usage proxy with 10% reserve (Q5); hub and headless PC as transports (Q2); minimal interrupts (Q4).
- Unknown is not zero or healthy; a merged PR is not proof every gate passed; a completed delegate job is not acceptance; evidence must match the artifact and revision (user brief 8 Dec).
- UI only from the approved prototype; implementation only through delegate and hub-delegate on nachi's PC.

## What changes and what stays unchanged
Changes: new modules under tools/factory/, additive fields in state and ledger schemas, a prepush result file, commit statuses on PR heads, a liveness workflow, a board UI, a registered fidelity screen. Unchanged: existing state files remain valid, the order and meaning of prepush steps, CI required checks, product code under web/, internal/, cmd/, desktop/, the approved prototype file, and every existing permission and merge rule.

## Invariants
1. No code path acts while a PAUSE file exists. 2. No gate is recorded pass without evidence that resolves and a revision that matches. 3. No reader reports a failed read as nothing. 4. No Claude job starts without an owner-visible cause. 5. No merge happens except through the PR merge API at L3 with valid evidence.

## Requirements
### REQ-001
| Field | Content |
|---|---|
| Behaviour | Every prepush run, including early exit and --skip-tests, leaves one gate-result.json with ordered steps (id, status ok|failed|skipped|ended-early, secs, logFile), head, base, failing step with last 40 lines and a failure class. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | Test: run prepush against fixtures for ok, failed, skipped, ended-early; file validates against its schema. |
| Sources | SPEC 2.3; A: R1, V7 |

### REQ-002
| Field | Content |
|---|---|
| Behaviour | The prepush gate is pass only when every step is ok at the current head; skipped, ended-early, missing, truncated or head-mismatched results are uncertain; a failed step is fail. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | Test matrix on sync.mjs with one case per state; real prepush --skip-tests run yields uncertain. |
| Sources | SPEC 2.2 |

### REQ-003
| Field | Content |
|---|---|
| Behaviour | A gate recorded after the cutover date (2026-12-09) as fail names the failing step id, class and at most three tail lines; any new gate record needs evidence that resolves to a file or URL; older records stay valid. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | factory validate on fixtures before and after cutover; every committed state file still validates. |
| Sources | SPEC 2.3, 2.7; A: R1, R2 |

### REQ-004
| Field | Content |
|---|---|
| Behaviour | Per-step seconds are recorded and summarised so the 5 and 15 minute targets are measurable per step. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | gate-result summary prints seconds per step and total for a fixture and for a real run. |
| Sources | SPEC 3 S3 |

### REQ-005
| Field | Content |
|---|---|
| Behaviour | Per-PR gate facts are published as commit statuses factory/<gate> on the head SHA (state, reason of at most 140 characters, target_url); a new SHA starts with none; carry-forward only when the change since the attestation is under docs/ or .forge/, with a carried-from note. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | Tests with an injected gh runner: write, rewrite idempotently, new SHA no status, carry-forward allowed and refused, dry-run writes nothing. |
| Sources | SPEC 2.1 |

### REQ-006
| Field | Content |
|---|---|
| Behaviour | Every observer reader returns a value or unknown with a reason and since-time; it never throws and never returns an empty value for a failure; every list is paged and capped; a whole pass has a time budget (default 60 s) and exceeding it yields unknown:budget. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | Fixture tests: gh missing, 403 rate limit, timeout, malformed JSON, hub down, 150 jobs paged, budget exceeded. |
| Sources | SPEC 2, 6.4; unknown is not zero |

### REQ-007
| Field | Content |
|---|---|
| Behaviour | The observer reads .forge state files from origin/develop and from every open PR head without checkout; branch to item links and merged-PR coverage are derived. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | Fixture repo test: item only on a PR head is visible; deleted branch mid-read gives unknown; duplicate PRs for one item are reported. |
| Sources | SPEC 2.1, 2.7 |

### REQ-008
| Field | Content |
|---|---|
| Behaviour | The latest run of every non-required workflow and every required check on head is observed; an advisory-red workflow becomes a health finding, never hidden. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | Fixture test: red non-required workflow appears as a finding with name, run URL and age. |
| Sources | SPEC 2.7 |

### REQ-009
| Field | Content |
|---|---|
| Behaviour | Usage is observed from the hub Claude lanes and always labelled proxy; never presented as the owner quota; unreadable usage is unknown. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | Test: usage value carries label proxy; failure gives unknown. |
| Sources | Q5; SPEC 2.5 |

### REQ-010
| Field | Content |
|---|---|
| Behaviour | Gates are derived from facts per the SPEC 2.2 table; every derived gate carries its evidence and the head SHA it was derived at; an attestation for another SHA is not counted unless carried forward with a note. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | Golden tests per gate and per degraded state; counter of attestations for other SHAs is 0 in fixtures. |
| Sources | SPEC 2.2; A: R3 |

### REQ-011
| Field | Content |
|---|---|
| Behaviour | A merged PR makes its item done with the unmet gates listed in a closedBy record; validateStage accepts closedBy; the board can show merged with unmet gates. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | state tests: done on merge with and without unmet gates; old committed states still validate. |
| Sources | SPEC 2.2, 2.1 |

### REQ-012
| Field | Content |
|---|---|
| Behaviour | The planner is a pure function of facts, state, ledger, requests and usage; every action has id, key, kind, item, why, since, command or requestTemplate, guard and evidence; keys are idempotent; at most 2 Claude actions per item per day per gate class. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | Golden tests per action kind; same input twice gives the same output; key stable across new SHAs for diagnosis. |
| Sources | SPEC 2.4; T2 |

### REQ-013
| Field | Content |
|---|---|
| Behaviour | The executor runs only allow-listed auto actions, logs each one, stops all acting while a PAUSE file exists, defaults to dry-run (acting needs --act), and never commits to develop or to a branch a builder is working on. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | Tests: PAUSE blocks, non-allow-listed refused, dry-run changes nothing, commit rules enforced. |
| Sources | SPEC 2, 2.1 |

### REQ-014
| Field | Content |
|---|---|
| Behaviour | Repeated, concurrent or interrupted passes cause no duplicate and no lost action: two simultaneous passes run one; a pass killed midway is re-derived fully on the next pass (level-triggered). |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | Chaos tests: duplicate run, concurrent run, kill between actions, stale lock, corrupted cache file. |
| Sources | SPEC 2; user brief PROVE |

### REQ-015
| Field | Content |
|---|---|
| Behaviour | On the real state of 2026-12-08 the planner plans exactly the nine advances named in RECONCILIATION.md and no other stage move. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | Golden file from a captured snapshot; real read-only rehearsal output attached as evidence. |
| Sources | SPEC 3 A1; RECONCILIATION |

### REQ-016
| Field | Content |
|---|---|
| Behaviour | Hub job outcomes are derived with a basis (patch lines present in merge diff = accepted or reworked, PR closed unmerged = rejected, no merge in 7 days and branch gone = abandoned); the Hub-Job trailer links a commit to a job; jobs past the first 60 are read; 5 or more jobs older than 24 h without outcome raise one batched judge action. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | Matcher fixtures per outcome; trailer check accepts trailer and old text; 150-job paging; batched action count 1. |
| Sources | SPEC 2.7; A: A5 |

### REQ-017
| Field | Content |
|---|---|
| Behaviour | Each conductor pass sets the commit status factory/conductor; a GitHub workflow with no AI fails when the status is older than 2 hours; the installed task copy is hash-compared with the repo and drift flagged; one whole task run stays within 120 s idle and 100 MB. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | Test with fake clock for the 2 h rule; hash drift fixture; measured run time and memory in evidence. |
| Sources | SPEC 2.7, E3, R4 |

### REQ-018
| Field | Content |
|---|---|
| Behaviour | A touch log records every human touch with its reason; a retrospective baseline job counts past touches; per-session records and daily snapshots exist and are readable by the board. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | CLI tests; baseline output on the real repo history attached as evidence. |
| Sources | SPEC 4, 6A V10, V11; A6 |

### REQ-019
| Field | Content |
|---|---|
| Behaviour | Decision rounds of every item are listed (pending, answered, superseded); answers are read from R*.answers.json for the latest revision; unanswered or not-sure is never approval; a round type "Claude asks" exists; answered rounds produce desk-item changes. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | Fixture tests incl. superseded and malformed answers; real R1 round of factory-complete read correctly. |
| Sources | SPEC 6A V5; W12 |

### REQ-020
| Field | Content |
|---|---|
| Behaviour | The control centre equals the approved prototype (sha256 11be2f48006a07d9a99631ae9604d8326bda84ae7ff878641c3695a1180f3d1e): the build-fidelity gate shows zero differences for the registered screens in light and dark; every button and link reaches its target. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | fidelity attest check passes; every-button test passes; screenshot diff within the registered tolerance. |
| Sources | SPEC 6.1-6.3, 6A; build-fidelity rule |

### REQ-021
| Field | Content |
|---|---|
| Behaviour | The board snapshot, the CLI twin (factory board) and the MCP tool factory_board return the same data. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | Parity test comparing the three outputs on fixtures and on real data. |
| Sources | UI parity rule |

### REQ-022
| Field | Content |
|---|---|
| Behaviour | The board never shows unknown as zero or healthy, unproven as passed, sample data as real, or hub load as quota; Home shows at most 14 counted numbers. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | Playwright and unit tests on the 17 prototype states plus every degraded state of SPEC 6.4. |
| Sources | SPEC 6.1, 6.4; honesty rules |

### REQ-023
| Field | Content |
|---|---|
| Behaviour | Playwright journeys cover every journey of SPEC 6.5 including hidden and exceptional states, with an evidence report that keeps screenshots of passing tests (E2E_EVIDENCE=1). |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | Evidence report lists each journey with pass, screenshot and revision; run time recorded. |
| Sources | SPEC 6.5; T-criteria |

### REQ-024
| Field | Content |
|---|---|
| Behaviour | Attested gates are written only by the dispatcher from a result bound to the request id and the rev of that request; any other writer needs --manual and is labelled hand-recorded everywhere. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | Tests: attest with wrong request id, wrong gate, wrong rev refused; hand record labelled. |
| Sources | SPEC 2.2, 2.5; B3 |

### REQ-025
| Field | Content |
|---|---|
| Behaviour | Judging jobs receive no write tools, no network and no secrets; untrusted text (PR titles, hub output, logs) is inserted as quoted data; results must match a JSON schema. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | Bundle builder tests with planted secrets and planted instructions; schema rejection tests. |
| Sources | SPEC 2.5 |

### REQ-026
| Field | Content |
|---|---|
| Behaviour | The dispatcher starts a job only when usage is under the guard (default keep 10% free), fewer than N=3 jobs run (one per item), the transport is reachable and caps and cooldowns allow; otherwise it records the wait reason and re-check time. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | Dispatcher tests with fake clock and usage; zero starts above guard over 1000 random trials. |
| Sources | SPEC 2.5; R6; Q5 |

### REQ-027
| Field | Content |
|---|---|
| Behaviour | The request store is durable and crash-safe: losing the folder loses only queue state; a stale lease expires; an interrupted job resumes from its checkpoint or is re-queued once; no job is dispatched twice. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | Chaos tests: kill dispatcher mid-job, delete store, duplicate request key, stale lease. |
| Sources | SPEC 2.5; user brief PROVE |

### REQ-028
| Field | Content |
|---|---|
| Behaviour | The implement actor runs a packet in a fresh worktree via delegate or hub-delegate, verifies the diff, runs prepush, pushes to its own branch, opens the PR with the project attribution lines, returns result.json {pr, rev} and never merges; a separate fresh job attests. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | Dry-run recipe test with fake delegates; one real rehearsal on a trivial packet. |
| Sources | SPEC 2.5, B2 |

### REQ-029
| Field | Content |
|---|---|
| Behaviour | The check actor runs only allow-listed read-only live checks, attaches the output as evidence and ticks the backlog item only with that evidence. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | Allow-list tests; attempted write command refused; real read-only check recorded. |
| Sources | Q1; SPEC 2.4 |

### REQ-030
| Field | Content |
|---|---|
| Behaviour | Judge job templates exist for spec, plan, review, diagnosis and decision-round preparation; each filled from facts; each result schema-validated; each carries an action key and token count into the ledger. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | Template fill tests; ledger row written per job in fixtures. |
| Sources | SPEC 2.5; E2 |

### REQ-031
| Field | Content |
|---|---|
| Behaviour | The L3 merge guard never merges a PR touching tools/factory/**, .github/**, tools/ci/**, routing.json, docs/prototypes/fidelity/**, tools/prototypes/**; nor a risky-list PR without an Opus review attestation at head; nor a PR not authored by the owner or the factory; nor one with a hold label or open blocker; nor one with any gate status not success at head; merges only through the PR merge API. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | Guard unit tests: one case per exclusion and a all-clear case; shadow comparator needs 10 correct plans before the level can switch on. |
| Sources | SPEC 2.6; Q3 |

### REQ-032
| Field | Content |
|---|---|
| Behaviour | An autonomy level switches on only when its evidence file exists and validates: L1 needs a shadow week with 0 false advances; L2 needs dispatcher tests; L3 needs 10 correct merge plans and an Opus review; nothing above L3 exists; lowering is always allowed and PAUSE overrides everything. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | autonomy tests: each level refused without evidence, accepted with it; level above L3 unrepresentable. |
| Sources | SPEC 2.6; ladder ceiling L3 |

### REQ-033
| Field | Content |
|---|---|
| Behaviour | A shadow report compares every plan of the shadow week with what actually happened and counts false advances, missed obvious moves and wrong plans. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | Report generated from a fixture week and from the real recorded week. |
| Sources | SPEC T3, R5 |

### REQ-034
| Field | Content |
|---|---|
| Behaviour | A deterministic weekly report ranks failure classes by lost minutes; a class seen 3 times in 14 days raises exactly one judge action "propose a preventive check". |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | Fixture test of ranking and threshold; idempotent action key. |
| Sources | SPEC 2.7 Learning |

### REQ-035
| Field | Content |
|---|---|
| Behaviour | Ledger rows carry task type, lane, model, tokens, verify result and outcome; unknown cost is unknown, never 0; every Claude job is traceable to an action id; ledger report shows cost per accepted outcome by lane when data exists. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | ledger validate and report tests; E2 check counts rows without action id. |
| Sources | SPEC E2, E4 |

### REQ-036
| Field | Content |
|---|---|
| Behaviour | Impacted development verification takes at most 5 minutes and full release verification at most 15 minutes without removing coverage; per-step seconds prove it; the owning CI-speed thread delivers it, W15 only if it has not. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | gate-times and per-step seconds compared with the targets; matrix ratchet and diff-cover do not regress. |
| Sources | SPEC S1-S3, T5; X1 |

### REQ-037
| Field | Content |
|---|---|
| Behaviour | Evidence-driven model routing is advisory: a recommendation table per task type from ledger rows, refused with "insufficient data" under 5 rows per type; it never changes a lane by itself. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | Router tests with 0, 4, 5, 20 rows. |
| Sources | SPEC 2.7 Router |

### REQ-038
| Field | Content |
|---|---|
| Behaviour | Recovery and checkpoints: the conductor, dispatcher and every actor survive PC disconnect, session death, usage exhaustion and interrupted jobs by resuming from persistent checkpoints, never restarting finished work or duplicating it; unknown states are shown as unknown. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | Chaos suite per failure; resume tests prove no duplicate PR, no duplicate request, no lost result. |
| Sources | User brief CHALLENGE |

### REQ-039
| Field | Content |
|---|---|
| Behaviour | No Claude job runs on a timer: every Claude job traces to an owner-visible event; usage exhaustion becomes a wait action with the reset time, never a retry loop. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | Lint over the request log; planner tests for wait. |
| Sources | SPEC E1; user brief |

### REQ-040
| Field | Content |
|---|---|
| Behaviour | Factory scheduled tasks start through the windowless launcher delivered by the thread "Stop terminal windows popping up", log to its log folder and keep their exit codes; the factory adds no console-creating launch. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | Guard check from that thread passes on the factory installers; one observed task run shows no console. |
| Sources | Coordinator note; branch claude/hidden-consoles |

### REQ-041
| Field | Content |
|---|---|
| Behaviour | Every plan task carries a machine-readable eval block; a runner executes it, checks write-scope compliance and reports pass or fail without model judgment; plan lint proves the dependency graph is acyclic, write scopes of parallel tasks are disjoint and every requirement is covered. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | plan-lint and eval-runner tests; lint on this plan returns 0. |
| Sources | User request 8 Dec 09:59 UTC |

### REQ-042
| Field | Content |
|---|---|
| Behaviour | Each gate result records which impact areas and specs ran and the coverage-ratchet and diff-cover verdicts; a regression in either makes the derived no-coverage-loss fact fail, and an unmeasured verdict is unknown. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | Fixture tests per verdict; real prepush result contains the fields. |
| Sources | SPEC T5; user brief (test impact selection, regression verification) |

### REQ-043
| Field | Content |
|---|---|
| Behaviour | A watchdog coverage inventory lists every factory scheduled task, hook and session class with whether it is watched; anything not watched or not readable is shown as unwatched or unknown, and a cloud thread is shown as not seen. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | Inventory test against fixtures; real run lists the installed tasks. |
| Sources | SPEC 2.7; user brief (watchdog coverage) |

### REQ-044
| Field | Content |
|---|---|
| Behaviour | A timing trend report shows per-step seconds across the last runs against the 5 and 15 minute budgets and names the steps that breach them. |
| Scope | factory tooling on the PC and GitHub; owner-visible effects only through the desk |
| Verification | Fixture trend tests; real report on local results. |
| Sources | SPEC S1-S3; user brief (runtime optimisation) |

## Acceptance scenarios
- Given the real state of 2026-12-08, when the planner runs in dry-run, then it plans exactly the nine advances of RECONCILIATION.md and writes nothing (REQ-015, REQ-013).
- Given a prepush run started with --skip-tests, when sync reads its result, then the prepush gate is uncertain with the skipped steps named (REQ-001, REQ-002).
- Given gh is unavailable, when a pass runs, then every GitHub-derived fact is unknown with a reason and no item advances (REQ-006, REQ-010).
- Given the dispatcher is killed after submitting a hub job, when it restarts, then it collects that job and starts no second one (REQ-027, REQ-038).
- Given a PR touching tools/factory/**, when the guard runs at L3, then it holds with the reason (REQ-031).
- Given the board is open and the conductor is two hours stale, when a person looks, then the state line says so and no number shows as healthy (REQ-017, REQ-022).

## Success conditions (measurable)
SPEC.md section 3 criteria A1 to A7, R1 to R6, E1 to E4, S1 to S4 and T1 to T5 measured by docs/factory/vision/evidence.mjs and recorded in SCORECARD.md; where a target is not met, the constraint and the strongest alternative are written beside the number.

## Traceability
Each requirement lists its sources above; plan.md maps every requirement to its tasks.

## Readiness
Ready for planning. No material decision is open: Q1 to Q5 are answered, the prototype and spec rev 4 are approved. Product questions that may still come up (for example what the desk shows for a rejected approval) go through a decision round, not through assumptions here.
