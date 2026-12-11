Cost: about 70k tokens, about 15 min

GOLDFISH REVIEW, round 2
Reviewer: claude-sonnet-5-5, effort: medium

## Tasks
1. Partly: On the first screen the green banner "Recording. Newest reading 12 seconds ago." plus seven "Recording" chips and all Gaps "0" tell me it is recording. But "Windows events" shows "Quiet / Few events. Usually fine." with newest reading 13:52:00, 10 minutes old, and I cannot tell whether that counts as "everything". The header "the computer called web" (other states: "This PC") never says whether that is the computer I am sitting at. In "SQL unknown" the banner starts "Recording." while two rows say "Cannot tell" and "Not recorded", so the banner alone would mislead me. The word "should" has no list: nothing says what a computer ought to be recording ("SQL absent" says it is fine to not record SQL, but only in that one state).
2. Partly: For "SQL unreadable" I can name the data (row "SQL Server", chip "Not readable") and I get an action ("Type this on the computer called This PC, in a command prompt as an administrator. It only reads." and "unravis-blackbox sql-status"). But "since when" is never answered: the row shows "—" in Oldest, Newest and Gaps. The command "only reads", so it does not fix anything, and I am not told what to do with its output. In "Gaps" I can name the kind (Host numbers, 17) and the day (2 December) but no action exists at all. In "SQL behind" ("Behind by 22 minutes") and "Clock wrong" there is no action either.
3. Partly: "Keeps 30 days. Oldest: 6 Nov 2026 14:02 UTC." answers how far back. Newest: the banner "Newest reading 12 seconds ago" and the "Newest reading" column. But the table column "Oldest reading" says "05-Dec 14:02:00", a different answer to the same question, and the screen never explains the difference (the "?" says "first in the last 24 hours"). Trusting the newest numbers: no screen text says "yes, trust these". Only the clock-wrong, behind, stopped and saved-copy states tell me when not to. In "Windows services" the "Oldest reading" is 14:03:06, later than "As of 14:02".

## Story test
| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| All fresh (first screen) "Coverage" | P: "Coverage, the computer called web", but "Blackbox" in the top bar and "recorder" in text; three names for one thing | "Recording. Newest reading 12 seconds ago." | None | None shown; no order of anything | P: ticks and 0 gaps, but "Quiet" row is a grey chip with a hedge | None offered; "Refresh" is the only button, and nothing says to press it |
| Stopped | P | "Stopped. Last reading 14 minutes ago, Nov 28 13:48 UTC." | P: whole table stopped; SQL Server row is "Not recorded" with "—" and no reason | None | N | Yes: "Start the Unravis Blackbox service on that computer, then press Refresh." (does not say how to start a service) |
| SQL behind | P | "SQL is 22 minutes behind the rest." | Y: SQL Server row "Behind by 22 minutes" | None | N | None. No action, no cause |
| SQL unreadable | P | "SQL login needs permission." | Y: SQL Server row, "Not readable" | None | N | Y: run "unravis-blackbox sql-status" on "This PC" (outside knowledge); then unclear |
| Saved copy | P | "Saved copy. Last pulled 09:10 UTC." | None | None | P: not live, but all rows say "Saved" (not good or bad) | None; no way to get a live reading |
| Copy, stopped | P | "Saved copy. Last pulled 09:10 UTC. The recorder had stopped." | P: all rows "Stopped" | None | N | None |
| Clock wrong | P | "This PC's clock looks wrong." | P: every row "Times unreliable" | None | N | None. "Do not trust the times below." is not an action |
| SQL unknown | P | "Recording. The recorder cannot say why SQL is off." | Y: SQL Server "Cannot tell"; also Windows services is "Not recorded" with no mention in the banner | None | N, though the banner starts "Recording." | P: same "sql-status" command, but no reason for it |
| Never recorded | P | "This Blackbox has not recorded anything yet." | All rows "Not recorded" | None | N | None. No hint how to start recording |
| Read error | P: no computer name shown | "Unravis could not read the recording from that computer." | Unknown | None | N | Y: "Try again" |
| Loading | P | "Reading the recording..." (after 4 s: "Taking longer than usual. Press Refresh to try again.") | None | None | Unknown | After 4 s: Refresh. Before that: only "Close" |
| No Blackboxes | P | "No Blackbox is saved yet." | None | None | N | Y: "Add a Blackbox" (leads to a dead end, see finding 9) |
| Long name | P | "Recording..." same as fresh | None | None | P | None |
| Cut short | P | "The read was cut short. Some readings may be missing." | P: last three rows say "Cannot tell", the banner does not name them | None | N | None; no retry offered |
| Read limit | P | "Unravis asked too often; wait a minute." | None | None | N | "Try again" (works at once, which contradicts "wait a minute") |
| Gaps | P | "17 gaps on 2 December. Each lasted 45-48 seconds." | Y: "Host numbers" row, Gaps cell "17" | None | N | P: the "17" is clickable (not obvious); opens a list of 3 gaps |
| Earlier gaps | P | "7 gaps on 30 November." | Y: "Host numbers", "7" | None | P | None; unclear if this is still a problem now |
| Sign-in failed | P | "SQL sign-in failed." | Y: SQL Server "Not readable" | None | N | Y: same "sql-status" command |
| Too many rights | P | "SQL login has too many rights." | Y: SQL Server row | None | N | P: command shown; row text says "Ask your database administrator to give it read-only rights", which is the real fix |
| SQL denied | P | "SQL server refused the recorder." | Y: SQL Server row | None | N | P: same command |
| SQL absent | P | "Recording. SQL Server is not installed." | SQL row "Not recorded" | None | Y | None needed |
| SQL off | P | "Recording. SQL is off." | SQL row "Not recorded" | None | P: "SQL is not running or is turned off" can be a fault or fine | None; cannot tell if I should turn it on |
| After "Close" (list screen "Blackbox": "web", "This PC") | P | Nothing; the coverage panel just disappears | None | None | Unknown | Y: "Open status" / "Open charts" (but "Open charts" shows only a stub, see finding 11) |

