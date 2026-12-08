Cost: 150000 tokens, 30 min

GOLDFISH REVIEW, round 2
Reviewer: claude-sonnet-5-5, effort: medium

## Tasks
1. Partly: The first screen shows "As of 6 Dec 14:02 UTC", the column header "First reading (5 Dec)" and times such as "14:01" under "Newest reading". Nothing there is a control for the dates. The only place to change anything is the second tab "From my investigation", where "Investigation window 6 Dec 2026 02:00 → 02:30 UTC · 30 min" and "Compare it with (comparison period) 5 Dec 2026 02:00 → 02:30 UTC" each have a "Change" button. The "Last 24 hours" view cannot be changed, and "Newest reading" has no date, so I had to assume it is the as-of day.
2. Yes, but only after I clicked "From my investigation". The first screen says nothing about a comparison period. After the click there is a column "Comparison period" with chips "Recorded" or "— Not recorded" per row. In the state "Comparison missing" the note says "Recording started on 5 Dec 18:00 UTC, so there is no earlier time to compare with." and the footer says "Not recorded here means there is nothing to compare with." The big top banner stayed green "Recording. Newest reading 12 seconds ago." in that state, so it did not help.
3. Yes: the banner at the top ("Stopped. Last reading 14 minutes ago, 28 Nov 13:48 UTC.") plus the button "Refresh" top right. Nothing on the first screen says Refresh re-checks; "Refresh is manual" is only in the "?" box. From the Blackbox list, "Open status" then "Coverage" is the route, and the list shows no state next to "web" or "This PC", so I would have to open each one.

## Story test
| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| First screen "Coverage, the computer called web" (All fresh) | P: "Unravis > Blackbox", title "Coverage". Never says what coverage means | "Recording. Newest reading 12 seconds ago." | None shown. "Quiet" on Windows events is not explained | None shown | Yes by green tick; "Quiet" unexplained, Gaps column is all ticks without saying what a tick means | No clear action. "Refresh" or "Close" |
| Stopped (the computer called This PC) | P | "Stopped. Last reading 14 minutes ago, 28 Nov 13:48 UTC." | Whole recorder; SQL Server row says "Not recorded" with no reason | Not shown | No. Gaps column still shows ticks on stopped rows | "Start the Unravis Blackbox service on that computer, then press Refresh." (what service, where: outside knowledge) |
| SQL behind | P | "SQL is 22 minutes behind the rest." | SQL Server row: "Behind by 22 minutes" | None | Partly | "press Refresh in a few minutes" |
| SQL unreadable / Sign-in failed / Too many rights / SQL denied (This PC) | P | A red x banner, e.g. "SQL login needs permission." | SQL Server row, "Not readable", with "Show details" | Command box: "unravis-blackbox sql-status" | No | Copy command, run it as administrator, send output to "your database administrator" (outside knowledge) |
| Saved copy / Copy, stopped | P | "Saved copy. Last pulled 6 Dec 09:10 UTC." | The whole copy is old | None | Partly | "Copy the recording again on that computer to refresh it." Not clear how, and Refresh looks like it should do it |
| Clock wrong | P | "This PC's clock looks wrong." | Unknown which clock; every row says "Times unreliable" | None | No | "Check the date and time on this PC and on the computer called web." |
| SQL unknown | P | "Recording, but the recorder cannot say why SQL is off." | SQL row "Cannot tell"; Windows services row "Not recorded" with no mention in the banner | Command box | Partly | Run the command |
| Never recorded | P | "This Blackbox has not recorded anything yet." | Every row "Not recorded" | None | No | "Start the Unravis Blackbox service on the computer, then press Refresh." |
| Read error | P | "Unravis could not read the recording from that computer." | Unknown | None | No | "Try again" |
| Loading | P | "Reading the recording..." | None; after about 4 seconds "Taking longer than usual. Press Refresh to try again." | None | Unknown | Wait, then Refresh |
| No Blackboxes | P | "No Blackbox is saved yet." | None | None | Yes | "Add a Blackbox" |
| Add a Blackbox (from No Blackboxes) | P | "Adding a Blackbox is a separate screen (not built yet)." | The screen does not exist | None | No | Only "Close". Dead end |
| Long name | P | Same as first screen; title reads "the computer called web · Saved Blackbox recording" | None | None | Yes | None new |
| Cut short | P | "The read was cut short. Some readings may be missing." | IIS, queue, services rows "Cannot tell" | None | No | "Try again" button (works) |
| Read limit | P | "Unravis asked too often; wait a few seconds." with a clock icon | Nobody asked anything that I know of | Countdown "Try again in 9 s" | Unknown | Wait, then "Try again" |
| Gaps (17 gaps on 2 December) | P | "17 gaps on 2 December. Each lasted 45–48 seconds." in an orange warning | Host numbers row, button "17 ›" | Click "17 ›" opens a list far below the table | Banner says "Nothing to do" while styled as a warning | Click "17 ›" (the banner says "open the number") |
| Earlier gaps | P | "7 gaps on 30 November." | Host numbers row "7 ›" | Same | Same | Same |
| SQL absent | P | "Recording. SQL Server is not installed on the computer called web (nothing to fix)." | SQL row "Not recorded" | None | Yes | None |
| SQL off | P | "Recording, with one problem: SQL is not recorded." | SQL row "Not recorded" | None | Unclear: "This is a fault if this computer should run SQL Server." | "Turn SQL Server on, or check its settings." |
| From my investigation tab (Investigation, Window gap) | P | "Recording now, but the investigation window has a gap." | One row: "Partly recorded (1 gap) ›", "Missing 6 Dec 02:09 UTC to 02:18 UTC" | Click the chip, list opens below the table | Mostly | Click the chip to see the gap |
| Comparison missing | P | Green "Recording. Newest reading 12 seconds ago." | Comparison column all "Not recorded"; the note is in the strip above | None | Banner says fine, column says not | "Change comparison period" button inside the strip |
| Window too long | P | The "Change investigation window" box is open already; red: "Each window needs an end after its start, and no window may be longer than 7 days." | The dates 2026-11-20 to 2026-12-06 | Quick ranges, calendar, start/end boxes, Cancel, Apply | No. The top banner is green | Change the start or end date. "Apply" looks usable but is disabled |
| Blackbox list (reached by "Close") | P: list "web / Open status / Open charts", "This PC / Open status" | Nothing | None | None | No state shown for either computer | "Open status" |
| Blackbox status (web) | P | "Recording." | None | None | Yes | "Coverage" or "Close" |
| Blackbox charts (web) | P | Only a "Coverage" button | Nothing to look at | None | Unknown | "Coverage". Dead end otherwise |

