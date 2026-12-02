# Homestretch polish v8, triage of round 1

Review: `homestretch-polish-v8-r1.md` (fresh Codex reviewer, one round only). 22 findings. v8 changed only the Overview (verdict title, branch table, open pull request table with search, scope note). Almost all findings sit on run pages, Releases, Queue, Machines and Holds, which v8 did not touch, or are prototype-data limits. No code change after this round.

| # | Finding | Decision | Reason |
|---|---|---|---|
| 1 | "Verified" against failed code checks | Rejected (done v6) | Tooltip says verified is the release smoke test only. |
| 2 | PR 485 has only "Log", no way to grant permission | Deferred (HS-06, HS-12) | CI-owned rule (BL-765, BL-771). |
| 3 | PR 493 cause and fix unclear | Deferred (HS-06) | Run page content. |
| 4 | Several failures, which first | Deferred | Run page. |
| 5 | Local failed, GitHub passed unexplained | Deferred (HS-02) | Same-commit comparison needs data. |
| 6 | Promote needs PowerShell and passphrase | Rejected | Real constraint (signing passphrase). |
| 7 | Promote may build a newer commit than the rc | Rejected | True and stated plainly; it is the real policy. |
| 8 | Release details tab empty | Rejected | Prototype data lacks it. |
| 9 | PR 490 run not readable | Rejected | Prototype data lacks that run. |
| 10 | Queue shows no step inside a running job | Deferred (HS-03) | No stage field in the queue record. |
| 11 | Group and step wording on the run page | Deferred | Run page naming. |
| 12 | Stable feed unreachable, no next step | Deferred (HS-07) | Needs data the app does not collect. |
| 13 | Pause click shows no change | Rejected | Prototype only, nothing is paused. |
| 14 | "Drain" jargon | Deferred | Machines copy pass (KNOWN-CONFUSIONS). |
| 15 | Add a machine needs token and command | Rejected | Real constraint. |
| 16 | "Other conditions can still block Promote" unnamed | Deferred (HS-01) | Needs the promotion policy as data. |
| 17 | Lower "Releases" and "Queue" headings expand instead of navigate | Rejected | They are folds with a link inside; same pattern as the other folds. |
| 18 | Check bars have no legend | Rejected | Tooltip names order, colours and window; a visible legend would add words. |
| 19 | "Who may build what" too wordy | Deferred | Machines screen. |
| 20 | "Queue order and commands" too wordy | Deferred | Queue help; collapsed already. |
| 21 | Promote instructions too wordy | Deferred | Releases screen. |
| 22 | Coverage incomplete | Noted | Reviewer states its limits. |

First-screen words: reviewer estimate 170, precheck count 197 against the 120 budget. The pull request table (asked for by the role-based review) is the extra. Reported to nachi as a trade-off.

New in this round for v8 itself: nothing in the Overview changes was flagged as confusing. The reviewer read the verdict as "Something failed, two things are re-checking, and two pull requests need attention", which matches the new wording.