## Scan test
Takeaway in one sentence: A green tick says the computer called web is recording, with a table of seven kinds of data all ticked.
Scan or read: scan (the banner, ticks and 0s are enough on the fresh state; problem states need reading)
Visual or wall of text: Mostly visual on the fresh state (banner plus chips). Problem states turn into text: banner, instruction paragraph, command and long row sentences. Heaviest block: the "SQL Server" row in "Too many rights" ("The SQL login has too many rights, so Unravis refused to use it. Ask your database administrator to give it read-only rights."), then the "?" help text.
Rough words on first screen: about 185

## Findings
1. [major] [disconnected] "More" button inside the "SQL Server" row, in states "SQL unreadable", "Sign-in failed", "Too many rights", "SQL denied", "SQL unknown"
   Expected: More detail to open under or near the row.
   What I saw / thought: Pressing it makes the "Type this on the computer called This PC..." box and the command vanish from the top banner. The label stays "More". Pressing again brings them back. Nothing opens in the row.
   Why it lost me: The button I pressed is far from what changed, it removed the only fix instructions, and the label does not say it hides them. I did not know the box could return.

2. [major] [no-next-step] Banner and table in "Clock wrong" ("This PC's clock looks wrong. Do not trust the times below. Times come from the recorder.")
   Expected: What to do about it.
   What I saw / thought: Every row says "Times unreliable" but the times are still shown. No action, no explanation of whose clock is wrong or how.
   Why it lost me: I cannot finish task 3 (can I trust the newest numbers) and I cannot fix anything.

3. [major] [no-next-step] Banners "SQL is 22 minutes behind the rest." (SQL behind), "17 gaps on 2 December..." (Gaps), "7 gaps on 30 November." (Earlier gaps), "This Blackbox has not recorded anything yet." (Never recorded), "The read was cut short..." (Cut short), "Saved copy..." states
   Expected: A step or at least "nothing to do".
   What I saw / thought: Warning triangles with a statement and no action and no cause.
   Why it lost me: Task 2 ("what do you do about it") fails in six states.

4. [major] [wrong-signal] Banner "Recording. The recorder cannot say why SQL is off." (SQL unknown); banner "Recording. SQL is off."; "Recording. SQL Server is not installed."
   Expected: A banner that says whether anything is wrong.
   What I saw / thought: Banner starts with "Recording." in a mixed state. In "SQL unknown" the "Windows services" row is also "Not recorded", but the banner does not mention it. "SQL is off" does not say if that is a fault.
   Why it lost me: I could stop at the green-style word and wrongly say everything is fine.

