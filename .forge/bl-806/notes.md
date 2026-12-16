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

## Review round and gate (2026-12-17)

An independent fresh-context review read the whole packet and said "accept with fixes"
(`.forge/bl-806/review-independent.md`). Its one SHOULD — row 21 cited `internal/blackbox/sample.go:40-45` (CPU and memory
fields) for the recordings-volume free space it means, which is `DiskFreePct` at `sample.go:47` — is fixed, and its two NOTEs
(the Kit caches are still reachable in the branch history; the verifier checks bounds, not content) are now stated in the
document and in `primary-sources.md`. `verify.mjs` still passes with all six mutants rejected.

First gate run, `bash tools/ci/prepush.sh` in a detached **LF** worktree at `00cbf2998`, while a second gate and several
`go test` runs shared the machine: steps 1, 2, 3, 7, 8, 11, 13, 14, 15 and 16 ok; 5, 6, 10 and 12 skipped (no Go, module or
web file changed); **step 4 FAILED** on `node tools/ci/test-prepush-result.mjs` and **step 9 FAILED** (`9 failing, 39 in
baseline, 6 new`). Logs: `gate-prepush-lf-first-run.log`, `gate-result-first-run.json`.

Neither failure can come from this branch, which changes no Go file (`git diff --name-only origin/develop...HEAD -- '*.go'`
prints nothing) and no tooling file:

- `node tools/ci/test-prepush-result.mjs` **passes alone** at the same commit in the same worktree — 20 tests, 0 failed,
  30.8 s (`tool-prepush-result-alone.log`). The gate runs its tool tests six at a time and retries a failed one once; both
  attempts were made while a second gate was running the same pool on the same machine.
- Step 9's named new failures were `TestClumsyStopInTheMiddleOfWritingLeavesWholeLinesAndACleanManifest` ("only 1 ticks
  finished collecting, want 3") and `internal/localci.TestAgentRunsRequestsAndRespectsSlots`. The first also failed in the
  SWP-1126-5 gate, a second branch that likewise changes no Go file, and passes alone on clean `origin/develop` `f870063c8`
  (`1/1` and `3/3`, `external/evidence/clean-f870063c8-two-tests-*.log`).

The gate is re-run on a quiet machine; no gate pass is claimed until then.

## Second gate run (2026-12-17, quiet machine)

`bash tools/ci/prepush.sh` again in the same LF worktree, at `e017858c1`, with no other gate on the machine
(`gate-prepush-lf-run2.log` is kept outside the repository at `../gate-bl-806-run2.log`).

- **Step 4 now passes**: `tool tests: 80 ok (57 skipped: identical inputs to a recorded pass), 0 failed, wall 220.92 s`. The
  first run's step 4 failure was the second gate sharing the machine.
- Steps 1, 2, 3, 7, 8, 11, 13, 14, 15 and 16 ok; 5, 6, 10 and 12 skipped (no Go, module or web file changed).
- **Step 9 still FAILS**, and the set of "new failures" is different from the first run: this time
  `internal/blackbox.TestClumsyStopInTheMiddleOfWritingLeavesWholeLinesAndACleanManifest` ("only 1 ticks finished collecting,
  want 3"), `internal/secretscrub.TestMaskHostileInputIsFast`, `tools/ops-spike/jobspike.TestWindowsReader/scheduled-interactive`
  and the packages `internal/blackbox`, `internal/localci`, `internal/pipesec`, `internal/remote/sshdirect`, `internal/server`
  and `internal/setup`. The first run named `TestClumsyStopInTheMiddle…` and `internal/localci.TestAgentRunsRequestsAndRespectsSlots`
  and the packages `internal/blackbox`, `internal/localci`, `internal/server` and `internal/setup`.

The set moves from run to run on branches that change no Go file at all, which is what a timing-sensitive suite on a busy
Windows host looks like; the whole-repository run on a clean checkout of `origin/develop` `f870063c8` is the comparison that
settles it (`external/evidence/clean-f870063c8-all.log`). No gate pass is claimed.
