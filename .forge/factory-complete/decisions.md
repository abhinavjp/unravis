# Decisions: factory-complete

Binding record. Source: decision round R1 (`.forge/factory-complete/decisions/R1.answers.json`, nachi 7 Dec 2026 18:22 UTC) and nachi's own messages. Every answer took the recommendation.

## D-1 Live checks (FAC-Q1)
Claude may run read-only live checks and tick backlog items only with attached evidence. Anything that writes or needs his hands is a "you" action. Affects REQ-029.

## D-2 Transports (FAC-Q2)
Hub Claude lanes for judging jobs (transport A) and a headless Claude session on his PC for implementation and live checks (transport B). The GitHub-workflow transport D is a later option once its cost is known; a polling standing session (C) is rejected. Affects REQ-026, REQ-028.

## D-3 Autonomy ceiling (FAC-Q3)
Ceiling L3 (merge to develop by the guard) with the exclusion list, 10 correct plans in shadow and an Opus review before it can switch on. L4 and L5 need separate approvals. Affects REQ-031, REQ-032.

## D-4 Interrupts (FAC-Q4)
Minimal: the desk shows decisions and health only, plus one daily summary. Affects REQ-019, REQ-022.

## D-5 Usage reserve (FAC-Q5)
Keep 10% of the hub Claude-lane usage free, using the hub proxy and labelling it a proxy. Affects REQ-009, REQ-026.

## D-6 Prototype approval (8 Dec 07:55 UTC)
The simplified four-lane kanban control centre with stage tags (sha256 11be2f48006a07d9a99631ae9604d8326bda84ae7ff878641c3695a1180f3d1e) and spec revision 4 are approved. Record: docs/factory/vision/APPROVAL.md. The stage-tag change had no new independent review; this is stated there.

## D-7 Execution mandate (8 Dec 09:51 UTC, "Finish the Autonomous Software Factory") and planning-first order (8 Dec 09:59 UTC)
Complete the factory through the approved roadmap and the Forge pipeline; groom, spec and plan first with detailed work packages, a dependency graph, readiness for parallel execution and deterministic eval criteria; then implement. Implementation only through delegate and hub-delegate on his PC; verify their output independently; keep the autonomy ladder, shadow periods, merge exclusions, PAUSE and authority boundaries; never activate higher capabilities before their evidence and approvals.

## D-8 Standing rules that bind this plan
Blanket approval for routine steps (push, merge to develop, builds, rc releases via the release scripts); stop only for the signing passphrase, Windows UAC, secrets or deleting user data. Prototype first for any UI change. UI parity: a UI feature needs a CLI and MCP twin. Housekeeping: clean up own temp files and worktrees. No model identifiers in commits or PRs.
