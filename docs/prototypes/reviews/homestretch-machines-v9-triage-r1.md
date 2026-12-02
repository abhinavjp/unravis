# Triage, homestretch-machines-v9, round 1

Review: `homestretch-machines-v9-r1.md` (Codex, unchanged). Scope of this prototype: the Machines "Not accepting" state and its start/stop controls. Screens not touched by v9 (Overview, Runs, Releases, Holds, Activity) were already approved in v8; findings about them are rejected here and stay with the v8 backlog.

| # | Finding | Decision |
|---|---|---|
| 1 | "Needs you" next to "resumes by itself" | Rejected: the Overview row is unchanged from approved v8. Text now says what to do ("Accept jobs during release") only on Machines. |
| 2 | "Accepting runs" vs "local (paused)" in waiting rows | Fixed: in the accepting states the waiting rows now say "Waiting for a free slot on local (2 of 2 slots busy)". |
| 3 | "Accept jobs now" while both slots busy | Fixed: button renamed "Accept jobs during release"; the confirm says a waiting job starts only when a slot is free. |
| 4 | Shared CPU, disk, network not explained | Fixed: confirm says "both may run slower". |
| 5 | "every machine on this PC" | Fixed: "Running jobs are not cancelled. This is the same as pausing the queue on this PC." |
| 6 | "pause file" | Fixed: now "You paused this PC by hand." No file named on screen. |
| 7 | Machine paused vs queue paused | Fixed: queue warning and machine card both say "paused by hand on this PC"; Resume and Start accepting do the same thing (one PC). |
| 8 | Drain vs Stop accepting | Rejected for v9: Drain is an existing v8 control. Open question for the build: add one line under Drain. |
| 9 | Passed banner vs Needs you | Rejected: unchanged v8 Overview. |
| 10 | Run not in prototype data | Rejected: prototype-only (captured data holds a few runs). Real app reads any run. |
| 11 | Feed not reachable | Rejected: unchanged v8. |
| 12 | Branch, full check jargon | Rejected: unchanged v8; beginner-copy pass is a separate backlog item. |
| 13 | GitHub agrees? blanks | Rejected: unchanged v8 (HS-09). |
| 14 | Idle vs push running | Rejected: unchanged v8. |
| 15 | Who may build what paragraph | Rejected: unchanged v8. |
| 16 | Activity intro | Rejected: unchanged v8. |
| 17 | Check bars | Rejected: v6 tooltip already explains them. |
| 18 | Demo box covers rows | Rejected: prototype-only bar, not in the real app. |

Round 2 uses a new reviewer on the rebuilt file (`homestretch-machines-v9-r2.md`).
