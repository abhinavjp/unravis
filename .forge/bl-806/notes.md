# BL-806 documentation correction

## Goal
Verify the existing 100-row Brent Ozar catalogue against primary sources and current Unravis code; re-score SQL coverage without claiming equivalent diagnosis or live proof from collection alone.

## Current
Worktree: external/bl-806, factory registration already committed at 409cebb58. Catalogue exists; backlog still describes the separate matrix re-score as unfinished. Proposed scores supplied in the task are hypotheses, not evidence.

## Acceptance
All 100 numbered rows unique and individually sourced; eight groups counted separately. Each score names current code evidence or a checked absence. Collection, equivalent alert, external readback, and live proof remain distinct. Matrix edits confined to section 0 and SQL summary/rows. Commit actual deterministic red/green and final full prepush evidence. Do not tick backlog.

## Failure and scope boundaries
No server/database access, push, PR, merge, authentication/settings changes, product code, external/PROGRESS.md, docs/BACKLOG.md, baseline/generated-output changes, release/localci/factory tooling changes, dispatcher attestations or manual state JSON. SQL statement text and object names must not be exposed externally. In-flight claude/bbx-sqlread intent is not current implementation. Source ambiguity and unproved live behavior remain explicit gaps.

## Sources
Verify First Responder Kit commit 94c281ae29c042330ccf71246090bc4267caae7c: priority catalogues, README, sp_Blitz.sql, sp_BlitzFirst.sql, sp_BlitzIndex.sql. Verify relevant Microsoft Learn DMV, counter and XE scalar timestamp documentation. Current code is read-only evidence.

## Reuse map
- docs/research/blackbox-sql-vs-brent-ozar.md: extend the merged catalogue, not a second catalogue.
- docs/blackbox/COVERAGE-MATRIX.md: small section 0 and SQL-only correction, no other area re-score.
- internal/blackbox SQL collectors and internal/server readback: inspect, do not alter.
- tools/ci/prepush.sh and existing matrix checks: reuse unchanged; a .forge-only verifier may check documentation evidence.

## Plan
1. Read repository requirements and inspect existing catalogue/matrix/current collectors and readback.
2. Create an evidence-only verifier and record its initial failure on stale documentation.
3. Verify pinned primary checks and current projections; revise catalogue and minimal SQL matrix text.
4. Run deterministic checks to green, commit docs and evidence, run full prepush after that commit with a long timeout and record actual outcome.
5. Return scope, pins, gaps and a suggested unticked backlog line to the coordinator for independent review.

## Applicability
Help: NA — documentation correction, no product capability or command.
What's New: NA — no feature announcement.
UI: NA — no screen or flow change.
CLI: NA — no command or readback change.
MCP: NA — no tool or schema change.
CodeMode: NA — no capability or typing change.
Security: NA for implementation change — existing statement-text/object-name boundary is audited and preserved; no access or credentials requested.
Windows: NA for product behavior — documentation/verifier only; run checks in the existing Windows Git Bash environment.
Footprint: NA for product footprint — no binary, agent, service, collector or generated assets change; only small documentation evidence.
