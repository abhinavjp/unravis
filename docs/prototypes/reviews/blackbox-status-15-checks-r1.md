Cost: 158908 tokens, 10.6 min

```
GOLDFISH REVIEW, round 1
Reviewer: claude-sonnet-5-5, effort: medium

## Tasks
1. Partly: In the made-up "All fine" state (SQL Server tile, "What to record"), "Everything" says "Adds 15 extra checks" and "Full blocking chain: Who blocks whom" shows "3 of 3". But "Deep" is "Everything, plus the heaviest queries" and says 17. The blocking row sits behind "Pick items one by one" and then "Waiting and blocking". With Data "Real", SQL Server is "Off", so I must set up a connection before I can see any of this.
2. Partly: "Copy a note for the server admin" appears at the bottom right of the status window only with "Another server" plus a refused Redis. On "This PC", Redis > "Set up Redis recording" has "Copy a note for that server's admin", which asks the admin to install Unravis. "Case: add Redis" instead lets me type another computer's address and offers no note. The status screens never say "cache".
3. Partly: The "Gaps" tile says "Old gaps. 682 gaps, longest 21.6 h" and its page says "Counted over last 7 days". Nothing says which of them fell in the last day, or when. "Open charts" shows "Last 24 hours" but says "PROTOTYPE: sample curves" and marks no gap.

## Story test
| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| Blackbox (first screen) | P: "web this PC"; I do not know what a Blackbox is | Y: "Nothing needs you", "Recording" | Y: none shown | N: none shown | Y: green tick | P: "Open status", with no reason to press it |
| Blackbox, "More about this recorder" | P | N: six new words appear | N | N | Y | N: six links, all answer "does nothing here" |
| web This PC, "Nothing needs you now" | Y | Y | Y: none | N | P: "Old gaps" is grey, not green | P: tiles with arrows |
| Recorder | Y | Y: "Recording" | Y: none | N | Y | Y: "Back" |
| SQL Server, Off / set-up form | Y | Y: "Nothing is broken" | Y: none | P: no step count | Y | Y: "Set up SQL recording", then a long form |
| Redis / MongoDB, "Not set up" and set-up form | Y | Y | Y: none | P | P: "Not found on this PC", yet "Test only" then says "Connected" | Y: "Set up ... recording" |
| "1 thing needs you: Redis / MongoDB / SQL Server" (This PC) | Y | Y: "Refused" or "No access" | Y: red tile | P: "Step 1" with no total | Y: no | P: I must guess to press the red tile |
| Redis, "Step 2 of 2" (after "Another problem") | Y | Y: password accepted | Y: read rights | Y | Y: no | Y: "Copy command", "I did it, check again" |
| "Fixed. Redis is recording." / SQL the same | Y | Y | Y: none | P | Y | Y: "Done" |
| Recording has stopped (Many problems) | Y | Y | P: five red tiles; drive D is named | N: no order beyond D first | Y: no | N: "Free space on drive D first", no button to do it |
| Recording is stopped (Service not running) | Y | Y | Y | P | Y: no | P: PowerShell command; needs outside knowledge |
| Applying your change (Restarting, Slow) | Y | Y | Y: none | P: seconds counter, no steps | P: old "Last known" values | P: "do not need to do anything" |
| Applying your change (Windows) | Y | P: waiting for my OK | P: a window I cannot see | P | N | P: "Try again", which changed nothing |
| Recorder unreachable (Over 90 s) | Y | Y | Y | P | Y: no | P: "Open Windows Services", outside knowledge |
| web Another server, "View only" | P: still called "web", same as This PC | Y | Y | N | P | Y on the summary (copy note), N inside the Redis page |
| Disk space (E: low, share unreadable or slow) | Y | P: "All fine" above "low" or "Can't read" | Y: red or named drive row | N | N: the two messages disagree | P: "Check the path with whoever runs that server" |
| Gaps | Y | Y: 682 gaps | N: no times listed | N | P: "Nothing to do unless you need that time" | N: only "Back" |
| Files / Time zone | Y | Y | Y: none | N | Y | Y: "Back" |
| Charts: web | Y | N: sample curves | N | N | N | Y: "Close charts" |
| Coverage: web | P | N: placeholder | N | N | N | Y: "Close coverage" |
| IN A NUTSHELL (Case: add Redis) | P: I jumped from Blackbox to "sources" | N: "0 sources ready to add" | Y: none | P: "Nothing is read until the last button" | N | P: pick a kind; I see no "last button" |

## Scan test
Takeaway in one sentence: Something called "web" on this PC is recording and needs nothing from me.
Scan or read: scan
Visual or wall of text: The first screen and status tiles scan well; the SQL, Redis, Disk space and "Pick items one by one" pages are walls of text, the heaviest being the fully opened "What to record" list (and the "Cost and history details" paragraph).
Rough words on first screen: 30

## Findings
1. [blocker] [disconnected] "Another server" + "Redis password refused": red tile "Refused. Redis refused the saved password." versus the page behind it, "Not known from here"
   Expected: the tile's page to explain the refusal.
   What I saw / thought: "A Blackbox on another server does not report Redis. Unravis cannot tell if it is set up."
   Why it lost me: One says it was refused, the other says it cannot know. I would not know whether to send the admin the note.
2. [blocker] [wrong-signal] "Yes, stop" after "Stop recorder" on the Recorder page
   Expected: "Stopped".
   What I saw / thought: "Applying your change. The recorder is restarting... You do not need to do anything", "Wait until the restart finishes", still so after 5 seconds, with "Stop recorder" still there.
   Why it lost me: I asked it to stop and was told it is restarting. I would think I pressed the wrong thing.
3. [major] [wrong-signal] "Disk space" tile and page with "E: nearly full", "Share not reachable", "Share slow"
   Expected: a warning.
   What I saw / thought: "All fine" and "Nothing needs you now", while the same tile says "E: is low on space" (4% free) or "1 can't be read".
   Why it lost me: I would not open a tile that says "All fine".
4. [major] [disconnected] Redis on another computer: status set-up form "Server (locked: this PC only)" versus "Case: add Redis", field "Server: The name or address of the computer that runs Redis"
   Expected: one answer.
   What I saw / thought: One says install Unravis on that server; the other says "Something on another computer? Pick its type above and type the address."
   Why it lost me: I cannot tell whether I need the admin at all.
5. [major] [no-next-step] "Copy a note for the server admin", far bottom right of the "Another server" status window
   Expected: the button on or near the red Redis tile and on its page.
   What I saw / thought: It is in the footer beside "Close"; the Redis page has only "Back" and "only the server admin can change it".
   Why it lost me: I opened the red tile first and found nothing to send.
6. [major] [no-next-step] "Gaps" page, "Gaps over 45 seconds 682"
   Expected: a list with dates and times.
   What I saw / thought: A count, a longest length, "last 7 days", and "Back".
   Why it lost me: I cannot answer whether anything was missed yesterday.
7. [major] [unclear/other] "Old gaps" label on the "Gaps" tile
   Expected: "old" to say how old.
   What I saw / thought: 682 gaps with the longest 21.6 h, inside the last 7 days, under "Nothing needs you now".
   Why it lost me: "Old" made me assume none are recent, and nothing says that.
8. [major] [disconnected] "Everything" and "Deep" under SQL "What to record"
   Expected: "Everything" to be all of it.
   What I saw / thought: "Everything" adds 15, "Deep" adds 17; with "Everything" chosen, "Sessions and work 4 of 5 on" and "Heaviest queries 0 of 2 on".
   Why it lost me: I would tell someone everything is recorded when it is not.
9. [major] [jargon] "Tasks waiting right now" and "Full blocking chain" under "Waiting and blocking"
   Expected: one plain entry for who is holding up whom.
   What I saw / thought: "Which waits are queued and who is blocked" and "Who blocks whom and how deep the chain runs".
   Why it lost me: Two candidates, and "waits", "queued", "latch" and "grants" mean nothing to me.
10. [major] [hidden-state] Time after "Test only" and "Start recording" (Redis), and after a fix
   Expected: times to move forward.
   What I saw / thought: "Last reading 3 Dec, 16:14" became "Last reading 3 Dec, 05:40"; "Checked 3 Dec, 05:40"; SQL "Last read 3 Dec, 05:44". "Cost and history details" says "measured on 9 Dec 2026".
   Why it lost me: I cannot tell whether readings are fresh or what time it is.
11. [major] [dead-end] "Open charts" and "Coverage"
   Expected: charts of my readings and an explanation of coverage.
   What I saw / thought: "PROTOTYPE: sample curves" and "PROTOTYPE: the Coverage screen opens here." Opened together, they stack.
   Why it lost me: Both are places I would go for task 3.
12. [major] [dead-end] "More about this recorder": "Apply settings", "Snapshot", "Remove", "Diagnostics", "Use in a case", "Check connection"
   Expected: something to happen.
   What I saw / thought: "Prototype only. ... does nothing here." "Apply settings" has no settings beside it.
   Why it lost me: Six bare verbs with no object, two of which also exist elsewhere under other names.
13. [major] [outside-knowledge] "Start the Blackbox service" (Service not running) and "Recorder unreachable"
   Expected: a button.
   What I saw / thought: "Open PowerShell as administrator, paste this" and "Open Windows Services, find 'Unravis Blackbox'".
   Why it lost me: I do not know what either is; only PowerShell has a help link.
14. [major] [jargon] "Give the login access" page
   Expected: something I can send to whoever can do it.
   What I saw / thought: "Run it in SSMS", "Run SELECT @@VERSION", "GRANT VIEW SERVER PERFORMANCE STATE".
   Why it lost me: I cannot do this and would not know whom to ask.
15. [major] [no-next-step] "Recording has stopped" banner and "Recorder" tile
   Expected: a way to free space.
   What I saw / thought: "Free space on drive D first." The banner buttons are "Open charts" and "Coverage". Next to it, "100 MB of 2 GB used".
   Why it lost me: Nothing says what to delete, and "100 MB of 2 GB" suggests there is plenty of room.
16. [minor] [dead-end] "Try again" (Windows restart state) and "What is redis-cli?"
   Expected: a visible response.
   What I saw / thought: I could not tell that anything happened.
   Why it lost me: I would keep pressing.
17. [minor] [dead-end] "Blackbox" at the top right of the header
   Expected: a way to a list or back.
   What I saw / thought: Nothing changed; it only repeats the heading.
   Why it lost me: I could not tell whether it is a button or a label.
18. [minor] [hidden-state] Control strip "Readings: None"
   Expected: the screen to say there are no readings.
   What I saw / thought: Card, status window and charts looked the same, with "Last reading 3 Dec, 16:14" and curves.
   Why it lost me: I cannot tell what an empty recorder looks like.
19. [minor] [other] Name "web", on both "this PC" and "Another server"
   Expected: a name that reads as a computer.
   What I saw / thought: "web" looks like a website. Elsewhere the computer is "DESKTOP-QQDVSD1".
   Why it lost me: I did not know what was being recorded.
20. [minor] [disconnected] "What to record" under "Recorder" and under "SQL Server"
   Expected: one place, or two clearly different names.
   What I saw / thought: The same heading with different choices ("Recommended/Light/Custom" against "Standard/Everything/Deep/Custom").
   Why it lost me: For task 1 I opened the Recorder one first, and it has no database blocking entry.
21. [minor] [too-much-text] "SQL Server No access" tile (Many problems, SQL permission missing)
   Expected: a few words, such as "Cannot read. Give access."
   What I saw / thought: A 36-word paragraph with "NT SERVICE\UnravisBlackboxSql", making this tile taller than the others.
   Why it lost me: I skipped it.
22. [minor] [too-much-text] "Copied." after "Copy a note for the server admin"
   Expected: said once.
   What I saw / thought: "Copied." and then "Copied. Send the note below to the server admin."
   Why it lost me: I wondered if I had copied two things. The note's "Please set the right read-only password" also does not say where.
23. [minor] [too-much-text] "Fixed. Redis is recording." and "Step 1. Enter the Redis password. Still not fixed..." lines at the bottom
   Expected: each message once.
   What I saw / thought: The page text repeats at the bottom what is already at the top.
   Why it lost me: It reads like a second event.

## Balance
too wordy; the three worst places: the opened "Pick items one by one" list (a count per group with descriptions behind "?"); "Cost and history details" (table only, paragraph collapsed); the Redis set-up form (one "?" for the encryption and password notes).

## Words I could not explain
Blackbox: heading and header
web: card title
Recorder, recording: card and tiles
SQL Server, Redis, MongoDB: tiles
Old gaps: Gaps tile
Coverage: status banner
Snapshot, Diagnostics, Apply settings, Use in a case: "More about this recorder"
Also watching "a network service": Recorder page
0.1.0-rc.79: Recorder page
IIS, log catalogue, crash dump: Recorder "What to record"
Counters, checks, Load, latch, memory grants, View server state: SQL "What to record"
TLS, CA file, port: Redis set-up
Latency spikes, client counts: Redis "What to record"
ACL SETUSER, redis-cli: Redis "Step 2 of 2"
SSMS, GRANT: SQL "Give the login access"
NT SERVICE\UnravisBlackboxSql: SQL tile and form
PowerShell, Windows Services: stopped and unreachable states
Query Store, "IN A NUTSHELL", sources, case: "Case: add Redis"

## Outside knowledge used
That SQL Server is the "database" in task 1.
That Redis is the "cache server" in task 2 (the status screens never say so; only the Case screen says "Cache health").
That "blocking" means one job holding up another.
That the grey tiles with arrows can be pressed to fix a problem.
That a "port" and "encryption" are things an admin would know about.
```

## Triage (author)

"Kept" means a change to this proposal. The proposal differs from the approved status prototype only by the 15th SQL row and its count, the Redis "admin" button on This PC, the "What to record below" line, and the Coverage button (PR 1167). Findings about other screens are not changed here, so the owner approves only those differences; they are listed in BACKLOG BL-1188.

| # | Disposition |
|---|---|
| Task 1 | Rejected for this file: "Everything 15, Deep 17" is the existing design (Deep is Everything plus the two heaviest queries). |
| Task 2 | Rejected for this file: the note asks the admin to install Unravis because a Blackbox reads Redis only on its own computer (the field's own hint). |
| Task 3, 11 | Rejected: Coverage and the charts are stand-ins here; Coverage has its own prototype (`web/prototype/blackbox-coverage-PROTOTYPE.html`). |
| 1, 2, 3, 6, 7, 8, 9 | Existing screens, BL-1188. Seen in the prototype only, not checked in the app. |
| 4, 5, 10, 12-23 | Existing screens or prototype stand-ins and made-up states. Not changed. |
| Word "Coverage" not understood | Open for the owner: it is PR 1167's label and the coverage prototype's title. The button's tooltip explains it. |
