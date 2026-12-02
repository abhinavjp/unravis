GOLDFISH REVIEW, round 1
Reviewer: claude-sonnet-5-5, effort: medium

## Tasks
1. Partly: The answer exists but is hidden. I only found it by opening the collapsed row "Local checks 20 agree, 6 disagree" and reading "Pull requests in a row that agree with GitHub: All branches 1 of 20" plus "The gate looks at All branches" and "GitHub decides merges until 20 pull requests in a row agree." The collapsed line "20 agree, 6 disagree" reads as nearly there (20 of 26), which contradicts "1 of 20". "Gate", "advisory" and "trusted" are never explained. In the "Example: gate met" state the bars turn full green with the label "Gate met", but "20 agree, 6 disagree" and "GitHub decides merges until 20 … agree" stay unchanged, so I cannot tell what is different now (who decides?).
2. Partly: In the live state the rows read All branches 1 of 20, Into develop 1 of 20, Into master 0 of 20. The only reason given is "Counted from the newest pull request back. One disagreement restarts that row." Nothing says why master is 0 (no pull requests into master? a recent disagreement?). Nothing says what to do or wait for to raise the numbers; I had to infer "more matching pull requests". I also could not reconcile "1 of 20" with PR 634, one of the newest, which is marked "Local passed · GitHub failed".
3. No: The link "See 6 disagreements" (inside the collapsed Local checks) opens Runs with a "GitHub disagrees ×" chip and the text "0 of 200 loaded" and "No run matches. Clear the search or pick All to see every run again." Every tab count (All, Failed, Running, Passed, Stopped) is 0, so "pick All" does nothing. The only disagreement visible anywhere is the PR 634 row, where "Local passed · GitHub failed" is plain text. Its "Run" link and the "Open latest run" links open a page that says "The run could not be read. This prototype holds only a few real runs and logs."

## Story test
| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| Overview, "Real data now" (first screen) | P: "Homestretch / Unravis / Overview" is clear. What Homestretch is, is not | Yes: "A main branch failed its last full check" | Partly: develop and master are named with a step ("package › 16 Screenshots…", "go-tests-2-4 › 5 Go - tests (shard 2 of 4)"), but those labels are cryptic | P: "2 running · 0 on hold · 1 waiting" and a Queue section further down, but no order of steps | No: the red banner and "Failing for 52 h 58 min" | P: "Needs you → PR 634 … Run". It is unclear whether Run re-runs, opens or approves, and it leads to a dead end |
| Overview, Local checks opened | P | Partly: "1 of 20" bars | N: the disagreements are not located | N | Unclear: "advisory" | P: "See 6 disagreements", which gives an empty page |
| Example: develop at 11 | P | Partly: bars show 11 of 20 for All branches and Into develop | N | N | Cannot tell: no sentence says what 11 means for me | None |
| Example: gate met | P | Partly: "Gate met" label | N | N | Contradicted by unchanged "6 disagree" and "advisory" text | None; nothing says what is now allowed |
| Runs (from See 6 disagreements) | Y | No: "No run matches" | N | N | No: the empty result contradicts "6 disagree" | The advice "pick All" does not work |
| Run page (from Run / Open latest run / PR row) | N: no run is shown | No: "The run could not be read" | N | N | No | Two links, "See develop runs" and "See master runs", which are unrelated to the run I clicked |
| Queue / Machines / Holds / Activity / Releases tabs | Y: each has a one-line purpose | Partly | N | Partly: the Queue lists order and states | Partly | Partly: buttons such as Pause…, Cancel, Move to top, Start the hold. I did not click the ones that change anything |

## Scan test
Takeaway in one sentence: A red banner says a main branch failed, one PR needs me, and there are branches and pull requests with statuses, but I cannot tell what the "PC trust" count is without opening a closed row.
Scan or read: scan for the failure; read for everything about trust, the gate and disagreements.
Visual or wall of text: The top of the screen scans well (big red banner, status icons, coloured words, tiny bar chart). The section the three tasks are about (Local checks, Releases, Machines, Queue) is collapsed to one grey line each, and when opened it is plain text and thin bars. The heaviest block is the opened Queue/Machines lists, and the Local checks footnotes ("Counted from the newest pull request back. One disagreement restarts that row. The gate looks at All branches." and "These checks are advisory. GitHub decides merges until 20 pull requests in a row agree.").
Rough words on first screen: about 210

## Findings
1. [blocker] [disconnected] "See 6 disagreements" link inside Local checks (Overview) → Runs page
   Expected: a list of the 6 results where this PC and GitHub disagreed.
   What I saw / thought: "0 of 200 loaded (906 in all)", all counts 0, "No run matches. Clear the search or pick All…". Picking All changes nothing.
   Why it lost me: The one place the screen sends me for disagreements is empty, and its advice is wrong. I would wrongly conclude there are none, or that I broke the filter.
