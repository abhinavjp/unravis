Cost: about 75k tokens, about 14 min

GOLDFISH REVIEW, round 1
Reviewer: claude-sonnet-5-5, effort: medium

## Tasks
1. Partly: On the first screen the green banner "Recording. Newest reading 12 seconds ago." and seven rows (six "Recording", one "Quiet") say yes. I cannot tell what "everything it should" means: there is no list of what ought to be recorded, and the row "Windows events ○ Quiet" is neither fine nor broken (only the ? text says "The recorder may have seen no events or may have missed them"). In "SQL absent" and "SQL off" the banner still says "Recording." while SQL Server shows "— Not recorded".
2. Partly: The kind is easy to find, because it is the row with a non-green chip (for example "SQL Server  × Not readable", "▲ Behind by 22 minutes", "? Cannot tell"). "Since when" is not answered: the table has no start time for a problem. "First in the last 24 hours" and "Newest" are the only times, and Newest has no date. For SQL there is a sentence plus "Run unravis-blackbox sql-status on that computer to see why. It only reads." but only after opening the small collapsed line (for example "SQL sign-in needs permission"). For every other kind (Stopped, Cannot tell, Quiet, Behind) there is no action at all.
3. Partly: "Keeps 30 days, as set. Oldest: 6 Nov 2026 14:02 UTC." answers how far back. The table, though, covers only "Last 24 hours", and the "As of 14:02 UTC" line has no date. "Can I trust the newest numbers" is answered by the banner "Newest reading 12 seconds ago", but "PC clock wrong" (Newest 14:10:00 while As of 14:02) and the missing date on the Newest column make me doubt it, and Refresh shows no sign it did anything.

## Story test
| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| Coverage, "All fresh" (first screen) | P: "Coverage / web" under Unravis > Blackbox; "web" is never explained | Banner "Recording. Newest reading 12 seconds ago." | None shown; "Quiet" row is unclear | none shown | P: green banner, but "Quiet" and the 10-minute-old Windows events are unexplained | None. Only Refresh, ? and Close; Close goes to a list |
| Stopped | P: subtitle is now "This PC" (was "web") | "Stopped. The newest reading is 14 minutes old." | All seven rows "■ Stopped"; SQL row is dashes | none | N | None. No restart step, no cause, no when it stopped |
| SQL behind | P | "SQL is 22 minutes behind the rest." | Row "SQL Server ▲ Behind by 22 minutes" | none | N | None. Collapsed "SQL is readable" does not talk about lag |
| SQL not readable | P | "SQL not readable." | SQL Server "× Not readable" | none | N | P: open "SQL sign-in needs permission", run a command "on that computer" |
| Saved copy | P | "Saved copy. Last pulled 09:10 UTC." | none | none | P: all green, but data is old by an unknown amount | None. Meaning of "Saved copy" and what to do not given |
| Saved copy, recorder stopped | P | "Saved copy. Last pulled 09:10 UTC. The recorder had stopped." | all rows Stopped, Newest 08:5x | none | N | None |
| PC clock wrong | P | "This PC's clock looks wrong. Times below are the recorder's." | Newest (14:10) later than As of (14:02); rows still green | none | N | None |
| Remote SQL unknown | P | "Recording. The recorder cannot say why SQL is off." | SQL "? Cannot tell"; Windows services "— Not recorded" | none | N | P: collapsed "SQL reason unavailable", command to run |
| Never recorded | P | "This Blackbox has not recorded anything yet." | all rows "— Not recorded" | none | N | None. No way to start recording |
| Read error | P | "Could not read the Blackbox recording." | not said | none | N | "Try again" (cause not given) |
| Loading | P | "Reading the recording..." | none | In progress; stays for 3.5 s+ with Refresh greyed out | Cannot tell | None except Close |
| Read limit | P | "Wait a minute and try again." | not said what is limited | none | N | "Try again" (it silently showed healthy data) |
| No Blackboxes | P: no subtitle | "No Blackbox is saved yet." | none | none | P | "Add a Blackbox" (opened a Coverage screen "This Blackbox has not recorded anything yet", not an add form) |
| Read cut short | P | "The read was cut short. Some readings may be missing." | three rows "? Cannot tell" | none | N | None |
| Recorded gaps | P | "17 gaps on 2 December. Each lasted 45–48 seconds." (green ✓) | Host numbers Gaps = 17; not clickable | none | P: green yet 17 gaps; "As of 00:00 UTC" | None |
| Earlier gaps | P | "7 gaps on 30 November." (green ✓) | Host numbers Gaps = 7 | none | P: table is for 30 Nov, not today | None |
| SQL sign-in failed | P | "SQL not readable. Sign-in failed." | SQL Server "× Not readable" | none | N | P: open collapsed text; its wording says a right is missing, which contradicts "sign-in failed" |
| SQL excess rights | P | "SQL stopped because its sign-in has too many rights." | SQL Server "× Not readable" | none | N | P: "Remove the extra rights" (where, who, how not given) |
| SQL denied | P | "SQL refused the recorder." | SQL Server "× Not readable" | none | N | P: the command line only |
| SQL absent | P | "Recording. SQL Server is not installed." | SQL Server "— Not recorded" | none | Y | None needed |
| SQL off | P | "Recording. SQL is off." | SQL Server "— Not recorded" | none | P: SQL is off, but is that wanted? | None |
| Blackbox list (after Close) | P: two items, "web" and "This PC" | none | none | none | cannot tell | "Open status", "Open charts" |
| Blackbox status (stub) | P | Shows only the banner line | none | none | P | "Open charts", "Coverage", "Close" |
| Blackbox charts (stub) | P | Empty apart from the heading | none | none | cannot tell | "Coverage" link, "Close" |

