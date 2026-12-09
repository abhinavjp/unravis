Cost: one fresh Sonnet reviewer, medium effort, 54 tool uses, about 184k tokens, 906 s. Build after round 1 fixes and the SPEC rev 2 merge.

GOLDFISH REVIEW, round 2
Reviewer: claude-sonnet-5-5, effort: medium

## Tasks
1. Yes. Headline "Needs attention. 3 failing, 10 not moved." and red "13 Stuck", "behind". Did not know what "not moved" or "Moving 1" mean.
2. Partly. Desk rows Answer, Get steps, Approve all open panels; answering, doing the live test and looking at the prototype happen elsewhere, so none could be finished from this screen.
3. Yes. 13 Stuck > a finished item > "Advance it", or a failing item > "Ask Claude to look into it".
4. Partly. Real failure reason is "not recorded"; only the pretend state shows one, and it does not match the item.
5. Yes. Tell the factory > Send > pick kind > queue; row appears under "Your requests".
6. Partly. Proof shows PR check slowest 12 min vs 5, Full CI slowest 19 vs 15, both flagged; typical only in panels; no pass rate.
7. Partly. Each degraded headline names the cause and one action; in 4 the action is "Nothing", in 5 "which machine?", in 7 "it" is ambiguous.
8. Partly. Accepted or not is visible; what the job did is "Not recorded".

## Scan test
Takeaway: needs attention (3 failing, 10 not moved), three things wait for me, checks slower than targets. Scan. Mostly visual; text is behind clicks. Rough words on first screen: 130 (precheck counts 120).

## Findings (31; the reviewer's own wording is shortened)
1 [blocker] Preview 2: desk row "Approve: Import pop-up" opens "Approve Blackbox wizard pop-up" (wrong item).
2 [major] Tiles "Needs you" and "Moving" look clickable and do nothing.
3 [major] "13 Stuck" vs headline "3 failing, 10 not moved"; 10 vs "Advance 7".
4 [major] Failed item: reason not recorded; only a commit id.
5 [major] "Queue for the reset" label and a 28-word guard line in every request panel; trace of the request is far away.
6 [major] Empty Ask Claude box queued text the user never wrote.
7 [minor] Empty Send only changes the placeholder.
8 [major] Proof row panels have no action.
9 [major] "slowest" unclear against the target; "0 of 12 / all" is not a sentence.
10 [major] Stage dots show no failing mark; Merge is 0 while merged PRs sit at Implement.
11 [major] Approve panel does not link the prototype.
12 [major] Answer opens a panel and sends to another page.
13 [major] Job: what it did is not recorded; work item unknown.
14 [major] "17 hub jobs" is handled, waiting and not accepted at once; "9 accepted" with different totals.
15 [major] Healthy preview says "on target" while Proof rows are red.
16 [major] Usage limit preview: "3 things need you" above "Nothing."; made-up reset time as headline.
17 [major] Hub unreachable: which machine, how to reload.
18 [major] Watchdog or conductor silent: two unnamed "Ask Claude" lines; Health says conductor not built.
19 [minor] UI audit appears nowhere else; "nobody was told" reads like blame.
20 [major] First run: speed rows still red; "no data" in red.
21 [minor] "?" panel about 330 words.
22 [major] Two unlabelled "Run" buttons in the Stuck panel.
23 to 31 [minor] gate list with three words for not applicable; truncated "About" menu; header usage has no label; three numbers for what waits on me; Evidence tab has no links; lane and model codes; repeated Activity lines; Preview-only request buttons look real; Preview menu clipped and a lone dot at 390 px.

## Triage (author; stop rule: no third round)

| # | Decision |
|---|---|
| 1 | Fixed: the sample approval row names its own item |
| 2 | Fixed: the two tiles are plain figures, not buttons |
| 3 | Kept: stuck is defined in the tooltip and the Stuck panel; "7" is the movable subset, "3" merged ones need CI recorded first |
| 4, 13 | Kept: real data gaps (SPEC R1, jobs carry no item), stated as unknown; the build must record them |
| 5 | Fixed: guard line shortened, button says "Send, starts at reset" |
| 6, 7 | Fixed: an empty request is refused in the box |
| 8 | Fixed: Proof panels carry the matching Ask Claude button (or "Show the stuck items") |
| 9, 10, 23 to 29 | Open: wording and dot marks for the build; logged below |
| 11, 12 | Kept: the decision page and the prototype are separate by design (SPEC 6.3); text no longer shows a folder name |
| 14 | Fixed: floor label now "jobs noted" |
| 15, 20 | Fixed: healthy preview uses sample on-target speeds; first run shows "no data" in grey |
| 16 | Fixed wording: "Nothing to do here" |
| 17 | Open: the machine name needs the build to know which hub failed |
| 18 | Fixed: the watchdog and conductor are described in the line |
| 19, 21, 22, 30, 31 | 22 fixed (Stuck panel buttons are labelled); the rest minor, open |

Open for the build and nachi (not fixed in the prototype): which hub is down; a failing mark on the stage dots; a reason for every failed gate (SPEC R1); job to item link; a label on the header usage figure; plain words in the gate list and Activity log; round-3 review is not allowed by the pipeline stop rule.
