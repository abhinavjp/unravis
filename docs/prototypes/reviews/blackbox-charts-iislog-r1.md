Cost: about 75k tokens, about 20 min

GOLDFISH REVIEW, round 1
Reviewer: claude-sonnet-5-5, effort: medium

## Tasks
1. Partly: In the 5xx stretch and Slow stretch states I can see a tall spike on "Failed requests" / "Slow requests", so yes, something went wrong. "When exactly" only came from hovering the line: the top-right label flips from "Latest, 10:47" to "At 10:32" and the legend changes to "Server errors 156". The charts have no time labels except "10:02" and "10:47" under the last chart, no marker on the spike, and only "15 minutes" / "45 minutes" ranges, so "this morning" cannot be reached. The legend under the spike still reads "Server errors 1" and the card chip still reads "Read normally" (green), which says the opposite. In the plain Normal state nothing says whether the site is fine or not.
2. Partly: The "Left out" state says "Not read: 2 sites do not use a daily log file. 1 site has logging off." It gives reasons and counts but no names, sits in small text under the card below "More lines", and has no button. "Not readable" names the site ("Site 2") and gives a reason ("a missing permission, or the file is gone"). "Many sites" hides some behind "Show 2 more sites". "Cut at the cap" says "More lines were recorded than this answer carries." and "Show 7 more sites". Which sites are missing, I can only tell in the Not readable state.
3. Partly: The collapsed "Use it from the command line" (bottom of the popup) shows "CLI unravis blackbox series --group iisLog", "MCP blackbox_get_series with group iisLog", "Code mode unravis.blackbox_get_series", each with "Copy", and "All three return the same numbers as these charts." I can copy text, but the heading says "command line", never says "AI helper", and I do not know what MCP or Code mode are or where to paste them. "For one site, add its id: iisLog.W3SVC2." does not match the "Site 2" shown on the card.

## Story test
| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| Charts: BG-SRV-UK-01 (Normal, first screen) | P: popup title is clear, "IIS request logs" / "Site 2" clear; yellow "PROTOTYPE" banner and dimmed page behind add noise | Guess only: nothing says "slow" or "fine" in words; green "Read normally" and flat lines | None visible | None shown | Probably, from flat lines and the green chip; chip wording is about the reading, so a guess | No obvious action; "Is the website slow or failing?" looks like a question to click but is a filter |
| 5xx stretch | P | Server-error lines spike; "Server errors 1" and "Read normally" say nothing happened | Spike on "Failed requests" and "Server error codes" charts, no time label on it | None | N, but chip says Y (conflict) | Hover the spike to read the time; nothing tells me to |
| Slow stretch | P | "Slow requests" chart spikes; legend "Over 1 s 0" | Spike on "Slow requests"; time axis only far below | None | N, chip says "Read normally" | Hover; not stated |
| No times | Y | Chip "Counts only"; "This log has no time-taken column, so there are counts but no times." | The empty "Time taken, at most" card | None | Partly: counts fine, no times | None offered |
| Reset | P | Note "Reset at 10:27. The recorder just started reading this log, so nothing was counted yet." | Note at bottom under "NOTED IN THIS LOG" | None | Unclear if numbers are trustworthy | None |
| New day | P | Note "New day at 00:00. IIS started a new day's log file." Axis "23:33 ... 00:18" with no date | Note at bottom | None | Unclear | None |
| Catching up | P | Chip "Catching up"; note "About 365 MB is still unread." | Legend "Log not read yet 500 MB" | "Catching up since 10:32" | Not yet | Wait; no next reading time given |
| Not readable | Y | "The recorder could not read this log (a missing permission, or the file is gone)." | Site 2 card | "What to check" lists 3 steps (permission, file exists, wait one reading) | N | Follow the 3 grey lines; none are clickable |
| Left out | P | Small line "Not read: 2 sites do not use a daily log file. 1 site has logging off." | Under the card, no names | None | Unclear | None |
| Switched off | P | "No reading" on every figure; "No IIS request log numbers in this stretch. The reading may have been switched off, or this server has no daily IIS logs." | Whole card | None | N | Button "Open What to record" |
| IIS not here | P | "IIS request logs: none of the 180 readings had it." and "IIS may not be on this server, or the reading is off." | Whole section | None | Unclear (two causes, no way to tell) | Button "Open What to record" |
| Many sites | Y | 5 sites, 3 cards shown | None | "Show 2 more sites" | Yes (all "Read normally") | Click "Show 2 more sites" |
| Cut at the cap | P | "More lines were recorded than this answer carries." | Bottom note | "To read one site only, add its id to the group, for example iisLog.W3SVC1." | Unclear | Type an id somewhere; not on screen |
| Log scale, zeros | P | "379 zero readings are not drawn." | Note under card | None | Unclear | None |
| Keyboard | P | Inline help text above chart; legend "At 10:27" | Not applicable | None | Yes | Tab / arrow keys |
| Lane picker (Timeline lanes) | P: "beside the case timeline" but no timeline visible | "Added 2 lanes for Site 2. Requests, Server errors (5xx)" after "Add to timeline" | None | Tick lanes, Add | Yes | None after adding |
| Check picker (What to record) | P | Switch beside "IIS request logs (numbers only)"; off shows "Off. Earlier recordings are kept; no new IIS log numbers are recorded." | None | None | Unclear: no save step | None |
| Decisions panel | N: prototype owner questions "D-1 ... BL-1002" | Not applicable | Not applicable | "Step 1 of 6" | Not applicable | Back / Next / Copy answers |