## Scan test
Takeaway in one sentence: A page called Coverage with a green "Recording" banner and a table of seven things that are all "Recording" except one "Quiet".
Scan or read: scan for the all-good state; read for every problem state, because the real cause and action sit in a collapsed line and in the ? panel.
Visual or wall of text: Mostly visual on the first screen: icon chips, a banner, a table. The ? panel is a wall of eight short lines.
Rough words on first screen: about 135 (including the yellow example bar)

## Findings
1. [major] [wrong-signal] Table columns "First in the last 24 hours" and "Newest", every screen
   Expected: "First" to be the earlier time and "Newest" the later one.
   What I saw / thought: "First" reads "05-Dec 14:02:00" with a date, and "Newest" reads "14:01:48" with no date, so the first reading looks later than the newest. (Hovering showed the Newest date is 06-Dec; the screen text does not.) In "Recorded gaps" the header says "As of 00:00 UTC" while Newest is "02-Dec 23:59:48".
   Why it lost me: I could not tell when anything started or whether the recorder started today, which is the "since when" of Task 2.
2. [major] [no-next-step] Banner "Stopped. The newest reading is 14 minutes old." (Stopped state) and "Saved copy ... The recorder had stopped."
   Expected: a stated cause or a step to start it again.
   What I saw / thought: Only Refresh, ? and Close. The collapsed "SQL is off" line says "The service may be stopped, missing or turned off."
   Why it lost me: the worst news on the page has no action next to it.
3. [major] [jargon] Collapsed line in five states: "Run unravis-blackbox sql-status on that computer to see why. It only reads."
   Expected: tell me where to type it and which computer.
   What I saw / thought: "that computer" is "web" or "This PC", and I do not know where a command is typed. The text is not clickable and has no copy control.
   Why it lost me: I cannot act on it without outside knowledge (a command prompt, a server).
4. [major] [hidden-state] Small green "▶ SQL is readable" / "SQL sign-in needs permission" line under the table, all states
   Expected: the SQL cause to be part of the banner.
   What I saw / thought: The cause and the fix are in a collapsed line below the table, at the bottom, while the banner above says only "SQL not readable." In healthy states the same line only repeats "SQL is being recorded and the SQL login the recorder uses passed the rights check."
   Why it lost me: I did not know the line was a button until I clicked it.
5. [major] [wrong-signal] Row chip "○ Quiet" on Windows events, all states
   Expected: either fine or not fine.
   What I saw / thought: It sits under a green "Recording" banner, but the ? panel says it may mean "missed them". The row also shows Newest "13:52:00", ten minutes behind the others, with no hint whether that matters.
   Why it lost me: I cannot answer Task 1 for this row without guessing.
