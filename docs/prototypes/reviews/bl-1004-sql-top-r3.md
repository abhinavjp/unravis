Cost: estimate, about 90k tokens, 20 min (reviewer estimate; no completion note available)

Reviewer: claude-opus-5-5 (goldfish, fresh context)
Date: 2026-12-28
Findings: 14
Status: open items
html-sha256: f4b7fe241e1d7836173bf8034efdafd2db9cc6edc3145bb72efb74b42cc870b9

- [ ] M1 Counted only / Not recorded deadlock states have no next action
- [ ] M2 Banner "See top statements" next to the deadlock headline suggests a link that the screen later denies
- [ ] M3 Deadlock times and the exact/counted list sit below the fold, far from the bars
- [ ] M4 14:31:40 exact row sits inside the 14:31:30-14:31:45 counted row; can't tell if it is one of the 2 or a third
- [ ] M5 Last 24 hours: flat hatched "about 2" bar lying on the grey gap band
- [ ] M6 No path to "which statements were in the deadlock"
- [ ] m1 Deadlock bars are 12 px wide tap targets at 390
- [ ] m2 Over 50: cap explained under the axis; "Show 56 more" does not match 73 or 50
- [ ] m3 Deadlock lane y-axis shows only 0 and 3
- [ ] m4 Selection text repeated three times
- [ ] m5 "What happened" has no deadlock line
- [ ] m6 "No slow query changed plan" next to "New plan seen"
- [ ] m7 Statements are named by code only
- [ ] m8 "Recorder restart" marker gives no hint whether deadlocks could be missed

Process notes (honest limits): I accidentally printed the start of the HTML source with `cat` before opening it in the browser. I saw toolbar button names, `data-*` attributes and some CSS, but no logic I used for judging. I captured 9 screenshots and looked at 6 (budget 8). I did not try the light theme. The states toolbar was used as given. Text was read through innerText.

