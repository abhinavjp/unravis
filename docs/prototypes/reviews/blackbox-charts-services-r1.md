Cost: about 110000 tokens, 16 min

```
GOLDFISH REVIEW, round 1
Reviewer: claude-opus-5-5, effort: medium

Questions used (caller gave one scenario; split into three in plain words):
1. "IIS went down at 10:00. What happened to the services, and when?"
2. "Is everything running again now? How do you know?"
3. "Something stopped or could not be read. What went wrong, and what do I do next?"

How states were reached: the yellow bar's "State: ..." button opens a list (Stopped and back, All running, Stopped now, Paused,
Many restarts, Gap and unreadable, Not installed, 16 services, Long names, None installed, Not recorded, Loading, Error,
Changes list, Command line, Lane picker, Keyboard, 390 px). Every one was opened at 1440x900; the first screen, a mark
click and the default state also at 390x844; light theme once. Clicked: time range chips, "Only changed services", every
"?", every mark, service names, legend items, "All changes", "Use it from the command line", "How to add a service",
"Open Blackbox status", "Try again", lane picker "?" and "Add chosen lanes", "Close charts", Esc. 7 screenshots.

## Tasks
1. Partly: the amber headline "IIS web sites stopped at 13:02 UTC." and the red "stopped" piece of the first bar tell me
   IIS web sites went down and came back ("Running again since 13:41"), and every other row stayed "running". But I was
   told 10:00. The axis (only after scrolling) has a "10:00" tick and nothing happens there. Every time is "UTC" and nothing
   on screen gives my own clock, so I could not tell whether 13:02 UTC is "my 10:00" or a different event.
2. Yes: chips "0 stopped now", headline line "Running again since 13:41", every bar ends in "running".
3. Partly: "Stop code 1067: an error." / mark detail "Stop code 1067: not 0, so it stopped on an error." says it was an
   error, but nothing says what 1067 means or where to look next; the only buttons are "Close charts" and "×". In "Gap and
   unreadable" the headline "No stop seen where readings exist." gives no time, no reason and no action, and the chip
   "could not be read in this range" cannot be clicked.

## Story test
| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| Stopped and back (first screen) | Y: "Charts: BG-SRV-UK-01", "Windows services" | Y: IIS web sites stopped 13:02, back 13:41 | Y: first row, red piece | P: order only from bar left-to-right; axis below the fold | Y: "0 stopped now" | N: no action about the stop; mark click shows nothing visible |
| All running | Y | Y: "All 9 services kept running." | n/a | n/a | Y | Y: nothing needed (implied) |
| Stopped now | Y | Y: "SQL Server Agent (default instance) is stopped now." | Y: first row | P | N, but "Stop code 0: a normal stop" under a red alarm icon: is it bad or not? | N |
| Paused | Y | Y: "IIS web sites was paused for 42 minutes." | Y | P | P | N; the hint "Pick Last hour" leads to an empty chart |
| Many restarts | Y | P: "came up again 5 times ... It stopped 3 times." does not add up | Y: Memurai row, "10" mark | P | N | N |
| Gap and unreadable | Y | N: "No stop seen where readings exist." | P: hatched bands in every row, no time given | N | Unclear: "never stopped" reads as "nothing stopped" | N |
| Not installed | Y | P: "MongoDB is not installed now. Gone since 12:00" (gone = removed? crashed?) | Y | P | P | N |
| 16 services | Y | Y | Y | P | Y | N |
| Long names | Y | Y | Y | P | Y | N |
| None installed | Y | Y | n/a | n/a | n/a | Y: "How to add a service" shows a command |
| Not recorded | Y | P: "older, or this recording is turned off" (which?) | n/a | n/a | n/a | Y: "Open Blackbox status" |
| Loading | Y | Y: "Reading the recording..." | n/a | n/a | n/a | Y: wait / Close |
| Error | Y | Y: "could not be read" | N: why? | n/a | N | P: "Try again" only; after 2 tries still only "Try again" |
| Lane picker ("Choose lanes") | P: what "timeline"? | Y | n/a | n/a | n/a | P: "Add chosen lanes" stays on the picker |

## Scan test
Takeaway in one sentence: one service (IIS web sites) stopped at 13:02 and is running again; the other eight never changed.
Scan or read: scan
Visual or wall of text: scans; one amber headline is the focal point, the bars carry the rest. Heaviest block of text is the
"About Windows services" "?" panel (9 lines), which is behind a click.
Rough words on first screen: about 122 at 1440x900 (about 10 of them the yellow prototype bar)

## Findings
1. [major] [hidden-state] Clicking a mark ("IIS web sites: stopped at 13:02 UTC", the "2" circle) or a service name, state
   Stopped and back (all data states), 1440 and 390
   Expected: the detail next to what I clicked.
   What I saw / thought: nothing changed in view. The detail ("running -> stopped. Changed between 13:02:00 and 13:02:15
   UTC.") is placed under the whole list, about y=948 at 1440 and y=1269 at 390, below the visible area. I thought the
   click did nothing.
   Why it lost me: the main way to dig into a stop looks broken.
   Fix: open the detail as a small popover anchored to the mark or row (or scroll it into view and focus it).

2. [major] [outside-knowledge] Every time on the screen ("13:02 UTC", axis "Times in UTC", "Time (UTC)" table), all states
   Expected: my own clock, since my report says "10:00".
   What I saw / thought: only UTC; at the "10:00" tick nothing happened, so I almost concluded the services were fine at
   the time of the outage.
   Why it lost me: I had to know my UTC offset to match the report to the chart.
   Fix: show local time next to UTC once ("13:02 UTC, 14:02 your time") or a UTC / local chip beside the time range chips.

3. [major] [wrong-signal] Mark detail hint "Pick Last hour to see these marks apart.", state Paused (marks at 09:10 and 09:52)
   Expected: the two marks drawn apart.
   What I saw / thought: after "Last hour" the headline says "All 9 services kept running. No change in the last hour." and
   the marks are gone, because the last hour is 13:30 to 14:30.
   Why it lost me: the hint sends me to a view that hides the event I was looking at and tells me nothing happened.
   Fix: replace the hint with a zoom to the mark's own time ("Zoom to 09:05 to 09:20"), or only show it when the mark is
   inside the last hour.

4. [major] [no-next-step] Headline card in Stopped and back, Stopped now, Many restarts ("Stop code 1067: an error.")
   Expected: one action about the failure: what the code means, or "see what else happened at 13:02".
   What I saw / thought: the only buttons on the screen are "Close charts" and "x". 1067 is a bare number.
   Why it lost me: I know which service stopped, but not why or where to look next; the screen ends there.
   Fix: put the stop code meaning behind a "?" on the code, and one button in the headline that jumps to that moment in
   the other charts (or to the matching log lane).

5. [major] [wrong-signal] Headline "No stop seen where readings exist. Some parts have no reading. Those are gaps, never
   stopped." and chip "could not be read in this range", state Gap and unreadable
   Expected: when the readings are missing, for which services, and why.
   What I saw / thought: every row has a hatched gap around 10:30 to 11:00 (time read off the axis, not stated). "never
   stopped" reads as "the services never stopped". If IIS went down inside that gap, this screen tells me all is fine.
   The "could not be read" chips are not clickable and give no reason or fix.
   Why it lost me: I would close the chart believing nothing stopped.
   Fix: headline with the time and scope ("No readings 10:40 to 10:55 UTC for all services: state unknown"), and a "?" or
   "Open Blackbox status" on the unreadable chip.

6. [major] [disconnected] Headline "Memurai (Redis for Windows) came up again 5 times. From 13:41 UTC. It stopped 3 times.",
   state Many restarts; detail rows "running -> running, came up again"
   Expected: restarts and stops that add up.
   What I saw / thought: 5 restarts but 3 stops; "running -> running" looks like nothing happened.
   Why it lost me: I could not tell whether I am reading 3 or 5 incidents.
   Fix: say it in one count ("Restarted 5 times; 2 were too quick to see it stop") with the reason behind "?".

7. [major] [not-reachable] "Choose lanes" screen, state Lane picker
   Expected: a button on the Charts screen that opens it.
   What I saw / thought: no control on "Charts: BG-SRV-UK-01" opens it; I reached it only through the prototype's state
   list. After "Add chosen lanes" it stays on the picker with "2 lanes added to the timeline." and I must press
   "Back to charts". It talks about "the timeline", a word the Charts screen never uses.
   Why it lost me: a real user could not add lanes, and after adding still has to go back.
   Fix: an "Add lanes" button in the Charts header; "Add chosen lanes" returns to Charts with the new lanes showing; call
   it "charts" in both places.

8. [major] [hidden-state] Time axis and legend, first screen at 1440x900 (Stopped and back)
   Expected: a time scale under or over the bars I am looking at.
   What I saw / thought: the axis ("Times in UTC 08:30 10:00 ...") and the legend sit below the fold inside the scroll
   area; the last row "Unravis Keeper" is cut by the footer. On the first screen the red piece has no time next to it.
   Why it lost me: I could not place "10:00" on the bar without scrolling.
   Fix: make the time axis sticky at the top of the bar column.

9. [minor] [disconnected] One event, three times: headline "13:02 UTC", mark "between 13:02:00 and 13:02:15 UTC", table
   "13:02:15", state Stopped and back
   Fix: one form everywhere (for example 13:02:15), the 15-second window behind the "?".

10. [minor] [jargon] "Now: running (Windows state 4)", "stopped (Windows state 1)", "paused (Windows state 7)" in row and
    legend details
    Fix: drop "Windows state N" from the shown text or move it behind "?".

11. [minor] [disconnected] Legend "restart" vs details and table "came up again" / "Came up again" column; "Came up again
    0 times" in the Paused mark detail
    Fix: one word for the same thing; drop the "0 times" line.

12. [minor] [disconnected] Chip "1 changed" next to "All changes (3)" and "3 changes in the last 6 hours"
    Fix: "1 service changed".

13. [minor] [wrong-signal] Numbered circle marks ("2", "10") are not in the legend, which lists only "change" and
    "restart"
    Fix: add "grouped marks: the number is how many changes" to the legend.

14. [minor] [wrong-signal] IIS web sites bar at 390x844, Stopped and back: the red piece has no "stopped" word, the "running"
    after it is gone, and the two marks sit 34 px apart on top of it, so the stop reads by colour only
    Fix: keep the state word (above the bar if the piece is too narrow) at 390.

15. [minor] [wrong-signal] Stopped now: red alarm icon and "1 stopped now" in red, but "Stop code 0: a normal stop."
    Fix: say plainly it was stopped on purpose ("Stopped normally, not a crash") so the red reads as "not running" and not
    "it crashed".

16. [minor] [jargon] "Use it from the command line" panel: "AI tools (MCP)", "Code mode", "blackbox_get_series", "plus the
    list of changes and the two notes" (which two notes?). The command is "unravis blackbox series" here but
    "unravis-blackbox config set ..." in the "?" and in "How to add a service"
    Fix: drop or "?"-hide the MCP and Code mode names, name the notes, use one command name.

17. [minor] [disconnected] Last hour in Stopped and back: headline becomes "IIS web sites changed state. At 13:40 UTC." and
    the stop and its code disappear
    Fix: "IIS web sites started again at 13:41 (it stopped before this hour)".

18. [minor] [dead-end] Error: after "Try again" it says "Tried 2 times. Nothing is lost. Try again." and offers only "Try
    again"; "Nothing is lost" does not say what is safe
    Fix: after the second failure add "Open Blackbox status" (as in Not recorded).

19. [minor] [wrong-signal] Not installed: "Gone since 12:00 UTC." I could not tell if gone means removed or crashed
    Fix: "Removed from this server at 12:00 UTC".

20. [minor] [other] Esc with the prototype "?" panel open closes the Charts behind it and leaves the "?" panel open
    (prototype bar only)
    Fix: Esc closes the topmost panel first.

21. [minor] [too-much-text] "About Windows services" "?" panel: 9 lines, including a server command and restart counting
    rules; the first line already explains the chart
    Fix: keep the first two lines and the stop code line; move the rest behind "More".

## Balance
right; headline, chips and bars scan. Wordiest places are behind clicks: the "About Windows services" panel, the mark
details with the 15-second sentence, and the command line panel.

## Words I could not explain
W3SVC, WAS, SQLSERVERAGENT, MSSQL$REPORTING, SQLAgent$REPORTING: mono line under each service name
app pools: "IIS process activation (app pools)"
Memurai: row name
Unravis Keeper, Unravis Blackbox recorder, recorder: rows, Not recorded state, "?" panel
Stop code 1067 / Stop code 1 / Stop code 3: headline and mark details
Windows state 1 / 4 / 7: row, legend and mark details
came up again: headline, table column
lane, timeline: Choose lanes screen
MCP, Code mode, blackbox_get_series: command line panel
"the two notes": command line panel

## Outside knowledge used
That IIS is the web server and "IIS web sites" (W3SVC) is the service that "IIS went down" means.
That "app pools" belong to IIS, so WAS staying up matters to the story.
That my 10:00 report is probably local time and must be converted to UTC.
That stop code 1067 is Windows for "the process ended unexpectedly".
That a hatched band usually means "no data" rather than "off".
```

