# Evaluator R2 changes applied to prototype v3 (7 Dec)

Source: the 12 "minimum changes" relayed by the vision thread (the file `docs/factory/vision/reviews/evaluator-r2.md` was not yet on the remote when this was done). No goldfish round 3 (pipeline stop rule).

| # | Change | Result |
|---|---|---|
| 1 BLOCKER | Merge state resolved by item from `evidence.json` (`items.merged`), not only by `links.pr` | The 3 merged PRs (741, 769, 754) leave "Failing". New group "Merged, checks open" (6 items); the real verdict reads "Needs attention. 6 merged with open checks."; Stuck still 13 (6 + 7 finished, not moved); tooltip and Stuck panel give the split |
| 2 | Decision page linked as sibling `factory-decisions-round.html` (a real link, opens in a new tab) | Needs the vision thread to place that file next to the HTML |
| 3 | Every gate tagged observed, attested or owner (SPEC 2.2), with a one-line key | Done in the item story |
| 4 | Removed "on this PC", "Sonnet", "never Opus", "nothing goes to the cloud" from the page, prompts and help; transport is said to be undecided | Done |
| 5 | "Hub jobs accepted first time" renamed "Hub jobs accepted"; note says redone jobs are included | Done |
| 6 | "since 26 Nov" and "nobody was told" removed from the optional-check preview | Done |
| 7 | New Proof row "Local dev run: 8 to 10 min vs 5 min" (SPEC S3, not measured by the board) | Done |
| 8 | New previews 11 "Cloud work not visible" and 12 "Several problems at once" (one verdict, what needs you first, each problem with its action) | Done |
| 9 | "Handled" counts events a tool recorded only; tooltip says so; "advanced" now counts only tool or auto events (real value 0) | Done |
| 10 | Preview numbers in Proof carry "(sample)" per row; Usage tab titled "Hub Claude usage (a proxy)" | Done |
| 11 | Free-text chips Direction, Feedback, Nudge | Done |
| 12 | Evidence tab names its ref: "Counted on origin/develop at <time> (evidence.json)" | Done |

Final auto gate after these changes: precheck 0 FAIL, 43 clicks none dead, no console errors, first screen 120 words; contrast 0 violations over 38,564 text runs (13 states x 6 tabs, light and dark, panels); no page errors in any state. Impeccable and AI Slop read-through: unchanged (flat rows, no cards, no gradients or side borders, drawn icons, one filled button style); new elements are small plain-text tags (`observed`, `attested`, `owner`) and a bold problem line in the multi-problem verdict.
