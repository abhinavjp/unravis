Cost: 137999 tokens, 5 min

GOLDFISH REVIEW, round 2
Reviewer: claude-sonnet-5-6, effort: medium

## Tasks
1. Partly: I set "From" and "To" to 21 Dec 12:00 and 18:00, pressed "Look back", then clicked an hour mark under "Pick an hour, Dubai". I got a table of "Processor / Memory used / Disk delay / Web queue". Nothing says which number is bad. "Process list", "Watched program activity" and "Windows events" are listed, but I found no way to open what is in them.
2. Partly: for that afternoon the "This PC" card says "Some parts missing" and "UK-WEB-01" says "Complete". "Partly recorded: Windows events" and "Partly recorded: 2 parts" name the rows, after I opened them. "Check this recorder" says "could not read some parts" and "Missed hours cannot be filled in". It never says why, and the button only gives a popup with "Close".
3. Yes: change "From", "To" and "Servers", then press "Look back". "Time (Dubai)", "Pick an hour, Dubai" and the "Time zone" box say which clock. I did not expect the zone box to rewrite the times I had typed.

## Story test
All states below except the first were reached with the unlabelled "results" dropdown at the top right.

| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| results ("Look back") | Y | P: two computers have "Some parts missing" for 22 Dec | P: rows named, hours unclear until opened | P: "From/To, Look back, Pick an hour" must be guessed | N: "Some parts missing" | P: "Check this recorder" or "Show readings" |
| web server | Y | P: Redis readings were missed on UK-WEB-01 | P: "Redis readings / Missed" | P | N | Y: "Check this recorder" (popup only) |
| sql locked | Y | Y: SQL data is "Partly locked" | Y: "SQL Server / Locked" | P | N | Y: "How to unlock" |
| everything recorded | Y | Y: "Complete" | Y: none | P | Y: "Complete" | P: "Load more" |
| older than kept | Y | Y: older readings were deleted | P: "Kept since 15 Dec 21:00" (no clock named) | P | N | Y: "Start from kept hours" |
| not read yet | Y | P: read only up to 20 Dec 14:00 | N: does not say why it stopped | N | N | Y: "Read the rest" |
| not reachable | Y | Y: "UK-SQL-01 did not answer" | Y: UK-SQL-01 | P | N | Y: "Try again" |
| too many reads | P | P: "Another look back is running" | N: which one, whose | N | P | Y: "Try again" |
| bad range | Y | Y: "To" must be after "From" | Y: the two time fields | Y | N | Y: "Use the last 24 hours" |
| loading | Y | P: "Reading 2 servers, one at a time" | Y: none | N: no sign which server or how far | P: cannot tell if stuck | P: "Stop reading" only |
| first visit | Y | Y: nothing yet | Y: none | Y | P | Y: "Look back" |
| blackbox list | P: "web this PC" | P: "Recording" | P: nothing shown | N | P: "Recording" only | P: three links, "Open status" and "Open charts" give a popup only |

## Scan test
Takeaway in one sentence: I am looking back at two computers, both have something missing (brown), and three of the five things recorded are switched off (empty boxes).
Scan or read: scan
Visual or wall of text: visual; the heaviest block is the right-hand column of the grid (five status phrases beside five buttons).
Rough words on first screen: 120

## Findings
1. [blocker] [dead-end] Rows "Process list", "Watched programs", "Watched program activity", "Windows events", opened under "Windows machine" (results)
   Expected: clicking a row or one of its green marks shows what the computer was doing.
   What I saw / thought: the row names are not clickable. A mark only picks an hour, and the table below still shows Processor, Memory used, Disk delay and Web queue.
   Why it lost me: the screen says these were "Recorded" and I cannot see them, so I cannot say what was running.
2. [major] [no-next-step] "Readings, oldest first" table after picking an hour
   Expected: something marking the unusual time or number.
   What I saw / thought: plain rows 15 seconds apart. No highlight, no "normal" value, no picture.
   Why it lost me: I was asked about something going wrong and had to guess which number mattered.
3. [major] [no-next-step] "Load more" under the readings table
   Expected: a way to move through the afternoon.
   What I saw / thought: each press adds only a minute or two of rows.
   Why it lost me: reading one afternoon this way would take a very long time, and hour picking is the only other way I found.
