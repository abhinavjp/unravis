Cost: 89,788 subagent tokens, about 1.5 min (agent completion note; Sonnet, medium effort)

GOLDFISH REVIEW, round 1
Reviewer: claude-sonnet-5-5, effort: medium

## Tasks
1. Partly: The headline "Factory running. 1 needs you, 2 failing." answers it, and the cream banner "Blackbox wizard pop-up / Owner live run pending" shows what needs me. I can't tell what "Factory" means (builds? tests? a helper AI?) or what "running" is based on. The watchdog row says "all clear" while two items are failing. After opening the banner I learn the wait is "TSK-22 owner live run pending", but it never says what a live run is or how to do one.
2. Partly: The red "Check failing 2" group holds "ops audit log: accept the folder of…" and "Local runner: fail-fast for ci-tools and changes…". Each has a red "pre-push" chip. Opening a row shows "Implement: pre-push check / Failed · by a tool, 16 h ago" (and 3 h ago for the second). That tells me which step failed, but not why. There is no error text, log or link. The only next step I can see is to guess. Separately, the pull requests panel shows "#762 … 3 failed", and that is not in the red group, so a third failing thing appears to exist. The headline says 2 failing, the pull request panel says "6 open, 2 failing", and I can't tell whether those are the same two things.
3. Partly: Each item has a row of 8 dots (Discover, Prototype, Clarify, Spec, Plan, Implement, Review, Merge), with the current one ringed. The legend only says "Done / Where it is now / Not reached yet / Skipped or not needed". The 8 stages are on the board only once the dot rows are opened, and the row's dots have no labels. The "Automatic or by hand" panel says "4 automatic, 8 by hand" and lists "Pre-push and packet checks", "Work item started from a branch", "Hub jobs noted in the ledger" and "Watchdog looks every 10 min" as automatic. It lists "Accept a hub job", "Move an item to the next stage", "Goal, spec and plan" and "Code review before merge" as by hand or never run. It does not say which stage each of those belongs to. I could not tell for sure which of the 8 stages are by hand.

## Story test
| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| First screen (Factory board, 1440x900) | P: "Factory board", but no idea what factory or which project | "Factory running. 1 needs you, 2 failing." | P: the red rows under "Check failing" | P: 8 dots per row, 5 shown as dashes with no labels | No: 2 failing; the "Watchdog all clear" line contradicts this | P: the banner is clickable but is not labelled as an action |
| Header "?" help | Y | A glossary opens: stage dots, dot shapes, speed bars, words | n/a | The 8 dot meanings are listed here | n/a | None; I have to find the close button myself |
| Banner "Blackbox wizard pop-up" (opened) | P: the title repeats the banner | Discover, Spec and Plan passed "filled in from prose, 1 d ago"; Implement, Review and Merge "Not recorded" | "Blocked since Dec 6: TSK-22 owner live run pending" | The list of 8 stages | No: it says built and merged, yet the Merge line says "Not recorded" | Not clear: "Owner live run" is by whom, how, where? |
| Failing item 1: "ops audit log…" (opened) | P | "Implement: pre-push check Failed · by a tool, 16 h ago" | Implement stage, pre-push check; no reason given | Skipped, Skipped, Skipped, then packets verified passed, then pre-push failed | No | None. No log or button. |
| Failing item 2: "Local runner…" (opened) | P | The same, failed 3 h ago | Same, no reason | Same | No | None |
| "Finished, not moved on 7" | P | Seven items: some say "PR 723 merged", some "All checks passed" | n/a | Opening a row: "Passed" on both checks, or "Not recorded" | Partly: a PR 723 item still shows "no gate has been recorded, nothing here is verified" | Not stated. "Move an item to the next stage" is called by hand elsewhere. |
| "Not checked yet 5" | P | "Needs 2 checks" on every item | Unclear | Rows open to notes such as "Decide whether phases 06/07 are still wanted" | Unknown | Read the note; nothing to click |
| "Running now 3 running" | P | Lists "Fast gate", "CI · develop", "Local hub", "Remote hub", with times | Unclear | Items running or waiting | The header says 3 running, but the list shows 2 running, 3 waiting, 1 running and 2 idle | None |
| "Pull requests 6 open, 2 failing" | P | #762 "3 failed", #743 "12/13 done", #681 "all passed" | #762 "3 failed" | None | No | None; not clickable and no detail |
| "Hub jobs 17 to accept" | P | Accepted 9 / Not accepted yet 17 / Reworked or dropped 3, plus 3 recent jobs ("claude-sonnet failed, 2 s") | The failed 2 s job | None | Unknown | "to accept" implies an action but there is no button |
| "Watchdog all clear" | P | intentional idle 7, dead record 4, healthy long run 2, task info 3 | "dead record 4" sits under "all clear" | None | Unclear | None |
| "Automatic or by hand 4 automatic, 8 by hand" | Y | Lists the 12 steps and numbers | Counts like "0 moved", "0 recorded" | Not stage-by-stage | Not good: most by-hand steps show 0 | None |
| Mobile 390x844 | P | The same content stacked; the 8 stage labels shrink to tiny text | n/a | Same | Same | Same |

