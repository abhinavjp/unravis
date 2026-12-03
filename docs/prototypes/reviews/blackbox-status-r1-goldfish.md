Cost: about 123,000 tokens, about 10 min (fresh Sonnet, medium)

GOLDFISH REVIEW, round 1
Reviewer: claude-sonnet-5-5, effort: medium

## Tasks
1. Partly: The pop-up headline says "Recording. 1 thing needs you." and the Recorder card shows green "Recording" and "Saved 3 Dec, 16:14". But I have no "now" to compare 16:14 against, so I cannot tell if it is fresh. The same headline starts with "Recording." while SQL Server shows "Stopped". The Gaps card ("682 gaps, Longest 21.6 hours") has no status word or icon, so I cannot tell if it is fine. In the "Everything works" state the headline is "Recording. Everything works.", which is clear. In "Many problems" the headline is still "Recording." although Disk space says "Running low" at "8% (41 GB)" free. The same page says "Recording stops when the drive has less than 10% free", so it should already have stopped.
2. Partly: In the default state "SQL Server  Stopped" has a green "Start it" button. I expected one press to start it. It opens a sign-in choice ("The recorder's Windows login" / "A saved SQL login"). I then had to press "Start SQL recording", which only printed "In the real app this starts the SQL part and the card turns to Recording." and the card stayed Stopped. In "Many problems" I could not fix anything. SQL "Needs a right" has the button "Fix the right", but the screen it opens has only "Check connection", which says "Failed. The login is not allowed to read server health data." Nothing says what to press or who to ask. Redis "Refused" and MongoDB "No answer" have "Fix it", which opens "Change the saved sign-in". That does nothing here except print "Opens the existing Redis sign-in box on top of this pop-up." Disk "See what to do" opens a facts page with no instruction. On "Another server" the only action is "Copy one note for the server admin", and I could not see the note.
3. Partly: The first screen says "Last reading 3 Dec, 16:14. 100 MB of 2 GB used." Opening the pop-up, the "Disk space" card shows "63% free / 349.6 GB on D:". That is the whole drive, not the recordings. The answer is on the "Files" card detail. It shows "Size 100 MB of 2 GB allowed", "First reading 26 Nov 2026, 12:00" and "Kept for 7 days". So "how far back" is only in "First reading" and "Kept for", two clicks deep. The card on the list shows "149 files / 100 MB, 25,759 readings", with no mention of how far back.

## Story test
| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| Landing: "Blackbox" list, row "web  this PC  1 to fix" | P ("web" is never explained; "Blackbox" appears twice) | "Last reading 3 Dec, 16:14. 100 MB of 2 GB used." No verdict | "1 to fix" chip does not say what | none | N: "1 to fix" implies no | "Open status" (clear, only button; the row itself is not clickable) |
| Pop-up list, default ("Recording. 1 thing needs you.") | Y ("web", "This PC") | "Recording" plus "1 thing needs you" | "SQL Server Stopped" card at top | none | P: the Gaps card is unmarked and the headline starts with "Recording." | "Start it", but it does not start anything |
| "Start it" screen (SQL Server) | Y | nothing yet | SQL part is "switched off" | N: three buttons ("Start SQL recording", "Check connection", "Save sign-in") with no order | N: "Check connection" says "Failed ... Start it first." while I am on the Start screen | P: "Start SQL recording", but the prototype does nothing and the old "Failed" text stays |
| Recorder detail | Y | "State Recording, Saves a reading every 15 seconds" | n/a | n/a | P | "Take a snapshot" / "Stop recorder"; after "Yes, stop" the screen says "Stopped (simulated)" but State still reads "Recording" |
| Disk space / Gaps / Time zone / Files details | Y | facts only | Gaps: no verdict | n/a | P | "Back" or "Change the time zone" / "Open the folder", which only print "Opens ..." |
| "Redis" / "MongoDB" detail ("Not set up") | Y | "Nothing is broken. Set it up only if you use Redis." | none | n/a | Y | "Set up Redis"; I cannot judge whether I use Redis |
| Many problems list ("Recording. 4 things need you.") | Y | 4 problems | SQL "Needs a right", Redis "Refused", MongoDB "No answer", Disk "Running low" | none | N | four buttons; three are labelled "Fix it" / "Fix the right" |
| "Fix the right" / Redis "Fix it" / MongoDB "Fix it" | Y | "Check connection" gives a failure | Redis: card says "said no to the saved password", check says "Nothing answered at that address and port" (contradiction) | none | N | none that fixes |
| Another server list | P ("Another server" chip, but the Recorder detail still shows "Computer DESKTOP-QQDVSD1" and drive D:) | same cards | same | none | same | "Details" / "Copy one note for the server admin" |
| Another server, "Details" | Y | "only the server admin can change it" | n/a | n/a | n/a | "Copy a note for the server admin"; nothing visible confirms what was copied |