## Triage

| Finding | Fixed / rejected | What changed or why not |
|---|---|---|
| 1 [major] details off-screen | Fixed | A mark, row, legend item or stop code "?" opens a small box anchored under it (under the row, centred on the mark), scrolled into view; it sits next to its opener in the tab order; ×, Esc and a click outside close it. |
| 2 [major] UTC only | Fixed | Times follow the app header's one time-zone choice ("Times in London", the real `TimeZoneToggle`, London by default); the axis names the zone; every detail adds the UTC time ("18:32:15 India time (13:02:15 UTC)", or "same as UTC"). |
| 3 [major] "Pick Last hour" empties the chart | Fixed | Hint removed. A grouped mark's details offer "Zoom to 09:08 to 09:12" (the chart shell's zoom), the tools show "Zoomed to ..." and "Back to the wider range"; the pause headline still reads its full 42 minutes while zoomed. |
| 4 [major] no next step after a stop | Fixed | Headline (and a stop's details) get "Windows events near 13:02", the charts' existing Windows events part (stand-in note here); the stop code has a "?" with its plain meaning (1067: the program ended unexpectedly). |
| 5 [major] gap wording | Fixed | Headline "No readings 10:20 to 10:42, every service." then "Their state then is not known, not stopped. 1 service could not be read at times; 1 service not at all."; the duplicate gap note is dropped; the unreadable bar is a button whose details give the reason and "Open Blackbox status", and say the answer covers the whole range, not each reading. |
| 6 [major] 5 restarts vs 3 stops | Fixed | One count: "Memurai (Redis for Windows) restarted 5 times." / "3 stops seen; 2 restarts were too quick to see a stop."; "running → running" became "restarted between two readings". |
| 7 [major] lane picker not reachable | Fixed | Choose lanes is the Investigation timeline's picker (`BlackboxLanes.svelte`), not a Charts control, so the suggested Charts header button was not added. The state now opens a stand-in of the timeline's "Blackbox lanes" with its own "Choose lanes" button; the picker uses the app's "Changes apply right away." and "Done", which lands back on the timeline with the lanes shown. |
| 8 [major] axis below the fold | Fixed | The time axis sits above the bars and is sticky at the top of the scroll area; rows lost their second line (see words), so more rows fit above the fold. |
| 9 [minor] three forms of one time | Fixed | Event times are hh:mm:ss everywhere (headline, details, table); the axis keeps hh:mm; the 15-second window is only in the "?". |
| 10 [minor] "Windows state N" | Fixed | Removed from the row, legend and mark details. |
| 11 [minor] restart vs came up again | Fixed | "restart" everywhere (legend, headline, details, table column "Restart", help); the "Came up again 0 times" line is gone (shown only when above 0). |
| 12 [minor] "1 changed" | Fixed | Chip reads "1 service changed" (or "N services changed"). |
| 13 [minor] numbered marks not in legend | Fixed | Legend item "changes close together" with a numbered mark, shown only when one is drawn; selecting it says the number is how many, and selecting the mark offers a zoom. |
| 14 [minor] 390: red piece without its word | Fixed | A stopped, paused or not-installed piece too narrow for its word gets the word under the bar (at any width). |
| 15 [minor] code 0 under a red icon | Fixed | "Stop code 0: stopped on purpose, not a crash."; red stays because it is not running now. |
| 16 [minor] command line jargon, two command names | Fixed in part; rest rejected | Fixed: "the two notes" now names them; the add command is called "the recorder's own command, on the server". Rejected: the three door labels (Command line, AI tools (MCP), Code mode) are the approved iisqueue and iislog cards' doors (family and parity rule) and sit in a collapsed panel; the two command names are two real programs (`unravis` on the PC, `unravis-blackbox` on the server), so they cannot be one. |
| 17 [minor] Last hour drops the stop | Fixed | "IIS web sites started again at 13:41:00." / "It stopped at 13:02:15, before this range. Stop code 1067: an error." with the Windows events button. |
| 18 [minor] Error retry dead end | Fixed | "The recording itself is safe."; from the second failure "Blackbox status shows whether the recorder is running." and "Open Blackbox status" beside Try again. |
| 19 [minor] "Gone since" | Fixed | "Not found on this server since 12:00:15 (removed or renamed)." The recorder cannot tell removed from renamed, so the reviewer's "Removed" was not used. |
| 20 [minor] Esc closes Charts under the prototype panel | Fixed | Esc closes the prototype's "?" or state panel first, then help, details, the lane picker (to the timeline), then the charts. |
| 21 [minor] 9-line help | Fixed | Three lines (what the bar is, the 15 s reading, stop code), the rest behind "More". |

Words I could not explain: the short Windows names (W3SVC, WAS, ...) left the rows; they stay in the details heading and the row's title. Memurai, Unravis Keeper and recorder are the backend's fixed plain names (not changed). "lane" and "timeline" now sit on the Investigation timeline itself.

Words on first screen: 120 (round 1: 119; budget 120). Added: the header zone ("Times in"), the axis ("London time" and five ticks, now above the fold), "service" in the chip, the headline's "Windows events near 13:02". Removed (one in, one out): the nine short Windows names on the rows, "off" on the quick button, "again" in the headline, "(GMT+0)" on the axis (in its title), "theme" and "not a" in the yellow bar.

Counts: 21 findings, 20 fixed, 1 fixed in part with the rest rejected (16). Round 2 is required (8 majors in round 1).