## Scan test
Takeaway in one sentence: A green "Recording" banner and a table of seven kinds of data, all recording, with one "Quiet", and tick marks.
Scan or read: scan on the first screen; read in every problem state.
Visual or wall of text: Mostly visual on the first screen (banner, chips, ticks). Problem states and the investigation tab become paragraphs; the heaviest block is the six-sentence "?" help box, followed by the two unlabeled grey explainer lines under the "Window" buttons and in the investigation strip.
Rough words on first screen: 130

## Findings
1. [major] [disconnected] Column "First reading (5 Dec)" next to "Newest reading", first screen and "Stopped"
   Expected: Two comparable times with the same date style.
   What I saw / thought: "First reading (5 Dec)" shows "14:02" and "Newest reading" shows "14:01" with no date. On the Windows events row "14:11" is first and "13:52" is newest. It reads as if the newest reading is older than the first. In "Stopped" the header says "(27 Nov)" and newest "13:48" has no day, while the banner says 28 Nov.
   Why it lost me: I had to guess that the newest reading is on the as-of day and the first is the day before.
2. [major] [jargon] Status chip "Quiet" on Windows events, first screen and most states
   Expected: A word I can explain.
   What I saw / thought: A grey circle and "Quiet" while the banner says "Recording". Newest reading is 13:52, ten minutes older than the others. No text near it explains it; "Quiet is not fine if other rows stopped or you expect events now" sits in the "?" box only.
   Why it lost me: I could not tell if "Quiet" is fine, a warning, or stopped.
3. [major] [wrong-signal] Column "Gaps" with a green tick on every row, first screen, "Stopped", "Saved copy"
   Expected: A number or a word; no tick on a stopped recorder.
   What I saw / thought: Ticks under "Gaps" including on rows that are "Stopped". Not recorded rows show "—". The header does not say a tick means none.
   Why it lost me: A tick reads as "fine", but those rows are stopped.
4. [major] [wrong-signal] Banner "17 gaps on 2 December... Nothing to do. The gaps are already counted; open the number to see when." in the "Gaps" state
   Expected: A warning sign means something to do, or a calm sign when not.
   What I saw / thought: Orange triangle and the words "Nothing to do".
   Why it lost me: Warning and "nothing to do" disagree. The list opens under the table, far from the "17 ›" button, with no sign that something happened.
5. [major] [disconnected] Line "Last 24 hours: what the recorder holds now. From my investigation: the two windows you chose there." under the "Window" buttons
   Expected: A line about the tab I am on.
   What I saw / thought: It stays the same on both tabs, and "my investigation" and "there" point to a place I have not seen. It also repeats the button labels.
   Why it lost me: Task 1: I cannot change the "Last 24 hours" window and the screen does not say so.
