# Approval record: finished factory spec and control centre prototype

## Current approval (supersedes the first)

Approved by nachi in the project thread, 2026-12-08 07:55 UTC (message "Approved"), after he asked "Are all of my stages covered?" and was offered stage tags on cards (recommended) or eight lanes; the approval was taken as covering the kanban board and the stage tags.

- Prototype: `docs/prototypes/factory-board/factory-board-prototype.html`, SHA-256 `11be2f48006a07d9a99631ae9604d8326bda84ae7ff878641c3695a1180f3d1e`, git commit `02623fb2` (Home is one screen: state line, To do inbox, four-lane kanban board with stage tags, three numbers; everything else behind Details).
- Spec revision 4: `docs/factory/vision/SPEC.md` (6.1 and 6.2 rewritten for this layout), with GAP-ANALYSIS.md and ROADMAP.md.
- Research: `docs/prototypes/research/factory-simplify.md` (incl. kanban addendum).
- Independent reviews of this lineage: `docs/prototypes/reviews/factory-board-v4-r1.md`, `v4-r2.md`, `v5-r1.md`, `v5-r2.md` (0 blockers each; all majors fixed). The final change (stage tags) had no new independent review; the full automatic test suite passes on this file (213 review-fix checks, 113 simple-Home checks, 156 contrast checks).
- Decisions: round R1, `.forge/factory-complete/decisions/R1.answers.json`.

What this unblocks: ROADMAP release 1 (W1 to W6, W12), only through `delegate` and `hub-delegate` on nachi's PC. W6 builds the board from this prototype. Not approved: autonomy above L3, and the open minors listed in `docs/prototypes/factory-board/ITERATION-2.md`.

## Earlier approval (superseded)

2026-12-08 04:11 UTC, prototype SHA-256 `f92dcafb0f5b428fd4ae1c018e94a44c41317e2062176602a7a1335d94b60e61` (commit a2b9313b), the eight-page version. nachi then found it too complicated; this approval was reopened and replaced.