## Scan test
Takeaway in one sentence: Something called web is recording, one thing (SQL Server, stopped) needs me, and a green "Start it" button sits under it.
Scan or read: scan (the pop-up); the page behind the pop-up and the yellow prototype bar read.
Visual or wall of text: The pop-up is mostly visual: warning triangle, big card values, green/amber status. The heaviest text blocks are the yellow bar "Path: Blackbox side panel, then Open status on the row. "Real" is read from this PC on 3 Dec ..." (about 60 words), and the help paragraphs inside the "?" popovers and detail pages.
Rough words on first screen: about 120 at 1440x900 with the yellow bar expanded (about 25 for the landing row alone; about 85 once the pop-up is open).

## Findings
1. [blocker] [no-next-step] "Fix the right" (SQL Server, "Many problems")
   Expected: a button or instruction that gives the login the right.
   What I saw / thought: it opens "HOW THE RECORDER SIGNS IN" with only "Check connection", which fails with "The login is not allowed to read server health data."
   Why it lost me: nothing says what a "right" is, what to change, or who does it.
2. [blocker] [no-next-step] "See what to do" (Disk space, "Many problems")
   Expected: steps.
   What I saw / thought: a page of facts (Drive D:, Free 8% (41 GB), Stops writing below 10% free) and "Back". No action.
   Why it lost me: the label promises steps and none exist. 8% is below the 10% limit, so recording may already have stopped, yet the headline says "Recording."
3. [major] [wrong-signal] "Start it" (SQL Server card)
   Expected: the SQL part starts.
   What I saw / thought: it opens a sign-in form with three buttons. Pressing "Start SQL recording" printed "In the real app this starts the SQL part..." and the card stayed Stopped.
   Why it lost me: the label overpromises, and a note about the real app is shown as the result.
4. [major] [disconnected] Check results on the "Start it", Redis and MongoDB screens
   Expected: results that match the card.
   What I saw / thought: Redis card says "Redis said no to the saved password", but Check connection says "Failed. Nothing answered at that address and port." On the Start screen, "Check connection" says "Failed ... Start it first." although I am already on the Start screen. The "Failed ..." line stays after I press "Start SQL recording".
   Why it lost me: two answers for one thing, and a circular instruction.
5. [major] [wrong-signal] Headline "Recording. 1 thing needs you." / "Recording. 4 things need you."
   Expected: the headline to describe the recorder as a whole.
   What I saw / thought: it begins with "Recording." even when SQL is stopped or the disk is below the stop limit.
   Why it lost me: the first word says fine, the rest says not fine.
6. [major] [hidden-state] "Stop recorder" then "Yes, stop"; "Take a snapshot"
   Expected: State changes or I learn where the snapshot went.
   What I saw / thought: "Stopped (simulated)" appears, but State still reads "Recording" and the list card still says "Recording". "Snapshot saved (simulated)" says nothing about where it was saved or what it contains.
   Why it lost me: I could not tell if the recorder stopped, and I never saw what a stopped recorder looks like or how to start it again.
7. [major] [disconnected] MongoDB "Fix it" leads to "Change the saved sign-in"
   Expected: a way to change the address or port.
   What I saw / thought: the problem is "Nothing answered at that address and port", but the only change offered is the sign-in. The address and port are never shown.
   Why it lost me: the fix does not match the problem.
8. [major] [dead-end] "Change the saved sign-in", "Set up Redis", "Change the time zone", "Open the folder"
   Expected: something opens.
   What I saw / thought: only a line of text appears ("Opens the existing Redis sign-in box on top of this pop-up.", "Opens the time zone picker.", "Opens D:\UnravisBlackbox in File Explorer.").
   Why it lost me: I cannot tell whether I should wait for a window or whether it broke.
9. [major] [disconnected] "Disk space 63% free / 349.6 GB on D:" versus "100 MB of 2 GB used" (landing row) versus "Files 149 files / 100 MB, 25,759 readings"
   Expected: one place for "how much space the recordings use".
   What I saw / thought: three different figures. "349.6 GB on D:" does not say whether it is free or total. "Kept for 7 days" and "First reading 26 Nov 2026, 12:00" only appear inside the Disk space and Files details.
   Why it lost me: I had to open two cards to answer task 3.
10. [major] [wrong-signal] "Gaps" card: "682 gaps / Longest 21.6 hours"
    Expected: a status word or icon like the other cards.
    What I saw / thought: no status. The help says a gap is for example "while the PC slept".
    Why it lost me: 21.6 hours with nothing recorded looks serious, yet it sits in "THE REST" as if fine.
11. [major] [no-next-step] "Copy one note for the server admin" / "Copy a note for the server admin" (Another server)
    Expected: to see or confirm the note.
    What I saw / thought: it only says "A short note was copied. Send it to the server admin to run once." I never saw the note, so "run once" is unexplained.
    Why it lost me: I cannot check what I would be sending, and the two button labels differ ("one note" versus "a note").
12. [minor] [disconnected] "Another server" state, Recorder detail shows "Computer DESKTOP-QQDVSD1", "D:" and the same figures as This PC
    Expected: a different computer.
    What I saw / thought: the same computer and drive.
    Why it lost me: I cannot tell which machine I am looking at.