6. [major] [hidden-state] Strip text "These are the same windows as in your investigation. Changing them here changes them there.", "From my investigation" tab
   Expected: To know where "there" is, and whether Apply is safe.
   What I saw / thought: Changing a window here edits something on another screen that I cannot see.
   Why it lost me: I would be afraid to press "Change". After "Apply" on "Last 4 hours" the window became 6 Dec 2026 10:02 → 14:02 UTC and every row showed "Missing 6 Dec 14:01 UTC to 14:02 UTC", a one-minute gap in seven rows, which looks like a fault.
7. [major] [jargon] "Investigation window" / "Compare it with (comparison period)" / "Comparison period" column, and "Right now" vs "Recording" vs "Recorded"
   Expected: One name per thing.
   What I saw / thought: Three names for the two periods, the line "Right now = the last reading; the two windows are the times you chose." and chips "Recording" (right now) vs "Recorded" (window) side by side.
   Why it lost me: I could not tell "Recording" from "Recorded" without the extra line.
8. [major] [wrong-signal] Green banner "Recording. Newest reading 12 seconds ago." in "Comparison missing" and "Window too long"
   Expected: The comparison column is all "— Not recorded", so a sign that something is wrong.
   What I saw / thought: Green tick and a calm line. The real news is a small note in the strip: "Recording started on 5 Dec 18:00 UTC, so there is no earlier time to compare with."
   Why it lost me: The screen says fine and the table says nothing to compare.
9. [major] [wrong-signal] Button "Apply", dialog "Change investigation window" in "Window too long"
   Expected: A clearly dead button next to the red message.
   What I saw / thought: "Apply" is still teal and only slightly dim. It is disabled; the reason ("Fix the window first") only shows if I hover. The "Last 30 days" quick range is greyed with no reason. Calendar highlights only one day, not the range.
   Why it lost me: I pressed Apply and nothing happened until I looked at the red line.
10. [major] [too-much-text] Help box after the top "?" button (six sentences), and "?" next to "Comparison period"
    Expected: Help next to what it explains.
    What I saw / thought: The top "?" opens six unlabeled sentences above the window buttons (for example "Behind compares a row with the newest host reading."). The "?" at the "Comparison period" header opens one line, "It may not have been healthy.", at the right edge below the table with no subject.
    Why it lost me: "It" has no referent; the box stays open when I scroll away.
11. [major] [no-next-step] "Blackbox list" reached through "Close" (web: "Open status" "Open charts"; This PC: "Open status")
    Expected: A state beside each name, so I can see which one stopped.
    What I saw / thought: Names and buttons only. To find a stopped recorder I must open each status. "This PC" has no "Open charts" and no reason.
    Why it lost me: Task 3: the only way to find out is to try each one.
12. [major] [jargon] Command block "Type this on the computer called This PC, in a command prompt as an administrator. It only reads. unravis-blackbox sql-status" in the SQL error states
    Expected: Plain steps.
    What I saw / thought: "SQL login", "command prompt", "administrator", "database administrator".
    Why it lost me: Outside knowledge (outside knowledge). Also the banner titles differ ("SQL login needs permission", "SQL sign-in failed", "SQL server refused the recorder") and the row says "Not readable", the row text repeats the banner, and "Show details" repeats once more ("Run the command above and send the output...").
13. [major] [disconnected] Banner "This PC's clock looks wrong." in "Clock wrong" (the page is for "the computer called web")
    Expected: Which clock.
    What I saw / thought: "This PC" is also the name of the other computer in the list, and the text says "Check the date and time on this PC and on the computer called web." All rows turn to "Times unreliable", which hides whether each row is recording.
    Why it lost me: I do not know which PC I am on or whether it is recording.
14. [major] [disconnected] Banner "Saved copy. Last pulled 6 Dec 09:10 UTC. This is an older copy. Copy the recording again on that computer to refresh it." in "Saved copy" and "Copy, stopped"
    Expected: To know what a saved copy is and whether Refresh helps.
    What I saw / thought: "pulled", "copy the recording", "that computer" and chip "Saved". The same screen has a "Refresh" button that cannot do this.
    Why it lost me: I did not know where to press.
15. [major] [dead-end] "Add a Blackbox" (from "No Blackboxes") and "Blackbox charts"
    Expected: A form, or a chart.
    What I saw / thought: "Adding a Blackbox is a separate screen (not built yet)." with only "Close". "Blackbox charts" shows one button "Coverage".
    Why it lost me: No way to do what the banner said ("Press Add a Blackbox below to set one up").
