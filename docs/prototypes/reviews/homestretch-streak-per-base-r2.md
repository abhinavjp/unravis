GOLDFISH REVIEW, round 2
Reviewer: claude-sonnet-5-5, effort: medium

## Tasks
1. Partly: The collapsed row "Local checks 20 agree, 6 disagree" reads as the 20 needed being met; opening it shows "All branches 1 of 20", "Into develop 1 of 20", "Into master 0 of 20" and "GitHub decides merges until 20 pull requests in a row agree. Until then these checks only advise." Which row must reach 20 is not stated. In the gate-met example the collapsed line still says "20 agree, 6 disagree" and "may now decide merges" gives no sign of how the switch happens.
2. Partly: "Into master 0 of 20" says "None yet: the newest one disagrees, or there is none." Two reasons, none chosen, no action. "Newest first, until the first disagreement" implies a newer matching pull request raises it. All branches and Into develop are also low with no reason.
3. Partly: "See 6 disagreements" opens Runs with a "GitHub disagrees" chip listing 4 runs (PR 636, PR 630, PR 634, PR 623), footer "4 of 200 loaded (1135 in all)". 6 became 4. Overview shows PR 630 "Stopped" and PR 636 "Waiting", Runs shows PR 630 "Passed" and PR 636 "Failed".

## Findings (as returned; the full story-test table, scan test and word lists were returned too and are summarised here by finding)
1. [blocker] [wrong-signal] "Local checks 20 agree, 6 disagree" (collapsed line): "20 agree" reads as the target met; the real answer (1 of 20) is hidden.
2. [blocker] [dead-end] "Run" on "PR 634 Local passed · GitHub failed", "PR 634", "Open latest run": "The run could not be read. This prototype holds only a few real runs and logs."
3. [major] [disconnected] "See 6 disagreements" lists 4 rows; the other 2 are missing.
4. [major] [disconnected] PR 630 and PR 636 differ between Overview and Runs.
5. [major] [no-next-step] "Into master 0 of 20 / None yet: the newest one disagrees, or there is none."
6. [major] [too-much-text] "Newest first, until the first disagreement. The bars count only the unbroken run, so they are lower than the totals above." (22 words, "totals above" unnamed)
7. [major] [jargon] "Only on GitHub 18 / Only on this PC 4": no label of what is counted; 18 + 4 = 22 matches neither 20 nor 6.
8. [major] [hidden-state] Bottom pill "Example: develop at 11 / Example: gate met": clicking collapses the open sections; the pill overlaps the last 40 px and hides lines at 390 px.
9. [major] [wrong-signal] Gate-met example: headline still red, collapsed row still "20 agree, 6 disagree", "See 6 disagreements" still shown.
10. [major] [no-next-step] "may now decide merges": no button or instruction.
11. [major] [too-much-text] Red banner subline repeats the main-branches table (30+ words, nested brackets).
12. [major] [jargon] "Fast gate", "Full CI", "compared with the baselines", "shard 3 of 4", "go-race-3-4 › 5".
13. [major] [wrong-signal] Checks column mini bars, no visible legend.
14. [minor] [jargon] "GitHub agrees?" and "Local": "Local" never says this PC.
15. [minor] [wrong-signal] Blank cells in "Where it failed" and "GitHub agrees?".
16. [minor] [too-much-text] "Merge state and release membership are not recorded here yet."
17. [minor] [wrong-signal] Underlined section titles toggle instead of link.
18. [minor] [hidden-state] "All projects" looks active, does nothing.
19. [minor] [wrong-signal] Header "1 waiting" vs Queue badge 3.
20. [minor] [other] "Disk: 65.5515251159668 GB free", "last seen 983 min ago".
21. [minor] [no-next-step] "waiting 16 h 23 min" not flagged.
22. [minor] [hidden-state] "?" opens keyboard shortcuts, not help.
23. [minor] [too-much-text] Releases opened text, "smoke test", "feed".
24. [minor] [other] Mobile: pill covers body text; tabs wrap.
25. [minor] [outside-knowledge] rc, hashes, branch names.

## Balance
too wordy; worst places: the opened Local checks section, the red headline subline, the Releases opened text.

## Words I could not explain
CI / Full CI, Fast gate, shard, baseline, GitHub agrees/disagrees, Local, streak bars, "Only on GitHub / Only on this PC", rc, stable, feed, smoke test, slot, Recommended 16, Drained, Rules, "decide merges / advise", Needs you, Promote, Idle, hashes.

## Outside knowledge used
Local means this PC; a pull request is a proposed change; the demo pill is not the product; shard and rc; that branch health and PC trust are separate questions.

---

## Triage (round 2)

1. Fixed: the collapsed line now leads with the streak: "1 of 20 in a row agree · 20 agree, 6 disagree in all".
2. Rejected: the same capture limit as r1 finding 2; the real app opens every run.
3. Rejected: prototype capture holds the newest 200 of 1135 runs; the real list is complete.
4. Rejected: prototype capture mixes run snapshots; the real app reads one source.
5. Fixed: both notes now say one thing, "None in a row yet."; the help line says why counting stops.
6. Fixed: help line cut to "Counted newest first, stopping at the first disagreement. Lower than the totals."
7. Rejected: existing counters, outside this slice.
8. Rejected: the pill is prototype-only and not in the real app.
9. Rejected: the red headline is branch health, a separate question from PC trust.
10. Rejected: what the gate does after 20 is existing app behaviour, outside this slice.
11 to 25. Rejected: existing Overview, Machines, Releases and shell UI, outside this slice (logged for follow-up where noted in r1).
