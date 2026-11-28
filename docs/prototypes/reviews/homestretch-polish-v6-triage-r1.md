# Homestretch polish v6, triage of round 1

Review: `homestretch-polish-v6-r1.md` (fresh Sonnet goldfish). 19 findings: 1 blocker, 8 major, 10 minor.

| # | Finding | Decision | Reason |
|---|---|---|---|
| 1 | Banner says failing, rows say Running, "Failing for" empty | Fixed | The cell now reads "failed <age>" while a re-check runs; the verdict no longer repeats the age. |
| 2 | "Needs you" rows have no next step (blocker) | Deferred (HS-06) | The Dependabot refusal is CI-owned (BL-765, BL-771). Per-item impact and next step needs data the app does not collect. |
| 3 | "Verified" next to a failed code check | Fixed | Feed line tooltip: Verified is the release's own smoke test and says nothing about code checks on that commit. |
| 4 | Hold started but "No hold is active" | Rejected | Prototype POSTs change nothing; the real app lists the hold. |
| 5 | Waiting times differ across screens | Rejected | Different measures: median over history (Machines, Runs) against this job's enqueue-to-claim time (Queue). |
| 6 | Release details and PR 490 are dead ends | Rejected | The prototype capture does not include those records. The real app reads them. |
| 7 | PR 493 run page repeats the failure in four places | Deferred | Run-page cards are outside this review's scope (Overview and Queue). |
| 8 | Activity says drained, Machines says accepting | Rejected | Real data: the last drain was resumed a day ago. Old rows lack a "why". Not an Overview or Queue change. |
| 9 | Jargon (slot, shard, allow-list, drain, rc, stable, feed) | Deferred | Added to KNOWN-CONFUSIONS; copy pass is a separate item. |
| 10 | Promote and withdraw are PowerShell only | Rejected | Real constraint (signing passphrase). Stated plainly on the page. |
| 11 | "Check again" shows no new time | Deferred | Needs the real re-check result; prototype shim returns the capture. |
| 12 | Pause the queue does nothing | Rejected | Prototype only. |
| 13 | Look-alike links and labels | Rejected | Minor; links go where their titles say. |
| 14 | Slots repeated in Machines and Queue folds | Deferred | Minor; folds are collapsed on first load. |
| 15 | 18/9 against 23/3 do not add up | Rejected | Different measures: the shadow comparison against GitHub-only and PC-only counts. |
| 16 | Run-page order labels wordy | Deferred | Run page out of scope. |
| 17 | Names differ across screens | Deferred | Cross-screen naming pass, backlog. |
| 18 | Appearance panel long | Rejected | Prototype-only panel. |
| 19 | Relative and absolute times mixed | Deferred | Minor; backlog. |

Round 1 done. Precheck after fixes: 120 words, 0 FAIL.