13. [minor] [jargon] "Needs a right", "Refused", "No answer", "Nothing found here", "health numbers"
    Expected: plain words.
    What I saw / thought: "Needs a right" and "Fix the right" use "right" as permission. "Nothing found here" under "Not set up" is unclear. "reads its health numbers, never your data" is not explained.
    Why it lost me: I would guess at each.
14. [minor] [too-much-text] "Not set up" repeats three times per Redis/MongoDB card (big value, status chip, "Nothing found here")
    Expected: one word or icon.
    What I saw / thought: the same message three times.
    Why it lost me: it adds weight, not meaning. The big "Every 15 s" on the Recorder card is the least important fact and gets the biggest font.
15. [minor] [too-much-text] Yellow prototype bar, "Path: Blackbox side panel, then Open status on the row. "Real" is read from this PC on 3 Dec ..."
    Expected: a short label.
    What I saw / thought: a wall of text above the real screen, taking about 210px at 1440x900. It also overlays the pop-up when scrolling. The control labels ("Real, read from this PC", "Everything works", "Many problems") are not explained.
    Why it lost me: I do not know which words belong to the product and which to the prototype.
16. [minor] [wrong-signal] Detail cards on the pop-up list (Recorder, Redis, Gaps, ...)
    Expected: some sign they open.
    What I saw / thought: no chevron or hover cue. They look like static tiles, but all open a detail page. The landing row ("web", "this PC", "1 to fix") looks clickable but is not.
    Why it lost me: I only found them by clicking everything.
17. [minor] [hidden-state] "?" circles
    Expected: some sign they open.
    What I saw / thought: the explanation appears inline with no sign it opened. A second press hides it.
    Why it lost me: easy to miss the change, especially on the list where it pushes the "Start it" button down.
18. [minor] [other] Pop-up "Close" and "×"
    Expected: both close it, and clicking the dimmed area too.
    What I saw / thought: Escape closes it, "×" closes it, but clicking the dimmed backdrop does nothing. At 900px height "Close" is cut off at the bottom and needs a scroll.
    Why it lost me: small friction.
19. [minor] [outside-knowledge] "Time zone: UTC+4 / Arabian Standard Time", "Files are saved in UTC"
    Expected: a plain "times shown for you".
    What I saw / thought: UTC and "universal time" are never explained. Also, "3 Dec, 16:14" has no year or zone on the list.
    Why it lost me: I cannot tell what time the "last reading" is in.
20. [minor] [other] "Check connection" shows "Failed. Type the server name first." for "A saved SQL login"
    Expected: the fields to be marked or the button disabled.
    What I saw / thought: nothing is marked and three buttons ("Start SQL recording", "Check connection", "Save sign-in") are all active with no order.
    Why it lost me: I do not know whether I must save before I can start.

## Balance
too wordy for the prototype bar, the "?" helps and detail pages; the pop-up list itself is about right. Three worst places: the yellow "Path: ..." paragraph (could be a short label plus a "?"); the "Not set up / Not set up / Nothing found here" triple on Redis and MongoDB cards (could be one grey word); the explanatory sentences on the detail pages ("The recorder saves one file per hour and deletes files older than the keep time itself.", "A gap is a stretch where nothing was written, for example while the PC slept. A case never counts missing minutes as zero.").

## Words I could not explain
Blackbox: page heading and chip on the landing screen
web: row name, landing and pop-up title
Recorder: card title (I guessed it is the program that saves readings; "small program" in the "?" helped)
Readings: "25,759 readings", Files detail
Gaps: card title (only the "?" explains it)
Case: "A case never counts missing minutes as zero." in the Gaps "?"
Needs a right / Fix the right: SQL Server card in "Many problems"
Refused, No answer: Redis and MongoDB cards in "Many problems"
Nothing found here: Redis and MongoDB cards when "Not set up"
Health numbers: SQL Server "?" help
Stopped writing / "Stops writing below 10% free": Disk space detail
Kept for 7 days: Disk space and Files details (files older than 7 days are deleted, per the Files "?")
UTC / universal time: Time zone detail
Program version 0.1.0-rc.79: Recorder detail
Also watching: "Tailscale (service)" on the Recorder detail
Snapshot: "Take a snapshot" on the Recorder detail
Check connection: three screens
Save sign-in: SQL login form
Server: "sql01 or sql01\SQLEXPRESS" placeholder, SQL login form
Real, read from this PC: yellow prototype bar

## Outside knowledge used
That SQL Server, Redis and MongoDB are databases (the "?" help said it only for SQL, Redis and MongoDB in the detail help). That "Not set up" for Redis/MongoDB is acceptable even though they appear next to a red/amber problem. That "Windows login" versus "SQL login" are two ways to sign in and that the default (Windows login) is probably right for a local PC. That "port" and "address" refer to where a database listens. That "UTC" is the standard time zone files use. That "Computer DESKTOP-QQDVSD1" is the machine name.
