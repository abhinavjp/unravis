# Homestretch branch runs: triage of goldfish round 1

Source: `homestretch-branch-runs-r1.md`. One in, one out.

| # | Finding | Verdict | Why / change |
|---|---|---|---|
| 1 | Dead ends: log not captured, run not in prototype data | Fix | Prototype-only gap. Friendly note says the prototype holds a few real runs; links to latest develop and master run. Real app has the full logs. |
| 2 | "exit code 1" cards say the same | Reject | Pre-existing run page, outside this change. Backlog. |
| 3 | "Open latest" vs branch link vs "Re-checking" go to different places | Fix | Rename to "Open latest run" so it differs from the branch link. |
| 4 | Banner step vs "Failed first" log panel | Reject | Pre-existing run page. Backlog. |
| 5 | Chip counts do not add up (no Stopped chip) | Fix | Add Stopped chip to the branch page. |
| 6 | Tag rc.75 on failed check vs "verified" | Reject | Pre-existing Overview and Releases. Backlog. |
| 7 | Checks bars have no legend | Reject | Pre-existing Overview. Backlog. |
| 8 | "Fast gate" and "Full CI" unexplained | Fix | Tooltips on the two names on the branch page. |
| 9 | Long repeated "Where it failed" text | Reject | Pre-existing Overview. Backlog. |
| 10 | Passed and running run pages have no next action | Reject | Pre-existing run page. Backlog. |
| 11 | Overview tab stays highlighted on a branch page | Reject | By design: a branch is reached from Overview. |
| 12 | Step "Every gate passed" shown as failed | Reject | Pre-existing real step name. |
| 13 | Jargon: local, slot, Holds | Reject | Pre-existing. |
| 14 | Relative vs absolute times | Reject | Pre-existing. |
| 15 | Empty PR cells | Reject | Pre-existing Overview. |
| 16 | Appearance panel too big | Reject | Pre-existing. |
| 17 | Narrow screen tab wrap | Reject | Pre-existing; desktop first. |

Also added (from the story test): a sentence for the running state on the branch page, and a "Showing N of M" line when a filter is on.

Rejected items go to `docs/prototypes/KNOWN-CONFUSIONS.md`.
