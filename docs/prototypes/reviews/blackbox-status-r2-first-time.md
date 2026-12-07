Cost: not reported by the harness (fresh Sonnet, medium)

FIRST-TIME USER REVIEW, round 2
Reviewer: claude-sonnet-5-5, effort: medium

## Tasks
1. Partly: Page opens on the "web" card, no clicks. | Card says "this PC", amber "1 to fix", "Last reading 2 min ago (3 Dec, 16:14). 100 MB of 2 GB used." So I knew something was wrong in about 3 seconds, but not what, and nothing on the card says "recording is OK". Only after clicking "Open status" did the panel say "1 thing needs you / Start with SQL Server." and "Recorder / Every 15 s / Recording / Last reading 2 min ago". In "Everything works" the card shows only a green-ish "Recording" badge and the panel says "Everything works", which is clear. The "Recording" badge on the closed card in that state looks like it describes only the Recorder, not all areas. The closed card never says "OK" in words.
2. Yes (with a guess): "Open status" > "Set up SQL" > radio "A saved SQL login" (text "For another server, or a SQL user name.") > typed Server, Login name, Password > optional "Check connection" > "Start SQL recording". | Check gave "Passed. Connected and read the server version only. Nothing was changed." Start gave "Started. SQL recording is on. Now: saved SQL login." and the badge changed from "Stopped" to "Recording". After "Back", the list header read "Everything works" and the row "SQL Server / On / Recording / Now: saved SQL login". I had to guess the Server value ("localhost"). The placeholder only shows "sql01 or sql01\SQLEXPRESS". "Check connection" also said "Passed" for "nosuchserver/x/x", "sql01/sa/wrong" and "10.0.0.5/recorder/bad password", so I could not tell a real pass from a fake one. Only an empty field is rejected ("Type the login name."). After Start the button turns into "Save sign-in"; pressing it said "Saved. Now: saved SQL login." and I could not tell what it saved that Start had not. After "Close", the card behind still said "1 to fix" (stale).
3. Partly (2 of 4 fixed, 1 not fixable by me, 1 not fixable in the app): "Many problems" > "Open status". Header: "Recording has stopped / The drive is nearly full. 4 things need you."
 - Redis ("Refused", "Redis refused the saved password."): "Change the sign-in" > typed in Password > "Check connection" said "Failed. Redis refused the saved password." (it tested the old password, not the one I typed) > "Save" said "Saved. Press Check connection to test it." > "Check connection" said "Passed. Connected. Nothing was read or changed. The card now shows Recording." > "Back": Redis moved from NEEDS YOU to THE REST as "On / Recording / Port 6379"; header now "3 things need you". Fixed.
 - MongoDB ("No answer", "Nothing answered at that address and port."): "Change the address" > "Check connection" said "Failed..." > typed an Address and Port > "Save" > "Check connection" said "Passed ... The card now shows Recording." > "Back": "On / Recording / Port 27017", header "2 things need you". Fixed. It passed for a made-up host "mongo01".
 - SQL Server ("Not allowed to read health data"): "Give the login access" shows "GRANT VIEW SERVER STATE TO [blackbox_reader];" with "Ask the server admin to run this line once." > "Copy the line" said "Copied. Send the line to the server admin." > "Check connection" said "Failed. Still not allowed to read health data." Could not fix. I would need someone else to run SQL. It also says "may not" in the card, which is vague.
 - Disk space ("Below the limit", "Recording stopped: less than 10% free on D:."): "See what to do" lists "Free space on D: until more than 10% is free. / Or move the recordings to a bigger drive. / Or lower the size cap or the keep time. / Then open Recorder and press Start recording." Only controls are "Back" and "Open the folder". "Open the folder" > "Copy the path" ("Copied. D:\UnravisBlackbox") and "Open in File Explorer" ("Opened. D:\UnravisBlackbox is open in File Explorer."). I could not free space from the screen. I tried Recorder > "Start recording" and it said "Not started. D: has less than 10% free. Open Disk space to see what to do." I found no control for "size cap" or "keep time". "Take a snapshot" said "Snapshot saved to D:\UnravisBlackbox\snapshots\status-2026-12-03-1616.json" (not asked for, unclear why I would want it). Not fixed.