4. [major] [disconnected] Table rows after "Load more", "All servers" selected
   Expected: both computers listed up to the same time.
   What I saw / thought: "This PC" rows stop at 01:01:17 while "UK-WEB-01" rows go on to 01:02:52.
   Why it lost me: it looks as if This PC stopped recording. Nothing says otherwise.
5. [major] [wrong-signal] Buttons "Check this recorder", "Set up SQL recording", "Change what is recorded", "Keep recordings longer", "Change the whole connection"; links "Open status", "Open charts"
   Expected: the named screen opens.
   What I saw / thought: a popup saying "Opens..." or "This screen exists today and does not change", with only "Close".
   Why it lost me: the main next step for every problem goes nowhere.
6. [major] [no-next-step] "Check this recorder" popup, text "The recorder could not read some parts in some hours. ... Missed hours cannot be filled in."
   Expected: why it was missed and what I should do so it does not happen again.
   What I saw / thought: no cause and no fix. It says it "runs its check", but I saw no check.
   Why it lost me: I cannot answer "why is it missing".
7. [major] [hidden-state] "Time zone" box above the results
   Expected: the times I typed stay as typed, or I am told they changed.
   What I saw / thought: picking "London" turned "From 22 Dec 01:00" into "21 Dec 21:00" by itself. "India" made it 02:30.
   Why it lost me: if I type the time first and pick the zone second, I end up looking at different hours, possibly on a different day.
8. [major] [hidden-state] "Look back" button after changing only "Time zone" or "Servers"
   Expected: some visible sign that it ran.
   What I saw / thought: the zone and the server cards had already changed before I pressed it. Pressing it showed nothing new.
   Why it lost me: I could not tell whether it worked, or when I need to press it. Dates need it ("Press Look back to update what is below."), these two do not.
9. [major] [disconnected] Server cards "This PC" / "UK-WEB-01" and the second switch "All servers / This PC / UK-WEB-01" above the table
   Expected: choosing a card chooses whose readings I see.
   What I saw / thought: the card changes only the grid. The table keeps its own choice.
   Why it lost me: the grid showed one computer while the table showed both.
10. [major] [wrong-signal] Hour marks under "What was recorded" (thin lines, with a time on every fourth one only)
    Expected: buttons that look like buttons, each with its hour.
    What I saw / thought: they look like a ruler. After I clicked 03:00 it became an empty box with no time in it. "Pick an hour, Dubai" sits far to the right.
    Why it lost me: I could not tell where to click or which hour I had picked.
11. [major] [other] Hour marks at 390x844
    Expected: times above the marks, big enough to tap.
    What I saw / thought: a row of short dashes with no times at all, packed very close together.
    Why it lost me: on a phone I cannot choose yesterday afternoon except by blind tapping.
12. [major] [hidden-state] Clicking an hour while "Windows machine" is open, or on the narrow screen
    Expected: I see the readings, or I am taken to them.
    What I saw / thought: the table appears far below and the page does not move.
    Why it lost me: it looked as if nothing happened.
13. [major] [disconnected] Row "Windows events", status "Missed" (opened under "Windows machine")
    Expected: "Missed" means missed for the whole time, or says which hours.
    What I saw / thought: the row says "Missed" but several of its marks are solid green.
    Why it lost me: I do not know if the hour I care about is there without matching stripes to the hour line by eye.
14. [minor] [other] "Partly recorded: Windows events" at 1440x900
    Expected: the whole phrase.
    What I saw / thought: the end is cut off by the "Check this recorder" button.
    Why it lost me: the name of the missing part is the thing I need.
15. [minor] [disconnected] "Partly recorded: 2 parts" on "Web (IIS)"
    Expected: the two names.
    What I saw / thought: only a count. I had to open the row to find them.
    Why it lost me: an extra step to learn what is missing.
16. [minor] [other] Opening a second row such as "Web (IIS)" while "Windows machine" is open
    Expected: both stay open.
    What I saw / thought: the first one closed by itself.
    Why it lost me: I could not compare them.
