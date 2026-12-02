# Triage, homestretch-machines-v9, round 2

Review: `homestretch-machines-v9-r2.md` (Codex, new reviewer, unchanged). Scope: the Machines "Not accepting" state and its start/stop controls. Screens v9 does not touch were approved in v8; findings about them are rejected and stay with the v8 backlog. No third round (limit is two).

| # | Finding | Decision |
|---|---|---|
| 1 | "Needs you" says it resumes by itself | Rejected: Overview unchanged from approved v8; the row links to Machines, where the action is. |
| 2 | "Release is running" unexplained | Fixed: "Release 0.1.0-rc.70 is running here: Unravis is publishing a new version." |
| 3 | Start accepting, but slots stay busy | Fixed: note under the button, "Waiting jobs start as slots free up." Same line in the release confirm and the override note. |
| 4 | "Wait for the release" does not say it stops accepting | Fixed: "Stop accepting until release ends". |
| 5 | Waiting rows say "queue is paused" in the hand state | Fixed: rows say "You paused this PC by hand. Nothing new starts until you start accepting." |
| 6 | Drain needs `unravis-ci serve`, no place to run it | Rejected for v9: existing v8 control. Build question: say one line under Drain how it differs from Stop accepting. |
| 7 | Drain is a no-op in the prototype | Rejected: prototype-only. |
| 8 | Run links unreadable | Rejected: prototype data holds a few runs; the real app reads any run. |
| 9 | "Fast gate" vs "full check" | Rejected: unchanged v8. |
| 10 | "Passed" next to a stopped machine | Rejected: unchanged v8 Overview. |
| 11 | Feed not reachable, no next step | Rejected: unchanged v8 (HS-11). |
| 12 | Promote needs PowerShell | Rejected: unchanged v8; the real action is a CLI today. |
| 13 | "Fit and permission" paragraph | Rejected: unchanged v8 text. |
| 14 | Add a machine needs agent and token | Rejected: unchanged v8. |
| 15 | Disk flips unknown/ok with state | Rejected for v9: existing real-UI rule (`app.js`: disk is "ok" only when the machine is ready). Build question: show "not checked" while paused. |
| 16 | Stop confirm repeats "not cancelled" | Fixed: one sentence, "Jobs running now finish and are not cancelled." |
| 17 | Accept confirm is a paragraph | Fixed: three short lines. |
| 18 | Check bars unexplained | Rejected: v6 tooltip explains them. |
| 19 | Runs 701 vs All 30 | Rejected: unchanged v8. |
| 20 | Holds jargon | Rejected: unchanged v8. |

Also changed: dropped "same as pausing the queue" from the stop confirm (the waiting rows and queue warning now carry that link). First screen is 178 words (budget 120; v8 approved at 197).