4. Yes for seeing, No for changing: "Another server" > "Open status". The pill says "Another server". The panel shows the same cards. SQL row has "Details" instead of "Set up SQL". Detail text: "This Blackbox is on another server. Unravis only reads it, so only the server admin can change it." Time zone says "Read-only: only the admin changes it". I can read Recorder, Files, Disk, Gaps. The only action is "Copy a note for the server admin", which showed "NOTE FOR THE SERVER ADMIN / Hello, Unravis Blackbox on the server "web" needs help with: - SQL Server: ... Thank you." and "Copied. Send the note below to the server admin." The note is plain, but the SQL line does not say which login or how to give the user name and password.
5. Yes: "Open status" > card "Files": "149 files / 100 MB of 2 GB, kept 7 days. First reading 26 Nov." Click it for "Files 149, Readings 25,759, First reading 26 Nov 2026, 12:00, Folder D:\UnravisBlackbox, Size 100 MB of 2 GB allowed, Kept for 7 days". Even the closed card says "100 MB of 2 GB used" (the 2 GB being a cap is not clear there). "How far back" needs two readings: "First reading 26 Nov" (actual) vs "kept 7 days" (setting), and these disagree slightly (26 Nov 12:00 to 3 Dec 16:16 is over 7 days).

## Scan test
Takeaway in one sentence: Something needs fixing on the "web" box (SQL Server), and recording otherwise looks on.
Rough words on first screen: about 25 (card only, excluding the yellow prototype bar); about 110 once "Open status" is pressed
Heaviest block of text: "Disk space" detail > "See what to do" (four sentences plus five label/value rows), and the multi-line "NOTE FOR THE SERVER ADMIN". The 4-problem panel in "Many problems" also forces scrolling (the SQL card's button is below the fold at 1280x900).

## Findings
1. [major] [wrong-signal] Closed "web" card badge "1 to fix" after fixing SQL, and Redis/MongoDB "Recording" in Many problems
   Expected: Badge on the card updates when the panel says "Everything works", and in Many problems a fixed Redis would not read "Recording" while the Recorder says "Stopped".
   What I saw / thought: After SQL started and I pressed "Back" the panel said "Everything works", but after "Close" the card still said "1 to fix" and "Last reading 2 min ago (3 Dec, 16:14)". In Many problems, after fixing Redis/MongoDB their rows show "On / Recording" while the Recorder row says "Not recording / Stopped / Drive nearly full".
   Why it lost me: I could not tell which was true.
2. [major] [wrong-signal] "Everything works" heading with Gaps row "682 gaps / Long gap" (amber) in This PC > Real after fixing SQL
   Expected: Either the gap warning is a problem counted in "needs you", or it is explained as harmless.
   What I saw / thought: A warning-coloured "Long gap, Longest 21.6 hours with no readings" sits under "Everything works" and was never in "1 thing needs you". In "Everything works" data the same card says "2 gaps / Longest 3 minutes".
   Why it lost me: 21.6 hours of no recording is exactly what I check the recorder for. The screen calls it fine, and the "Gaps" detail page (Gaps over 1 minute 682, Longest 21.6 hours, Counted over last 7 days) gives no dates, no cause, and no next step.
3. [major] [no-next-step] Disk space > "See what to do" (Many problems)
   Expected: Buttons to change the size cap/keep time or move the folder.
   What I saw / thought: The text says "Or lower the size cap or the keep time." but the page only has "Back" and "Open the folder". Nothing says where the cap or keep time is set. Recordings use only 100 MB, so I could not tell what is filling D:.
   Why it lost me: I finished no fix; I would have to leave the app.
4. [major] [hidden-state] "Check connection" / "Start SQL recording" / "Check connection" on Redis and MongoDB: results do not depend on what I typed
   Expected: A wrong password or unknown server fails.
   What I saw / thought: "sql01/sa/wrong", "nosuchserver", "10.0.0.5/bad password" all gave "Passed". Redis "Check connection" before "Save" tested the old password and failed even with the new one typed.
   Why it lost me: I cannot trust "Passed", and the order "type, Check, Save, Check again" is not obvious (only "Saved. Press Check connection to test it." explains it, after the fact). (May be a prototype limit; the order issue is real.)
5. [major] [disconnected] Another server panel title "web" + "Computer DESKTOP-QQDVSD1" + "Folder D:\UnravisBlackbox"
   Expected: The other server's own name, so I know which machine I am looking at.
   What I saw / thought: Another server and This PC show the same name "web", the same computer name and the same path. Only the small pill changes.
   Why it lost me: I cannot tell whether the data is the other server's or this PC's.
6. [major] [dead-end] SQL Server > "Give the login access" > "Check connection" (Many problems)
   Expected: A way to proceed when I have no admin.
   What I saw / thought: The only outcome is "Failed. Still not allowed to read health data." after I copied the line. "Copied. Send the line to the server admin." names no channel, and the card said "may not", so I do not know whether it is really blocked.
   Why it lost me: I had to guess that this was my only path.
7. [minor] [wrong-signal] Recorder card in "Many problems": "Last reading 2 min ago (3 Dec, 16:14)" and Recorder detail "Last reading 3 Dec, 16:14 (2 min ago)" stay the same while "Stopped"; "Start recording" gives "Not started"
   Expected: A last reading time that moves, or "Stopped at ...".
   What I saw / thought: The time never changes in any state ("2 min ago" is frozen).
   Why it lost me: The stopped recorder looks like it just worked.
8. [minor] [hidden-state] Many problems: SQL Server card and its button "Give the login access" below the fold
   Expected: See all 4 problems and their buttons without scrolling.
   What I saw / thought: At 1280x900 the SQL card shows its text but its button is cut off by the footer.
   Why it lost me: I had to know to scroll inside the panel.
9. [minor] [hidden-state] Redis > "Change the sign-in" and MongoDB > "Change the address": fields appear after a pass
   Expected: One stable form.
   What I saw / thought: After "Passed" the form gained "Port" (Redis) and "Login name / Password" (MongoDB) fields, and the title badge changed to "Recording" while I was still on the form.
   Why it lost me: I did not know whether I could or must fill them.
10. [minor] [jargon] SQL setup radio "The recorder's Windows login"
   Expected: Which account that is.
   What I saw / thought: "No password to keep. Best when SQL Server is on this PC." It is the preselected default and I do not know whose login it is.
   Why it lost me: I picked "A saved SQL login" only because the task said so.
11. [minor] [other] "Start SQL recording" turns into "Save sign-in" after success; the password field keeps its text
   Expected: A clear done state.
   What I saw / thought: "Save sign-in" gave "Saved. Now: saved SQL login." with no new information.
   Why it lost me: I did not know whether Start had already saved my password.
12. [minor] [other] Recorder > "Take a snapshot" and "Stop recorder" (Everything works)
   Expected: Know what a snapshot is.
   What I saw / thought: "Take a snapshot" printed a path to a .json file; "Stop recorder" asks "Stop recording on this PC? Nothing is deleted." with "Keep recording" / "Yes, stop" (I did not confirm). A first-time user does not know why they would take a snapshot.
   Why it lost me: Unexplained buttons next to the recorder state.
13. [minor] [jargon] Time zone detail: "Shown in Arabian Standard Time (UTC+4) / Files are saved in UTC"
   Expected: Short reason it matters.
   What I saw / thought: Two time zones with no explanation; "Change the time zone" button result not tested.
   Why it lost me: Unclear which one the times on other screens use.
14. [minor] [other] Redis/MongoDB "Not set up / Nothing found here" and "Set up Redis"
   Expected: Calm state.
   What I saw / thought: Detail says "Nothing is broken. Set it up only if you use Redis." which helps, but the card text "Nothing found here" is ambiguous (not found where?).
   Why it lost me: Small guess about whether this is expected.

## Balance
right (slightly too wordy in the panels). Three worst places if too wordy: the Disk space "WHAT TO DO" block (four sentences plus five rows), the "NOTE FOR THE SERVER ADMIN" block, and the Recorder detail (6 rows incl. "Program version", "Computer", "Also watching").

## Words I could not explain
Free 8% / "Below the limit": Disk space (Many problems), what the limit is and where it is set
size cap / keep time: Disk space "See what to do"
Gaps (and "Gaps over 1 minute", "Counted over"): Gaps card/detail
Also watching / Tailscale (service): Recorder detail
Program version 0.1.0-rc.79: Recorder detail
Take a snapshot: Recorder detail
Files are saved in UTC: Time zone detail
health data / health numbers / read health data: SQL Server card and "Give the login access"
GRANT VIEW SERVER STATE: SQL Server > "Give the login access"
Refused / No answer: Redis and MongoDB badges
the recorder's Windows login: SQL setup radio
Readings (25,759): Files detail
Read-only: only the admin changes it: Time zone card on Another server (which admin?)
Blackbox: header chip "Blackbox", "Blackbox" heading, and "web": which one is the machine and which the product
