Cost: 126651 tokens, 4 min

GOLDFISH REVIEW, round 1
Reviewer: claude-sonnet-5-6, effort: medium

## Tasks
1. Partly: A and C gave me "6 things stand out" after I typed times or pressed "Use the whole range shown". Each "Details" has a "Next:" line, such as "Give the query fingerprint to your database admin." Nothing mentions the web server or how slow it was. All six cards look equally important, with six different next steps, under "Places to look, not proven causes." In B the answers were already on top, for "14:00 to 15:00", with no From/To boxes to ask about just after two. "Two in the afternoon" also forced me to guess that my two o'clock is 14:00 under "Times are in UTC."
2. Partly: Redis, I cannot say for sure: "Redis, MongoDB: Nothing slow was recorded. That never proves they were fine." Disks, the screen says both things. "Ruled out (4)" says "Disks: Disk transfers stayed quick for the whole incident window." Under "What happened", Windows says "disk reads and writes stalled (often about 30 seconds or more)".
3. Partly: "Server details" > "5 found, 3 not found, 2 could not be read" > "Web server error log (HTTP.sys) C:\Windows\System32\LogFiles\HTTPERR". I reached it only through the "Prototype only" bar (Screen: Server details). Nothing on the Charts window leads there. The meanings are in the "Meaning" column under "What happened", with no time of day and no next step.

## Story test
| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| Charts: web-a, "When was it slow?" (first screen) | P: "web-a" is not explained | P: the line jumps after 14:00 | P: the chart only | Y: "checks 15 usual causes" | N: no statement | Y: "Check this time" |
| "Check this time" with empty boxes | P | N | N | Y | N | Y: "Enter both From and To." |
| Things stand out, layout A | P | P: six separate things | P: six places, no order | P: "Seen in the same minute" | N | P: hidden inside each "Details" |
| Things stand out, layout B (reached with Layout menu) | P | P | P | N: I did not run anything | N | P: "Details" |
| Things stand out, layout C (Layout menu) | P: "Find the cause" moved to the top row | P | P: bars have no explanation I understood | P | N | P: "Details" |
| "Show on chart" marks | P | P | P: dashed lines | N | N | Y: "Clear marks" or "Back to Find the cause" |
| Nothing stands out (State menu) | P: times are now 09:00 to 10:00 | Y | N | Y: "10 checks were read in full" | N: 5 "Cannot tell" | Y: "Use the whole range shown" |
| SQL checks are off (State menu) | P | Y: "SQL Server was not recorded" | P | Y | N | P: "Open What to record" is hidden inside "Cannot tell (9)" |
| No permission for SQL (State menu) | P | Y | P | Y | N | N: "Open this Blackbox by its http:// address", no link |
| Part could not be read (State menu) | P | P | N: which part? | P | N | Y: "Try again" |
| Recorder was stopped (State menu) | P: "Saved copy" | Y: "The recorder was stopped" | P | N | N | P: "Go to the last reading" |
| Time too long (State menu) | P | Y | Y | Y | N | Y: "Use the last 24 hours" |
| From after To (State menu) | P | Y | Y: From/To | P: old answer stays | N | Y: fix the boxes |
| Reading (State menu) | P | Y: "Checking 15 usual causes" | N | P: no progress | N | Y: "Stop" |
| Read failed (State menu) | P | Y: "could not be read" | N: no reason | N | N | Y: "Try again" |
| What happened: events with sources (top tab) | P | N: a list, no result | P: rows marked Error and Warning | N: no times | N: "recorder is working normally" is about the recorder only | N |
| What happened: older recording (Screen and State menus) | P | N | N | N | N | N: "Look up this ID in Event Viewer" |
| What happened: no events | P | Y: "No events were recorded" | N | N | N | N |
| Latest compared / Everything (top tabs) | N: same page as "What happened" | N | N | N | N | N |
| Counters / Busiest programs (left tabs) | P | N | N | N | N | N: tick boxes only |
| Server details (Screen menu) | Y | Y: "Nothing changed in the last 24 hours." | P: "not found", "Could not be read" | N | P | N: only "Refresh" and "Close" |
| Server details, paths not read (State menu) | Y | Y | Y | N | N | P: "Check that ... is ticked under What to record", no link |