## Scan test
Takeaway in one sentence: A dark popup for server BG-SRV-UK-01 with three wavy line charts for "Site 2" tagged "Read normally", with numbers 563, 21, 1 and 50 ms, so I guessed all is fine.
Scan or read: scan for the shape of the charts; read to learn whether it is good or bad
Visual or wall of text: Mostly visual (charts, chips, numbers). No wall of text on the first screen; the left list ("Machine 8", "IIS worker processes 5", "IIS request logs 19") is bare numbers with no meaning. Text-heavy blocks appear only in some states and in the "?" helps. Heaviest block on the first screen: the yellow banner sentence plus the legend rows under the third chart; in other states the 4-sentence HTTPERR note under "Failed requests".
Rough words on first screen: 195

## Findings
1. [major] [wrong-signal] Green chip "Read normally" at top right of the "Site 2" card, 5xx stretch and Slow stretch states
   Expected: A sign of whether the website was fine.
   What I saw / thought: Chip says "Read normally" with a green tick while the chart below spikes.
   Why it lost me: It means the log was read, but sounds like the website is normal. It contradicts the spike.
2. [major] [hidden-state] Legend values under "Failed requests" ("Visitor errors 21", "Server errors 1") and "Slow requests" ("Over 1 s 0"), 5xx and Slow states
   Expected: The numbers to match the picture above.
   What I saw / thought: The spike reaches about 150 but the number says 1; only after hovering does it show 156 and the label switch from "Latest, 10:47" to "At 10:32".
   Why it lost me: The number is the latest reading, not the worst moment; nothing says hover works (the only mention is inside the "?" text about arrow keys).
3. [major] [no-next-step] Time axis of the "Requests", "Failed requests" and "Slow requests" charts
   Expected: The time of the spike written on the chart.
   What I saw / thought: Times "10:02" and "10:47" appear only under the last chart, far below; no marker, label or flag on the spike. "When exactly" needs hovering and guessing.
   Why it lost me: I could not answer "when" from the screen without trial and error.
4. [major] [other] Range buttons "15 minutes" and "45 minutes" at top
   Expected: A way to look at "this morning".
   What I saw / thought: Only the last 15 or 45 minutes; no date anywhere; "New day" state shows "23:33" to "00:18" with no date.
   Why it lost me: Task 1 cannot be answered for a morning unless it was within 45 minutes ago.
5. [major] [wrong-signal] "Is the website slow or failing?" button, top of left column
   Expected: An answer (yes or no, when).
   What I saw / thought: It only changes which lines are shown and adds a small grey line "Showing Site 2: requests, server errors, slowest 1 in 20, slower than 5 s." No verdict; no visible pressed state; looks like a question box.
   Why it lost me: I clicked for an answer and got a filter, with the explanation far from the charts. Could be a short "Showing: ..." chip on the button.
6. [major] [disconnected] "Not read: 2 sites do not use a daily log file. 1 site has logging off." under the card, Left out state
   Expected: Names of the missing sites and what to do.
   What I saw / thought: Counts and reasons, no names, no button, small text at the bottom under "More lines".
   Why it lost me: Task 2 asks which ones; I can only say "3, unnamed". "daily log file" and "logging off" are not explained.
