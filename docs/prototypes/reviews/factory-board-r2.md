Cost: 90,545 subagent tokens, about 1.5 min (agent completion note; Sonnet, medium effort, new agent)

GOLDFISH REVIEW, round 2
Reviewer: claude-sonnet-5-5, effort: medium

## Tasks
1. Partly: The headline reads "Factory running. 1 needs you, 2 items failing." and a banner reads "Blackbox wizard pop-up / Your live test pending". I can tell it is running and that one thing needs me. I cannot tell what "running" is based on. I could not see how fresh that claim is, apart from "Dec 7, 06:11 PM" in the top corner. The Watchdog line says "no stuck sessions", which fits, but I only saw it after I opened a row.
2. Partly: The two failing items are "ops audit log: accept the folder…" and "Local runner: fail-fast for ci-too…", both with a red chip "pre-push check", in the row group "Check failing 2". When I opened a row it said "Implement: pre-push check Failed · by a tool, 16 h ago" and "Why it failed The factory stored only the commit 81d9eba, not the reason." So I know where (the Implement step) but not what went wrong. The next step is "Run tools/ci/prepush.sh on claude/ci-fix-ops-acl-1796600000 to see it". That is a command I would not know how to run.
3. Partly: The stage dots (Discover to Merge) show a filled dot for the current step, and the opened row lists each step with a result. The "Tool or by hand" section says Discover, Prototype, Clarify, Spec, Plan, Review and Merge are "By hand" and Implement is "Tool". Matching a given item to "by hand" needs several clicks. In the opened row, "Not recorded · by hand" appears only for Review.

## Story test
| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| First screen "Factory board" | P: title is clear, but what the factory builds is not stated | "Factory running. 1 needs you, 2 items failing." | Red "Check failing 2" group, Implement column | Dots Discover to Merge, 15 sits on Implement | No, per headline and the amber "slowest 10 min" | P: the banner arrow is visible, but nothing says to click the rows |
| "?" help panel | Y | Nothing happened; it is a glossary | none | Stage descriptions, Done, Where it is now, Not reached, Skipped | n/a | No next action; the panel sits at the top and pushes the page down, and the page returns to the top |
| Banner "Blackbox wizard pop-up" opened | P | "Your live test pending"; steps show "Passed · written afterwards from notes" | None named. The Implement and Merge steps say "Not recorded" | Discover, Spec and Plan passed. Implement, Review and Merge not recorded | Unclear | "Do the live test, then node tools/factory/factory.mjs unblock blackbox-wizard-popup B1". I do not know what the live test is or how to run the command (outside knowledge) |
| Row "ops audit log…" opened | P | Pre-push check failed 16 h ago | "Implement: pre-push check Failed" | Packets verified passed, pre-push failed, Review and Merge not recorded | No | Run tools/ci/prepush.sh on a branch. Needs outside knowledge |
| Row "Local runner…" opened | P | Same as above, 3 h ago | Same | Same | No | Same command on claude/gate-speed-n3 |
| "Finished, not moved on 7" opened, then one row | P | PR 723 merged / All checks passed | None | Implement not recorded, yet the PR is merged | Unclear: merged, but steps say "Not recorded" | "Record the merge: node tools/factory/sync.mjs … --ci, then node tools/factory/factory.mjs advance …" Commands |
| "Not checked yet 5" opened, then a row | P | "Needs packets, pre-push" | Missing records | Spec and Plan passed, Implement not recorded | Unclear | "See what is missing: node tools/factory/factory.mjs next investigation-timeline" |
| "Running now 3 running" | P | Lists Nightly e2e, Fast gate, CI · develop (one "waiting", one "running 17 min") | None | n/a | Unclear: is 17 min long? | None |
| "Pull requests 6 open, 2 with failed checks" | P | List of #764 to #289 with "12/14 done", "3 failed", "draft" | "#680 3 failed" and one more | n/a | No | The PR rows link out to GitHub |
| "Hub jobs 17 to accept" | P | 17 not accepted, with the latest jobs listed | "claude-sonnet failed, 2 s" | n/a | Unclear | "Accept one: node tools/factory/ledger-hub.mjs <job> --outcome accepted" Command with a placeholder |
| "Watchdog no stuck sessions" | P | 4 / 4 / 2 / 3 counts | None | n/a | Yes | None |
| "Tool or by hand 9 by hand" | P | Table of stages and who does them | None | Each stage, then Between stages | n/a | None |

## Scan test
Takeaway in one sentence: A factory board that is running, with one item needing me, two failing items, and a row of stages where everything sits at Implement.
Scan or read: scan
Visual or wall of text: Mostly visual: a big headline, a flag icon, speed bars, stage dots and red warning triangles. The text-heavy parts are inside the opened rows and the "?" panel. The heaviest block on the first screen is the right-hand list of four collapsed sections.
Rough words on first screen: 570 (about 90 at the first 5-second look)