## Scan test
Takeaway in one sentence: The factory is running, one thing is waiting on me and two things are failing at the "pre-push" step.
Scan or read: scan for the headline and banner; read as soon as I go lower down.
Visual or wall of text: The top is visual (big flag icon, bars, dots, red triangles). The lower half is a collapsed list of text rows. When the panels are opened, it becomes a wall of short text lines.
Heaviest block of text: the "?" help panel, or the "Automatic or by hand" panel once opened (about 12 labelled lines with counts and explanations).
Rough words on first screen: 110

## Findings
1. [major] [no-next-step] Failing row "ops audit log: accept the folder of…" and "Local runner…", opened
   Expected: the reason for the failure and a way to see it or act on it.
   What I saw / thought: only "Failed · by a tool, 16 h ago". No error, no log, no link, no button.
   Why it lost me: Task 2 says "what would you do about it"; I cannot answer that.
2. [major] [wrong-signal] Headline "2 failing" against the "Pull requests 6 open, 2 failing" row and "#762 … 3 failed" and "Watchdog all clear"
   Expected: one consistent set of failures that are linked together.
   What I saw / thought: three different "failing" counts, and "all clear" next to "dead record 4".
   Why it lost me: I can't tell which problems are the two in the headline.
3. [major] [disconnected] Banner "Blackbox wizard pop-up", opened: "Merge: CI green / Not recorded" versus the note "Built and merged (PR 13…)"
   Expected: merged means the Merge step is done.
   What I saw / thought: it says merged and also that Merge is not recorded.
   Why it lost me: I cannot trust either the dots or the note.
4. [major] [jargon] "Owner live run pending", "TSK-22", "BL-130/132/135", "SDDL writes RID 500 as LA", "PR 13 per docs/BACKLOG.md", "ci-fix-ops-acl-1796600000"
   Expected: plain words about what I must do.
   What I saw / thought: codes and file names, with no explanation.
   Why it lost me: the one thing that "needs me" is written in a way I can't act on. (outside knowledge)
5. [major] [hidden-state] First screen: the dots on each row have no labels
   Expected: to know which step each dot is.
   What I saw / thought: five dashes, then three dots, with one ringed. Names only appear after opening the row, or in the "?" legend.
   Why it lost me: Task 3 depends on this, and I only got it after clicking.
6. [major] [too-much-text] "Automatic or by hand" opened
   Expected: a short list of stages with an icon for person or tool.
   What I saw / thought: 12 lines such as "command exists, 0 recorded, 3 merged PRs" and "12 results, all filled in afterwards from prose".
   Why it lost me: these are long, mix numbers and sentences, and do not say which stage they belong to. This could be a table with a "by tool" or "by person" icon per stage.
7. [minor] [wrong-signal] Whole rows and panels: header rows with a chevron are clickable, but nothing changes in the heading or the page when a row opens apart from the chevron turning; nothing tells me the title row "Blackbox wizard pop-up" is also clickable
   Expected: some sign that rows can be opened.
   What I saw / thought: the opened detail sits inside the row. For "Running now", "Pull requests" and "Hub jobs", the opened lists are not clickable and offer no detail.
   Why it lost me: I clicked the individual PRs and jobs and nothing happened.
8. [minor] [jargon] "pre-push" red chip, "Fast gate", "Full CI", "Pull request check"
   Expected: a plain word for what the check is.
   What I saw / thought: "pre-push" is only explained in the "?" panel ("The tests run on this PC before code is sent").
   Why it lost me: the chip is the key to what failed. (outside knowledge)
9. [minor] [disconnected] "Check speed" bars: "Pull request check 4 min of 5, slowest 8 min" and "Full CI 9 min of 15"
   Expected: a clear good/bad.
   What I saw / thought: the line markers (solid and dotted) are only explained in "?", and "slowest 8 min" is amber while "slowest 12 min" is grey, with no explanation for the difference.
   Why it lost me: I can't tell whether this is a problem.
10. [minor] [other] Truncated titles: "ops audit log: accept the folder of…", "Local runner: fail-fast for ci-tools and changes…"
   Expected: enough text to know what the item is.
   What I saw / thought: titles cut at about 40 characters and the full title only appears after clicking.
   Why it lost me: I cannot tell the two items apart or what they do.