16. [major] [too-much-text] Collapsed section "For the team", all states
    Expected: Nothing about builds on a screen I use.
    What I saw / thought: "Not part of the product. Window: reuse of the Investigation's Investigation window... Backend: coverage needs a window parameter (not built)... CLI unravis blackbox coverage --host web · MCP blackbox_get_coverage · Code mode unravis.blackbox_get_coverage". Also says "Example numbers; only the 6 Dec Windows events case is real."
    Why it lost me: It is on the screen but says it is not part of the product, and "CLI", "MCP", "Code mode" mean nothing to me. I do not know whether I can trust the numbers.
17. [minor] [wrong-signal] Header "Unravis" and "Blackbox" at the top; the yellow bar with "Example data" and "Light theme"
    Expected: "Blackbox" looks like a link back; it did nothing when clicked. The yellow bar has states such as "Sign-in failed" and "Window too long" that I cannot tell from real features.
    What I saw / thought: Clicking "Unravis" or "Blackbox" changed nothing.
    Why it lost me: I could not tell what was part of the product.
18. [minor] [jargon] Banner "Unravis asked too often; wait a few seconds." with "Try again in 9 s" and a clock icon ("Read limit"); banner "Unravis could not read the recording from that computer." ("Read error")
    Expected: Who asked, and why.
    What I saw / thought: I did nothing yet it says Unravis asked too often. The read error gives no cause. After the wait, "Try again" works.
    Why it lost me: I do not know if my data is safe.
19. [minor] [jargon] Footer "Kept 30 days. Records go back to 7 Nov 14:02 UTC. Older records were removed to stay under 5 GB." / "Recording began inside the keep window." / "The recorder does not say what limited it."
    Expected: One plain line.
    What I saw / thought: "keep window", "limited it" are unclear; the last sentence is stuck onto the line before.
    Why it lost me: I could not tell if something was lost.
20. [minor] [hidden-state] Hover-only times in the table (the time text has a tooltip like "2 Dec 23:58 UTC · 12 seconds old · This kind is recording.")
    Expected: The full time visible.
    What I saw / thought: Times look like plain text with no sign of a tooltip.
    Why it lost me: Dates are missing in the cells and only appear on hover.
21. [minor] [other] "Refresh" in "All fresh": after pressing, the text said "Checked again just now. Newest reading 12 seconds ago." and "As of 6 Dec 14:03 UTC" while the reading age stayed "12 seconds".
    Expected: An age that grows.
    What I saw / thought: A minute passed and the age did not.
    Why it lost me: I could not trust the age.
22. [minor] [disconnected] Banner "The recorder is not running on this computer. Start the Unravis Blackbox service on that computer" in "Stopped"
    Expected: One word for the computer.
    What I saw / thought: "this computer" and "that computer" in one sentence, with the subtitle "the computer called This PC". Also four names: "Blackbox", "recorder", "recording", "service".
    Why it lost me: I could not tell which machine to go to.
23. [minor] [other] Mobile 390x844, first screen
    Expected: The table to fit.
    What I saw / thought: It fits without sideways scroll; column heads wrap ("Newest reading" on two lines) and row labels such as "Waiting requests per pool" wrap to three lines.
    Why it lost me: Small friction only.

## Balance
too wordy; the three worst places: (1) the six-sentence "?" help box and the single "It may not have been healthy." line; (2) the problem banners, which carry a title plus one or two instruction sentences plus the command block plus "Show details" that repeats them; (3) the "From my investigation" strip with its two explainer lines and the "For the team" section.

## Words I could not explain
Coverage: title of the screen and the page name
Quiet: status chip on Windows events
Gaps: column header and the ticks under it
Behind: chip "Behind by 22 minutes"; "SQL is 22 minutes behind the rest"
Saved / Saved copy / pulled: chip and banner in "Saved copy"
Times unreliable: chip in "Clock wrong"
Cannot tell: chip in "Cut short" and "SQL unknown"
Not readable: SQL row chip
Recording vs Recorded: columns "Right now" and "Investigation window"
Right now: column header in the investigation tab
Host numbers / host reading: row label and the "?" box
Window: label before "Last 24 hours" / "From my investigation"
Comparison period: header and strip
keep window: "Recording began inside the keep window."
SQL login, command prompt, administrator, database administrator: SQL error states
Blackbox, recorder, service: used for the same thing
CLI, MCP, Code mode: "For the team"
End (not included): label in the "Change window" box
Times · UTC: label above the hour and minute boxes
Quick ranges: label in the "Change window" box

## Outside knowledge used
That "UTC" is a time zone. That a tick means "none" in the Gaps column. That a "service" runs on a Windows computer and can be started. That "IIS request logs" are website logs. That "SQL Server" is a database program. That a green banner outranks a note in the strip. That "This PC" is a name, not "my PC". What a "command prompt" and an "administrator" are.