## Findings
1. [major] [outside-knowledge] "Next step" lines in every opened row (for example "Run tools/ci/prepush.sh on claude/ci-fix-ops-acl-1796600000 to see it")
   Expected: A button, or a plain sentence saying what to do.
   What I saw / thought: A shell command with a branch name. There is no copy button and no hint of where to type it.
   Why it lost me: I cannot act without knowing a terminal and the repo.
2. [major] [no-next-step] "Why it failed" in the opened rows: "The factory stored only the commit 81d9eba, not the reason."
   Expected: The reason the check failed.
   What I saw / thought: It says it does not know. Task 2 ("what went wrong") cannot be answered.
   Why it lost me: Dead end on the exact question the screen exists to answer. The commit code means nothing to me.
3. [major] [wrong-signal] Headline "Factory running." beside "Pull request check 4 min of 5 / slowest 10 min" and "Full CI 9 min of 15 / slowest 12 min"
   Expected: A clear meaning for the two bars.
   What I saw / thought: The first bar is amber with a warning triangle but the headline says "running". The meaning of "4 min of 5" against "slowest 10 min" is only in the "?" panel.
   Why it lost me: The amber bar looks like a problem, yet it is not counted in "2 items failing". I cannot tell if it needs me. The black tick and dotted line are not labelled on the page.
4. [major] [disconnected] Banner "Blackbox wizard pop-up / Your live test pending" vs the failing rows
   Expected: "1 needs you" to explain itself.
   What I saw / thought: The banner has no label saying it is the "needs you" item and no icon naming the action. Its opened version says "Do the live test" but not what or where.
   Why it lost me: The thing that needs me is the least explained thing on screen.
5. [major] [hidden-state] Opened rows: stage dots in the row show Discover, Spec and Plan as "—" while the opened text says "Skipped"; the row beside the dots in the failing rows shows a ringed dot at Implement
   Expected: The row marks to match the opened list.
   What I saw / thought: Row for "ops audit log" has dashes for five steps, then a ringed dot on Implement. "Skipped" and "Not needed" both appear in the opened text. In "Finished, not moved on" the row says "PR 723 merged" but Implement and Merge read "Not recorded".
   Why it lost me: A merged item with "not recorded" steps looks like a contradiction. I cannot tell whether work was done and not logged, or not done.
6. [minor] [jargon] "Pull request check", "Full CI", "pre-push check", "PR", "Pre-push"
   Expected: Plain words.
   What I saw / thought: Only explained in the "?" panel. "Pre-push check" is explained as "The tests run on this PC before code is sent", which is fine but hidden.
   Why it lost me: The red chip is the main failure signal and I cannot read it without opening "?".
7. [minor] [jargon] Column headers above rows: Discover, Prototype, Clarify, Spec, Plan, Implement, Review, Merge
   Expected: One-line meaning on hover or beneath.
   What I saw / thought: They are explained only in "?". "Spec" and "Clarify" are vague.
   Why it lost me: Task 3 needs these meanings.
8. [minor] [wrong-signal] Row labels truncated: "ops audit log: accept the folder of…", "Local runner: fail-fast for ci-too…"
   Expected: Titles I can read.
   What I saw / thought: Cut off mid-word; the full title shows only after opening the row.
   Why it lost me: I cannot tell the two failing items apart without a click.
9. [minor] [hidden-state] Opening a row on the first screen
   Expected: A visible change near the click.
   What I saw / thought: The details open in the same list; with several open, I lose which row I clicked. Sections stay open when I open others.
   Why it lost me: Long page, no sticky header; headline scrolls away.
10. [major] [too-much-text] "?" panel, opened at the top of the page
   Expected: A small tooltip or collapsed section.
   What I saw / thought: About 150 words of glossary placed above the board; it pushes the page down. Words like "Done / Where it is now / Not reached yet / Skipped or not needed" are listed without showing the shapes.
   Why it lost me: Page jumps and I must scroll to compare the legend with the dots.
11. [minor] [jargon] Section "Tool or by hand": "By hand", "Tool", "Between stages", "7 could move", "0 moved", "a tool can check the match"
   Expected: Short, plain statement of who does what.
   What I saw / thought: Rows read "Prototype By hand 0 recorded; a tool can check the match". I take it a person does this and nothing is recorded, but I cannot tell if that is bad.
   Why it lost me: Nothing says whether "by hand" is a problem. 9 "by hand" in grey looks neutral; there is no sign of what I should do about it.
12. [minor] [no-next-step] "Hub jobs 17 to accept" and "Accept one: node tools/factory/ledger-hub.mjs <job> --outcome accepted"
   Expected: A button to accept.
   What I saw / thought: A command with a placeholder "<job>". The job names "claude-it-sonnet" give no id to substitute.
   Why it lost me: I do not know what accepting means, who accepts, or whether 17 waiting is bad.
