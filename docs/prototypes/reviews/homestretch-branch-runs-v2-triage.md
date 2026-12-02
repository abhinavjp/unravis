# Triage: Runs screen with branch filter, goldfish round 1

Note: the saved r1 file condenses the story-test table; the findings, tasks and word lists are as the reviewer wrote them.

Scope of this slice: the branch click opens Runs with a branch filter. Findings about older screens are logged, not fixed here.

| # | Verdict | Reason |
|---|---|---|
| 1, 2 | Rejected, prototype limit | Only a few real logs are captured. The real app opens every log. The prototype already says so. |
| 3 | Part fixed | Dead-end rows are the same limit. The run page breadcrumb now returns to the branch (Runs / develop / run), so back goes to develop only. |
| 4 | Fixed | The branch verdict line now ends with "Open the failed run" when develop or master is failing, or re-checking after a failure. |
| 5 | Fixed | Same link: the verdict points at the failed run, not only the running one. |
| 6, 13, 15, 16, 17 | Out of scope | Existing run-page wording and layout. Logged for a separate run-page pass. |
| 7 | Fixed | "Latest per PR or branch" is hidden on a branch view and ignored there, so the failure cannot vanish. |
| 8, 9, 10, 14, 19, 21 | Out of scope | Existing Overview wording (Checks bars, job names, banner). Logged. |
| 11 | Out of scope | Releases wording on Overview. Logged. |
| 12 | Real-build item | The prototype filters only loaded runs. The real `/api/runs` gets a `branch=` filter so counts are true. |
| 18, 20, 22, 23 | Out of scope | Existing Runs menu, Machines figure, run title, mobile layout. Logged. |
| 24 | Part fixed | Switch links no longer look underlined. The chip stays: it is the clearable filter, the switch is the quick hop between branches. |

Reviewer answers on the three tasks: develop is "not confirmed fine, a new check is running" (correct). Master: which job and step, but the log is a prototype limit. Branch route: found and returned without help.

## Round 2

- 13 Fixed: the plain Runs screen now shows the same "All runs / develop / master" switch, so the branch view can be reached from the Runs tab too.
- 3 (bars) Already handled: bars now open the branch's runs.
- 1, 2 Prototype limit (captured logs only).
- 4, 5, 6, 7, 8, 9, 10, 11, 12, 14-26 Out of scope: existing Overview and run-page wording, logged for a later pass.
- The reviewer found no new problem with the branch filter itself: found it, used it, got back.