5. [major] [disconnected] "Oldest reading" column ("05-Dec 14:02:00") versus footer "Keeps 30 days. Oldest: 6 Nov 2026 14:02 UTC."
   Expected: One answer to "how far back".
   What I saw / thought: Two different "oldest" values on the same screen. Also each row's Oldest reading is a different time (14:02:00, 14:02:11, ..., 14:03:06), with "Windows services" later than the "As of 14:02" time. The "?" text says it is the first reading in the last 24 hours, but that is hidden behind "?".
   Why it lost me: I thought the data started yesterday, then thought the footer was wrong. Times after "As of" look like errors.

6. [major] [hidden-state] Gaps cell "17" (and "7") in the "Gaps" states
   Expected: A number is a number.
   What I saw / thought: It is a button. Clicking it opens a list far below the table ("17 example gaps on 2 December", only 3 rows, "... 17 total on 2 December") with its own "Close" button above the page "Close". Nothing in or near the table says it is clickable or that something opened below the fold.
   Why it lost me: I would not find the list, and two "Close" buttons look the same; the first closes the list, the second closes the screen.

7. [major] [jargon] "For the team (not part of the product)" collapsed section, any state
   Expected: Nothing I need.
   What I saw / thought: Opens to "CLI unravis blackbox coverage --host web · MCP blackbox_get_coverage · Code mode unravis.blackbox_get_coverage", "Recommended decisions: D-1 A, D-2 A, D-3 A.", "Unknown real fix locations (such as adding a Blackbox or changing login rights) are decided by the owner." and "All fresh example: newest Windows event reading is 10 minutes old."
   Why it lost me: It tells me it is not for me, then shows me; "D-1 A" and "owner decides the fix location" make me think the app's fix steps are not decided. It is inside the product.

8. [major] [jargon] Row "SQL Server" in "SQL unreadable" and the "Sign-in failed" / "SQL denied" / "Too many rights" states; instruction "in a command prompt as an administrator", "unravis-blackbox sql-status", "Copy command"
   Expected: A way to fix the problem from this screen.
   What I saw / thought: I must open a command prompt on another computer and run a command. The screen never says what the command prints or what I do next. "Only reads" tells me it fixes nothing. Reasons differ ("password was refused", "missing a right", "too many rights") but the action is the same. "SQL login", "rights", "recorder" are not defined.
   Why it lost me: Outside knowledge; I would guess. "Copy command" gives "Copied" with no indication it landed anywhere.

9. [major] [dead-end] "Add a Blackbox" button in "No Blackboxes"
   Expected: A way to add one.
   What I saw / thought: The yellow example bar loses its dropdown and the screen turns into "Add a Blackbox / Adding a Blackbox is a separate screen (not built yet)." and "Close". "Close" returns to the empty state.
   Why it lost me: Dead end, and the example data switch disappeared in the middle of testing.

10. [major] [dead-end] "Never recorded", "No Blackboxes", "Cut short" states
   Expected: A step to start recording or retry.
   What I saw / thought: "This Blackbox has not recorded anything yet." with seven "Not recorded" rows and no step ("start the service" is only in the "Stopped" state). "Cut short" has no Try again.
   Why it lost me: I cannot get from the problem to a result.

11. [minor] [dead-end] After "Close", screen "Blackbox" with "web" / "This PC" and buttons "Open status", "Open charts"; "Blackbox charts" screen
   Expected: Charts.
   What I saw / thought: The charts screen is the title, "web", a "Coverage" link and "Close". Nothing else. "Open status" is green-filled for "web" and outlined for "This PC" with no reason.
   Why it lost me: It reads as broken. I could not tell why one button is highlighted.

12. [minor] [disconnected] "Try again" in "Read limit" ("Unravis asked too often; wait a minute.")
   Expected: Wait before it works.
   What I saw / thought: Pressing it at once works and shows "Read again just now".
   Why it lost me: The text and the behaviour disagree; and "Read again just now" appears in small text beside the banner.

13. [minor] [hidden-state] "Refresh" in any state
   Expected: A visible change.
   What I saw / thought: The whole panel is replaced by "Reading the recording..." and then comes back with "Updated just now" in small text and "As of ... 14:03" changing by one minute. "Refresh" is also the button to press after the stopped fix, with no sign that it did anything if the result is the same.
   Why it lost me: I could not tell what changed.

14. [minor] [jargon] Row labels "Host numbers", "Programs running", "Windows events", "IIS request logs", "Waiting requests per pool", "Windows services"; chips "Quiet", "Behind", "Saved"; header "As of 6 Dec 2026 14:02 UTC · Last 24 hours"
   Expected: Plain words.
   What I saw / thought: Only some rows have grey sub-text ("Processor, memory, disk", "Web server request log", "Queued web requests"); "Programs running", "Windows events", "Windows services", "SQL Server" have none. "Host" and "pool" are unexplained. "UTC" is shown without explanation or my local time.
   Why it lost me: I cannot say what is being recorded without outside knowledge.