13. [minor] [outside-knowledge] "Helper machines (hubs) Local hub idle / Remote hub idle", "Watchdog ... Scheduled tasks seen 3", "Old session files, ignored"
   Expected: Words I can follow.
   What I saw / thought: "Hub", "sessions", "Scheduled tasks seen", "Waiting on purpose", "Long run, looks fine" are not explained.
   Why it lost me: I cannot judge from them if the system is healthy.
14. [minor] [other] Header "Claude usage: 5 h 84%, week 96%"
   Expected: To know if it matters.
   What I saw / thought: Looks like a limit meter; 96% week is not marked as good or bad.
   Why it lost me: No label says what happens at 100%.
15. [minor] [wrong-signal] "Pull requests" list rows (#764 etc.) are links; "Running now" and "Hub jobs" rows are not
   Expected: Same behaviour across lists.
   What I saw / thought: Only the PR rows open GitHub; the PR links show no external-link icon.
   Why it lost me: I could not tell which rows go somewhere.
16. [minor] [other] On 390x844, the stage dots wrap into two lines of four, and the page puts the failing rows before the side sections.
   Expected: Same reading order.
   What I saw / thought: It works, but the dot labels and rows lose the column alignment, so which dot belongs to which step is shown only as text ("Implement" under the title).
   Why it lost me: Minor; acceptable.

## Balance
too wordy. Three worst places: (1) the "?" panel glossary, (2) the opened-row stage lists and "Next step" commands, (3) the "Tool or by hand" section with its many rows.

## Words I could not explain
Implement: pre-push check (what is checked and why it failed): failing rows
Full CI: speed bars
Hub job / hub: "Hub jobs", "Helper machines (hubs)"
Accepted / Not accepted yet / Redone or dropped: Hub jobs section
Watchdog: right-hand list
Waiting on purpose, Long run looks fine: Watchdog section
Needs packets, Packets verified, Not recorded, Written afterwards from notes: opened rows
Advance / unblock / sync: Next step commands
B1: Blackbox "unblock" command
Ledger: Hub jobs command
Slowest 1 in 10 runs: "?" panel (dotted line)

## Outside knowledge used
- What a command line is and that "node tools/..." is run in a terminal.
- That "PR 723 merged" means the code is already in the main product, so "Not recorded" means the factory missed it, not that the work is missing.
- That "CI" and "pre-push" are test runs, and that red means failed tests.
- That "hub" means a helper machine or AI worker.
- That the branch names (claude/gate-speed-n3) are code branches.

## Triage (author)

Words on first screen: 118 (round 1 ended at 117). No blocker. Majors 1, 4, 5 were partly outside-knowledge or real data; no third round (stop rule), what is left is listed below.

| # | Result | What changed or why not |
|---|---|---|
| 1 | fixed | Every command now has a Copy button. The commands stay because the user of this board is the person who runs the factory; a button that would run them is a later add (see PLAN.md). |
| 2 | rejected | The reason is not stored by the factory. The row says so and names the command that shows it. Reported to nachi as a real gap in the factory (store the failing step's last lines with the gate). |
| 3 | fixed | "slowest 10 min, over" now says over in words; tooltip and "?" explain the ticks and the amber. The bar is not counted in "items failing" because it is a speed, not a failing check. |
| 4 | rejected | The waiting item is the first row under the headline with a flag icon and the chip "Your live test pending"; what the live test is lives in the original note, which is the only source. |
| 5 | rejected | Dash means skipped or not needed, as the "?" panel says. A merged item with unrecorded steps is the real state of the factory (nobody recorded the merge); the row says so and gives the command. |
| 6, 7, 13 | rejected | Terms sit behind "?" by pipeline rule (jargon help never inline). Tooltips on the stage columns already name each stage; the "?" panel has the meanings. |
| 8 | rejected | 8-word label budget; full title one click away and as a tooltip. |
| 9 | rejected | Opening a row keeps the page in place; the chevron turns. A sticky header is a build question, not a prototype one. |
| 10 | rejected | The "?" panel is an overlay under the header, not part of the page flow, and is the one place for jargon help. |
| 11 | rejected | Whether "by hand" is a problem is nachi's call; the screen shows the count and which steps. |
| 12 | fixed | The command carries the real id of the latest hub job instead of a placeholder, with a Copy button. |
| 14 | rejected | Tooltip explains it; nachi knows his plan limit. |
| 15 | fixed | PR links show an external-link icon and "Opens GitHub" in the tooltip. |
| 16 | rejected | Acceptable on the phone (reviewer's own words); desktop wins per the standing rule. |
