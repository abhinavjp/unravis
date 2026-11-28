# Homestretch polish v7, triage of round 1

Review: `homestretch-polish-v7-r1.md` (one goldfish pass, run through Codex `gpt-6.1-terra`, medium, to save tokens; usage limit allows one round only). 20 findings: 2 blocker, 14 major, 4 minor. Reviewer counted about 125 words on the first screen; precheck measures 120.

No code change in this round. Every finding either repeats a v6 round, sits on a screen v7 did not change, or would add words to a first screen already at its 120-word budget.

| # | Finding | Decision | Reason |
|---|---|---|---|
| 1 | PR 485 permission row ends in "Log" (blocker) | Deferred (HS-06, HS-12) | CI-owned approval path (BL-765, BL-771); same as v6 r1 #2. |
| 2 | PR 493 failure has no corrective action (blocker) | Deferred (HS-06) | Run-page content; cause is in the log; same as v6 r2 #4. |
| 3 | Branch failing beside "rc verified, stable unknown" | Deferred (HS-01) | Readiness rule needs policy as data. |
| 4 | Stable unknown, retry only | Rejected | Real state: feed unreachable from this PC. "Check again" is the one action. |
| 5 | "How to promote / withdraw" unavailable | Rejected | Real constraint (signing passphrase); hover says why. |
| 6 | Seven future jobs have no names | Rejected | Real: names exist only after jobs start. Said on screen. |
| 7 | Exit code and test name in the log | Rejected | Raw log text, shown as recorded. |
| 8 | "Local failed, GitHub passed" | Deferred (HS-02) | Same-commit comparison. |
| 9 | "Running" beside "failed 18 h ago" | Rejected | v6 round 1 design: a re-check is running after a failure; both facts shown. |
| 10 | Bars under "Checks" have no key | Rejected | Tooltip names order, colours, window (v6, v7). A visible key adds words past the budget. |
| 11 | Verified, rc, stable need outside knowledge | Deferred | Jargon pass (KNOWN-CONFUSIONS). |
| 12 | Release step names | Deferred | Releases screen copy. |
| 13 | "newer head arrived" | Deferred | Cross-screen naming (HS-10). |
| 14 | Runs 672 against 90 against 90 of 672 | Deferred (HS-05) | Count scopes. |
| 15 | "Rules and drain" | Deferred | Machines copy, out of scope. |
| 16 | "Other conditions can still block Promote" | Deferred (HS-01) | The conditions are the readiness rule. |
| 17 | Mobile shows an icon for Appearance | Rejected | Existing icon-only pattern on narrow screens; has a title. |
| 18 | Mobile hides "Failing for" and "Checks" | Rejected | Deliberate narrow-screen layout; desktop wins (owner rule 22 Nov). |
| 19 | Machines intro too long | Deferred | Machines screen, out of scope. |
| 20 | Activity intro too long | Deferred | Copy pass; one sentence kept for first-time users. |

One round done. Precheck unchanged: 120 words, 0 FAIL.
