Cost: not reported by the harness (fresh Sonnet, medium)

GOLDFISH REVIEW, round 2
Reviewer: claude-sonnet-5-5, effort: medium

## Tasks
1. Partly: The card on the first screen says "web", "this PC", "1 to fix", "Last reading 2 min ago (3 Dec, 16:14). 100 MB of 2 GB used." Nothing on the card says the recorder is working; "1 to fix" suggests something is wrong. In the panel (Open status) the Recorder tile says "Every 15 s", "Recording", "Last reading 2 min ago". Clicking the tile gives State "Recording" and "Last reading 3 Dec, 16:14 (2 min ago)". I only guess that "2 min ago" is fresh enough, because "Every 15 s" is shown next to it and 2 minutes is 8 missed readings. The top banner says "1 thing needs you" (amber), which reads like a problem with the recorder. The recorder is judged "working" only by the small green "Recording" word, which contradicts the amber warning and "682 gaps / Long gap".
2. Partly: Open status, then Set up SQL (under "SQL Server / Stopped"). I chose "A saved SQL login", filled Server, Login name and Password, pressed Check connection ("Passed. Connected and read the server version only. Nothing was changed."), then Start SQL recording. Result: green "Started. SQL recording is on. Now: saved SQL login." and the header changed to "Recording". The Back button then showed an SQL Server tile reading "On / Recording / Now: saved SQL login". Problems: nothing told me which radio is selected by default (the Windows login is preselected, and Check connection with it says "Passed" without naming what it tested). The Start button silently turned into "Save sign-in". A wrong password ("wrongpw") still showed "Passed" and "Started", so I could not tell whether the check does anything. The card behind the panel still said "1 to fix" after success, even after Close.
3. Partly: Yellow bar, Another server, then Open status. I can see everything (all tiles open and show details). I can't change anything. Evidence: "This Blackbox is on another server. Unravis only reads it, so only the server admin can change it." (shown inside Recorder, Redis, SQL Details), Time zone tile "Read-only: only the admin changes it", and "Only the server admin can change the time zone here." Buttons like Stop recorder, Set up and Take a snapshot are gone. I can use "Copy a note for the server admin". Nothing near the top says "read-only" or "view only" before I open a tile. The pill still just says "another server". The details show "Computer DESKTOP-QQDVSD1" and "Folder D:\UnravisBlackbox", the same as This PC, so I cannot tell it is a different machine. Disk space and Files on Another server still show "D:" paths I cannot reach from here.

## Story test
| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| First screen (Real, This PC) 1440 | "Unravis > Blackbox", a card named "web", "this PC" | Only a "1 to fix" amber chip and "Last reading 2 min ago" | Not shown; need to guess it is inside Open status | None shown | No: "1 to fix" implies not fine, but the recorder status is not stated | "Open status" (clear) |
| Panel, Real, main | Side panel "web / This PC" | "1 thing needs you. Start with SQL Server." | SQL Server card in NEEDS YOU | Set up SQL (one button) | Partly: banner says not, small green items say yes. "682 gaps / Long gap" in amber is not in NEEDS YOU, so is it a problem? | Set up SQL (clear) |
| Set up SQL screen | SQL Server / Stopped | "Now: switched off" | The sign-in choice | Pick radio, fill, Check, Start (nothing says order, nothing says Check is optional) | Unknown: the default Windows login is preselected; "Passed" appears without a test target | Start SQL recording |
| After Start (saved SQL login) | SQL Server / Recording | Green "Started..." | None | Button now "Save sign-in" | Partly: green, but the card behind still says "1 to fix" | Back (nothing says go back) |
| Panel after Back, post-start | Panel header with only "Last reading 2 min ago." | Title area is now blank except that line | None | None | Yes-ish, but no explicit "all fine" banner; "ALL AREAS" and a gap warning still sit there | Close |
| Recorder detail | Recorder / Recording | Rows of facts | None | Take a snapshot / Stop recorder | Yes | Take a snapshot (what it is is not explained) |
| Stop recorder confirm | Recorder | "Stop recording on this PC? Nothing is deleted." | Self-inflicted | Keep recording / Yes, stop | Not fine after Yes: "Stopped" | Start recording |
| After stop, Back, Close | Panel then the card | Banner "Recording is stopped / You stopped it. Open Recorder to start it." | Recorder | Open Recorder, Start recording | Card behind still says "1 to fix" and "Last reading 2 min ago", never "Stopped" | Unclear |
| Redis/MongoDB (Not set up) | Redis | "Redis is not set up. Nothing is broken. Set it up only if you use Redis." | None | Set up Redis: Port 6379 prefilled, Password empty | Yes | Set up Redis only if I use it (I cannot know) |
| Disk/Files/Gaps/Time zone tiles | Detail pages | Facts only | Gaps: 682 gaps over 7 days, "Long gap" amber but no action | Gaps has no button | Partly: Gaps shows a warning with no next step | Back |
| Another server, Real | Same panel, "another server" | Same cards; Set up SQL is replaced by "Details"; Time zone says "Read-only" | SQL Server | Details, then Copy a note for the server admin | Same as This PC | Copy a note (shown at the very bottom of the panel, below the note) |
| Everything works (both) | Panel | "Everything works / Last reading 2 min ago." | None | None | Yes; but the card says only "Recording", and Redis and MongoDB are "On / Recording" | Close |
| Many problems (both) | Panel | "Recording has stopped / The drive is nearly full. 4 things need you." | Disk space first, then Redis, MongoDB, SQL | See what to do / Change the sign-in / Change the address / Give the login access | No | Buttons differ per card; on Another server the Disk space button is "See what to do" but the rest are "Details" |

