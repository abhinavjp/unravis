# Blackbox: find the cause, files and folders, event sources
Status: v3 approved 2026-12-26 (cmsg_01VVUHoHEyyvssnDwyqE3iAcPhULQ5B2RcCzD7xPEugeBP), layout A; drafted 2026-12-26. Two first-time readers reviewed earlier versions; this version, with the second reader's fixes, was checked by the author only.
HTML: index.html
Changes existing screen: yes

Three additions to approved screens. Nothing existing is removed. The prototype draws the new parts and just enough of each screen to place them. Not redrawn, and staying as today: the help strip, scale, zoom buttons, coverage strip, quick questions, counter search, the values table, the notes and timeline in What happened, Recording health, services and certificates in Server details.

Only the place of "Find the cause" is still a question (layout A, B or C). The files section, the event columns and one new doorway are minor, reversible additions, built as drawn under the owner's standing authority of 26 December 2026. The doorway: a finding about the website has "Where are the logs?", which opens Server details from Charts with the files list open; "Back to Charts" returns to the same finding. Charts has no way to Server details today.

## Three layouts for "Find the cause"
| | Where it lives | What it checks |
|---|---|---|
| A (recommended) | A third tab beside Counters and Busiest programs | The time you drag across or type |
| B | A card above the charts | Always the range shown, read each time Charts opens or the range changes. Dragging or typing a time changes the range for the card and the charts together |
| C | Its own view beside What happened | The time you drag across or type, with one time line per finding |

Why A: the slow time, the charts and the answer are side by side on a desktop, and the rest of the range stays in view for comparison. B pushes the charts down for everyone, and over a long range it mixes separate problems. C puts the findings below the charts and adds a view to a full row of buttons. The earlier point against B, that six hours hid the costly query, is gone with engine change (c): over six hours it is now named.

## Wording
| Where | Text |
|---|---|
| Tab or view | Find the cause |
| First time | When was it slow? / Drag across the slow part of a chart, or change the times. / Check this time / Unravis then checks 16 usual causes. |
| Time boxes | Always hold real times: the range shown, then the checked time. Under them the zone as the app names it: London time (GMT+0). Screens without the boxes name it in the header, as today. |
| Result title | N things stand out / 1 thing stands out / Nothing stands out, with the time / Nothing was recorded then |
| Under the title | Places to look, not proof. / Start with these two. / Earliest first. |
| More findings | Show N more / Also stood out, earliest first: |
| "?" by the title | Compared with FROM to TO, the same length just before. |
| Over 60 minutes | Pick only the slow part: a long time mixes separate problems. |
| Finding | plain name; one number, "from TIME"; Next: one action; Chart / Clear marks; Details / Hide details |
| Website findings | Where are the logs? |
| Details | who to give what; query code; readings as bars; The first and the highest, 8 of N readings; how long before or after the processor got busy |
| Folds | Cannot tell (N), one row per check with a short reason / Ruled out (N). The engine's full reason is a tooltip. |
| Nothing found | N of 16 checks were read in full and showed nothing. M cannot tell. / Use the whole range shown, or: You can choose a longer time range above. |
| Range changed | FROM to TO is outside this range, so its answer was cleared. |
| SQL off | SQL Server not recorded. / What to record |
| No permission | SQL: ask an administrator. |
| Partial | Part was unreadable. / Try again |
| Stopped | The recorder was stopped. Last reading: TIME. / Go to the last reading / To record again, press Start recording in Blackbox status. / Open Blackbox status |
| Too long | This time is too long to check. Choose 24 hours or less. / Use the last 24 hours |
| Form errors | From must be before To. (Swap them) / Enter both From and To. / Write a time like 14:05. / That time is not on the chart. Choose a longer time range first. |
| Marks | Marked: 6 of 18, first and highest. / Clear marks |
| Server details | Logs and settings files / N found, N could not be read, N not found / Unravis never opens these files. / On the server, open the newest file. |
| Not recorded | Not read / Tick "Log and config file paths" under What to record. |
| Events | Level, Source, Event ID, Count, When, Meaning / Unravis has no meaning for this event. Look up ID in Event Viewer. / Not recorded / Could not be read / Some events have no source. An older recorder did not save it. |

Plain names, one per check, used in cards and details: PLAIN and AREA in the prototype's script. Reasons: OUT, and REASON by the engine's reason code. Source names: SRC.
Anything marked "Prototype only" is a note for the reader of this prototype and is not built.

## States
- First time
- Things stand out
- Marks on the chart
- Answer cleared by a new range
- Nothing stands out
- SQL checks are off
- No permission for SQL
- Part could not be read
- Recorder was stopped
- Time too long
- From after To
- Reading
- Read failed
- Layout B card on top
- Layout C own view
- Events with sources
- Events from an older recording
- No events
- Files and folders folded
- Files and folders open
- Files and folders not recorded
- Logs opened from a finding
- Charts closed