6. [major] [wrong-signal] "PC clock wrong" state
   Expected: a clear verdict on whether to trust the numbers.
   What I saw / thought: Banner "This PC's clock looks wrong. Times below are the recorder's." but all rows keep green "✓ Recording", and Newest "14:10:00" is later than "As of 14:02 UTC".
   Why it lost me: it says do not trust the times, yet no row shows that and no step is offered.
7. [major] [wrong-signal] "Recorded gaps" and "Earlier gaps" states, green ✓ banner "17 gaps on 2 December. Each lasted 45–48 seconds." / "7 gaps on 30 November."
   Expected: a warning colour for missing data, and where to see the gaps.
   What I saw / thought: Green tick, "Recording" chips, "Gaps" cell "17" that does nothing when clicked. The table says "Last 24 hours" but shows 2 Dec (or 30 Nov) times, so I cannot tell whether the recorder is running today.
   Why it lost me: the sign says fine, the number says not fine.
8. [major] [hidden-state] "Refresh" button, all normal states
   Expected: a visible change, such as a new "As of" time or a "Updated just now" note.
   What I saw / thought: "Reading the recording..." flashes, then the page returns exactly as before, same "As of 14:02 UTC".
   Why it lost me: I could not tell that anything happened.
9. [major] [outside-knowledge] Help panel (?) line "Recommended decisions: D-1 A, D-2 A, D-3 A. Quiet events follow the recorder's health."
   Expected: help for a user.
   What I saw / thought: Internal decision codes. Also "In the All fresh example, the newest Windows event reading is 10 minutes old." refers to a test picture.
   Why it lost me: I do not know what D-1 A is, and "All fresh example" means nothing to me.
10. [major] [disconnected] Banner "SQL not readable. Sign-in failed." versus collapsed text "The SQL login is missing a right the recorder needs, so SQL is not recorded." (SQL sign-in failed state)
    Expected: the detail to explain a failed sign-in.
    What I saw / thought: The detail is word for word the "SQL not readable" detail (missing right), and the chip says "Not readable", the heading says "sign-in needs permission" in the other state. Three names for nearly one problem.
    Why it lost me: I do not know if it is a wrong password, a missing right or a refusal.
11. [major] [no-next-step] "SQL stopped because its sign-in has too many rights." / "Remove the extra rights."
    Expected: where and how to remove them.
    What I saw / thought: No place, name of the login, or person is given.
    Why it lost me: I would be guessing.
12. [major] [dead-end] "Read error" and "Read limit" states
    Expected: a reason, then a retry.
    What I saw / thought: "Could not read the Blackbox recording." has "Try again" only. "Wait a minute and try again." gives no hint of what limit. Clicking "Try again" in the Read limit state replaced the screen with the healthy "Recording." table without saying so.
    Why it lost me: I could not tell if the problem was real, and the success looked like it came from nowhere.
13. [major] [dead-end] "Loading" state
    Expected: it ends or says it is taking long.
    What I saw / thought: "Reading the recording..." still showing after 3.5 seconds, Refresh greyed out, nothing else except Close.
    Why it lost me: no sign of progress or timeout.
14. [major] [disconnected] Footer "CLI unravis blackbox coverage --host web" on a screen whose subtitle says "This PC"
    Expected: the same name in both places.
    What I saw / thought: The subtitle switches between "web" and "This PC", the command always says "--host web". "web" is never explained.
    Why it lost me: I cannot tell which machine I am looking at.
15. [major] [dead-end] "Add a Blackbox" button in "No Blackboxes" state
    Expected: a form or steps to add one.
    What I saw / thought: It opened a Coverage screen "This PC — This Blackbox has not recorded anything yet."
    Why it lost me: I wanted to add something, but ended up on an empty report.
16. [minor] [dead-end] "Blackbox status" and "Blackbox charts" screens, reached by Close then "Open status" / "Open charts"
    Expected: content.
    What I saw / thought: Status is one banner line plus "Open charts", "Coverage", "Close". Charts is only a heading plus a "Coverage" link and "Close".
    Why it lost me: pages with nothing to read. Also "Close" from Coverage goes to a list, not back to where I came from.