## Scan test
Takeaway in one sentence: A recorder called "web" on this PC has "1 to fix" and I can press Open status.
Scan or read: scan (the card is tiny); the panel needs reading.
Visual or wall of text: neither; visual and sparse on the first screen. Heaviest block: the line "Last reading 2 min ago (3 Dec, 16:14). 100 MB of 2 GB used." Inside the panel, the heaviest block is the Files tile ("100 MB of 2 GB, kept 7 days. First reading 26 Nov.") and the SQL setup option descriptions.
Rough words on first screen: 42 (about 25 excluding the yellow prototype bar)

## Findings
1. [major] [wrong-signal] Card on first screen after any change inside the panel (SQL started, recorder stopped)
   Expected: the card ("1 to fix" chip, "Last reading 2 min ago") updates after I start SQL or stop the recorder.
   What I saw / thought: After "Started. SQL recording is on." and after "Yes, stop" then Close, the card still says "1 to fix". Once the recorder is stopped, no "Stopped" shows.
   Why it lost me: I could not confirm that my fix worked from the outside screen, and after stopping the recorder it still looked fine-ish.
2. [major] [no-next-step] SQL setup, after pressing "Start SQL recording"
   Expected: a clear finish (go back, see the list is green).
   What I saw / thought: A green line "Started. SQL recording is on. Now: saved SQL login." The "Start SQL recording" button turns into "Save sign-in". The form stays open with the same fields.
   Why it lost me: I did not know if I was done or had to press Save sign-in. The Back button gives no hint.
3. [major] [hidden-state] SQL setup, default selection "The recorder's Windows login"
   Expected: to see the selected option when I open Set up SQL.
   What I saw / thought: Windows login is preselected, and Check connection says "Passed. Connected and read the server version only." without telling me which login and which server it tested. Start SQL recording with the default goes straight to "Started" without any form.
   Why it lost me: I could start recording with an option I never chose and not know it.
4. [major] [wrong-signal] SQL setup, Check connection with a fake password
   Expected: failure or at least a hint that I should not trust the check.
   What I saw / thought: "Passed" with the nonsense password "wrongpw" and server "sql01". (This may be the prototype, but a first-time user would believe it.)
   Why it lost me: Success proves nothing.
5. [major] [wrong-signal] Panel top banner, Real: "1 thing needs you / Start with SQL Server." next to "682 gaps / Long gap" (amber warning, no action) and green "Recording"
   Expected: one answer for "is it working".
   What I saw / thought: The banner says 1 thing needs me, Recorder says Recording, and Gaps shows an amber warning that is not in NEEDS YOU and has no button or explanation.
   Why it lost me: I cannot tell if 682 gaps or 21.6 hours with no readings is a problem. Task 1 became guesswork.
6. [major] [other] Another server panel, Recorder/Files/Disk details
   Expected: details that identify the other server.
   What I saw / thought: "Computer DESKTOP-QQDVSD1", "Folder D:\UnravisBlackbox", "D:" shown, identical to This PC. The only hint is the "another server" pill.
   Why it lost me: I cannot tell whose disk and folder these are.
7. [minor] [no-next-step] Another server panel, top area (no "read-only" label)
   Expected: a visible "view only" label near the title.
   What I saw / thought: I learn it only by opening a tile ("This Blackbox is on another server. Unravis only reads it...") or by seeing Time zone's "Read-only".
   Why it lost me: I only saw that buttons were missing, and thought it was broken until I read the footer sentence.
8. [minor] [dead-end] Another server, "Copy a note for the server admin" in the panel footer
   Expected: the note near the button.
   What I saw / thought: A note box appears under all the tiles and the "Copied" confirmation is at the bottom, away from where I pressed it; with the panel scrolled I might miss it.
   Why it lost me: I did not see the confirmation without scrolling.