## Rules the build must keep
- Order and verdicts are the engine's. The page never ranks, scores or upgrades a finding.
- Where to start: up to three findings in the earliest `links` minute, else the first two in the engine's order. They are always first; the others follow under their own line, in the engine's order. No list or label moves them.
- One time per finding: `firstSeen`, on the card. The line above the cards has no time.
- The charts of the findings to start with are drawn without asking, in every layout. Chart order is fixed: processor, disk, web, held-up tasks. Marks are drawn on the finding's own chart only.
- On a narrow screen "Chart" scrolls to the marked chart and "Clear marks" scrolls back to the finding.
- With a wrong time in the boxes no answer is shown, so two different times are never on one screen. "Stop" keeps the times.
- One comparison rule everywhere: the same length of time just before. The "?" gives the real times.
- "Cannot tell" is never drawn as fine and its count is always visible. Redis and MongoDB can only stand out or be "cannot tell".
- The number on a card is the highest reading the answer lists; the engine keeps the highest ones. Marks and Details say how many of how many are listed (`evidenceTotal`).
- No SQL text anywhere. A query is its fingerprint ("query code"). A program, app pool or crash file name comes from the server, so it goes through `safeText` and prints as plain text.
- A window is at most 24 hours and must not start after it ends. The route answers 400 with one general message for both, so the page checks first and says which.
- A range that covers two days shows the day in the boxes and on the chart.
- Changing the range keeps the chosen time when it still fits, says so when it does not, and never drops a warning such as "not recorded".
- "What to record" and "Start recording" are the app's own actions. They appear only where the app offers them (this PC). For another server today's sentence stays: use Services on that server.
- Reasons are chosen by the engine's reason code. An unknown code shows the engine's own `why`.
- Server details is still reached from Blackbox status as today, and now also from "Where are the logs?" (web requests, website workers, crash files) and "Open Server details" (server changes).
- "What happened" says the recorder was stopped when it was. It never says "working normally" over a saved copy.

## Needs engine change, in progress
Another worker builds these now; the prototype relies on them. Checked against the working copy of 26 December 2026, 11:10, not a merged version.
- (a) A disk suspect is not ruled out when Windows recorded storage stalls (disk 153, storvsc 129) in the window. The working copy names the disks for them.
- (b) Evidence keeps the first and the highest readings and says when it was cut (`evidenceCut`, `evidenceTotal`).
- (c) A costly query is judged by its worst interval, so a wider window does not hide it.
- (d) A 16th suspect for web requests (`webRequests`: request queue, 503 answers, slowest 5 in 100 requests).
- (e) Each event row carries its first and last time (`firstAt`, `lastAt`). FirstAt is exact to one recording round.
- (f) Each "cannot tell" has a reason code (`reason`).

## Still not given by the engine
1. Crash events (1000, 1026) are read by no check; crash files stay "cannot tell".
2. The files read (`paths`) does not say why it is absent (off, or an older recorder).
3. An unreadable part is not named: the answer says only that a part could not be read.
4. `internal/blackbox/events_providers.go` has no meaning for the website worker events 5002, 5011, 5013 and 5074. The page says what the engine's website check says about them; the build should add it to that table.

## Decided by the author, not asked
- "Compare with another time" stays in the CLI, MCP and Code mode.
- Files are grouped: found, could not be read, not found; each group in the recorder's order.
- On a phone each event is a small card, and "Find the cause" comes before the charts.
- When an event has no recorded source, today's "Usually means" text stays; with none, the row says Unravis has no meaning for it.
- The engine's longer event meanings lose their last bracket on screen; the full text is the tooltip.

## Drawn shorter than today, the build keeps today's words
- The sentence about the recorder at the top of What happened, the hint under Windows events, the header line with the recorded span, and "Times are in" before the zone.
- From and To are the app's date and time boxes (StampField) in the build.
- Counter names are shorter ("Disk response time"): the Perfmon name in brackets is a tooltip here. Changing it for all charts is a separate item.

## Simulated vs Verified
Verified: every finding, reading, reason and pair in the prototype is an answer of `internal/correlate`, working copy of 26 December 2026, 11:10, with changes (a) to (d) and (f), captured with a throwaway test for each time you can pick. If those changes move before they merge, capture again. Event names and meanings are the real text of `internal/blackbox/events_providers.go`, except the website worker meaning and the plain source names.
Simulated: the 36-hour recording itself, the events in it, the web request times, the first and last event times, the program shares, the server details, reading and failure states, and where "Open What to record" leads. Picked times snap to 5 minutes (30, 120 or 360 on longer ranges) and the bar at the bottom says when they were rounded; the build takes any minute. The Blackbox status window is a stub. Not checked on a real server.

## Acceptance tests
- First time: the boxes hold the range shown and "Check this time" uses it; no result before that; works by mouse and keyboard.
- Things stand out: the same findings stay first after "Show N more", each card has one time, and their charts are drawn, in every layout.
- Answer cleared by a new range: the page names the time that was cleared.
- Marks on the chart: marks on the matching chart, with how many of how many; the other charts do not move; at 390 the marked chart is in view.
- Nothing stands out: never says all is fine; the cannot tell count stays visible.
- SQL checks are off: a line above the findings says SQL Server was not recorded, with the button beside it.
- No permission for SQL: a line above the findings says SQL Server was not checked and who to ask.
- Part could not be read: nothing is ruled out from the unread part.
- Recorder was stopped: no finding and no "nothing stands out"; one button goes to the hour of the last reading, one opens Blackbox status where Start recording is.
- Time too long: no request is sent; one button picks the last 24 hours, and both boxes show the day.
- From after To: the typed text stays, the error names the fix, "Swap them" fixes it, and no answer for another time is shown.
- Reading: says it is working; Stop keeps the times.
- Read failed: Try again repeats the same time.
- Layout B card on top: built only if chosen; a time can be typed or dragged; hidden, it still says how many things stand out.
- Layout C own view: built only if chosen; each finding has its own time line.
- Events with sources: two rows with the same event ID and different sources are both listed; every row has a time and a meaning, or says there is none and what to do.
- Events from an older recording: Source says Not recorded and the old meaning stays.
- No events: today's sentence.
- Files and folders folded: the counts are visible without opening.
- Files and folders open: unreadable and linked paths are never shown as missing; an added path shows no path text.
- Files and folders not recorded: says Not read, never None.
- Logs opened from a finding: the files list is open and "Back to Charts" returns to the same finding.
- Charts closed: the status window behind Charts still has Open charts and Server details.
