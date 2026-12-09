Cost: one fresh Sonnet reviewer, medium effort, 20 tool uses, about 134k tokens, 400 s. Pre-merge build of v3 (SPEC rev 1).

GOLDFISH REVIEW, round 1
Reviewer: claude-sonnet-5-5, effort: medium

## Tasks
1. Yes: The headline "Needs attention. 2 need you, 13 stuck." with the amber flag icon, and the red "13 Stuck" and "behind Efficiency" tiles, tell me the factory is not OK. The "Moving 1" tile and "Nothing is running" (in the healthy sample) are the only calm signals. I had to guess what "stuck" and "behind" mean.
2. Partly: "Your desk" lists "Blackbox wizard pop-up / Live test" and "Approve: Factory board". Each has only a "Get help" button. Nothing says "Approve" or "Do the test", and "Get help" opens a draft request for Claude. In sample state "2. Needs you", the "Answer" button opens a box saying "Open the decision page", which is not a real answer either. I could read that something needs me but could not answer it.
3. Partly: Opened Work items, then "Failing 3", then a row. The side panel shows gates and "WHAT HAPPENS NEXT: Waits for a person. Nothing retries the failed check by itself yet." The offer is "Ask Claude to look into it". For the 10 "Finished, not moved" rows I only read the labels ("All checks passed", "PR 693 merged"). The text and badge gave no reason why they are stuck, and I did not open one.
4. Partly: In the real state, "Why it failed: not recorded. The factory kept only the commit cc14713." Clicking "Ask Claude to look into it" opened a box, and "Queue for the reset" put a row "Find why ops audit log: accept... failed / Waiting for usage, just now" under "RUNNING NOW". Claude did not start. In Preview "3. Gate failed, with a reason" the first screen looks the same as real, apart from the grey banner. The sample reason shows only inside the first failing row (ops audit log), after Work items > Failing > row.
5. Yes: The "Tell the factory" box and "Send" button. Pressing Send with an empty box still opened a dialog ("What should the factory do?", "Queue for the reset"). I could not confirm that the text I typed carried over. The footer says "Prototype: nothing is sent or run."
6. Partly: The Proof table shows "PR check, slowest 12 min / target 5 min" and "Full CI, slowest 19 min / target 15 min", both flagged with warning triangles. The Health tab says "Pull request check 7 min of 5, slowest 1 in 10: 12 min" and "Full CI 11 min of 15, slowest 1 in 10: 19 min". It is unclear which number is the one measured against the target. Reliability is only hinted at by "Failure reasons 0 of 12" and "Stuck items 13".
7. Partly: In Preview 4 to 7 the banner states what is wrong ("Degraded. Hub unreachable. Jobs cannot be sent or read."). I saw no button or instruction for what to do, other than "2 things need you."
8. Partly: Jobs tab > row "#105236" opens "Hub job #105236" with Lane, Model, Started, Output tokens, "WORK ITEM Unknown", "WHAT IT DID Not recorded". Every row shows "Not accepted yet", so accepted-or-not is visible. What it did is not. The only action is "Ask Claude to check it".

## Story test (summary)
First screen: where P, what happened "Needs attention. 2 need you, 13 stuck.", problem P, steps P, fine N, next P. Work items, Failing row panel (next Y), Ask Claude dialog and queued state (problem N, next N), Jobs tab, Evidence, Health, Usage, Activity (all mostly P or N; no action), Degraded previews 4 to 7 (next N), Healthy preview (all Y), First run (all Y or P).

## Scan test
Takeaway in one sentence: Something is wrong (red 13 stuck, "behind"), two things are waiting for me, and a pipeline of dots has 19 things piled in one spot.
Scan or read: scan for the top half; read for everything below the tabs and every side panel.
Visual or wall of text: first screen scans well. Heaviest blocks: the "?" panel (about 330 words) and the "WHAT CLAUDE WILL BE TOLD" prompt box.
Rough words on first screen: 215 (the reviewer counted more than the precheck, which counts 120)