7. [major] [no-next-step] Switched off and IIS not here states ("The reading may have been switched off, or this server has no daily IIS logs." / "IIS may not be on this server, or the reading is off.")
   Expected: One cause, or a way to find which.
   What I saw / thought: Two possible causes; the button "Open What to record" opens a picker where I must guess.
   Why it lost me: "may" and "or" leave me guessing; the button does not say which switch to look at.
8. [major] [outside-knowledge] "Use it from the command line" section (collapsed, at the very bottom), Normal state
   Expected: A plain "Ask an AI helper" way.
   What I saw / thought: "CLI", "MCP", "Code mode", "blackbox_get_series", "with group iisLog", "unravis.blackbox_get_series" with Copy buttons.
   Why it lost me: Task 3 needs me to know what MCP is and where to paste the text. Could be a short "Ask an AI helper" collapsed section with one line per tool name.
9. [minor] [disconnected] "iisLog.W3SVC2" in "For one site, add its id: iisLog.W3SVC2." versus card "Site 2"; "iisLog.W3SVC1" in the Cut at the cap state
   Expected: The id to look like what is on screen.
   What I saw / thought: "W3SVC2" appears nowhere else.
   Why it lost me: I cannot tell that "Site 2" and W3SVC2 are the same thing.
10. [minor] [hidden-state] "More lines" and "Use it from the command line" below the first screen, Normal state
   Expected: A sign there is more below.
   What I saw / thought: The popup is cut after "Time taken, at most" at 1440x900; no visible scrollbar or fade; "More lines" is plain grey text that looks like a label.
   Why it lost me: I almost missed both; "More lines" opens four toggles (see 11).
11. [minor] [wrong-signal] "More lines" (collapsed) with "Succeeded and redirected", "Exact error codes", "Slow requests", "Reading health"
   Expected: Tick boxes or tabs.
   What I saw / thought: They are buttons with no checked look; clicking "Succeeded and redirected" silently adds "Succeeded 489" and "Redirected 52" to the Requests legend. "Reading health" means nothing to me.
   Why it lost me: No sign of which are on; one name unexplained.
12. [minor] [jargon] "Time taken, at most", "Typical", "Slowest 1 in 20", "Slowest 1 in 100", "Slowest request", Normal state
   Expected: Plain slow/fast words.
   What I saw / thought: "At most" plus an axis "1.5 s" while the slowest request is "921 ms"; "1 in 20" needs a sum to read.
   Why it lost me: I could not tell which number is the bad one. The "?" explains "top of a time bucket" in a sentence I had to reread.
13. [minor] [jargon] "reading" used as a noun and verb: "Counted in each reading of about 15 seconds.", "Read normally", "No reading", "1 site read", "180 readings", "379 zero readings"
   Expected: One meaning.
   What I saw / thought: Sometimes a 15-second count, sometimes a log read, sometimes a chart point.
   Why it lost me: Every use needed a guess.
14. [minor] [jargon] "recorder", "log", "pool", "app pools", "HTTP.sys", "HTTPERR", "5xx", "4xx", "(2xx)" in help and line list
   Expected: Short plain words.
   What I saw / thought: "recorder" is never defined (Not readable, Catching up, Reset, What to record).
   Why it lost me: Everything about "why" rests on a thing I never met.
15. [minor] [too-much-text] Note under "Failed requests" in 5xx stretch: "A 503 sent because the pool was full is logged somewhere else. So this number can be lower than what visitors saw. The somewhere else is the HTTP.sys error log (HTTPERR)."
   Expected: A short warning.
   What I saw / thought: Three sentences, two terms I do not know, and it sits between title and chart. In Normal it is hidden behind the "?" so I would not know the caveat exists.
   Why it lost me: Could be a short "Can be lower than what visitors saw" with a "?" for the rest.
16. [minor] [disconnected] Left numbers "Machine 8", "IIS worker processes 5", "IIS request logs 19", "Site 2 19"; "Lines (7)" button at 390 px
   Expected: A label for the number.
   What I saw / thought: No unit; at 390 px "Lines (7)" while the list shows 19 and 8 and 5.
   Why it lost me: I cannot tell what is counted or why it is 7.