17. [minor] [jargon] Row label "Waiting requests per pool"
    Expected: a plain meaning.
    What I saw / thought: "pool" and "waiting requests" are not explained; the ? panel explains "IIS" only.
    Why it lost me: I do not know what it measures or when low is good.
18. [minor] [jargon] "Host numbers", "Programs running", "Windows services", "IIS request logs" (rows)
    Expected: one short hint each.
    What I saw / thought: "Host numbers" could be anything; "IIS" is explained only in the ? panel (outside knowledge: IIS is a web server).
    Why it lost me: I cannot say which rows matter for my question.
19. [minor] [hidden-state] Banner "Saved copy. Last pulled 09:10 UTC."
    Expected: what a saved copy is and how old is too old.
    What I saw / thought: Rows say "Recording" in green although the copy is from earlier ("As of 09:10 UTC").
    Why it lost me: "Recording" reads as now, but the data is old.
20. [minor] [too-much-text] "?" panel, eight lines opened above the table
    Expected: short help.
    What I saw / thought: Eight lines that repeat the table (Not recorded, First means first within the last 24 hours, All seven kinds stay visible, Refresh is manual).
    Why it lost me: a wall of small grey text; it pushes the table down.
21. [minor] [jargon] "Lag", "Behind compares it with the newest host reading", help panel
    Expected: plain words.
    What I saw / thought: "Lag" is never used on the page itself ("Behind by 22 minutes").
    Why it lost me: extra vocabulary with no use.
22. [minor] [jargon] Long caption "Keeps 30 days, as set. Older records were removed to stay under 5 GB." (SQL behind state)
    Expected: why that matters.
    What I saw / thought: "as set" - set by whom, where? "5 GB" appears from nowhere.
    Why it lost me: I do not know if records were lost.
23. [minor] [wrong-signal] Footer line "CLI unravis blackbox coverage --host web · MCP blackbox_get_coverage · Code mode ..."
    Expected: something I can click or copy.
    What I saw / thought: Small grey code text next to Close. Looks clickable, is not.
    Why it lost me: three unlabelled jargon words (CLI, MCP, Code mode).
24. [minor] [other] Yellow top bar "Example ▼ All fresh" and "Light theme"
    Expected: part of the page.
    What I saw / thought: A drop-down of 22 names such as "PC clock wrong", "Remote SQL unknown". It looked like a filter on the report until the bar said "Example data."
    Why it lost me: I thought it was a real control.
25. [minor] [other] Mobile 390x844, "SQL not readable" row
    Expected: same clarity.
    What I saw / thought: Works without sideways scroll, but the chip "× Not readable" wraps to two lines and the collapsed SQL line is cut off at the bottom, below the fold.
    Why it lost me: the only action sits off-screen.
26. [minor] [wrong-signal] Stopped state, SQL Server row "■ Stopped — — —"
    Expected: a distinction from the others.
    What I saw / thought: The SQL row has dashes while the other six rows have times, so SQL never recorded, yet it says "Stopped".
    Why it lost me: "Stopped" implies it once ran.

## Balance
too wordy; the three worst places: the ? help panel (eight lines, includes "Recommended decisions: D-1 A..."), the collapsed SQL text blocks (two to three sentences each plus a command), and the banners in problem states.

## Words I could not explain
Quiet: Status chip on "Windows events", all states
Gaps: Table column header, banner "17 gaps"
Newest: Column header; "Newest reading"
First in the last 24 hours: Column header
Saved copy: Banner in two states
Behind: Chip "Behind by 22 minutes"
Blackbox: Page title, list screen
This PC / web: Subtitle under Coverage
Host numbers: Row label
Waiting requests per pool: Row label
IIS request logs: Row label
Not recorded: Chip, rows in several states
Cannot tell: Chip
Lag: ? panel
unravis-blackbox sql-status: Collapsed SQL text
CLI / MCP / Code mode: Footer line
Recorder: Banners everywhere
Rights check, SQL login, rights: Collapsed SQL text

## Outside knowledge used
Knowing "SQL" is a database server and "IIS" is a web server. Knowing "CLI" is a text command line and that "unravis-blackbox sql-status" is something typed into a terminal on a server. Knowing "UTC" means a world time zone. Knowing what a login's "rights" are. Reading "Quiet" as probably normal came from guessing, not from the screen.
