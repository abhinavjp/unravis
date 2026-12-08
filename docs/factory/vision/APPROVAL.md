# Approval record: finished factory spec and control centre prototype

Approved by nachi in the project thread, 2026-12-08 04:11 UTC (message "Approved"), after the delivery of 2026-12-07 22:32 UTC.

- Prototype: `docs/prototypes/factory-board/factory-board-prototype.html`, SHA-256 `f92dcafb0f5b428fd4ae1c018e94a44c41317e2062176602a7a1335d94b60e61` (git commit a2b9313b).
- Spec revision 3: `docs/factory/vision/SPEC.md`, with GAP-ANALYSIS.md and ROADMAP.md (commit 37bd2278).
- Reviews: `docs/prototypes/reviews/factory-board-v4-r1.md`, `factory-board-v4-r2.md` (0 blockers each; 27 majors fixed; no third review by pipeline limit). Evaluator reports in `docs/factory/vision/reviews/`.
- Decisions: round R1 answers in `.forge/factory-complete/decisions/R1.answers.json` (Q1 read-only, Q2 hub and PC, Q3 ceiling L3, Q4 minimal interrupts, Q5 reserve 10%).

What this unblocks: ROADMAP release 1 (W1 to W6, W12), implemented only through `delegate` and `hub-delegate` on nachi's PC. Not approved by this record: any higher autonomy than L3, the L4 and L5 questions, and the seven unfixed minor findings in `docs/prototypes/factory-board/ITERATION-2.md`.