2. [blocker] [dead-end] "Run" at the right of "Needs you / PR 634 Local passed · GitHub failed", and every "Open latest run" and PR row click
   Expected: the run for PR 634 with its log or the disagreement.
   What I saw / thought: "The run could not be read. This prototype holds only a few real runs and logs. The real app opens every one."
   Why it lost me: The only visible next action on the first screen ends in an apology. Even as a prototype limit, it blocks the "where do I look" task. The "PR 634" text itself does nothing when clicked.
3. [major] [hidden-state] Collapsed "Local checks 20 agree, 6 disagree" row, below the fold on Overview
   Expected: the answer to "how close is this PC to being trusted" near the top.
   What I saw / thought: It is under the Pull requests table, after scrolling, in a closed row (as are Releases, Machines and Queue). Closing state resets whenever I switch example state (the page reloads), so I have to reopen it each time.
   Why it lost me: The core number (1 of 20) is the least visible thing on the screen.
4. [major] [wrong-signal] Collapsed line "Local checks 20 agree, 6 disagree" vs bars "1 of 20"
   Expected: the same story.
   What I saw / thought: 20 agree reads as almost there. It means all-time agreement counts, not the streak. "Only on GitHub 18 / Only on this PC 4" (22) matches neither 6 nor 20.
   Why it lost me: Three different counts (20/6, 1 of 20, 18/4) with no sentence linking them.
5. [major] [jargon] "The gate looks at All branches" and "These checks are advisory. GitHub decides merges until 20 pull requests in a row agree." (Local checks)
   Expected: a plain statement like what this PC may do once it reaches 20.
   What I saw / thought: "Gate", "advisory", "decides merges" are not explained; I do not know what changes when "Gate met" appears. "Gate met" label appears under All branches with no consequence stated.
   Why it lost me: I cannot say what "trusted" means or what happens at 20.
6. [major] [no-next-step] Rows "Into develop 1 of 20" / "Into master 0 of 20"
   Expected: why master is 0 and what raises it.
   What I saw / thought: Only "One disagreement restarts that row." Nothing states that a new pull request must finish and agree, or which of the 6 disagreements restarted it.
   Why it lost me: I cannot act on the number; zero has no reason shown.
7. [major] [wrong-signal] PR table row "Passed … PR 634 … Local passed · GitHub failed"
   Expected: a warning-looking status, since the two sides disagree.
   What I saw / thought: Green check "Passed" in the Result column, disagreement only in grey text under "GitHub agrees?". The "Needs you" list shows the same PR with a yellow "waiting" ring.
   Why it lost me: The same PR looks passed, waiting and failed in three places.
8. [major] [disconnected] "Gate met" example state
   Expected: the screen to change visibly to say the PC is trusted.
   What I saw / thought: Only the three bars change. "20 agree, 6 disagree", "These checks are advisory… until 20 … agree" and "See 6 disagreements" remain.
   Why it lost me: The screen contradicts itself.
9. [major] [jargon] Main branches rows: "package › 16 Screenshots - tests of the tools themselves", "go-tests-2-4 › 5 Go - tests (shard 2 of 4)", "Full CI", "Fast gate", "d41da41", "0.1.0-rc.78"
   Expected: plain words.
   What I saw / thought: "package", "go-tests-2-4", "shard", the leading numbers 16 and 5, hashes and rc tags are meaningless to me. "Fast gate" is never defined.
   Why it lost me: The "where is the problem" line is the part I cannot read.
10. [minor] [wrong-signal] "Checks" column bars on develop/master (Main branches)
   Expected: a legend or hover.
   What I saw / thought: Orange, teal, blue, grey bars, no legend, no hover text, nothing happens when I hover or click.
   Why it lost me: Looks informative but I cannot decode it.
11. [minor] [other] "Example: develop at 11" / "Example: gate met" / "Real data now" bar at the bottom
   Expected: a clear active state.
   What I saw / thought: Clicking reloads the page and closes opened rows; the bar overlaps the last table rows (also on phone width, where it covers the master "Go - tests" line). Only the green underline marks the current state.
   Why it lost me: I cannot tell I changed state, other than numbers moving, and the bar hides content.
12. [minor] [outside-knowledge] Releases row "rc.75 verified, stable unknown" vs master tag "0.1.0-rc.78"
   Expected: to understand why different rc numbers appear.
   What I saw / thought: No link or explanation between "rc.78" on master and "rc.75 verified".
   Why it lost me: Cannot tell which release is current.
13. [minor] [disconnected] Machines tab: "last seen 983 min ago · Disk: 65.5515251159668 GB free" and "Recommended 16", while the header says "Updated just now" and the machine runs jobs "2 min ago"
   Expected: consistent freshness and tidy numbers.
   What I saw / thought: A machine "last seen" 16 h ago yet running current jobs; the long decimal; "Recommended 16" has no unit or meaning.
   Why it lost me: Cannot trust the page.
14. [minor] [too-much-text] Queue block: "The queue has not reported why this run is waiting." repeated three times, plus "Last job failed 23 h ago."
   Expected: one short explanation or an icon.
   What I saw / thought: A repeated sentence that gives no reason.
   Why it lost me: It is noise.
