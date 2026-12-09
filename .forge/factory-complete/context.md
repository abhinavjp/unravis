## Goal
Problem: The factory (work-item gates, watchdog, hub sweep, ledger, decision app, prototype pipeline) records and watches work but does not move it: 27 items sit open, 9 have every gate met and were never advanced, any thread can type a gate, a passing prepush can mean skipped, nothing recovers an interrupted job by itself, and nachi still coordinates routine steps.
Outcome: A factory nachi can leave unattended for days and return to meaningful, independently verified progress, with only genuine product decisions and actions only he can perform waiting for him: observed gates, automatic legal stage transitions, request dispatch, job execution with attestations, delegation tracking and recovery, one trustworthy control centre built from the approved prototype, deterministic verification evidence, preventive checks from recurring failures, and measured cost and runtime.
Done when: (nachi, 8 Dec 09:51 UTC, with real evidence) zero unnecessary manual stage advancements; correct reconciliation of existing work, gates, PRs and delegated jobs; no unsupported success claims or false gate advancement; one useful control centre; reliable recovery without duplicated or lost work; complete UI evidence for tested journeys; impacted dev verification under 5 min and full release verification under 15 min without weakening coverage; recurring mistakes turned into preventive checks; measurable cuts in human coordination and recurring AI effort. Where a target cannot be met, the constraint and the strongest alternative are shown.
Not in scope: the CI-speed work itself (thread "Cut all test and review gates to 15 min"), the terminal-window fix itself (thread "Stop terminal windows popping up", branch claude/hidden-consoles), autonomy above L3, activating any higher capability before its evidence and approval exist, a second source of truth, a new service or daemon.

## Evidence
- docs/factory/vision/GAP-ANALYSIS.md, SPEC.md rev 4, ROADMAP.md rev 3, APPROVAL.md, RECONCILIATION.md (8 Dec 2026, checked against develop c447b8d).
- `node tools/factory/factory.mjs status` and `queue.mjs` (8 Dec): 27 open items, 9 with next gate "advance".
- tools/factory/routing.json enforceFrom 2026-12-13. Present: tools/factory state machine, sync, queue, ledger, watchdog, sweep, decisions, evidence, matrix. Absent (checked by listing): observe, conductor, gate-result.json, Hub-Job trailer, attest, dispatch, board server.
- Project library: factory/factory-explained.md (8 Dec), FACTORY-HANDOFF-PROMPT.md.
- Prototype: docs/prototypes/factory-board (sha256 11be2f48006a07d9a99631ae9604d8326bda84ae7ff878641c3695a1180f3d1e), reviews under docs/prototypes/reviews/.
- Memory: factory-vision-decisions-dec7.md (Q1 to Q5 and approvals).
- Not checked: live state of nachi's scheduled tasks and escalation.json this session; hub lane availability today (profile hub-lane-models is 34 days old; refreshed by TSK-00.2).

## Impact coverage
Actors: nachi (desk, approvals), Claude sessions on the PC, delegate and hub builders, the conductor task, GitHub (statuses, workflows), the hub. States: stale, unknown, paused, interrupted, duplicated, disconnected, usage exhausted. Paths: observe, derive, plan, act, record, dispatch, attest, merge. Permissions: owner authority boundaries, PAUSE, merge exclusions. Integrations: git, gh, hub, scheduled-task launcher, decision app, Playwright, fidelity gate. Regressions: existing state files, prepush order, CI required checks, matrix ratchet, diff-cover.

## Prototype assessment
Optional: no further prototype for the control centre. It is approved (8 Dec 07:55 UTC, sha256 11be2f48…, spec rev 4). Any new screen, visual state or change of look needs a new prototype through the prototype pipeline before it is built. The Claude-output viewer idea from the terminal-window thread is a separate UI and needs its own prototype.

## Open human decisions
None. Answered: Q1 to Q5 (decisions.md). Product questions that arise during the build go through a decision round (3 to 5 questions with recommendations), never assumed.