```
GOLDFISH REVIEW, round 3
Reviewer: claude-opus-5-5, effort: medium

## Tasks
Task as given: "The app got slow at 14:30. Were there deadlocks, when, how many, and which statements?"

1. Were there deadlocks around 14:30, and how many? Yes. The banner says "About 7 deadlocks and 1 new plan". A tall bar stands at about 14:31. Clicking it gives "14:31 to 14:32: about 3 deadlocks. 1 with exact time, about 2 counted only."
2. When exactly, and which are exact vs only counted? Partly. The legend "3 exact" (solid) / "about 4 counted only" (hatched) plus the "?" text is clear. The exact list ("14:31:40 Deadlock, exact time", "Between 14:31:30 and 14:31:45 About 2, counted only") sits below the CPU and lock-wait charts, off the first screen. The exact 14:31:40 falls inside the counted 14:31:30-14:31:45 window, so I could not tell if it is part of the "About 2" (see M4).
3. Which statements? Partly. The answer is "unknown". It is stated only in quiet text under the deadlock list: "The recording keeps only the time, not which sessions or statements were in a deadlock." The banner's big button "See top statements" made me first think the statements would answer it. "Top statements then" gives CPU-heavy statements for 14:30-14:35, named only by code and procedure.
4. What do I do next about the deadlocks? No. No button in the deadlock lane or list says what to do: no "record exact deadlocks", no "where to find the statements". The only primary button goes to the statements card.

## Story test
| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| First screen, Last hour, "Exact and counted" | Y: "Charts: BG-SRV-UK-01", SQL Server card | Y: "About 7 deadlocks and 1 new plan" | P: bar at ~14:31; the time is read from an axis about 350 px lower | n/a | Y: warning triangle on the banner | P: "See top statements", which is not about deadlocks |
| Bar 14:31 clicked | Y: band across all three charts | Y: tooltip "about 3 deadlocks. 1 with exact time, about 2 counted only" | Y | n/a | n/a | P: "Top statements then" / "Show the whole hour"; the filtered list is below the fold |
| "Top statements then" | Y: scrolled to the Top statements card, "← Back to the chart" | Y: "From 14:30 to 14:35", "does not link them to a deadlock" | P | n/a | n/a | P: open a row; it shows codes only |
| Deadlocks "Counted only" | Y | Y: "About 7 counted only" | P: "Exact times are not recorded on this setting." Which setting? | n/a | P | N: no button |
| Deadlocks "None" | Y | Y: "No deadlock in this range." | Y | n/a | Y | Y: nothing needed (not said, but clear) |
| Deadlocks "Not recorded" | Y | P: "The deadlock counter was not in these readings." | N: why, and how to fix it? | n/a | N | N: no button (the statements card has "Open What to record" in the same situation) |
| Deadlocks "Over 50" | Y | Y: "About 73 deadlocks" | P: "Exact times kept for the newest 50 of 73" sits under the time axis | n/a | P | P: "Show 56 more" |
| Last 24 hours | Y | Y: "About 15 deadlocks" | N: flat hatched "about 2" bar on the grey gap band | n/a | P | N |
| Last 7 days | Y | Y: "About 19 deadlocks", "per 2 hours" | Y: bars bunch on 25 Dec | n/a | P | P |
| Statements "Not recorded" / "Error" | Y | Y | Y | n/a | Y: says not fine | Y: "Open What to record", "Try again", "Open status" |
| 390 x 844 first screen | Y | Y: banner | N: the deadlock lane is below the fold (the prototype toolbar takes ~300 px) | n/a | Y | P |

## Scan test
Takeaway in one sentence: about 7 deadlocks happened, mostly as small red bars, with a cluster at ~14:31 that lines up with the CPU and lock-wait spikes.
Scan or read: scan
Visual or wall of text: visual. One banner, three stacked charts, a solid-vs-hatched legend. The heaviest text block is below the fold: the "?" help of the deadlock lane (4 sentences).
Rough words on first screen: 70 (without the prototype toolbar)

## Findings
1. [major] [dead-end] Deadlock lane, states "Counted only" ("Exact times are not recorded on this setting.") and "Not recorded" ("The deadlock counter was not in these readings.")
   Expected: what to change so I get exact times or any deadlocks next time, and one button to do it.
   What I saw / thought: a sentence, no button. "This setting" is not named. The statements card in its own "Not recorded" state does offer "Open What to record".
   Why it lost me: a dead end in exactly the states where I need help.
   Fix: use the statements card's pattern. One short line plus the same "Open What to record" button, e.g. "Exact deadlock times are off. [Open What to record]". "Not recorded": "Deadlocks were not recorded here. [Open What to record]". Drop "counter was not in these readings".

2. [major] [wrong-signal] Banner "About 7 deadlocks and 1 new plan" with its only, primary button "See top statements" (all deadlock states, first screen)
   Expected: the big button next to a deadlock headline helps with the deadlocks.
   What I saw / thought: it jumps to CPU-heavy statements. For a moment I read the top statement (new plan, 14:31) as "the cause". The screen only later says the recording does not link statements to deadlocks.
   Why it lost me: I could take a wrong conclusion, blaming Statement 7F00A1C.
   Fix: let the button follow the headline. With deadlocks present: "Show deadlocks" (scrolls to the list) as the primary, statements secondary. Or split the banner into two chips: "7 deadlocks" leads to the list, "1 new plan" leads to statements.

3. [major] [hidden-state] "Deadlocks in this hour" list, placed after "Lock waits per second" (1440 x 900, first screen)
   Expected: the "when exactly" and "exact vs counted" answer right under the deadlock bars.
   What I saw / thought: on the first screen there are only bars with a 0/3 axis. The time ticks (14:00 ... 15:00) sit about 350 px lower, under two other charts. The list with the exact times is below the fold.
   Why it lost me: to answer "when" I had to drag my eye down and scroll. After clicking a bar, the filtered list also changes below the fold with no sign.
   Fix: put the deadlock list (first 3 rows plus "Show N more") directly under the deadlock lane, or give the lane its own small time ticks. On a bar click, scroll the list into view or show "List below ↓" in the selection bar.

4. [major] [disconnected] Rows "Between 14:31:30 and 14:31:45 · About 2, counted only" and "14:31:40 · Deadlock, exact time" (also the bar tooltip "about 3")
   Expected: one clear count per moment.
   What I saw / thought: 14:31:40 lies inside 14:31:30-14:31:45. Is the exact one one of the "About 2", or a third? Only the bar total "about 3" lets me guess "a third". "About" on a count of 2 adds doubt.
   Why it lost me: "how many" became a puzzle at the one moment that matters (14:31).
   Fix: one row per 15-second window: "14:31:30-14:31:45 · 3 deadlocks: 1 exact at 14:31:40, about 2 counted only". Or nest the exact row under its window.

5. [major] [wrong-signal] Last 24 hours, deadlock lane: flat hatched bar labelled "about 2" lying on the grey band near 18:00 (tooltip "24 Dec 17:09 to 17:50, about 2 deadlocks")
   Expected: bars that are 15 minutes wide, in a chart titled "Deadlocks per 15 minutes".
   What I saw / thought: a 41-minute flat bar sitting on a grey band that otherwise means a gap (the "Not recorded" legend sits under the axis). Did deadlocks happen during the gap or not?
   Why it lost me: I could not read it at all. It looks like a different kind of mark with no legend.
   Fix: show it as a chip above the gap, "about 2 during the gap", with the tooltip "counted across a gap, time unknown". Add "gap" to the lane legend next to solid/hatched.

6. [major] [no-next-step] "The recording keeps only the time, not which sessions or statements were in a deadlock." (quiet text under the deadlock list)
   Expected: since "which statements" is my real question, one pointer to where I can find out.
   What I saw / thought: a full stop. I know (outside knowledge) that SQL Server keeps deadlock reports elsewhere, but the screen does not say so.
   Why it lost me: the task ends with "unknown" and no way on.
   Fix: shorten it to a chip "Statements not recorded" with a "?" that names the one place to look, or a button like "How to see the statements". Move it next to the lane legend so it is seen on the first screen.

7. [minor] [other] 390 x 844: the deadlock bars are 12 px wide tap targets (four bars at x 62, 102, 127, 210)
   Expected: bars easy to tap.
   Fix: make each bar's hit area at least 24 px wide (the visible bar can stay thin).

8. [minor] [hidden-state] "Over 50": "Exact times kept for the newest 50 of 73" sits under the time axis, and the list button says "Show 56 more"
   Expected: the cap explained where the hatched bars are. A "more" count that matches what I read.
   What I saw / thought: hatched bars at 14:00-14:07 with no hint why. Then 61 rows for 73 deadlocks.
   Fix: legend chip "50 exact (newest only)". Button "Show all 61 rows".

9. [minor] [other] Deadlock lane y-axis shows only "0" and "3" (Last hour)
   Expected: to read 1 vs 2 at a glance.
   Fix: there are only 4 bars, so put the count on top of each bar, or add ticks 1 and 2.

10. [minor] [too-much-text] After a bar click and "Top statements then", the same sentence shows three times: in the selection bar ("Showing 14:31 to 14:32: about 3 deadlocks"), in the tooltip, and in a line at the top ("... Top statements and the deadlock list follow.")
    Fix: keep the selection bar only. Drop the top line. Keep the tooltip only on hover or focus.

11. [minor] [disconnected] "What happened" list (processor, backups, checks, jobs, Query Store) has no deadlock line, though the banner leads with deadlocks
    Fix: add "Deadlocks · about 7 (3 exact)" as the first row, or leave deadlocks out of the banner.

12. [minor] [disconnected] "Slowest query plans (Query Store): No slow query changed plan" directly above the warning "New plan seen for Statement 7F00A1C"
    Expected: no contradiction.
    Fix: "1 plan changed, not slower" in the What happened row.

13. [minor] [jargon] Top statements rows named "Statement 1A2B3C", "Procedure 1977058079, name not visible". The opened row shows only "Statement code 0x...", "Plan code 0x..."
    Expected: some words of what the statement does.
    Fix: show the first line of the SQL text if it is recorded. If not, rename the column to "Statement (code)" and keep "Copy code" with its "?".

14. [minor] [hidden-state] Yellow triangle "Recorder restart" at ~14:05 under the charts
    Expected: whether deadlocks could be missed around a restart.
    Fix: tooltip "Recording restarted; a few seconds may be missing".

## Balance
right. First screen ~70 words and it scans. The text that does exist is in the wrong place, not too much: the key "statements not linked" sentence is buried, and the cap and gap notes sit under the axis.

## Words I could not explain
counted only: deadlock legend (helped by "?")
plan / new plan / Plans seen: banner, statements table
Query Store: What happened, plan warning
Lock waits: chart title
SQL detail, SQL reader: statements "Not recorded" states
Statement code, Plan code: opened row
"this setting": deadlocks "Counted only"
"deadlock counter ... readings": deadlocks "Not recorded"

## Outside knowledge used
What a deadlock is (the "?" explains it adequately). What a query plan and Query Store are. That SQL Server keeps deadlock reports with the statements somewhere else, so "not recorded" is a limit of this tool, not of the server. That a counter read every 15 s cannot give exact times.
```

