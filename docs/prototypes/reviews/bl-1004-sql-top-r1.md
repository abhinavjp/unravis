Cost: about 90,000 tokens, 15 min (reviewer's estimate; fresh agent, not Sonnet, see Reviewer line)

```
GOLDFISH REVIEW, round 1
Reviewer: claude-opus-5-5, effort: medium
```

File: `web/prototype/bl-1004-sql-top-PROTOTYPE.html`, opened in Chromium (npm @sparticuz/chromium, Playwright) at 1440x900 and 390x844. Rendered text and clicks only; no page source read. Every switcher state, every deadlock mark, every "Show" in What happened, every statement row, every "?", Copy code, All plans seen, Show all 20, Try again, Open What to record, Open status, the time chips, Light theme and the phone deadlock button were clicked. 8 screenshots (1440 default, deadlock popover, row 1 open, a redundant 24 h one, Over 50, light + Error, 390 default, 390 Long numbers table).

Scenario given: "the app got slow at 14:00, was it the database?"

## Tasks
1. "The app got slow at 14:00. Was it the database? How do you know?" Partly: the banner "About 7 deadlocks and 1 new plan" and the two charts say something happened, but the screen never says yes or no. The only time shown is "10:00 to 11:00 UTC", so I cannot find "my" 14:00, and "Last 24 hours" / "Last 7 days" change nothing when clicked. "SQL Server processor share: Processor use was normal" (green tick) pulls me towards "no", while the processor chart peaks near 70 at 10:32.
2. "Something is marked as a warning. What went wrong, where, and what do I do?" Partly: deadlocks are clear as marks with exact times ("Deadlock at 10:01:12"). What to do is not: the popover's "See top statements" opens the same table for the whole hour, and the popover says "Which session was stopped is not recorded." The "new plan" warning has no "is this bad / what to do".
3. "Which work used the database most while it was slow, and what do I hand on?" Partly: "Statement 1A2B3C used the most CPU: 41.2 s", "In dbo.usp_GetOrderLines", and "Copy code" are there. I only guessed that the procedure name is what I pass to whoever owns the database; nothing says what the code is for.

## Story test
| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| Charts: BG-SRV-UK-01, default (Rows, Exact and counted) | Y: charts of one server, last hour | P: "About 7 deadlocks and 1 new plan", but the marks add to 8 if I count them | P: marks on the Deadlocks lane; the new plan's place is only in the table further down | P: time order only in "What happened" (collapsed) | N: banner warns, "Slowest query plans (Query Store): No query changed plan" says fine | Y: "See top statements" |
| Deadlock mark popover ("A deadlock happened here") | Y | Y: one exact time | P: no statement or session named | n/a | N | P: "See top statements" goes to the whole-hour table, not this deadlock |
| "Deadlocks counted here" (about 2 / about 3) | Y | P: "about 3 ... 1 of them has an exact time: 10:31:40" makes me recount everything | P | n/a | N | P: same as above |
| Top statements, row opened | Y | P: "A new plan was seen for 1 statement / Statement 1A2B3C used the most CPU" reads as if 1A2B3C got the new plan | P: the plan change is on row 2 | n/a | P | P: "Copy code"; what for is not said |
| What happened (opened) | Y | P: "7" next to the title looks like the 7 deadlocks; it counts 7 events | Y | Y: time order, newest first | P | Y: "Show" / "Show statement" |
| 20 rows | Y | Y | n/a | n/a | n/a | Y: "Show all 20" / "Show the first 10" |
| Long numbers | Y | Y | n/a | n/a | n/a | P |
| Totals low | Y | P: "Some readings were cut" (cut how, how much lower?) | N | n/a | P | N |
| Nothing heavy | Y | P: "No statement was heavy in this range. SQL Server was read." | n/a | n/a | P: "SQL Server was read" is odd | P: none, but not said that none is needed |
| Statements Not recorded (Deep off) | Y | Y | Y | n/a | n/a | Y: "Open What to record" |
| Loading | P: everything below the time chips is replaced | Y: "Reading the recording…" | n/a | n/a | n/a | wait |
| Error | P: charts and all cards gone | P: "The recording could not be read." no reason | N | n/a | N | P: only "Try again" |
| Reader stopped | Y | Y | Y | n/a | n/a | Y: "Open status" |
| SQL too old | Y | P: which version is needed? | Y | n/a | n/a | Y: "Nothing to do here." |
| Deadlocks Counted only | Y | Y | Y | n/a | n/a | n/a |
| Deadlocks None | Y | P: banner "No deadlock and 1 new plan" | n/a | n/a | P | Y |
| Deadlocks Not recorded | Y | P: banner is the fragment "1 new plan" | Y | n/a | n/a | P |
| Over 50 | P | P: "73 deadlocks", 50 red stripes across both charts; What happened shows "5" | N: the charts are unreadable | n/a | N | P |
| Watched list Fallback | Y | P: words only change behind "?" | n/a | n/a | n/a | n/a |
| Phone width 390 | Y | Y: deadlock lane becomes the button "About 7 deadlocks", which opens a list | Y | Y | as desktop | Y |

## Scan test
Takeaway in one sentence: "This server had about 7 deadlocks and a new plan in the last hour; a button shows the top statements."
Scan or read: scan
Visual or wall of text: scans on the first screen (one banner, one chart card, clear marks). It turns into text below the fold: five status cards, then the Top statements card stacks three text blocks (the "?" note, the intro sentence, the warning box) before the table. In Over 50 the charts become a wall of stripes.
Rough words on first screen: 121 at 1440x900 including the yellow prototype bar (about 30 of those); about 90 inside the dialog.

## Findings
1. [major] [needs outside knowledge / dead end] Time line "10:00 to 11:00 UTC" and the chips "Last 24 hours", "Last 7 days", default state.
   Expected: my own clock time (14:00) or both, and a way to get to the hour I care about.
   What I saw / thought: UTC only; the two other chips do nothing (no text or chart changes, "Last hour" stays pressed).
   Why it lost me: the incident question starts from a local clock time; I cannot tell whether this hour is my 14:00, so I may judge the wrong hour. Fix: show local time first with UTC secondary ("14:00 to 15:00 your time · 10:00 to 11:00 UTC"), and make the chips change the range in the prototype (or show them as not available).
2. [major] [things that do not connect] Area card "Slowest query plans (Query Store): No query changed plan" (green tick) vs banner "About 7 deadlocks and 1 new plan" and the Top statements box "A new plan was seen for 1 statement", default state.
   Expected: one answer to "did a plan change?".
   What I saw / thought: green "no", yellow "yes", one scroll apart.
   Why it lost me: I do not know which to trust. Fix: say what each source covers in its row ("Query Store: no change" vs "Recorder: 1 new plan for 7F00A1C"), or let the Query Store card reflect the plan the recorder saw.
3. [major] [unclear words] Top statements warning box: headline "A new plan was seen for 1 statement", sub-line "Statement 1A2B3C used the most CPU: 41.2 s.", default state.
   Expected: the sub-line names the statement with the new plan.
   What I saw / thought: I read it as "1A2B3C got a new plan"; the "New plan seen" chip is actually on row 2, 7F00A1C.
   Why it lost me: two unrelated facts in one box. Fix: name the statement in the headline ("New plan for Statement 7F00A1C at 10:31") and move "used the most CPU" out of the warning box (row 1 already shows it).
4. [major] [things that do not connect] Deadlock popover button "See top statements" (and "Which session was stopped is not recorded.").
   Expected: the statements in this deadlock, or at least statements near 10:01.
   What I saw / thought: the same whole-hour table, scrolled to; a "← Back to the deadlock" link appears.
   Why it lost me: the label promises a link between this deadlock and statements that the screen does not give. Fix: label it "See top statements for this hour", or show which rows ran at that minute.
5. [major] [things that do not connect] Deadlock count: banner "About 7", lane marks (3 diamonds, "about 2", "about 3"), "What happened 7", default state; "What happened 5" in Over 50.
   Expected: the marks and the list add up to the banner, and the number beside "What happened" means deadlocks.
   What I saw / thought: I counted 8 marks; only the "about 3" popover says "1 of them has an exact time: 10:31:40", and What happened lists 10:31:40 and "About 3 deadlocks counted" as two rows. "7" next to What happened counts 7 events (with a restart and a new plan), not 7 deadlocks; in Over 50 it says "5" next to 73 deadlocks.
   Why it lost me: I spent time adding up and still was not sure. Fix: drop the number beside "What happened" or make it "7 events"; show the counted row as "about 3 (incl. 10:31:40)".
6. [major] [too much / scan] Over 50: both charts covered by 50 red dotted lines; legend "Showing the newest 50 of 73 deadlocks".
   Expected: the charts stay readable.
   What I saw / thought: a wall of stripes; I cannot see the lock-wait curve under them, and the counted-mark legend entry is gone.
   Why it lost me: the busiest case is the one an investigator most needs. Fix: above a threshold keep marks in the Deadlocks lane only (or a per-minute count bar) and drop the vertical lines through the charts.
7. [major] [dead end] Error state: "The recording could not be read." with "Try again" only; the charts and all cards are gone.
   Expected: why, what to check, and the parts that did read still shown (the switcher puts Error under "Statements").
   What I saw / thought: an empty dialog with one button; Try again just brings everything back.
   Why it lost me: no way forward if it fails again. Fix: keep the charts, show the error in the Top statements card, and add one "what to check" line or a link to Open status (as Reader stopped does).
8. [major] [unclear words / no next action] "New plan seen" chip, row 2 detail "A new plan was seen at 10:31: plan 0x5D02B7E1C3A49F80 after plan 0x9A11F0C2D4E5B6A7. ?", column "Plans seen".
   Expected: whether a new plan is bad and what I do about it.
   What I saw / thought: two 16-digit hex codes and a "?"; a warning triangle in the banner, but no action anywhere.
   Why it lost me: "plan" is outside knowledge; the warning invites action and gives none. Fix: one line behind the "?" ("SQL Server changed how it runs this statement; if it got slower at 10:31, this is a likely cause"), hex codes collapsed.
9. [minor] [colour alone] Chart vertical lines: "Recorder restart" (grey dotted, about 10:06) vs deadlock lines (red dotted), default state. Same dotted style, only colour differs. Fix: a different line style or an icon at the top of the restart line.
10. [minor] [text collision] Deadlocks lane: the "about 2" and "about 3" labels touch the circle marks (1440). Fix: a small gap or put the number inside or under the mark.
11. [minor] [layout] Deadlock popover covers the chart titles ("Processor used by SQL Server" shows as "Pr", "Lock waits per second" as "Lo"). Fix: open the popover above the lane or to the side of the mark.
12. [minor] [unclear words] Popover toggle "? Which session lost?" opens "Which session was stopped is not recorded." A question that answers "unknown" costs a click. Fix: drop it, or show the answer directly in grey.
13. [minor] [things that do not connect] "SQL Server processor share: Processor use was normal" while the processor chart peaks near 70 at 10:32. Fix: say what normal means ("below 80 %" or "peak 70 %").
14. [minor] [too much text] Opened statement row repeats the four numbers already in the row (41.2 s, 58.9 s, 12,400, 1,203) as tiles. Fix: keep only the explanations behind the column headers' "?" and drop the tiles.
15. [minor] [too much text] Top statements card stacks three text blocks before the table (the "?" note, "The statements that used the most SQL Server time in this range.", the warning box). Fix: drop the intro sentence; the heading and the sort header already say it.
16. [minor] [unclear words] "No statement was heavy in this range. SQL Server was read." (Nothing heavy) and "No deadlock in this range. SQL Server was read." (None). "was read" is odd. Fix: "Checked: no heavy statement this hour."
17. [minor] [unclear words] Banner in Deadlocks Not recorded is the fragment "1 new plan"; in None it is "No deadlock and 1 new plan". Fix: "1 new plan; deadlocks not recorded".
18. [minor] [jargon inline] "SQL detail is switched off for this computer (the Deep setting)." "Deep" is inline jargon. Fix: put "Deep" behind a "?".
19. [minor] [unclear words] Totals low: "Some readings were cut, so these totals are lower than the real ones." Cut how, how much? Fix: a number ("2 of 12 readings missing").
20. [minor] [unclear words] SQL too old: "This SQL Server is too old for this view." No version named. Fix: "Needs SQL Server 2016 or later" (whatever applies).
21. [minor] [unclear] "Copy code" on an opened row: nothing says who the code is for. Fix: tooltip "to look the statement up in SQL Server".
22. [minor] [looks clickable, does nothing] Dialog "×" and "Close" do nothing (the × tooltip says "The existing close button"); the time chips do nothing (see 1). Fine for a prototype, but nothing on screen says so except the tooltip.
23. [minor] [phone] At 390 the long procedure name is cut with "…" ("dbo.usp_Reconcile_Customer_Ledger_Entries_For_…") in Long numbers; I did not find where to read it whole. Fix: wrap the name in the opened row.

## Balance
right on the first screen; too wordy below the fold. Three worst places: the Top statements intro stack (finding 15), the opened row with repeated tiles plus hex plan codes (14, 8), the stack of five SQL area cards above Top statements that the investigator must scroll past.

## Words I could not explain
plan / new plan / Plans seen: banner, Top statements, row 2
Statement 1A2B3C, Statement code 0x…: Top statements rows
Query Store: area card "Slowest query plans (Query Store)"
procedure, dbo.usp_…: under each statement
sessions: deadlock popover
Lock waits per second: second chart
Disk reads: pages read: table and opened row
recorder, "The recorder started again": legend, What happened
Deep setting, SQL detail, SQL reader: Not recorded and Reader stopped states
cached: Watched list "?" text
Consistency checks and damaged pages, Agent jobs: area cards

## Outside knowledge used
That a deadlock means two queries blocking each other and one being killed; that a stored procedure name (dbo.usp_…) is what a database owner would recognise; that a "plan" change can make one query slower; that UTC is not my local time; that "Times run" and "CPU time" together show a hot query. Without these I could not answer task 3.

## Triage (step 6, author, 25 Dec 2026)

Words on first screen: 119 (round 0: 119). One in, one out: the time line grew (local and UTC); the chart's middle axis label "50", "(dotted line)" in the key, the count beside What happened, the Top statements intro sentence, the "used the most CPU" line, the four number tiles in an opened row and the "Which session lost?" toggle went.

| # | Fixed / rejected | What changed, or why not |
|---|---|---|
| 1 | fixed | Times show in the Unravis time zone first and UTC second ("14:00 to 15:00 your time, 10:00 to 11:00 UTC"), as the approved status screen keeps UTC in the files and shows its own zone. Axis, marks, notes, What happened and plan times are local; an exact deadlock note adds the UTC time. The range chips work: Last 24 hours and Last 7 days redraw charts, deadlocks and statement sums. |
| 2 | fixed | The new-plan box says "The Query Store card above looks only at the slowest plans" (that card's approved help: the plans with the longest runs), and the plan "?" says what a plan is. The approved Query Store card is left unchanged. |
| 3 | fixed | The box now names one fact: "New plan seen for Statement 7F00A1C", "Seen at 14:31", with a Show statement button. The heaviest-statement line is gone (row 1 already shows it). |
| 4 | fixed | The button says what it gives: "See top statements for this hour" (or "these 24 hours", "these 7 days"), and the note says "The recording does not say which sessions or statements were in it." |
| 5 | fixed | A counted mark that shares its reading with an exact one says "about 2 more"; its note and What happened say "about 3 in all" and which one has an exact time. Marks now add up to the summary (3 + 2 + 2 = about 7). The number beside What happened is gone. Over 50 says "47 more on the chart. 23 older ones have no time kept." |
| 6 | fixed | Above 12 exact marks, and on every range longer than an hour, the lane counts deadlocks per bin (5 minutes, hour, 6 hours) as bars with the number, hollow when counted ones are included, and no lines cross the charts. A bin's note lists its deadlocks. |
| 7 | fixed | Error keeps the charts and every card. The Top statements card says "Top statements could not be read", "The charts above were read. If it fails again, check the SQL reader in Open status." with Try again and Open status. |
| 8 | fixed | The opened row says "A new plan was seen at 14:31. Often normal; a likely cause if this statement got slower after it." Both plan codes stay (D-6 A) on one quiet line, marked new; "All plans seen" only when there are more than two. "?" explains what a plan is. Copy code says what the code is for (title). |
| 9 | fixed | The restart line is long-dashed, the deadlock lines short-dotted; the key draws the same. |
| 10 | fixed | Count labels sit further from rings and bars. |
| 11 | fixed | The note opens in the flow under the lane with a pointer to its mark, so it covers no chart title or line. |
| 12 | fixed | The toggle is gone; the answer is shown in grey in the note. |
| 13 | fixed | The shortened processor card says "Normal: averaged 36 %, peak 69 %", computed from the drawn line. |
| 14 | fixed | The repeated tiles are gone; the column meanings are behind the Top statements "?". |
| 15 | fixed | The intro sentence is gone. |
| 16 | fixed | "No heavy statement in this range" / "Nothing to do here." and "No deadlock in this range." (spec REQ-043 words to update at approval). |
| 17 | fixed | "1 new plan; deadlocks not recorded", "No deadlock; 1 new plan seen". |
| 18 | fixed | "SQL detail is switched off for this computer." with a "?" that names the Deep setting. |
| 19 | rejected | The server's answer has only the state `cut` (bbSQLStateCut, a reading cut at its row cap or stopped early); it does not return how many readings were cut, so a count would be invented. |
| 20 | rejected | No version gate for the statements read is established in the code or spec (only the deadlock file needs 2017); a version number here would be made up. The words are the Open status SQL card's (REQ-043). |
| 21 | fixed | Copy code has the title "Copy the statement code, to look it up in SQL Server or send it to whoever runs the database". |
| 22 | rejected | The × and Close are the existing screen's buttons and out of scope; the prototype note says they do nothing here. The chips part is fixed under 1. |
| 23 | fixed | On the phone the procedure name wraps in full under the statement. |

Fixed 20, rejected 3. Round 2 (step 7) is due: round 1 had 8 majors, and the range views and the per-bin deadlock lane are new.