## Findings
1. [blocker] [no-next-step] "Your desk" rows "Blackbox wizard pop-up / Live test" and "Approve: Factory board", button "Get help". Expected a button to approve or to start the live test. Get help opens a draft request to Claude; I never approved anything.
2. [major] [no-next-step] Degraded banners (Previews 4 to 7). No button or instruction; "2 things need you." does not say which.
3. [major] [disconnected] Headline "2 need you, 13 stuck" vs Work items groups and floor dots: 2 + 1 + 13 = 16 of "20 ITEMS"; "Not checked 5" is not in the headline; "Failing 3" plus "Finished, not moved 10" is the 13 "stuck".
4. [major] [wrong-signal] Work items > "Finished, not moved 10" rows have a green tick but count as red "stuck".
5. [major] [disconnected] Proof table vs Health tab speed numbers show typical and slowest in different places; cannot tell which is measured against the 5 and 15 min targets.
6. [major] [hidden-state] Preview "3. Gate failed, with a reason": the first screen shows only a grey banner; the reason is inside the first failing row after Work items > Failing > row.
7. [major] [dead-end] Real "Why it failed: not recorded. The factory kept only the commit cc14713." No reason or log.
8. [major] [wrong-signal] After "Queue for the reset": a waiting request appears under "RUNNING NOW".
9. [major] [outside-knowledge] "WHAT CLAUDE WILL BE TOLD" prompt box has file paths, "TSK-22" and model names.
10. [major] [no-next-step] Jobs panel "WHAT IT DID Not recorded" and "WORK ITEM Unknown"; all 12 visible rows "Not accepted yet" while the header says "9 accepted".
11. [minor] [hidden-state] Work items groups start collapsed.
12. [minor] [hidden-state] No tab selected at first load: a blank band under the tab strip looks unfinished.
13. [minor] [wrong-signal] Tiles "2 Needs you" and "1 Moving" look clickable but nothing visible happens.
14. [minor] [wrong-signal] Proof rows and "Can be handled now" titles: some rows open a panel, some text does nothing.
15. [minor] [jargon] "Can be handled now": "Advance 7 finished items", "Record CI for 3 merged PRs", Run dialog lists node commands.
16. [minor] [too-much-text] "?" help panel, about 330 words.
17. [minor] [jargon] Activity rows show raw JSON, "light work item", "packets-verified".
18. [minor] [disconnected] Evidence tab: "Failed gates on record 12", "Latest tests before push Failed 4", Work items "Failing 3": three failure counts.
19. [minor] [other] Mobile 390: width checked only (no sideways scroll), layout not seen.
20. [minor] [disconnected] "Send" in Tell the factory and the top "Ask Claude" do near-identical things; empty Send still opens a dialog.
21. [minor] [jargon] Work item names such as "Blackbox wizard pop-up", "OPS-R4b", "SDDL writes RID 500 as LA".
22. [minor] [no-next-step] Usage tab text "The real build must read it ..." is a note to builders.

## Balance
too wordy; worst places: the "?" help panel and prompt boxes; the Activity tab and Work-item side panel; the Usage, Evidence and Jobs notes.

## Words I could not explain
Gate, Advanced, Hub job, Lane and model, stage names, Moving, Stuck, Efficiency, behind, Proof, Handled 24 H, Preview, Live test, Tests before push, Not checked, Checks open, Finished not moved, Waiting for usage, Queue for the reset, Watchdog, CI, PR, pre-push, commit id, Evidence link, Ledger, Decision round, "7 min of 5", "set in spec", "after 20", "light work item", "packets-verified", SDDL, RID 500, TSK-22.

## Outside knowledge used
"Gates" read as pass/fail checks (from "?"); commit id meaning; PR and CI from "?"; hub job from "?"; "Not accepted yet"; "Queue for the reset"; the Preview selector, understood from the grey banner.

(Condensed from the reviewer's reply: tasks 1 to 8 and findings 1 to 22 keep the reviewer's words; the story-test table and the long lists of unexplained words are shortened.)

## Triage (author, after round 1 and the SPEC rev 2 merge)

Round 2 trigger fired (1 blocker, 9 majors). Changes made, one in and one out: first-screen words stay at 120 (budget 120).

| # | Finding | Decision |
|---|---|---|
| 1 | Desk rows only "Get help" | Fixed: approval rows have an Approve button (opens a confirm panel), live-test rows say "Get steps" |
| 2 | Degraded banners with no action | Fixed: every problem gets a "what you can do" line, with Ask Claude where Claude can help |
| 3 | Counts do not add up | Fixed: headline now says "3 failing, 10 not moved"; the Stuck tile tooltip gives the same split |
| 4 | Green tick on a stuck item | Fixed: amber pause icon and amber chip for "Finished, not moved" |
| 5 | Proof vs Health speeds | Fixed: both show the slowest 1 in 10 against the limit, typical in small print; speed rows come first in Proof |
| 6 | Gate preview change is far from the selector | Fixed: the preview banner has "Open the failed item" |
| 7 | Failure reason not recorded | Kept: it is a real gap, said plainly on the item; the build must record it (SPEC R1) |
| 8 | Waiting request under Running now | Fixed: own heading "Your requests" |
| 9 | Prompt box developer wording | Kept: SPEC 6.3 says the exact request is shown first; a plain "why" line sits above it |
| 10 | Job: what it did, work item unknown | Kept: real gap (SPEC 2.1, jobs carry no item); stated as unknown |
| 11, 12 | Collapsed groups, no tab selected | Partly: "Choose a tab." line under the strip; groups stay collapsed |
| 13, 14 | Tiles and rows that look clickable | Kept: tiles scroll to their zone; known |
| 15, 16, 17 | Jargon in Run dialog, help text, raw activity JSON | Fixed raw JSON; the rest kept (commands must be shown, SPEC 6.3) |
| 18 | Three failure counts | Fixed: labels now say "ever recorded" and "latest check" |
| 19 | Phone layout not seen | Precheck overflow PASS at 390; screenshots in the design-gate file |
| 20 | Send vs Ask Claude | Fixed: Send needs text and says so; the top Ask Claude stays for any question |
| 21 | Internal item names | Kept: real item names |
| 22 | Usage note for builders | Fixed: reworded |

SPEC rev 2 states added: "Merged with open checks" (real: 6 of 13 merged changes), "An optional check is red" (UI audit, sample framing), conductor silent with the off-PC alert (in preview 7), usage labelled as the hub's proxy, the real decision round shown as "5 decisions, 6 min" with its five questions.
