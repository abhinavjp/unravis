Cost: 160449 tokens, 15.7 min

GOLDFISH REVIEW, round 2
Reviewer: claude-sonnet-5-5, effort: medium

## Tasks
1. Partly: I clicked "For this PC, with SQL". It dropped me into a 9-step wizard at step 4 "SQL Server figures", with a line "Prototype: the earlier steps (Name, Where, Record) were filled in for you". At step 4 the heading says "All 13 figures are recorded. There is nothing to choose here." Right below it sits a "Starting point" choice (Standard / Everything / Deep). I never learned what that choice changes. The Review card says "No SQL login" and "Waits, running requests and blocking are added later, on the Blackbox page, with a login you choose." So "records its SQL database" only partly happened: only 13 Windows counters are recorded. The wizard never says where "later" is. At the end the button "Place on this PC" gave "Blackbox placed. web-pc is placed and recording. The first sample arrives in about 15 seconds." with "Status: Ready soon". That message does not mention SQL at all. I could not tell it worked, because the list behind the dialog still shows only "BG-SRV-UK-01" and "web", and the SQL mark stayed "○".
2. No: "Add Redis to a server" opens the status pop-up of BG-SRV-UK-01. Redis shows "– Not set up", "Fix: Ask the admin of that server to set it up. Unravis cannot do this for another server yet.", and a button "How to set it up". Pressing the button shows a note below it: "Planned, not built: ... Nothing happens in this prototype." The "Steps for the server" section is collapsed and expanding it showed me nothing different. Another line says "so they offer Set it up", but no "Set it up" button exists. The only path I found is the pack wizard for a new recorder, and that is a new recorder, not Redis for an existing one.
3. Partly: for the recorder on this PC (found only via the prototype switch "Pop-up, this PC"), the SQL card has a "Change" button. It shows a note somewhere on the page, not beside the button: "...there is no SQL password to change. If SQL refuses it, run the grant script as an administrator. Nothing happens in this prototype." Failed SQL says "Access not granted ... A server admin has to grant it" with "Copy the fix for the server admin" (note: "Nothing happens in this prototype"). I never found a place to type a new sign-in. For the other server, I landed on a pop-up with only "Copy the fix". Redis has "Enter the password again", which does open a field. MongoDB has "Change the saved sign-in", which does nothing.
4. Partly: "Start a case with a database" opens "Create a new case", already at step 2 "Sources", showing the Blackbox recorder form. I had to click "Back to the list" and then the SQL Server tile. The form has server, user and password. "Test and list databases" returned "Not connected. Cannot read properties of undefined (reading 'length')". "Add and keep details" still added it ("1 SQL Server 192.168.4.2:1655"). The Review step says "Named only. Nothing is read from it." Once the case was created, the case home says "No SQL Server is kept yet. Add one on the Sources step, then come back." and "0 of 20 SQL Server connections saved". So the case ends up knowing only a name. Created without any source, it said "Create empty case" and then looked the same.

## Story test
| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| First screen "Blackbox: one flow map" | P: it says a map, and the buttons are "jobs" | N: nothing happened yet | none | no | N: nothing says anything yet | P: nine buttons, no hint which to pick; the green one "For this PC, with SQL" |
| Wizard step 4 "SQL Server figures" (this PC) | Y: "New Blackbox · step 4 of 9" | P: "All 13 figures are recorded. There is nothing to choose here." | none | Y: the 9-step bar. But the circles did not take me back when I clicked "Where" | P: unclear whether the Starting point matters | Y: "Next" |
| Wizard step 4 after "Check connection" | Y | Y: "Passed ... Works. SQL Server answered... Version 16.0.4135.4." | none | N | Y: ✓ Passed, but "Nothing is saved" in the same dialog makes me doubt it | P: "Next" |
| Step 8 "Where should recordings be saved?" (this PC) | Y | N: "No drives were found to pick from" yet "D: is not in the drive list" | P: the red text, not tied to any field I can fix | N | N: it warns but lets me press Next | P: type a path |
| Step 9 "Check it, then finish" | Y | N: nothing yet; "Nothing has been saved or installed yet" | none | P: cards with "Change" | P: the name is "web-pc" and the folder is D:\UnravisBlackbox though D: was just warned about | Y: "Place on this PC" |
| "Blackbox placed" | P | Y: "web-pc is placed and recording" | none | N | P: "Ready soon", "Read key Not saved on this PC" | P: "Done"; the new box is not in the list when I close it |
| Pack wizard end "Pack built" | Y | Y: "Your pack is ready: unravis-blackbox-uk-test.zip" | none | Y: copy, unzip, run install | P | P: "Come back and add the Blackbox by its address and read key" (no button) |
| Pop-up BG-SRV-UK-01, nothing failed ("Add Redis...") | P | P: "Ready. Nothing to do. It is recording." | Redis/MongoDB "– Not set up" | N | P: "Ready" while two databases are not set up | N: the "How to set it up" button gives a "Planned, not built" note |
| Pop-up, all databases refused ("Edit the SQL sign-in") | P | N: header says "Ready ... Nothing to do. It is recording." while all three cards say "✕ Failed" | the three cards, far down the page | P | N: the contradiction | P: "Copy the fix..." (prototype: does nothing) |
| Pop-up "this PC" refused | Y | same as above | the SQL card | P | N | P: "Fix sign-in" on Redis opens a 4-step connect wizard |
| New case, step 2 "Sources" | Y | N | none | Y: Name, Sources, Review | P | P: "Pick a kind above" but the tiles are not shown until I click "Back to the list" |
| Case home after "Create case" | P: "YOUR CASE · BBFLOWCA" | P: no confirmation message; the "Add files" dialog is already open on top | SQL source dropped | N | N | P: "Add files" dialog in the way |
| "Rule table" and "Flow map" pages | P | n/a | none | n/a | n/a | N: no way back except the top "Start" tab |