## Scan test
Takeaway in one sentence: Something called web-a was busy just after 14:00, and the green button wants two times from me.
Scan or read: scan
Visual or wall of text: The first screen scans. After a check, the left column becomes a wall of text, and the heaviest block is the stack of finding cards. "Show the full reasons" is heavier still.
Rough words on first screen: 150

## Findings
1. [blocker] [disconnected] "Ruled out (4)" > "Disks: Disk transfers stayed quick for the whole incident window", against the "What happened" rows "disk 153" and "storvsc 129"
   Expected: One answer about the disks.
   What I saw / thought: One place clears the disks. Another says reads and writes stalled, often 30 seconds or more, and the disk was reset. The disk line also rises in the slow part.
   Why it lost me: I would tell people "not the disks", and that could be wrong.
2. [blocker] [hidden-state] "What happened" table, column "Times" (values 1, 6, 2)
   Expected: The clock time of each event.
   What I saw / thought: "Times" is a count. No row says when it happened.
   Why it lost me: I cannot tell whether the disk stall or the crash was just after two.
3. [blocker] [disconnected] Button "Go to the last reading", State "Recorder was stopped"
   Expected: The time around 11:39, which the line above names as the last reading.
   What I saw / thought: Charts for 09:00 to 10:00, boxes "09:05" and "09:30", and "Nothing stands out".
   Why it lost me: I would report that nothing happened, after looking at a different time.
4. [major] [wrong-signal] "The recorder is working normally. Nothing to do about the recorder.", top of "What happened", while the header says "Saved copy" in State "Recorder was stopped"
   Expected: The same news as "The recorder was stopped."
   What I saw / thought: Two opposite statements one tab apart.
   Why it lost me: I do not know whether recording is on now.
5. [major] [dead-end] Top tabs "Latest compared" and "Everything"
   Expected: A comparison, and everything.
   What I saw / thought: The same text and table as "What happened". The tab lit up and nothing else differed.
   Why it lost me: I thought the click had failed.
6. [major] [dead-end] Left tab "Busiest programs"
   Expected: A list of programs and how much each used.
   What I saw / thought: The same six tick boxes as "Counters".
   Why it lost me: The processor card's "Next:" sends me there: "Open Busiest programs to see how much it used."
7. [major] [no-next-step] Charts window, all tabs: no way to "Server details"
   Expected: A link or button to the server's files and settings.
   What I saw / thought: Only the "Prototype only" menu shows that page.
   Why it lost me: I could not have found the error log on my own.
8. [major] [no-next-step] "6 things stand out" list, layouts A, B and C
   Expected: One line saying where to start and who to tell.
   What I saw / thought: Six equal cards. Each "Next:" is hidden under "Details", and only one opens at a time.
   Why it lost me: I had to open six and combine them myself.
9. [major] [disconnected] Whole screen, against "the web server was slow"
   Expected: Web page speed, or a statement that it was not checked.
   What I saw / thought: Processor, memory, disk and database. No card or "Ruled out" row is about web page speed.
   Why it lost me: I cannot confirm the web server was slow, or link any card to it.
10. [major] [hidden-state] Layout B, result card: no "From", "To" or "Check this time"
    Expected: A way to say "just after two".
    What I saw / thought: Answers for "14:00 to 15:00" already there, and no instruction to drag.
    Why it lost me: I did not know how to ask about another time.
11. [major] [hidden-state] Layout B, "Hide" on the result card
    Expected: A small collapsed line that still says six things were found.
    What I saw / thought: Only "Show what stands out". Dragging on a chart afterwards did nothing.
    Why it lost me: The count and the answer are gone.
12. [major] [disconnected] Boxes "From 15:00 To 15:00" after "Use the last 24 hours"
    Expected: Two dates and times.
    What I saw / thought: The same time twice, so zero minutes.
    Why it lost me: I thought the check was broken. No date is shown on the chart either.
13. [major] [disconnected] "Compared with the 25 minutes before." / "the hour before." / "the 15 minutes before."
    Expected: One clear baseline.
    What I saw / thought: It changes by layout and by how I picked the time. The counts also change between 6 and 5.
    Why it lost me: I cannot tell which answer to repeat to someone.
