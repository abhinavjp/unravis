# Homestretch polish v6, triage of round 2

Review: `homestretch-polish-v6-r2.md` (new fresh Sonnet goldfish). 29 findings. Most repeat round 1 or sit outside Overview and Queue (run pages, Releases, Machines, Activity) which this review did not change. No code change in round 2: the first screen is at its 120-word budget, so adding words to answer a finding would break it.

| # | Finding | Decision | Reason |
|---|---|---|---|
| 1 | Banner "re-checking" vs rows; no action (blocker) | Deferred (HS-01, HS-06) | Round 1 already put "failed <age>" in the branch row. The real state is failed, then re-running; the banner says so. A "ship / do not ship" rule is the readiness item (HS-01), not a UI-only rule. |
| 2 | Verified vs failed code check | Rejected (fixed r1) | Tooltip added in round 1; the details line already separates the two. |
| 3 | PR 485 no way to allow | Deferred (HS-06) | CI-owned (BL-765, BL-771). |
| 4 | PR 493 no action, flaky or real | Deferred (HS-06) | Run-page content, out of scope. |
| 5 | "Failed first" vs banner job | Deferred | Run page. |
| 6 | linux-gates log not captured | Rejected | The real log was not captured for that step; honest message. |
| 7 | Stopped runs not readable | Rejected | Prototype data lacks those runs. |
| 8 | Release details tabs empty | Rejected | Prototype data lacks them. |
| 9 | "Check again" shows no result | Deferred | Needs the real result; shim returns the capture. |
| 10 | 9 disagreements opens 5 | Deferred (HS-02, HS-05) | Same-commit comparison and count scopes. |
| 11 | Jargon | Deferred | In KNOWN-CONFUSIONS; copy pass separate. |
| 12 | Cancel, Stop, Stopped, Replaced | Deferred | Cross-screen naming pass. |
| 13 | Two commands to bring a machine back | Deferred | Machines screen, out of scope. |
| 14 | Activity drained vs Machines accepting | Rejected | Real data: resumed a day later; not Overview or Queue. |
| 15 | Promote is PowerShell only | Rejected | Real constraint (signing passphrase); stated plainly. |
| 16 | Project menu icon, "All projects" | Rejected | Existing behaviour; not in scope. |
| 17 | Pushes bars no legend | Rejected | Tooltip added in v6 (O09); a visible legend would add words past the budget. |
| 18 | Pause, Cancel show "nothing was changed" | Rejected | Prototype only. |
| 19 | Waited vs 0 s median | Rejected | Different measures (this job against history median). |
| 20 | Retry vs Re-run | Deferred | Run page buttons are "later" with tooltips (X01). |
| 21 | Appearance panel long | Rejected | Prototype-only. |
| 22 | Promote popup wordy | Deferred | Releases screen. |
| 23 | "Every gate passed" step failed | Deferred | Run page naming. |
| 24 | Step time vs job time | Deferred | Run page. |
| 25 | Latest-per-PR toggle changes counts | Deferred (HS-05) | Count scopes. |
| 26 | Releases fold has no summary | Rejected | The feed line under the verdict carries rc and stable; a second summary would repeat it and add words. |
| 27 | "?" only shows shortcuts | Deferred | Not in scope. |
| 28 | Hold with no reason shows a hint | Deferred | Holds form, out of scope. |
| 29 | Typed address gives "No such page" | Rejected | A file:// prototype artifact; the real app routes direct links. |

Two rounds done. Remaining findings are either outside Overview and Queue, prototype-only, or backlogged (HS-01 to HS-08).