15. [minor] [too-much-text] Appearance panel
   Expected: a small light/dark choice.
   What I saw / thought: Light/Dark/Match, four layouts A-D, colour modes, eight font pairs, three row densities, Copy settings, Reset. The "?" only shows keyboard shortcuts, not help for terms.
   Why it lost me: Far more than I need to read the screen; no help for the real confusion.
16. [minor] [wrong-signal] Phone width (390x844): the Checks column, "Where it failed" and "GitHub agrees?" columns disappear, and the top tabs wrap into two rows with "?" at the end looking like a tab.
   Expected: the same information.
   What I saw / thought: In the PR list, "Local passed · GitHub failed" is just a line under the name.
   Why it lost me: The disagreement column is lost.
17. [minor] [too-much-text] Local checks footnotes and "Counted from the newest pull request back. One disagreement restarts that row. The gate looks at All branches."
   Expected: the bars' meaning at a glance.
   What I saw / thought: Three sentences under the bars, over 20 words each combined.
   Why it lost me: Could be one short line plus a "?" help.
18. [minor] [jargon] "Failing for 52 h 58 min" next to "Failed 23 h ago"
   Expected: a single time.
   What I saw / thought: Two different durations for one failure.
   Why it lost me: Cannot tell which is when it started.
19. [minor] [no-next-step] Holds tab: "Holds stop Promote only; checks keep running. Other conditions can still block Promote."
   Expected: what Promote is.
   What I saw / thought: "Promote" and "release candidate to stable" are not defined; there is no link from the failing main branch to Holds.
   Why it lost me: Outside knowledge.
20. [minor] [other] "All projects" in the Unravis menu, text "Available once there are two or more projects."
   Expected: clearly disabled.
   What I saw / thought: An item that does nothing and a long sentence.
   Why it lost me: Looks like a choice.

I did not click "How to promote to stable", "How to withdraw", "View release", "Check again", "Add a machine", "Pause", "Cancel", "Move to top" or "Start the hold" (they change things). Not read from the page, so not assessed.

## Balance
too wordy; the three worst places: (1) the Local checks block with two footnote sentences and the "advisory" line, (2) the opened Queue/Machines lists with repeated "The queue has not reported why…" lines, (3) the Appearance panel and the empty-state/dead-end messages ("The run could not be read. This prototype holds only a few real runs and logs…"). The top banner is right-sized. A key number (1 of 20) is hidden, so it is also too sparse where it matters.

## Words I could not explain
gate / Gate met: Local checks, "The gate looks at All branches"
advisory: "These checks are advisory"
agree / disagree (with GitHub): Local checks summary, "GitHub agrees?" column
Only on GitHub / Only on this PC: Local checks (18 / 4)
restarts that row: Local checks footnote
Fast gate, Full CI: Queue, Runs, Main branches
package › 16, go-tests-2-4 › 5, shard 2 of 4: Main branches
Promote, hold, drained, release candidate, rc, stable, feed: Holds, Releases, Activity
slot, slot 1 of 2: Machines, Queue
Recommended 16: Machines
Idle vs Stopped: Main branches "Now"
Checks bars colours: Main branches
Needs you "Run": Overview
Waiting (yellow ring) for a PR that has a result: Needs you
d41da41, bbe79ad, 0.1.0-rc.78: Main branches
Merge state and release membership: under the Pull requests table

## Outside knowledge used
- Understanding that "Local" means checks run on this PC and "GitHub" is a second system that checks the same pull request.
- Understanding that a "pull request in a row" is a streak counted newest first.
- Knowing what a "branch", "develop", "master", "CI", "shard" and "commit hash" are.
- Guessing that "rc" is a release candidate and "stable" is the public channel.
- Guessing that "Promote" moves rc to stable.
- Guessing that the prototype "Example" buttons change the data rather than the page.

---

## Triage (round 1)

1. Fixed: runs capture refreshed from live `/api/runs`, so "See 6 disagreements" now lands on real rows.
2. Rejected: dead run page is the prototype's capture limit; the real app opens every run.
3. Rejected: the Local checks fold is existing Overview layout, outside this slice.
4. Fixed: help line says the bars count only the unbroken run, so they are lower than the totals above.
5. Fixed: the closing paragraph now says what changes at 20 ("this PC's checks may now decide merges") and what holds until then.
6. Fixed: row notes explain a zero ("the newest one disagrees, or there is none").
7. Rejected: PR table status colours are existing UI, outside this slice.
8. Fixed: the closing paragraph switches with the gate state; the totals line stays because it is a different count.
9. Rejected: existing Main branches labels, outside this slice.
10. Rejected: existing Checks column, outside this slice.
11. Fixed: bottom bar no longer overlaps content (padding), active state bold and underlined.
12. Rejected: existing Releases row.
13. Rejected: existing Machines tab (unrounded disk figure logged in BACKLOG as a follow-up).
14. Rejected: existing Queue copy.
15. Rejected: existing Appearance panel.
16. Rejected: existing phone layout; desktop first.
17. Fixed: footnotes cut to one help line.
18. Rejected: existing banner timings.
19. Rejected: existing Holds copy.
20. Rejected: existing menu.