14. [major] [disconnected] "One query used much more processor time", after "Use the last 24 hours"
    Expected: The card I saw for 14:05 to 14:30 to still be there for a longer time that includes it.
    What I saw / thought: "5 things stand out", and that card was not at the top any more.
    Why it lost me: The main suspect seems to move or vanish when I widen the time.
15. [major] [jargon] Card "A query got a new execution plan ... which has 2 plans cached"
    Expected: Plain words.
    What I saw / thought: "execution plan" and "cached" mean nothing to me.
    Why it lost me: I cannot judge whether it matters.
16. [major] [jargon] Card "SQL Server sessions blocked one another: Session 74 had waited 36.6 s behind session 61 at the head of the chain."
    Expected: "One database task held up others for 36 seconds."
    What I saw / thought: Numbered sessions and a chain.
    Why it lost me: I could not repeat it to anyone.
17. [major] [no-next-step] "Open What to record" inside "Cannot tell (9)", SQL checks are off
    Expected: The button next to "SQL Server was not recorded".
    What I saw / thought: It is inside a closed section.
    Why it lost me: The top message has no visible action.
18. [minor] [no-next-step] "No permission for SQL": "Open this Blackbox by its http:// address to read it."
    Expected: A link, or who to ask.
    What I saw / thought: An unknown address and the unknown word "Blackbox".
    Why it lost me: I cannot do it.
19. [minor] [wrong-signal] Pills "Query 7C1E…5F68", "Program sqlservr", "App pool ordersapi"
    Expected: Clicking opens that query or program.
    What I saw / thought: Nothing happened.
    Why it lost me: They look like buttons.
20. [minor] [wrong-signal] "×" at top right, and "Close" on Server details
    Expected: The window closes.
    What I saw / thought: Nothing changed.
    Why it lost me: I could not tell whether it registered.
21. [minor] [too-much-text] "Show the full reasons" (five long paragraphs)
    Expected: One short reason per item.
    What I saw / thought: Sentences well over 20 words. "Failed SQL sign-ins" and "SQL error log" repeat the same text word for word. Could be a "?" per row.
    Why it lost me: I stopped reading.
22. [minor] [too-much-text] "Details" of "One query used much more processor time"
    Expected: "1 s, then 27 s and rising."
    What I saw / thought: "Used ... s of processor in 180 executions since the reading before." eight times, ending at 14:12. Could be a small bar list.
    Why it lost me: The one useful change is buried.
23. [minor] [disconnected] "Seen in the same minute" (words "Blocking", "Costly query", "New query plan", "Processor")
    Expected: The same names as the cards.
    What I saw / thought: Different short names.
    Why it lost me: I had to match them by guessing.
24. [minor] [jargon] Layout C header "Bars: up to 8 readings. Shaded: same minute."
    Expected: What a tick means and what the shading tells me.
    What I saw / thought: "Bars" are tiny ticks. "Same minute" as what?
    Why it lost me: I ignored the whole timeline.
25. [minor] [jargon] Chart labels "(% Processor Time)", "(Avg. Disk sec/Transfer)", "(Segments Retransmitted/sec)", "Memory committed, share of the limit"
    Expected: Plain name only. The rest could be a "?".
    What I saw / thought: A code-like second name after each plain one, and no % mark on the 0 to 100 scale.
    Why it lost me: I wondered whether they were different measures.
26. [minor] [jargon] "Web server error log (HTTP.sys)", a "Folder"
    Expected: To know whether this is the web server's error log, and which file in it to open.
    What I saw / thought: "HTTP.sys" and only a folder.
    Why it lost me: I was not sure it was the right log.
27. [minor] [jargon] "What happened" row "source not read, Warning, 37": "The recorder could not read the name of this event's source (a current recording, not an older one)"
    Expected: What the warning means.
    What I saw / thought: A note about the recorder, not about the server.
    Why it lost me: One of the Windows warnings has no meaning at all.
28. [minor] [disconnected] Phone width (390), first screen, layout A
    Expected: The question "When was it slow?" and its answer first.
    What I saw / thought: Tabs and two charts first. The button is at the bottom edge, and after a check the cards sit below the fold.
    Why it lost me: I had to hunt down the page for the result.

## Balance
too wordy; the three worst places: "Show the full reasons"; the eight repeated readings under "Details"; the stack of finding cards in layout A.