## Triage (step 6, author, 28 Dec 2026)

Words on first screen: 120 (round 2: 118, budget 120). Two words in on purpose: the lane's y labels 1 and 2 (m3) and the "Which statements?" button (M6). Out: "See top statements" became "Show deadlocks", the prototype switch "Exact and counted" became "Exact + counted", and the restart detail went into a hover title instead of the key. Precheck: FAIL 0, WARN 6 (`bl-1004-sql-top-precheck/precheck-output-run7.txt`).

| Finding | Fixed / rejected | What changed, or why not |
|---|---|---|
| M1 | fixed | Counted only: a line under the lane head, "Exact times need SQL detail.", a "?" (SQL detail is Deep under What to record; it reads a SQL Server log file hourly, so exact times can come up to an hour late) and "Open What to record". Not recorded: "Deadlocks were not recorded for this range.", a "?" (any SQL setting reads the counter; if SQL Server is on, the reader may have stopped) and "Open What to record" plus "Open status". "Counter was not in these readings" and "this setting" are gone. |
| M2 | fixed | With deadlocks in the range the banner's only button is "Show deadlocks" (scrolls to the deadlock list and focuses its heading). Top statements stays one click away under "Top statements ↓" in the time row. With no deadlocks the button is unchanged. |
| M3 | fixed | The time axis moved from under the lock-waits chart to right under the deadlock bars (one axis, no extra ticks, like a timeline ruler). A bar click now names each exact second and counted window in the selection bar at the lane ("about 3 deadlocks. 1 at 14:31:40 (exact), about 2 counted between 14:31:30 and 14:31:45."), so the list below the fold is no longer needed to answer "when". |
| M4 | fixed | An exact time inside a counted 15-second reading now shares that reading's row: "Between 14:31:30 and 14:31:45 · About 3 deadlocks", sub-line "1 at 14:31:40 (exact), about 2 counted only". What happened uses the same words. "About" stays on counted numbers (D-2: a rough count). |
| M5 | fixed | A reading across a gap is no longer a flat hatched bar: it is a dashed bracket over the gap labelled "about 2, time unknown"; the lane legend adds "across a gap"; the tooltip says SQL Server counted them across a gap, so the time is unknown. |
| M6 | fixed | "Which statements?" in the lane head (first screen) opens: the recording keeps only when a deadlock happened; SQL Server keeps each report with both statements in its system_health session until its files fill up; in SSMS: Management, Extended Events, Sessions, system_health, filter on xml_deadlock_report. The list ends with the same first sentence and "Where to find them". Nothing new is recorded or read. |
| m1 | fixed | Each bar's tap area is at least 24 px wide, cut back only at the midpoint to a neighbouring bar so areas never overlap. Limit: in dense ranges (Over 50, every minute has a bar) the area is the bin width (5 px at 390); the list's "Show on chart" and the arrow keys reach every bar there. |
| m2 | fixed | "50 exact (newest only)" in the lane legend; the cap sentence ("The answer keeps exact times for the newest 50 of 73 deadlocks. The older ones show as counted.") is behind the lane "?"; the line under the axis went. The list button reads "Show all 61 rows". |
| m3 | fixed | The lane labels every whole number up to 4 (0, 1, 2, 3); above 4 it keeps 0, half and max. |
| m4 | fixed | The bar's tooltip no longer shows on the selected bar. The repeated line the reviewer read is the screen-reader live region (visually hidden); it now says only the selection ("Showing 14:31 to 14:32: ..."), without "Top statements and the deadlock list follow." |
| m5 | rejected | The five cards are the SQL Server cards approved on 24 Dec and unchanged by BL-1004; the deadlocks have their own lane, and the collapsed "What happened" (a different section) does list each deadlock. |
| m6 | rejected | "1 plan changed, not slower" would claim a plan change (D-6 rules out "plan changed") and a speed we do not have; the Query Store card and "New plan seen" come from different sources, and that card's wording is already flagged for the owner (round 2 M4). |
| m7 | rejected | No statement text in this release (D-4 as the brief keeps it); each row already carries its procedure name or id (D-1 B) and the code has its "?". |
| m8 | fixed | The restart triangle and its key carry a hover title "Recorder restart: 14:05:50 to 14:06:00 not recorded"; What happened says "The recorder started again, 10 seconds not recorded". |

Counts: 11 fixed (6 majors, 5 minors), 3 rejected. Open: the prototype toolbar still pushes the deadlock lane below the fold at 390 (review story table); it is prototype-only chrome, not part of the screen.
