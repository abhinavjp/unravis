Cost: 133262 tokens, 8 min

```
GOLDFISH REVIEW, round 1
Reviewer: claude-sonnet-5-6, effort: 1.5 (about medium)

## Tasks
1. Partly: I set From/To to "21-Dec-2026" 12:00 PM to 06:00 PM, pressed "Look back", "Show readings" and "14:00". I got numbers for UK-WEB-01 only. "This PC" says "Complete" but every row says "Not on this server", and it has no readings. Nothing says what was wrong or which number is bad.
2. No: For 21 Dec both boxes say "✓ Complete", yet "Windows machine", "Web (IIS)", "SQL Server", "Redis" and "MongoDB" all say "Not on this server". I cannot tell if nothing is missing or everything is. On the 22 Dec screen it does name "Missed: Windows events", but never why. "Check this recorder" only says "The missed hours cannot be filled in."
3. Partly: "From", "To", "Time zone: Dubai", "UTC: ..." and the "Servers" menu are there. Opening "Servers" after typing dates put the dates back to 22 Dec without telling me. The hour labels and the "Time" column do not name their clock.

## Story test
| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| results (first screen) | P: "Blackbox / Look back", I don't know what Blackbox is | P: two computers have "Some parts missing" | P: "Windows events", "2 parts"; no reason | N: "Pick an hour" only | N: "Some parts missing" | P: "Check this recorder"; "Pick an hour" is hard to find |
| web server (top box) | P | P: "Missed: Redis readings" | P: Redis row; no reason | N | N | P: "Check this recorder" |
| sql locked (top box) | P | Y: "Partly locked" | Y: SQL Server "Locked" | N | N | Y: "How to unlock" |
| everything recorded (top box) | P | P: "Complete", "Recorded" | Y: none shown | N | P: "✓ Complete"; no word on whether the numbers are normal | N: "Load more" only |
| older than kept (top box) | P | P: "Deleted before 15 Dec 21:00" | P: red blocks on 13 and 14 | N | N | Y: "Start from kept hours" |
| not read yet (top box) | P | P: "Read up to 20 Dec 14:00" | P | N: I don't know why reading stopped | N | Y: "Read the rest" |
| not reachable (top box) | P | Y: "UK-SQL-01 did not answer" | Y: UK-SQL-01 | N | N | Y: "Try again" |
| too many reads (top box) | P | P: "Another look back is running" | N: where is the other one | N | N | P: "Try again", no idea when |
| bad range (top box) | P | Y: "'To' must be after 'From'." | Y | N | N | Y: "Use the last 24 hours" |
| loading (top box) | P | Y: "Reading 2 servers, one at a time" | Y: none | N: no count of which is being read | N: not known yet | P: "Stop reading" |
| first visit (top box) | P | Y: nothing yet | Y: none | N | N: not known yet | Y: "press Look back" |
| blackbox list (top box, or "Back to Blackbox") | P: "Blackbox" twice | N: "web this PC Recording" | N | N | P: "Recording" | P: "Open status", "Open charts", "Look back" |
| 21 Dec result (changed From/To, "Look back") | P | N: "Complete" and "Not on this server" together | N | N | N: contradicts itself | N: no button in the rows |

## Scan test
Takeaway in one sentence: Two computers have warnings, and rows of striped, solid and empty blocks show that something was and was not recorded.
Scan or read: scan for "something is missing"; read for everything else.
Visual or wall of text: Mostly visual, not a wall; the heaviest text is the right-hand column of status words and buttons ("Missed...", "Not switched on" x3, "Change what is recorded" x2). The blocks have no key in view.
Rough words on first screen: 115

## Findings
1. [blocker] [wrong-signal] "✓ Complete" on both boxes, above five rows of "Not on this server" (21 Dec 12:00 to 18:00)
   Expected: What the computers recorded yesterday, or a clear "nothing recorded".
   What I saw / thought: A green tick, then every part, even "Windows machine" and "Processor", says "Not on this server". The same happened after "Read the rest".
   Why it lost me: I would report that yesterday's records are complete.
2. [blocker] [disconnected] "Show readings" table with "This PC" selected (21 Dec)
   Expected: This PC readings, or words saying there are none.
   What I saw / thought: Every line is UK-WEB-01. This PC is absent, although its box says "Complete".
   Why it lost me: I could not find out what This PC was doing.
3. [blocker] [hidden-state] "2 servers ▾" after typing other dates in "From" and "To"
   Expected: My dates stay while I choose computers.
   What I saw / thought: As soon as the menu opened, both dates went back to 22-Dec-2026. "Look back" then showed 22 Dec.
   Why it lost me: I would read today's records as the other day's.
4. [major] [wrong-signal] "From" / "To" changed but "Look back" not yet pressed
   Expected: The old results to be marked as old.
   What I saw / thought: The "UTC:" line changes to 21 Dec at once. The boxes, blocks and "Read just now" still show the earlier result.
   Why it lost me: Old results sit under new dates.
5. [major] [no-next-step] "Pick an hour", right of the hour labels
   Expected: To click a coloured block for an hour.
   What I saw / thought: Clicking blocks did nothing. Only the thin strip above them works, and most of its hours have no label.
   Why it lost me: The blocks are the big thing that looks clickable.
6. [major] [other] Hour strip on the narrow screen (390 wide), under "What was recorded"
   Expected: Hours I can read and tap.
   What I saw / thought: A row of tiny grey dashes with no times, then "Pick an hour".
   Why it lost me: I cannot tell which dash is yesterday's or today's afternoon.
7. [major] [disconnected] "This PC" / "UK-WEB-01" boxes against the "Readings, oldest first" table
   Expected: The table follows the selected box.
   What I saw / thought: "Machine" mixes both computers, line by line. The "Redis" and "MongoDB" tabs show UK-WEB-01 while This PC is selected.
   Why it lost me: I can easily read the other computer's number as this one's.
8. [major] [wrong-signal] Readings after picking "13:00": "Shown up to 13:00.", "Load more"
   Expected: The hour, or a summary of it.
   What I saw / thought: Six lines covering under 40 seconds. "Show readings" without an hour starts at the first minute of the range.
   Why it lost me: Finding "around then" looks like pressing "Load more" for a very long time.
9. [major] [no-next-step] Readings columns "Processor", "Memory used", "Disk delay", "Web queue"
   Expected: A mark on anything unusual.
   What I saw / thought: Plain numbers, all looking alike.
   Why it lost me: I was asked about something going wrong and cannot spot it.
10. [major] [wrong-signal] Orange striped blocks, "Windows machine" and "Web (IIS)" rows
    Expected: Striped means that hour has no records.
    What I saw / thought: 13:00 is striped, but its readings are there. Only "Windows events" is listed as missed. Nearly the whole day looks broken.
    Why it lost me: I would tell people the afternoon was lost.
11. [major] [no-next-step] "Missed: Windows events" / "Check this recorder"
    Expected: Why it was missed and what to do.
    What I saw / thought: A small box: "Opens Blackbox status and runs the check for This PC. The missed hours cannot be filled in."
    Why it lost me: No reason, and nothing was checked.
12. [major] [dead-end] "Not reachable UK-SQL-01 did not answer. The other server is shown."
    Expected: The other computer's results on screen.
    What I saw / thought: Nothing below the red bar. I had to click "This PC" to see them.
    Why it lost me: The sentence says it is already shown.
13. [major] [hidden-state] "Read the rest" button (not read yet)
    Expected: The later hours added to what I had.
    What I saw / thought: "From" jumped from 15 Dec to 20 Dec, the earlier days went, and the result became "Complete" with every row "Not on this server".
    Why it lost me: My range was swapped and the missing-part warnings vanished.
14. [major] [wrong-signal] "Start from kept hours" (older than kept)
    Expected: The same parts, with the deleted days removed.
    What I saw / thought: "SQL Server" and "Redis" went from "Not switched on" to "Missed".
    Why it lost me: I cannot tell whether they are switched on.
15. [minor] [disconnected] "Deleted before 15 Dec 21:00" next to "Recording began 13 Dec 12:00."
    Expected: One clear statement of what exists.
    What I saw / thought: It began on the 13th and is deleted before the 15th. I had to work it out.
    Why it lost me: The two dates seem to fight.
16. [minor] [hidden-state] "Time zone" menu
    Expected: To be told what changes.
    What I saw / thought: Choosing "London" silently rewrote "From", "To" and the hour labels at once, without "Look back".
    Why it lost me: I thought my chosen time had been lost.
17. [minor] [other] Tick boxes in the "Servers" menu
    Expected: Untick both, then choose.
    What I saw / thought: The last ticked box would not untick, with no message.
    Why it lost me: It looked stuck.
18. [minor] [jargon] "UTC: 21 Dec 21:00 to 22 Dec 17:00. End not included." under "From"
    Expected: Which clock the screen uses.
    What I saw / thought: A second set of times that does not match my boxes. Could be a '?' only.
    Why it lost me: I did not know which times the blocks use.
19. [minor] [jargon] "Set up SQL recording", "Change what is recorded", "Keep recordings longer"
    Expected: The action to happen or a next step.
    What I saw / thought: A box saying "Opens ...", with only "Close".
    Why it lost me: I did not get there.
20. [minor] [other] Block key, hidden behind "?" beside "What was recorded"
    Expected: To know solid, striped and empty at a glance.
    What I saw / thought: No key until I clicked "?".
    Why it lost me: I guessed green was good.
21. [minor] [too-much-text] "This account may not read the SQL folder on UK-SQL-01. Start Unravis with "Run as administrator", then look back again." ("How to unlock")
    Expected: Short steps.
    What I saw / thought: I do not know how to start something that way. Could be numbered steps.
    Why it lost me: "Account" and "Run as administrator" are not explained.

## Balance
right on the first screen; too sparse where something is wrong (no reason for "Missed", no meaning for the numbers).

## Words I could not explain
Blackbox: path at top, "Back to Blackbox"
recorder: "Check this recorder"
UTC: line under "From", "Time zone" menu
End not included: same line
Web (IIS): row name
SQL Server, SQL host counters, Deadlocks, Waits, Blocking, Temporary database: SQL rows
Redis, MongoDB: rows and tabs
Web request queues, Web workers, ASP.NET, .NET programs, IIS log catalogue: under "Web (IIS)"
Memory pressure, Crash dump list, Log copies, Extra Windows counters, Virtual machine: under "Windows machine"
Disk delay, Web queue, ms: readings table
Waiting clients, Readers waiting, Writers waiting: Redis and MongoDB tables
address or port: "not reachable" bar
Up to 16: "Servers" menu

## Outside knowledge used
That "server" means a computer. That "UK-WEB-01" and "UK-SQL-01" are computer names. That "This PC" is the one in front of me. That "UTC" is a reference clock (the "?" box confirms it). Nothing on screen told me that "Blackbox" is the thing doing the recording.
```