## Words I could not explain
web-a: title
UTC: header
Saved copy: header, Recorder was stopped
Latest compared, Everything: top tabs
Counters: left tab
% Processor Time, Avg. Disk sec/Transfer, Processes blocked, Segments Retransmitted/sec, Retransmits, Deadlocks: tick boxes and chart labels
Memory committed: chart
Query 7C1E…5F68, Query fingerprint: cards
execution plan, plans cached: third card and "Details"
session, head of the chain: second card
sqlservr: processor card
Error 1205, deadlock report: deadlock card
application pool, worker, recycled, ordersapi: app pool card, Server details
incident window: "Ruled out"
Redis, MongoDB, Memurai: "Cannot tell", Server details
Crash files, dump folders: "Cannot tell"
Blackbox: "No permission for SQL"
storvsc, WAS, Event ID, Event Viewer: "What happened"
IIS, HTTP.sys, Failed web request traces, Salt minion, A link: Server details

## Outside knowledge used
"web-a" is the name of one server, probably the web server.
"Two in the afternoon" is 14:00 on the chart, assuming my clock is UTC.
"sqlservr" is the database program.
A higher disk time means slower disks.
"Server details" would be reached from somewhere in the real product (I used the prototype bar).

## Triage (by the author, 26 December 2026)

The reader saw version 4f9bdf696b56. The fixes are in 02ffc060c8ee, which no fresh reader has seen yet.
Words on first screen: 82 (117 before, precheck). Every listed state is at 120 or less at 1440x900; opened Details, folds and "Show more" can go over.

| # | Result | What changed |
|---|---|---|
| 1 | fixed | New example recording: the disks are slow while Windows records the stalls, so they stand out. The real engine can still rule disks out in that case: engine gap 1 in SPEC.md. |
| 2 | fixed | The times stand above the table; press one to see only that minute. The answer has no time per row, so this uses the per-level times that are really there. |
| 3 | fixed | The button opens 10:40 to 11:40 with 11:10 to 11:40 checked, and still says the recorder was stopped. |
| 4 | fixed | What happened now says the Blackbox was stopped. |
| 5 | fixed | Both tabs open a page that says "Not part of this change. This view stays as it is today." |
| 6 | fixed | It lists programs with their average processor use. The processor card opens it. |
| 7 | fixed | Closing Charts shows the status window with its real "Server details" button. The website card says the way. No new link inside Charts, because the app has none. |
| 8 | fixed | One line says where to start; those cards come first, and every card shows its next step. |
| 9 | fixed | A web response time chart is drawn, and "Not checked: web speed" says it is not one of the 15 checks. Engine gap 2. |
| 10 | fixed | B has From, To and Check this time, and dragging works. |
| 11 | fixed | Hidden, the card still says "6 things stand out" and the time. Dragging opens it again. |
| 12 | fixed | Both boxes and the chart show the day when the range covers two days. |
| 13 | fixed | One rule in all layouts: the same length just before, with the real times behind "?". The same time now gives the same count in every layout. |
| 14 | fixed | Over 60 minutes a line says to pick only the slow part. The engine still judges a query on its average over the time (SPEC.md, gap 6). |
| 15 | fixed | "A query began running differently". The term execution plan is only in Details. |
| 16 | fixed | "Database work was held up, waited 37 s". Session numbers are gone. |
| 17 | fixed | The button stands beside "SQL Server: not recorded." |
| 18 | fixed | "SQL Server not checked: ask a server administrator." |
| 19 | fixed | The pills are gone. The query code is plain text in Details. |
| 20 | fixed | Both close the window and show the status window behind it. |
| 21 | fixed | One short reason per row; the long reason is behind "?" and is not repeated. |
| 22 | fixed | A small bar list. |
| 23 | fixed | That box is gone. The cards to start with carry the mark, so there is one set of names. |
| 24 | fixed | A key with the two marks: "one reading" and "same minute". |
| 25 | fixed | Plain names, % and ms on the scale, the Perfmon name in a tooltip. The build keeps today's labels; changing them for all charts is a separate item. |
| 26 | fixed | "Web server error log" and "Open the newest file in this folder." HTTP.sys is in the tooltip. |
| 27 | fixed | Source "Unknown", meaning "Not known: its source could not be read". |
| 28 | fixed | On a phone the question and the answer come before the charts. |

Rejected: none.