17. [minor] [hidden-state] Decisions button (top yellow banner), Normal state
   Expected: A panel only.
   What I saw / thought: Opening Decisions made the line "Not read: 2 sites do not use a daily log file. 1 site has logging off." appear behind it in the Normal screen.
   Why it lost me: The background screen changed without any note. The panel itself uses "D-1", "BL-1002", "doors", "Live server".
18. [minor] [too-much-text] "?" next to "IIS request logs" heading
   Expected: What IIS request logs are.
   What I saw / thought: "IIS is the Windows web server that runs websites. 5xx means the server answered with an error. Tab to a chart, then use the arrow keys to read each reading." Three unrelated points; "5xx" appears nowhere on the first screen.
   Why it lost me: Mixed content. It is also the only mention that arrow keys or hover reveal values.
19. [minor] [disconnected] "Cut at the cap" state: "10 sites read" with "Show 7 more sites", then "More lines were recorded than this answer carries."
   Expected: One count.
   What I saw / thought: The left list shows "Site 33 3" and "Site 34 3" against 19 for the others, with no reason. The fix "add its id to the group" is instructions for typing, not a click. Sidebar name "Example customer self-serv..." is cut.
   Why it lost me: I cannot tell what was left out or what to do on screen.
20. [minor] [hidden-state] Switch "IIS request logs (numbers only)" in What to record
   Expected: A Save or confirm.
   What I saw / thought: Toggling shows "Off. Earlier recordings are kept; no new IIS log numbers are recorded." at once; badge "Light" unexplained.
   Why it lost me: I do not know if I just changed a real server.
21. [minor] [jargon] "Scale Linear / Log" and "A zero cannot be drawn on it. 379 zero readings are not drawn." (Log scale, zeros)
   Expected: Short plain labels.
   What I saw / thought: Axis labels "10" and "1"; "Log" never explained.
   Why it lost me: Looks like data is missing without a reason.
22. [minor] [other] Timeline lanes dialog: "Numbers come from the import of this recording, not from the charts." and "unchanged" beside Machine / Network (TCP) / HTTP.sys request queues
   Expected: What I pick and where it goes.
   What I saw / thought: "case timeline" is not on screen; "Add to timeline" with nothing ticked gives "Tick at least one lane first." and I could not tell which were pre-ticked.
   Why it lost me: Unclear what "unchanged" and "import" refer to.
23. [minor] [dead-end] "What to check" list under Not readable
   Expected: A button to the fix.
   What I saw / thought: Three grey lines (permission, file exists, wait one reading), not clickable, no link to What to record.
   Why it lost me: I cannot act from the screen.
24. [minor] [jargon] "NOTED IN THIS LOG" (capitals, with "?") in Reset, New day and Catching up; chip "Counts only"; legend "Log not read yet 500 MB"
   Expected: Plain words.
   What I saw / thought: Notes read like system messages; "Log not read yet" plus "Not read yet 365 MB" repeats itself.
   Why it lost me: I could not tell if these states are good or bad.

## Balance
right (first screen scans well; wordy only in a few state notes). Worst three places if trimmed: the 3-sentence HTTPERR note under "Failed requests"; the "?" text under "IIS request logs"; the Decisions panel.

## Words I could not explain
Read normally: chip at top right of the Site 2 card
Counts only: chip in No times state
Catching up: chip and note
Reading health: under "More lines"
Time taken, at most: chart title
Slowest 1 in 20 / Slowest 1 in 100: legend
Typical: legend
reading / readings: many places
recorder: Not readable, Reset, Catching up, What to record
HTTP.sys / HTTPERR: note under Failed requests
5xx / 4xx: "?" text, line list, lane picker
pool / app pools: Failed requests note, What to record
MCP / Code mode: command line section
W3SVC2 / iisLog: command line section
Log / Linear (scale): range bar
Light (badge): What to record, beside IIS request logs
Machine / IIS worker processes: left list
NOTED IN THIS LOG: Reset, New day, Catching up
unchanged: Timeline lanes
daily log file / logging off: Left out
zero readings: Log scale state

## Outside knowledge used
That "Read normally" means the log was read and not that the site is healthy; that IIS is a web server; that 5xx means server errors; that "Site 2" and W3SVC2 are the same; that "MCP" and "Code mode" are ways an AI tool reaches the numbers; that hovering a chart shows a reading.
