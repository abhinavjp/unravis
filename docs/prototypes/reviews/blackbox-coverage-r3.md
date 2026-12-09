Cost: about 110000 tokens, about 17 min (estimate; no meter available)

```
GOLDFISH REVIEW, round 1
Reviewer: claude-sonnet-5-5, effort: medium

## Tasks
1. Partly: The first screen shows "Window  [✓ Last 24 hours] [From my investigation]  As of 6 Dec 14:02 UTC" and the column "Oldest reading 05-Dec 14:02:00 / Newest reading 14:01:48". So I can see a day and a time. I cannot change anything from the first screen: the only other button is "From my investigation". Only after pressing it do I see "Investigation window 6 Dec 2026 02:00 → 02:30 UTC · 30 min  [Change]" and "Compare it with (comparison period) 5 Dec 2026 02:00 → 02:30 UTC · 30 min  [Change]". The "Last 24 hours" button has no way to pick another length. Dates are written five different ways (see finding 3), so "which dates" took work.
2. Partly: On the first screen: No, nothing mentions a comparison period. After pressing "From my investigation": Yes, the column "Comparison period" shows "✓ Recorded" or "— Not recorded" per row. The same column shows "Not recorded" for the "Cut short" example where the banner says "Some readings may be missing" (the row says "Cannot tell"), so "Not recorded" does not always mean "nothing was recorded". The line "Not recorded here means there is nothing to compare with" helps, but it is shown even when every cell says Recorded.
3. Partly: The button "Refresh" (top right) is the only candidate. The words "press Refresh" appear only inside some banners (for example "Stopped. ... then press Refresh."). The first screen's banner "Recording. Newest reading 12 seconds ago." never says to press anything. The "?" help says "Refresh is manual", which is the only place that tells me nothing updates by itself. After I pressed Refresh on the stopped example it said "Updated just now" and the row still said "Stopped", so it is a re-check button, but nothing on the screen says that.

## Story test
| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| Coverage, All fresh (first screen) | P: "Coverage / the computer called web" under a header "Unravis | Blackbox". I do not know what Coverage covers until I read the table | P: "Recording. Newest reading 12 seconds ago." with a ✓ | No problem; "Windows events" shows "○ Quiet" which is neither good nor bad | None shown; the screen is a snapshot ("As of 6 Dec 14:02 UTC") | Mostly: green ✓ banner, ✓ chips. "Quiet: Few events. Usually fine." keeps me unsure | None shown. Refresh is the only button |
| Coverage, From my investigation | P: same screen; a block with two windows and "Change" buttons appears | P: table gains three columns "Status now / Investigation window / Comparison period"; the old "Oldest reading / Newest reading / Gaps" columns vanish | N/A | N | Mostly yes (all ✓ Recorded) | Not clear whether "Status now" is still the 24-hour view | "Change" next to either window |
| Change investigation window / Change comparison period (picker) | P: a panel opens in place, between the windows and the table | N: nothing says "opened"; the panel just appears | N/A | Pick "Quick ranges", or click a day, then Apply or Cancel | After Apply: "Investigation window changed." | Yes | Apply |
| Window too long | P | N: the picker is already open on arrival | "× Each window needs an end after its start, and no window may be longer than 7 days." sits under the time boxes | I cannot tell what I did to get here | No | Pressing Apply did nothing and nothing explained why | Pick a shorter range; "Last 30 days" in the same panel breaks the 7-day rule |
| Stopped | P | Y: "Stopped. Last reading 14 minutes ago, Nov 28 13:48 UTC." | Y: rows say "■ Stopped"; SQL Server says "— Not recorded" | N | No | Y: "Start the Unravis Blackbox service on that computer, then press Refresh." (I cannot do this from this screen) | Refresh does not start anything; after Refresh still Stopped |
| SQL behind | P | Y: "SQL is 22 minutes behind the rest." | Y: SQL Server row "▲ Behind by 22 minutes" | N | No | Y: "press Refresh in a few minutes" | Refresh |
| SQL unreadable / Sign-in failed / Too many rights / SQL denied | P | Y: a banner such as "SQL login needs permission." | P: the SQL Server row says a second, different sentence ("The SQL login is missing a right the recorder needs.") with "Show details" | N | No | P: "unravis-blackbox sql-status" with "Copy command", then "Send the output to your database administrator." I have no place on screen to paste or run it | Copy command (then leave the screen) |
| Saved copy | P | P: "Saved copy. Last pulled 09:10 UTC." | N: no date on "09:10"; table says "◈ Saved" | N | P | "Copy again to refresh it" but there is no button called Copy again | Refresh, which only moves "As of 09:10" to "09:11" |
| Copy, stopped | P | P: "Saved copy. Last pulled 09:10 UTC. The recorder had stopped." then the next line repeats "The recorder had stopped. This is an older copy." | Rows "■ Stopped" | N | No | Same dead "Copy again" | None visible |
| Clock wrong | P | P: "This PC’s clock looks wrong." | N: every row says "▲ Times unreliable" | N | No | P: "Check the date and time on this PC and on the computer called This PC." Same name twice | None |
| SQL unknown | P | P: "Recording, but the recorder cannot say why SQL is off." | SQL row "? Cannot tell"; also "Windows services" says "— Not recorded" with no explanation anywhere | N | No | Y: command + "Copy command" | Copy command |
| Never recorded | P | Y: "This Blackbox has not recorded anything yet." | All rows "— Not recorded" | N | No | Y: "Start the Unravis Blackbox service on the computer, then press Refresh." | Refresh |
| Read error | P | Y: "Unravis could not read the recording from that computer." | Not said why | N | No | Y: "Try again" | Try again (it worked at once and showed the fresh table) |
| Loading | P | Y: "Reading the recording..." | N/A | N | Unknown | Wait; only "Close" | Close |
| No Blackboxes | N: header shows "Unravis | Blackbox | Coverage" with no computer name | Y: "No Blackbox is saved yet." | N/A | N | No | Y: "Add a Blackbox" | Pressing it showed "Adding a Blackbox is a separate screen (not built yet)." Dead end |
| Cut short | P | Y: "The read was cut short. Some readings may be missing." | Three rows "? Cannot tell" | N | No | "Press Try again" | Try again at the bottom, below "For the team" |
| Read limit | P | Y: "Unravis asked too often; wait a minute." | N/A | N | No | Try again | Try again worked instantly, so "wait a minute" was untrue |
| Gaps / Earlier gaps | P | Y: "17 gaps on 2 December. Each lasted 45–48 seconds." | Y: "17 ›" in the Gaps column on Host numbers | N | Banner says "Nothing to do." with a ▲ | "open the number to see when" | "17 ›" opens a list of only 3 lines then "… 17 total" |
| Comparison missing | P | Y: "Recording started at 2026-12-05 18:00, so there is no earlier time to compare with." | Y: whole "Comparison period" column "— Not recorded" | N | No | Y: "Choose the comparison period yourself." | "Change comparison period" |
| Window gap | P | P: only the "Investigation window" cell for Host numbers: "▲ Partly recorded (23 of 30 minutes) Missing 02:11 to 02:18" | Y: that cell | N | The banner above still says ✓ "Recording" | None | None |
| Close (bottom of Coverage) | N: lands on a "Blackbox" list: "web [Open status] [Open charts]" and "This PC [Open status]" | P: screen replaced | N/A | N | N/A | "Open status" | "Open status" shows "Blackbox status" with a "Coverage" button and a "Close" button |
| Blackbox charts | P: "Blackbox charts / web" | Y: just a "Coverage" link and "Close" | N/A | N | N/A | "Coverage" | Coverage (returns to this screen) |

## Scan test
Takeaway in one sentence: A green "Recording" banner and a table of seven ✓ rows for a computer called web, for the last 24 hours.
Scan or read: scan (for the fresh state); read for any state with a problem.
Visual or wall of text: Mostly visual on the first screen (✓ chips, a coloured banner, a table). It turns into text as soon as a problem state or "From my investigation" is shown. The heaviest block is the three sentences under the investigation table ("These are the same windows ... Changing them here changes them there." plus "Not recorded here means ... It may not have been healthy."), and the six-sentence "?" help.
Rough words on first screen: 181 (including the yellow "Example data" bar)

## Findings
1. [major] [disconnected] "Gaps" column and the banner "17 gaps on 2 December. ... open the number to see when." in the From my investigation view
   Expected: after switching to "From my investigation", I could still find the 17 gaps.
   What I saw / thought: the banner still says "open the number", but the number is gone because the column "Gaps" is gone. Only the "Window gap" example shows a missing stretch ("Missing 02:11 to 02:18"), and only in that column.
   Why it lost me: the instruction points at something not on screen.

2. [major] [no-next-step] The "17 ›" gap list, Gaps column, "Gaps" example
   Expected: all 17 gaps.
   What I saw / thought: three lines ("00:14:10 – 00:14:56 (46 seconds)" ...) then "… 17 total on 2 December". The title says "17 example gaps". Times have no date. The other 14 cannot be reached.
   Why it lost me: the banner promised "to see when" and I see only 3 of 17. The word "example" appears in a real-looking list.

3. [major] [wrong-signal] Date and time formats everywhere on the first screen and in states
   Expected: one style.
   What I saw / thought: "As of 6 Dec 14:02 UTC", "05-Dec 14:02:00" (Oldest reading), "Kept 30 days. Oldest: 6 Nov 2026 14:02 UTC", "6 Dec 2026 02:00 → 02:30 UTC", "Nov 28 13:48 UTC" (month before day, Stopped banner, while the same screen says "28 Nov"), "2026-12-05 18:00" (Comparison missing), "2026-12-06" in the picker boxes, and "09:10 UTC" with no date (Saved copy).
   Why it lost me: I could not tell if "Nov 28" and "28 Nov" are the same, and in Task 1 I had to compare five styles.

4. [major] [jargon] "Oldest reading" column, Last 24 hours view
   Expected: the oldest reading that exists.
   What I saw / thought: every row says exactly "05-Dec 14:02:00", i.e. 24 hours before "As of 14:02". It reads like the start of the window, not a reading. Then "Kept 30 days. Oldest: 6 Nov 2026 14:02 UTC." says "Oldest" about something else.
   Why it lost me: two different "oldest" with different values, and no row ever differs.

5. [major] [hidden-state] Refresh button (top right), all states
   Expected: something visibly new.
   What I saw / thought: the whole body is replaced by "◷ Reading the recording..." for about a second, then returns with a small line "Updated just now" and "As of 6 Dec 14:03 UTC". "Newest reading 12 seconds ago." is unchanged and every number is identical. On "Stopped" and "Saved copy" it also says "Updated just now" while the data did not change.
   Why it lost me: I cannot tell whether anything was checked. "Updated just now" disappears when I press "Last 24 hours".

6. [major] [no-next-step] "Copy again to refresh it." (Saved copy and Copy, stopped banners)
   Expected: a button named Copy again, or a place to go.
   What I saw / thought: no such button. "Refresh" only moves "As of 09:10" to "09:11".
   Why it lost me: the only instruction is something I cannot do from here.

7. [major] [dead-end] "Add a Blackbox" button, No Blackboxes state
   Expected: a form or a next screen.
   What I saw / thought: it replaced the text with "Adding a Blackbox is a separate screen (not built yet)." Nothing else.
   Why it lost me: the empty state's one instruction ends in a dead end.

8. [major] [outside-knowledge] SQL banners (unreadable / Sign-in failed / Too many rights / SQL denied / SQL unknown): "Type this on the computer called This PC, in a command prompt as an administrator. ... unravis-blackbox sql-status ... Send the output to your database administrator."
   Expected: something I can do on this screen.
   What I saw / thought: I must open another program on another machine, run a command, and send the output to a person I do not know. The banner title is also different from the row text under it ("SQL login needs permission." / "The SQL login is missing a right the recorder needs.") and "Show details" adds a third sentence.
   Why it lost me: three messages for one fault and an action outside the screen. "this PC" vs "the computer called This PC" (finding 10).

9. [major] [wrong-signal] "Investigation window" column in "Cut short", "Clock wrong" and "Stopped" states
   Expected: matches the banner.
   What I saw / thought: "Cut short" says "Some readings may be missing" and the rows say "? Cannot tell", but the Investigation window and Comparison period cells say "— Not recorded". "Clock wrong" says "Do not trust the times below" but the cells say "✓ Recorded". "Window gap" has a banner "✓ Recording. Newest reading 12 seconds ago." above a "▲ Partly recorded (23 of 30 minutes)" cell.
   Why it lost me: Task 2 gets a confident answer that the banner contradicts.

10. [major] [jargon] Names "the computer called web" and "This PC", the Clock wrong banner and the SQL banners
    Expected: one clear name for the computer being watched.
    What I saw / thought: "This PC’s clock looks wrong. Do not trust the times below. Check the date and time on this PC and on the computer called This PC." The same name twice. "SQL absent": "SQL Server is not installed on this computer". Is it my computer or the recorded one? In "No Blackboxes" the header "the computer called ..." disappears.
    Why it lost me: I could not tell which machine to look at.

11. [major] [disconnected] "Window" row: "Last 24 hours" / "From my investigation"
    Expected: choose a length.
    What I saw / thought: the first button is fixed. To change it I must press the other button, then "Change", and the screen says "Changing them here changes them there." I do not know what "your investigation" is, where "there" is, or whether Apply changes something elsewhere.
    Why it lost me: Task 1 only completes by guessing that "Change" is where to go, and an edit here silently edits another screen.

12. [minor] [wrong-signal] Picker, "Quick ranges" list: Last 15 min, Last hour (default), Last 4 hours ... Last 30 days
    Expected: buttons.
    What I saw / thought: they look like plain bold text, no border. They are clickable. "Last 30 days" is offered while the same panel says "no window may be longer than 7 days"; it shows "30 d" and the error vanishes, and I could press Apply on 7 days only. "Last 24 hours" here is also the name of the Window button on the main screen.
    Why it lost me: I did not know they were clickable, and one of them is invalid.

13. [minor] [wrong-signal] "Apply" in the "Window too long" state
    Expected: an error message at the button.
    What I saw / thought: Apply does nothing and the page shows no change; the red "×" sentence is above Cancel/Apply, easy to miss. The panel is already open when I arrive.
    Why it lost me: pressing Apply gave no reaction.

14. [minor] [too-much-text] "Not recorded here means there is nothing to compare with. This earlier period is only used for comparison. It may not have been healthy." (under the table in From my investigation)
    Expected: only when something is Not recorded.
    What I saw / thought: it shows even when every cell is "✓ Recorded". "This earlier period" has no clear subject. Three sentences.
    Why it lost me: it repeats the layout and applies to nothing. Could be a "?" next to the column.

15. [minor] [too-much-text] "?" help
    Expected: short.
    What I saw / thought: six sentences ("Quiet is not fine if other rows stopped or you expect events now." "Behind compares a row with the newest host reading." "Records are removed oldest first. Refresh is manual.") in one block.
    Why it lost me: important things (Refresh is manual) are buried; words like "host reading" explained with more jargon. A collapsed per-word "?" next to each status would do.

16. [minor] [too-much-text] Banner text repeats: "Saved copy. Last pulled 09:10 UTC. The recorder had stopped." followed by "The recorder had stopped. This is an older copy. Copy again to refresh it."
    Expected: said once.
    What I saw / thought: same sentence twice, two lines apart.
    Why it lost me: noise.

17. [minor] [jargon] Statuses "Recording", "Recorded", "Saved", "Quiet", "Behind by 22 minutes", "Not readable", "Cannot tell", "Not recorded", "Stopped", "Times unreliable", and the icons ✓ ○ ◈ ▲ × ? ■ — ◷
    Expected: a few clear words.
    What I saw / thought: ten statuses and nine icons. "Quiet" has ○ and "Few events. Usually fine." which is a hedge. "Not recorded" vs "Not readable" vs "Cannot tell" look the same at a glance. I cannot tell if "◈" or "○" is good.
    Why it lost me: no legend on screen.

18. [minor] [jargon] Data names: "IIS request logs / Web request log", "Waiting requests per pool / Queued requests", "Host numbers / Processor, memory, disk", "Windows events", "Programs running"
    Expected: plain names.
    What I saw / thought: "IIS" and "pool" mean nothing to me; the second line helps only a bit. "Gaps" has no unit (0 what?). "reading" is never defined.
    Why it lost me: I do not know if "SQL Server" being not recorded matters for my case.

19. [minor] [disconnected] "Close" button at the bottom of Coverage
    Expected: close a panel.
    What I saw / thought: the whole page is replaced by a "Blackbox" list (web, This PC) with "Open status" and "Open charts". Coverage is reached again only via Open status then "Coverage" (or from charts). "Close" looks like leaving a dialog but moves me up two levels. There is no title for the screen that comes up.
    Why it lost me: I lost my place; the "Blackbox status" screen is almost empty ("Recording. Newest reading 12 seconds ago.", "Coverage", "Close").

20. [minor] [too-much-text] Yellow top bar "Example data [select with 26 names] [Light theme]" and "For the team (not part of the product)" disclosure
    Expected: nothing.
    What I saw / thought: the select offers names like "SQL absent", "SQL off" and "Window too long"; the disclosure shows "reuse of the Investigation's Investigation window ... (recommendation, not yet approved). ... Backend: coverage needs a window parameter (not built). Example numbers; only the 6 Dec Windows events case is real." and "CLI unravis blackbox coverage --host web · MCP blackbox_get_coverage · Code mode ...".
    Why it lost me: tells me the numbers are fake and the feature is unbuilt; I cannot tell which parts are real.

21. [minor] [hidden-state] "Last 24 hours" result of pressing "Last 24 hours" when already selected, and mixed "Status now"
    Expected: nothing changes or a hint.
    What I saw / thought: only "Updated just now" vanishes. In From my investigation the column "Status now" does not say whether it is the last 24 hours or right now; "Newest reading" / "Oldest reading" disappear.
    Why it lost me: columns appear and vanish without a note.

22. [minor] [wrong-signal] "Try again" in the "Read limit" state
    Expected: disabled for a minute.
    What I saw / thought: it worked at once, though the banner says "wait a minute".
    Why it lost me: the text and the button disagree.

23. [minor] [no-next-step] "Cut short" and "Read error" states
    Expected: a reason.
    What I saw / thought: "Press Try again" sits at the bottom of the page, below "For the team", far from the banner telling me to press it. In "Read error" there is no cause or second step if Try again fails.
    Why it lost me: the instruction and the button are far apart.

## Balance
too wordy; the three worst places: (1) the SQL problem banners, which stack a title, an instruction, a command, an explanation, a row sentence and "Show details"; (2) the From my investigation block with its two window lines plus two explanation paragraphs; (3) the "?" help block.

## Words I could not explain
Coverage: header of the screen; I only guessed it means "what was recorded when".
Blackbox / recorder: header; used without explanation ("Start the Unravis Blackbox service").
reading: "Newest reading", "Oldest reading", "Newest host reading".
Quiet: Windows events row, with "Usually fine".
Behind: "SQL is 22 minutes behind the rest".
Saved copy / Last pulled / Copy again: banners.
Gaps: column header.
IIS request logs, Waiting requests per pool: table rows.
Host numbers: table row.
SQL login, sql-status, command prompt as an administrator: SQL banners.
Investigation window / comparison period: second block.
Times unreliable: Clock wrong status.
Status now: column header in the investigation view.
Icons ○, ◈, ▲, ■, ◷: status chips and banners.

## Outside knowledge used
- I knew a "command prompt as an administrator" is a Windows program and that "SQL login" means a database account.
- I assumed "UTC" means a world clock time, not my local time.
- I assumed "Refresh" re-reads the data (the screen does not say so).
- I assumed "IIS" is a web server and a "pool" is a group of web-server workers; the screen does not say.
- I assumed "Blackbox" is a recorder on another computer, and that "Close" returns to a list.
```