11. [minor] [hidden-state] "Not checked yet 5" showing "Needs 2 checks"
   Expected: which two checks.
   What I saw / thought: no names, and no way to run them.
   Why it lost me: I don't know whether this is a problem for me.
12. [minor] [other] "Claude: 5 h 84%, week 96%" in the header
   Expected: a label saying what the percentages are.
   What I saw / thought: it looks like usage or a limit, but it could be anything.
   Why it lost me: unclear whether 96% is good or bad.
13. [minor] [other] Mobile layout: the stage labels (Discover … Merge) are tiny
   Expected: readable labels.
   What I saw / thought: very small text, and the "Factory board" title wraps onto two lines.
   Why it lost me: hard to read.

## Balance
too wordy for the lower half and too sparse for the failures. Three worst places: the opened "Automatic or by hand" panel; the opened banner (notes full of codes and file names); the "?" glossary.

## Words I could not explain
Factory: header "Factory board" and the headline
pre-push: the red chip on both failing rows
Fast gate: "Running now" list
Full CI / CI: "Check speed" and "Running now"
Packets verified: "Implement: packets verified"
Owner live run, TSK-22, BL-130/132/135: opened banner
SDDL, RID 500, LA: title of the first failing item
Hub, Hub job, Local hub, Remote hub: "Hub jobs" panel
Ledger: "Hub jobs noted in the ledger"
Dead record, healthy long run, task info, intentional idle: "Watchdog" panel
Reworked or dropped: "Hub jobs" panel
Filled in from prose: opened items (Discover, Spec, Plan)
Not recorded: all opened items
"claude-it-sonnet", "claude-sonnet": "Hub jobs" latest list
Branch names such as "claude/gate-speed-n3": bottom of opened items
Decision app: "Automatic or by hand"

## Outside knowledge used
- Knowing that "PR" is a pull request, and that "CI", "pre-push" and "merged" belong to a software workflow, although the "?" panel explains some of these.
- Reading the "Implement" step as "building the software" and that "failed" means tests did not pass.
- Guessing that the pale orange banner means "needs you" and the red triangles mean "failing".
- Guessing the speed bars show durations against a limit.
- Guessing that the "Claude: 5 h 84%, week 96%" line is a usage limit.

## Triage (author)

Words on first screen: 116 before round 1, 117 after the fixes (budget 120).

| # | Result | What changed or why not |
|---|---|---|
| 1 | fixed | Opened failing row says "Why it failed: the factory stored only the commit, not the reason" and gives the command to see it (`tools/ci/prepush.sh` on the branch). The factory really keeps no reason; that gap is real and is reported to nachi. |
| 2 | fixed | Headline says "2 items failing". Pull requests panel says "2 with failed checks" and a note that they are separate from the failing work items. Watchdog summary is now "no stuck sessions" and its lines use plain words ("Old session files, ignored"). |
| 3 | fixed | Every gate row in an opened item now says who records it ("Not recorded · by hand" or "a tool can record it"). The disagreement between "merged" in the note and "Merge not recorded" is real data and now explained by that line plus the next-step command. |
| 4 | fixed | The waiting chip reads "Your live test pending"; TSK id removed from primary text; the raw notes (ids, file names) sit behind "Original notes" inside the opened row. Titles with SDDL and RID are real commit-style titles and stay one click away. |
| 5 | fixed | The stage header is now the column header of every row: each dot sits under its stage name. Rows no longer carry an unlabeled strip. At 390 wide the row shows the stage name as text. |
| 6 | fixed | "Tool or by hand" is stage by stage: a Tool or By hand chip with an icon and one short number per stage, plus a separate "between stages" list. |
| 7 | fixed | Every row has a chevron that turns when opened; pull requests in the panel are real links to GitHub; the hub panel shows the command to accept a job. Panel lists that are only information say so in a note. |
| 8 | fixed | Chip reads "pre-push check"; the "?" panel explains it and the other terms. Fast gate is shown as "Pull request check". |
| 9 | fixed | The amber warning icon and tooltip say the slowest runs go over the limit; the "?" panel says amber means over. |
| 10 | rejected | The 8-word label budget forces a short title in the row; the full title is the tooltip and the first line of the opened row. |
| 11 | fixed | The chip names the missing checks ("Needs packets, pre-push"); the opened row names the command that shows what is missing. |
| 12 | fixed | Header reads "Claude usage: 5 h 84%, week 96%" with a tooltip saying it is the plan limit used. |
| 13 | fixed | At 390 wide the stage names are 12 px in two rows of four; the brand no longer wraps. |