## Scan test
Takeaway in one sentence: a page of nine buttons about a "flow map", with a yellow "PROTOTYPE controls" bar, and no clue which button is the real thing.
Scan or read: scan on the first screen (few items); the screens after it have to be read.
Visual or wall of text: the first screen is sparse, but the wizard pages and pop-ups are walls of text. Heaviest block: the BG-SRV-UK-01 status pop-up (the "Why you see this" box plus three database cards plus "Reached by", "What it records", "Use in a case", the timing-window pickers and "Diagnostics"). The Redis step in the wizard is next: its text stack is about 10 blocks.
Rough words on first screen: 70

## Findings
1. [blocker] [wrong-signal] Status pop-up header "Ready ... Nothing to do. It is recording." (state "Edit the SQL sign-in")
   Expected: something wrong with all three databases to be said first.
   What I saw / thought: the big green-ish "Ready / Nothing to do" sits above three red "✕ Failed" cards, and the row on the list says "Running".
   Why it lost me: I would believe the box is fine and stop.
2. [blocker] [dead-end] "Edit the SQL sign-in", SQL card (other server)
   Expected: a field to change the SQL sign-in.
   What I saw / thought: only "Copy the fix for the server admin", and the note "Nothing happens in this prototype".
   Why it lost me: I found no place to change anything, and I could not tell whether the button was ever meant to work.
3. [blocker] [dead-end] "Add Redis to a server": "How to set it up"
   Expected: steps to add Redis.
   What I saw / thought: "Planned, not built ... Nothing happens in this prototype." The line above also promises a "Set it up" button that does not exist.
   Why it lost me: I cannot do the task, and the "Fix:" line sends me to an admin without any text for them.
4. [major] [hidden-state] Every "Change", "Copy the fix" and "How to set it up" button
   Expected: an action, or a message beside the button.
   What I saw / thought: the explanation ("In the real app: ... Nothing happens in this prototype") appears under the whole card, off-screen, so I thought the click did nothing.
   Why it lost me: I could not tell whether anything happened.
5. [major] [wrong-signal] Case step 2, "Test and list databases" then "Add and keep details"
   Expected: a clear failure and no add.
   What I saw / thought: "Not connected. Cannot read properties of undefined (reading 'length')" (a programming error as the message); the source was added anyway, "Named only. Nothing is read from it."
   Why it lost me: I thought my database was connected; the case later says "No SQL Server is kept yet."
6. [major] [disconnected] Step 4 text "All 13 figures are recorded. There is nothing to choose here." vs the "Starting point" radio list below it (Standard / Everything / Deep)
   Expected: one or the other.
   What I saw / thought: I cannot tell what choosing "Deep" changes; "Query text is part of the Deep choice only", "once it is turned on", but no on switch exists.
   Why it lost me: the task "record its SQL database" is half-done, and "added later on the Blackbox page, with a login you choose" never says where.
7. [major] [disconnected] "Blackbox placed" dialog and the list behind it
   Expected: SQL named, and the new box in the list.
   What I saw / thought: the message never says SQL; the list still shows "web" and "BG-SRV-UK-01" and "○ SQL Server" (not checked); "Status: Ready soon".
   Why it lost me: I cannot tell how I would know it worked.
8. [major] [disconnected] Other-server Redis step: "Only this PC's own Redis is read." and "This PC tries the address and password now." vs "If Redis wants a password, it is typed on that server and never goes into the pack."
   Expected: one rule.
   What I saw / thought: three sentences that fight each other; the SQL step for the other server says "Recorded on its own if SQL Server runs on the server" and the Check box pre-fills "WEB-PC" (this PC).
   Why it lost me: I do not know what the check tests or which machine it is about.
9. [major] [disconnected] Step 8 Folder (this PC): "No drives were found to pick from" and "D: is not in the drive list" while the box holds D:\UnravisBlackbox
   Expected: a clear block or a clear ok.
   What I saw / thought: a warning, then a Review page that uses the same D: folder.
   Why it lost me: I do not know whether my choice will fail on install.