9. [minor] [dead-end] Gaps tile (This PC and Another server)
   Expected: a next step for "Long gap".
   What I saw / thought: Facts only ("Gaps over 1 minute 682 / Longest 21.6 hours / Counted over last 7 days"), no meaning or action.
   Why it lost me: Amber warning with nothing to do.
10. [minor] [jargon] Disk space detail: "Open the folder" button, then "Open in File Explorer" / "Copy the path"
   Expected: "Open the folder" opens the folder.
   What I saw / thought: It opens another page with path, then a second button. Same on Files.
   Why it lost me: Two clicks and a misleading label.
11. [minor] [other] Many problems, Disk space "See what to do": "Free 8% (41 GB)"
   Expected: same drive numbers as the card.
   What I saw / thought: 8% free here while 63% in Real; the card still says "Last reading 2 min ago" and Files still reads "149 files 100 MB of 2 GB".
   Why it lost me: Mixed signals about whether the data is current.
12. [minor] [wrong-signal] Many problems, MongoDB "Change the address", after Save
   Expected: the header to change.
   What I saw / thought: "Saved. Press Check connection to test it." but the header still says "No answer".
   Why it lost me: I do not know if the problem is still there.
13. [minor] [other] Many problems vs Another server: Disk space button says "See what to do" while Redis, MongoDB and SQL say "Details"
   Expected: consistent buttons.
   What I saw / thought: The fix pages are different, and Details has no fix.
   Why it lost me: Inconsistent "what to do" labels.
14. [minor] [jargon] SQL fix screen: "GRANT VIEW SERVER STATE TO [blackbox_reader];"
   Expected: plain words.
   What I saw / thought: A raw command with "Copy the line" and "Send the line to the server admin".
   Why it lost me: I cannot tell what the line does or whether it is safe.
15. [minor] [hidden-state] Time zone change, "Saved. Times now show in India Standard Time." (This PC)
   Expected: all times to change on the cards.
   What I saw / thought: Only the detail page changed (I did not see the cards refresh).
   Why it lost me: Not sure what it changed.
16. [minor] [jargon] Redis/MongoDB empty-state: "Nothing found here"
   Expected: a plain reason.
   What I saw / thought: Found where? Tile says "Not set up" and the detail says "Set it up only if you use Redis."
   Why it lost me: I do not know whether I use Redis.
17. [minor] [other] Panel header after stop/start: the banner text "Open Recorder to start it. 1 thing needs you." is two messages in one line.
   Expected: one clear action.
   What I saw / thought: "Recording is stopped" comes first, while the card also shows "Start recording" on the Recorder detail only.
   Why it lost me: The two-message line competes.
18. [minor] [other] Redis "Set up Redis" form: Save with empty Password gives "Type the password."
   Expected: Redis with no password to be possible.
   What I saw / thought: Forced password.
   Why it lost me: Unclear if blank is allowed.
19. [minor] [wrong-signal] First screen, "Everything works" card: only a green "Recording"
   Expected: "Everything works".
   What I saw / thought: The card says "Recording" while the panel says "Everything works".
   Why it lost me: Different words for the same state.
20. [minor] [other] Yellow bar "?" and "Blackbox" pill / "web" name on the card
   Expected: pill and name to be clickable.
   What I saw / thought: Nothing changed when I clicked the "Blackbox" pill or "web" (pills look like buttons).
   Why it lost me: Looks clickable, does nothing.

## Balance
right (first screen slightly too sparse for task 1; the panel is okay).

## Words I could not explain
Blackbox: header/pill and card title (what it records)
web: card name (server name? app name?)
1 to fix: card chip
Reading / Last reading: every card (a reading of what)
Gaps / Long gap: Gaps tile
Health data / health numbers: SQL fix screen, "The login connects but may not read health data."
Not allowed to read health data: SQL Server state label
Refused: Redis state label
Saved SQL login / recorder's Windows login: the SQL sign-in choice (whose login is "the recorder's")
Also watching / Tailscale (service): Recorder detail
Take a snapshot: Recorder detail
Program version 0.1.0-rc.79: Recorder detail
UTC+4 / Files are saved in UTC: Time zone tile
GRANT VIEW SERVER STATE: SQL fix screen
Check connection: whether it changes anything

## Outside knowledge used
SQL user name and password: I knew what a "SQL login" is vs a Windows login, which the screen only says as "For another server, or a SQL user name."
That Redis and MongoDB are databases (only SQL Server has the sentence "SQL Server is a database", and only behind its "?").
That "2 min ago" with "Every 15 s" is normal-ish.
That a "login" is the user name plus password pair.
That D: is a drive and what a "port" is (Redis Port 6379).
That Windows login means the identity of the program on the PC.
That Back means to return to the list and that the panel's "?" circles are help (the SQL "?" showed a sentence only after clicking; tooltips did not appear on hover).