17. [minor] [disconnected] Card icons beside "Some parts missing": a tick with a dash on "This PC", a warning triangle on "UK-WEB-01"
    Expected: the same words have the same icon.
    What I saw / thought: two different icons.
    Why it lost me: I thought one computer was worse than the other.
18. [major] [hidden-state] "Read the rest" (not read yet), with 17 Dec readings showing
    Expected: the missing hours are added and my place stays.
    What I saw / thought: the table jumped back to 15 Dec 23:00.
    Why it lost me: I could think I was still reading 17 Dec and copy the wrong day's numbers.
19. [minor] [no-next-step] "Read up to 20 Dec 14:00 / Later hours are not lost." (not read yet)
    Expected: why it stopped there.
    What I saw / thought: no reason.
    Why it lost me: it sounds like a fault.
20. [minor] [other] Day headings "13 14 15 16 17" and "15 17 19 21" (long ranges)
    Expected: a month with the numbers.
    What I saw / thought: bare numbers under "Pick a day, Dubai".
    Why it lost me: I could read them as hours.
21. [minor] [jargon] "UTC: 21 Dec 21:00 to 22 Dec 17:00. End not included." under the form
    Expected: plain words.
    What I saw / thought: a second set of times that differs from the ones I typed. The "?" says "The one clock every recording uses."
    Why it lost me: with "Dubai" also on screen, I had two clocks to juggle, and "End not included" meant nothing to me.
22. [minor] [jargon] "How to unlock" popup: 'Start Unravis with "Run as administrator"'
    Expected: where to click to do that.
    What I saw / thought: an instruction I do not know how to carry out.
    Why it lost me: I would have to ask someone.
23. [minor] [jargon] "This could also be the wrong address or port." and button "Change the whole connection" (not reachable)
    Expected: what is wrong and where.
    What I saw / thought: "also" refers to no first reason, and "port" and "whole connection" are unexplained.
    Why it lost me: I would not dare press it.
24. [minor] [no-next-step] "Another look back is running / One runs at a time." (too many reads)
    Expected: who started it, how long it takes, or how to stop it.
    What I saw / thought: only "Try again".
    Why it lost me: I would press it over and over.
25. [minor] [hidden-state] "Reading 2 servers, one at a time" (loading)
    Expected: progress.
    What I saw / thought: no change after several seconds.
    Why it lost me: I could not tell working from stuck.
26. [minor] [jargon] "-" in the "Web queue" column (17 Dec readings)
    Expected: a number or a word.
    What I saw / thought: a dash mixed with zeros.
    Why it lost me: I do not know if it means none, missed or broken.
27. [minor] [too-much-text] 31 rows each saying "Locked" (sql locked, "SQL Server" opened)
    Expected: said once.
    What I saw / thought: a long wall of the same word and stripes. It could be one "All locked" line, collapsed.
    Why it lost me: the one button, "How to unlock", is lost at the top of it.
28. [minor] [too-much-text] "Keep recordings longer" repeated on the top strip and on each deleted row (older than kept)
    Expected: one button.
    What I saw / thought: the same button five times.
    Why it lost me: I wondered whether each one did something different.

## Balance
too wordy in some states; the three worst places: the opened "SQL Server" list in "sql locked"; the five "Keep recordings longer" buttons in "older than kept"; the single-line strip in "not reachable" (status, sentence, three buttons and a hint).

## Words I could not explain
IIS / Web (IIS): grid row
SQL Server, Redis, MongoDB: grid rows and table switch
Web queue: table heading
Disk delay (ms): table
Waiting clients, Readers waiting, Writers waiting: Redis and MongoDB tables
UTC: line under the form
End not included: same line
Recorder: "Check this recorder"
Process list, Watched programs, Crash dump list, Log copies, Log and config paths, Extra Windows counters: opened "Windows machine"
ASP.NET / .NET programs, IIS log catalogue, Web workers, Web request queues: opened "Web (IIS)"
Deadlocks, Latches, Memory grants, Waits, Blocking: opened "SQL Server"
Blackbox: header
port: "not reachable"
web this PC: "blackbox list"

## Outside knowledge used
I took "Blackbox" to mean a recorder like the one on an aircraft, "server" to mean another computer, "IIS" to be something that serves web pages, and "UTC" to be a world reference clock. The screen does not explain the first three.