10. [major] [wrong-signal] Wizard step circles ("Name", "Where", "Record"...)
   Expected: clicking a ticked step goes back.
   What I saw / thought: clicking "Where" did nothing; only "Back" and "Change" work.
   Why it lost me: looks clickable, is not.
11. [major] [too-much-text] Status pop-up ("Why you see this", "What is not built yet", "See the rule table", "Words used here", "Reached by", "Use in a case", Step 9 time pickers, "Diagnostics")
   Expected: a short state and a next step.
   What I saw / thought: about 400 words and sixty time dropdown options in the text; the one thing I came for was far below.
   Why it lost me: could be a status icon plus one line, with the rest collapsed.
12. [major] [outside-knowledge] "What is not built yet", "See the rule table", "Planned, not built", "(a gap)", "Real or planned", "P1..P8" (pages "Flow map", "Rule table")
   Expected: product words.
   What I saw / thought: these are the maker's internal notes inside the screen I am meant to use.
   Why it lost me: I cannot tell prototype notes from the product.
13. [minor] [other] First screen: nine buttons and "Add one that exists", "Use one in an open case"
   Expected: a hint on which to start; "Add one that exists" is "Add a Blackbox" in the real panel, which is a different name; "Use one in an open case" opens a pop-up with a disabled-looking "Use in this case" and no case.
   What I saw / thought: I cannot match the map's names to the screens; the sentence "Each one opens the real screen with pretend data" is the only help.
   Why it lost me: the rest is "jobs", and I do not know the jobs.
14. [minor] [no-next-step] "Pack built": "Come back and add the Blackbox by its address and read key."
   Expected: a button "Add it now".
   What I saw / thought: only "Download again" and "Done".
   Why it lost me: the next action is in prose.
15. [minor] [jargon] Wizard step 4 "NT SERVICE\UnravisBlackboxSql", "Query Store", "Memory grants pending", "Free list stalls", "Page life expectancy", "Forwarded records", "IIS log catalogue", "NEW" badge
   Expected: plain words.
   What I saw / thought: "NEW" next to "Check connection" is unexplained.
   Why it lost me: I can only skip them.
16. [minor] [other] "Skip to review with recommended settings" and "Nothing is saved or installed until the last step"
   Expected: one safe route.
   What I saw / thought: the skip link is small, underlined, next to Next; unclear whether it skips the Redis and SQL checks.
   Why it lost me: I do not know what "recommended" includes.
17. [minor] [hidden-state] Case creation: "Create case" then the case home
   Expected: "Case created".
   What I saw / thought: there is no confirmation, an "Add files" dialog is already open, and "Started 30 Nov 2026" while the pop-up check time says 2 Dec 2026; the case name is also shown as "BBFLOWCA".
   Why it lost me: I do not know if it was saved or what "BBFLOWCA" is.
18. [minor] [wrong-signal] Case step 2: "Pick a kind above." when the tiles are hidden; the "Blackbox recorder" form opens first even though I asked for a database
   Expected: a database form.
   What I saw / thought: I had to find "Back to the list".
   Why it lost me: the wrong source type was waiting for me.
19. [minor] [other] Two different sign-ins for SQL: the recorder uses "its own Windows login ... no password", the case form asks "User name / Password / Remember password" or Windows Authentication
   Expected: a line saying these are separate.
   What I saw / thought: I could not tell which one "the SQL sign-in" in the task means.
   Why it lost me: I would edit the wrong one.
20. [minor] [too-much-text] Wizard step 5 Redis: the "Words used here", "Why you see this", "Included" and password paragraphs all appear at once; "set-redis-password command in an administrator window" is long.
   Expected: a short "?".
   What I saw / thought: the same sentence "Nothing is saved. Nothing is checked on its own. Read-only." repeats on several lines and cards.
   Why it lost me: I stop reading it.

## Balance
too wordy. Three worst places: (1) the BG-SRV-UK-01 status pop-up; (2) wizard step 4/5 (SQL and Redis text stacks with repeated "Read-only. Nothing is saved." lines); (3) the "Why you see this" grey boxes plus "What is not built yet", which are about the product's builder, not the user.

## Words I could not explain
Starting point (Standard / Everything / Deep): wizard step 4 and Redis step 5
NEW (badge): next to "Check connection"
Pack: "A pack for another server", "Build the pack"
Read key: "Read key Not saved on this PC", "Type a new read key"
Host steps / Step 9: "Host steps can use it from now on", "Step 9: Host and network"
Perfmon-style charts: "Open charts"
Snapshot now / Apply settings: this-PC pop-up buttons
Collect SQL data: bottom of this-PC pop-up
"the recorder says it works" vs "Not checked yet": SQL card
Sites and programs, app pool, IIS log catalogue: step 6 and review
Case key / BBFLOWCA: case home

## Outside knowledge used
Knew what SQL Server, Redis and Mongo are, that "Server, port" means a numbered address, what a zip/"unzip" and "run install as an administrator" mean, and what a Windows login and UAC are. Nothing on screen says which of the three databases a "this PC" box would need, or what "port 1433/6379/27017/1655/7788" is for.
