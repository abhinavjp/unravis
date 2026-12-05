# Branch-runs prototype, round 2 triage (2026-12-02)

Reviewer reply saved unchanged in `homestretch-branch-runs-r2.md`. Round 2 is the last round.

| # | Finding | Decision | Note |
|---|---|---|---|
| 1 | Headline "develop"/"master" open a run, table links open the branch page | Fix | Headline branch names now open the branch page; "re-checking" still opens the new run. |
| 12 | Branch page says only "Running", not that the last full check failed | Fix | Running branch page now says "The last full check failed N ago. A new full check is running now." and names Full CI as the one that counts. |
| 2 | Log and PR rows are dead ends | Reject | The prototype holds only the real logs captured for a few runs; the real app opens every log. The message says so. |
| 3, 3a, 4, 5, 6, 7, 14, 15, 16, 17 | Run page cards, repeated failure text, hidden jump, footnote, group labels, hatched bars, log buttons | Reject | Existing run page, not changed by this slice. Backlog. |
| 8, 18, 19, 20 | Needs-you copy, Local vs GitHub wording, stray sentence, top-bar counts | Reject | Existing Overview and top bar. Backlog. |
| 9 | Jargon on Fast gate, Full CI | Covered | Branch page tooltips from round 1, plus the new health sentence naming the full check. |
| 10, 11, 21, 22 | Checks bars legend, step wording, Machines page number, time styles | Reject | Existing screens. Backlog. |
| 13 | Release title vs "Full CI" | Reject | Existing run page, real release names. Backlog. |

No third round. Rejected items are in `KNOWN-CONFUSIONS.md`.