15. [minor] [too-much-text] "?" panel (five sentences) and the "Quiet" row "Few events. Usually fine."
   Expected: Short help.
   What I saw / thought: "Quiet is not fine if other rows stopped or you expect events now." and "Behind compares a row with the newest host reading." are long and abstract. "Records are removed oldest first. Refresh is manual." are two facts that matter only sometimes.
   Why it lost me: Dense and contradicts the "Usually fine." on the row.

16. [minor] [wrong-signal] Banner icons: "×" on the "SQL unreadable" banner while 6 of 7 rows are "Recording"; "▲" on "Earlier gaps" (7 gaps on 30 November, long past); "◷" for "Read limit"
   Expected: A severity that matches the problem.
   What I saw / thought: The red "×" and "Stopped ■" use similar colours for different things. The "Earlier gaps" warning looks current, while the "As of 30 Nov" time is small grey text.
   Why it lost me: I cannot rank problems by looking.

17. [minor] [jargon] Footer "Older records were removed to stay under 5 GB." (SQL behind), "The recorder does not say what limited it." (SQL unreadable), "Recording began inside the keep window." (Saved copy)
   Expected: Footer says how far back.
   What I saw / thought: Unexplained, appears only in some states. "5 GB" next to "Keeps 30 days" makes me wonder which rule applies; "keep window" is not a word I know.
   Why it lost me: Hidden state; the footer changes meaning per state.

18. [minor] [disconnected] Names for the thing: top bar "Blackbox", header "the computer called web", banner "recorder", "Blackbox service", "Unravis"; "This PC"
   Expected: One name.
   What I saw / thought: "Blackbox" is the saved item ("No Blackbox is saved yet"), the recorder, and the service. "This PC" is a computer name, but reads like "the PC I'm on".
   Why it lost me: I cannot tell what runs where, and which computer to open the command prompt on.

19. [minor] [other] Date formats: "Nov 28 13:48 UTC" in the Stopped banner versus "28 Nov 2026 14:02 UTC" in the header versus "05-Dec" in the table versus "00:00:06" with no date (Windows services in "Gaps")
   Expected: One format.
   What I saw / thought: Four formats on one screen; one row has no date.
   Why it lost me: Slows reading and hides which day.

20. [minor] [other] Mobile 390x844 "SQL unreadable"
   Expected: Table readable.
   What I saw / thought: The command box and instruction push the table below the first screen; the "SQL Server" row text wraps to a narrow column and the "Not readable" chip wraps ("Not / readable"). Columns "Oldest reading" and "Newest reading" wrap to three lines.
   Why it lost me: Minor, but the problem row is out of view.

## Balance
too wordy for problem states; right on the fresh state. Three worst places: (1) the "SQL Server" row sentences plus banner plus instruction block in the SQL error states, which repeat the same fact three times (could be one short line plus a "?"), (2) the "For the team (not part of the product)" section, which should not be shown at all, (3) the "?" help panel and the footer sentence ("Keeps 30 days. Oldest: ... Older records were removed to stay under 5 GB.").

## Words I could not explain
Blackbox: top bar, header, "No Blackbox is saved yet"
Recorder: banners
Host numbers: row label
Quiet: chip, row "Windows events"
Behind: chip "Behind by 22 minutes"
Saved / Saved copy / "Last pulled": chip, banner
Gaps: column header and banner
Cannot tell / Not readable / Not recorded: chips (what is the difference?)
Times unreliable: chip
IIS request logs: row label
Waiting requests per pool: row label
SQL login / rights / "too many rights": banners
sql-status: command
UTC: header
keep window: footer
CLI / MCP / Code mode / D-1 A: "For the team" section
Read limit / "asked too often": banner
Example data: yellow bar (it is a dropdown that changes everything, and is not part of the product)

## Outside knowledge used
- What "command prompt as an administrator" means and how to open one on another computer.
- That "IIS", "SQL Server", "Windows services" are server software, and what a "pool" is.
- That "UTC" is a time standard.
- That a "service" can be started to start the recorder (the "Stopped" banner).
- That "login password was refused" means a database account problem.
- That a grey "Quiet" chip is acceptable on a server with few events.
- That "the computer called This PC" is the monitored computer, and not necessarily the one I am sitting at.
