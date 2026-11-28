# Homestretch v6 Interactive UX Review: mapping to v7

Source: `Homestretch-v6-Interactive-UX-Review.md` (nachi, 2026-11-28). Decision: Taken (in v7), Deferred (backlog id), Rejected (reason).

| ID | Finding | Decision | Note |
|---|---|---|---|
| V01 | Readiness must describe the operation, not branch health | Deferred (HS-01) | Needs the promotion policy as data. v6 wording stays honest. |
| V02 | Stable withdrawal targets rc | Taken | Real code defect; dialog now takes the lane. Code-verified (capture has no reachable stable lane). |
| V03 | Feed absent vs feed unavailable conflated | Taken | Real code defect; "Unknown (<channel> feed not reachable)". |
| V04 | Newer workflow hides an unresolved PR failure | Taken in part | Latest per PR and workflow; "Checks" label. Revision identity semantics deferred (HS-09). |
| V05 | Activity hides records by reason words | Taken | Real code defect; filter removed. |
| V06 | Action scope and availability inconsistent | Deferred (HS-10) | Runs "Later" menu naming pass. |
| V07 | Data freshness and project scope boundaries | Deferred (HS-11) | Per-source "read at" labels. |
| V08 | "Needs you" as action list | Deferred (HS-06, HS-12) | CI-owned approval path for PR 485. |
| V09 | Compact release and execution summary on Overview | Deferred (HS-13) | First screen is at its 120-word budget. |
| V10 | Queue progress, waiting reasons, completed | Rejected in part | Stage and progress: no stage field (HS-03). Recent outcomes already shown in v6. Recent-result filter deferred (HS-13). |
| V11 | Connect releases to the queue | Deferred (HS-13) | Needs a shared scheduling model; not invented. |
| V12 | Runs investigation and return paths | Deferred (HS-14) | Return state and filters. |
| V13 | Releases lead with state; evidence without extra clicks | Taken in part | "View release" link on each lane. Evidence tabs unavailable in capture. |
| V14 | Machines: capacity linked to affected jobs | Deferred (HS-14) | |
| V15 | Holds: current effect and future windows | Deferred (HS-14) | |
| V16 | Activity deep links, nav, typography, a11y | Deferred (HS-04, HS-14) | |
| V17 | Copy evidence for humans or agents | Deferred (HS-08) | |
| V18 | "What changed since I last looked?" | Deferred (HS-08) | |

| Test | Result |
|---|---|
| T01, T02 | Deferred with V01 (HS-01) |
| T03 | Passes for rc; stable verified from code (V02) |
| T04 | Passes (V03) |
| T05 | Not testable on the capture (no withdrawn version on the feed) |
| T06, T07 | Passes in part (V04); same-PR rollup per workflow |
| T08 | Deferred (HS-02) |
| T09 | Deferred (HS-06; CI-owned BL-765, BL-771) |
| T10 | Rejected: no stage field (HS-03) |
| T11 | Deferred (HS-13) |
| T12, T13 | Prototype POSTs are no-ops; real app confirms. Pause scope already stated (v6) |
| T14 | Not testable on the capture |
| T15, T16 | Passes (v6 help text) |
| T17 | Passes for the captured scope; overlap case deferred (HS-14) |
| T18 | Passes (V05) |
| T19, T20, T21 | Deferred (HS-14) |
| T22 | Not testable: release detail tabs are not in the capture |
| T23, T24 | Deferred (HS-11) |
| T25 | Not testable on the capture (one project) |
| T26 | Mobile 390 and 1440 checked by precheck; keyboard and 200% zoom not run |
