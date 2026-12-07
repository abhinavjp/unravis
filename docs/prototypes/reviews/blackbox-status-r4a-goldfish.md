Cost: 168186 tokens, 13 min (fresh Sonnet, medium). Round 4a: SQL check picker (Run 11). Saved unchanged from the hand-back.

GOLDFISH REVIEW, round 1
Reviewer: claude-sonnet-5-5, effort: medium

## Tasks
1. Partly: I found the SQL filter only by trying every tile. Path: "Open status", then the "SQL Server" card, then "Set up SQL recording", then "Start recording". Only after that did the card gain a collapsed row, "What to record  Now: Standard". It opens "Starting point: Standard / Everything / Deep / Custom" plus about 17 tick boxes. I know what I picked from "Now: Standard", "Custom, based on Standard: 1 change. 13 of 13 Windows counters. 7 always-on checks. 1 extra check. Load: Medium." and "Saved. Now: Everything." The setup form has no "what to record" step, so "Start recording" silently picks Standard. On "Another server" it is impossible ("View only here. Open it on that server to change what is recorded."). The "Recorder" card has a second, different "What to record" that says "Choose single counters in the SQL step", so there are two places.
2. Partly: Some of it makes sense. Ticking the group "SQL Server counters in Windows" ticks or unticks all 13 counters, and unticking one counter turns the group box into a dash ("12 of 13"). Ticking "Text of the heaviest queries" also ticked "Heaviest queries". The visible hint is the grey chip "Needs Heaviest queries". The only explanation, "Also ticked Heaviest queries, which it needs." / "Also unticked Text of the heaviest queries, which needs it.", is a 1x1 pixel hidden line that I could not see. Unticking "Heaviest queries" also unticked the text row, and I was not told on screen. Under "What is recorded", "These come from one query, so they are ticked together" explains the locked figures, but those rows are not tickable.
3. Partly: "Discard" in the "Not saved yet  Save  Discard" bar (gives "Changes dropped."). "Reset to Standard" / "Reset to Everything" appears under the summary once I changed something. "Back" with unsaved changes shows "Save your changes?  Save  Discard  Keep editing". After "Save" there is no undo, and Reset goes back to the preset, not to what I had before. The label does not say that.

## Story test
| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| First screen: "Blackbox" list, card "web / this PC" | P ("web" is never explained; "Blackbox" appears 3 times) | A red chip "SQL needs you" sits beside a green chip "Recording" | Chip "SQL needs you", but no reason is given | None shown | No, and I cannot tell how bad it is (guess) | "Open status" (the only button) |
| Status panel, Real / None | P | Banner "1 thing needs you: SQL Server" | Red-edged card "SQL Server / Not recording / Found on this PC, not recorded yet." | None | Partly: 4 green "All fine", but "Gaps: Old gaps, 682 gaps, longest 21.6 h." has no verdict | Click the SQL card, then "Set up SQL recording" (the banner has no button) |
| SQL Server, Not recording | Y | Found but not recorded | The card itself | None | Not told whether this is a fault or just not set up | "Set up SQL recording" |
| SQL setup form | Y | Nothing yet | n/a | One long form: saved connection, server, authentication, encrypt, user, password, database, name | n/a | "Test only" or "Start recording" |
| After "Test only" | P | "Passed. Connected as the recorder's Windows login. Read the server version only. Nothing was changed." | None | Test, then Start | Yes | "Start recording" |
| After "Start recording" | Y | "SQL recording started. Connection works." Banner "Nothing needs you now" | None | Test, start | Yes. Odd: "Last read 3 Dec, 12:46" is earlier than the first screen's 16:14 | Open the SQL card, then "What to record" to filter |
| SQL Server, Recording, "What to record" open | Y | Four presets and 17 tick boxes | None | Pick a preset or tick; a "Not saved yet" bar appears | Unclear what changes after "Save" | "Save" |
| SQL Server, No access (Made-up problem: SQL permission missing) | Y | "The login cannot read the numbers the recorder reads." | The login | None | No | One of 3 buttons: "Check connection" / "Change sign-in" / "Give the login access" |
| Give the login access, Step 1 of 2, then Step 2 of 2 | Y | Script, then "Ask a SQL Server admin" | Missing permission | Copy script, Next, "I did it, check again" | After "Same problem": one new line "Still not allowed to read the numbers the recorder reads." After "Fixed": "Fixed. SQL Server is recording." After "Another problem": back to "Step 1 of 2 / Create the login first" | "I did it, check again" |
| Redis refused / MongoDB refused | Y | "Redis refused the saved password." | The password | "Step 1" (no total) | No | Type password, "Save and check" |
| Recorder, Service not running ("Recording is stopped") | Y | "Not running" | The service | Open PowerShell as administrator, paste, Enter | No | "Copy command", then "I did it, check again" |
| Many problems | Y | "Recording has stopped. Also needs you: SQL Server, Redis, MongoDB, Disk space." | Recorder "Stopped. The drive is nearly full. Free space on drive D first." | None | No | No button; the fix is in prose, and the Disk card has "Open the folder" |
| Another server (View only) | P | Same cards, no editing | Same | "Copy a note for the server admin" | Same | "Copy a note for the server admin" (it ends at an admin I must contact) |
| "Case: add Redis (proposal)" | P | Form for a Redis connection | None | One form | n/a | "Save connection" |
| "?" | N | A page of notes about the prototype | n/a | n/a | n/a | None (dead end) |

## Scan test
Takeaway in one sentence: A thing called "web" is recording but "SQL needs you", and "Open status" is the one button.
Scan or read: scan (the list screen), but the status panel and "What to record" need reading.
Visual or wall of text: The list screen scans well, with chips, a red/green contrast and one button. The status panel is clear groups of cards with icons. "What to record" under SQL is a wall of text (about 30 rows, 20+ words each). Heaviest block: the "What to record" list under the SQL card.
Rough words on first screen: 74 at 1440x900, of which about 51 are in the yellow prototype bar and about 23 in the product.

## Findings
1. [major] [hidden-state] Hidden text "Also ticked Heaviest queries, which it needs." / "Also unticked Text of the heaviest queries, which needs it." (SQL, "What to record")
   Expected: A visible note near the row I touched.
   What I saw / thought: The row I did not click changed. The 1x1 pixel text cannot be seen, and the row is far from where I was looking.
   Why it lost me: I could not tell why the other box changed.
2. [major] [no-next-step] "What to record" row on the SQL card, reached only after "Start recording"
   Expected: The setup form to offer the filter before I start.
   What I saw / thought: The form has no step for choosing what to record. Only the collapsed, grey row "What to record  Now: Standard" lets me.
   Why it lost me: I found Task 1 by trying every card, and I started recording with a default I never saw.
3. [major] [too-much-text] SQL "What to record" panel (about 30 rows, each with a description, a "Light / Medium / Heavier" chip, "n of n" and a "What is recorded" link)
   Expected: A short list.
   What I saw / thought: About 700 words and 17 boxes in one scroll, with the sticky "Not saved yet" bar covering the lower edge.
   Why it lost me: I cannot tell which things I care about. Candidates for replacement: one-line rows with a "?" and the descriptions collapsed.
4. [major] [jargon] Preset descriptions: "The 13 Windows counters and the 7 always-on checks." / "Adds 14 extra checks, all read only." / "Everything, plus the heaviest queries." / "Load: Light"
   Expected: Plain consequences.
   What I saw / thought: "Counters", "checks" and "Load" are not explained. "Deep: Everything, plus the heaviest queries" still leaves "Text of the heaviest queries" off.
   Why it lost me: I cannot choose between Standard, Everything and Deep.
5. [major] [disconnected] Footer button "Change" beside "Check connection" (SQL Server, Recording)
   Expected: It would let me change what is recorded.
   What I saw / thought: It opens the connection form ("Use a saved connection", Server name and so on).
   Why it lost me: Next to "What to record" it reads as the edit button.
6. [major] [disconnected] Two competing Save/Discard prompts: the sticky "Not saved yet  Save  Discard" bar, and after "Back" the footer "Save your changes?  Save  Discard  Keep editing"
   Expected: One place to decide.
   What I saw / thought: Both appear on the same screen, so there are two Saves and two Discards.
   Why it lost me: I do not know if they differ.
7. [major] [disconnected] "Reset to Standard" / "Reset to Everything" (SQL, under the preset text)
   Expected: Put back what I had before my edits.
   What I saw / thought: It resets to the preset, not to what was saved. After "Save" nothing returns me to the earlier state.
   Why it lost me: Task 3 is only half answered.
8. [major] [disconnected] Give the login access: "Step 1 of 2 / Copy the script. Run it in SSMS ..." versus Step 2 "Ask a SQL Server admin / A SQL Server admin runs the script in SSMS."
   Expected: One owner for the action.
   What I saw / thought: Step 1 says I run it. Step 2 says an admin runs it. "Step 1 of 2 done: you copied the script." treats copying as done.
   Why it lost me: I do not know who does what.
9. [major] [outside-knowledge] "SSMS", "SQL login", "GRANT VIEW SERVER PERFORMANCE STATE ...", "SELECT @@VERSION", "Open PowerShell as administrator"
   Expected: Plain wording.
   What I saw / thought: A script pasted into tools I have never used.
   Why it lost me: I would be guessing. "What is SSMS?" and "How do I open PowerShell as administrator?" are collapsed.
10. [major] [wrong-signal] SQL Server card "Not recording" (red) and the first-screen chip "SQL needs you", beside Redis/MongoDB "Not set up ... Nothing is broken"
    Expected: A reason SQL is urgent.
    What I saw / thought: SQL is not recording and nothing says what fails. Redis, also not recorded, is calm. SQL "Found on this PC" is the only difference.
    Why it lost me: I cannot tell whether SQL is broken or optional.
11. [major] [dead-end] Another server: SQL / Recorder: "View only here. Open it on that server to change what is recorded."
    Expected: A way to filter.
    What I saw / thought: Nothing is editable. There is no link to that server. The only action is "Copy a note for the server admin".
    Why it lost me: Task 1 cannot be done here.
12. [major] [wrong-signal] Heading "1 thing needs you: SQL Server" with a bright white/teal box around it (dark and light themes)
    Expected: Plain heading.
    What I saw / thought: It looks like a focused input or button. It is not clickable.
    Why it lost me: I tried to click it.
13. [major] [wrong-signal] Cards "MongoDB / API audit logs", "SQL Server / Slow calls", "Redis / Cache health" in "Case: add Redis (proposal)"
    Expected: Choosing a card switches the form.
    What I saw / thought: Redis is highlighted; the other two do nothing.
    Why it lost me: They look like a selector but are not clickable.
14. [minor] [hidden-state] Dash-box on "SQL Server counters in Windows" (12 of 13)
    Expected: Clear partial state.
    What I saw / thought: A "–" with "12 of 13". Clicking the box unticks all counters.
    Why it lost me: Meaning is a guess.
15. [minor] [hidden-state] Preset radios (Standard / Everything / Deep / Custom)
    Expected: A hint that the ticks below change.
    What I saw / thought: Picking "Everything" ticks 14 boxes far below. "Custom" with "based on Deep: 0 changes" changes nothing.
    Why it lost me: The feedback is far from the click.
16. [minor] [hidden-state] Give the login access: "Next" missing until I click "Copy script"
    Expected: A reason.
    What I saw / thought: Only after copying does "Copied. Next is now available." appear.
    Why it lost me: I thought the screen was stuck.
17. [minor] [hidden-state] "I did it, check again" results (Same problem / Another problem)
    Expected: A visible change.
    What I saw / thought: "Same problem" only inserts "Still not allowed to read the numbers the recorder reads." mid-page. "Another problem" jumps to "Step 1 of 2 / Create the login first / New problem: SQL Server has no login with this name."
    Why it lost me: The first problem is not marked as solved.
18. [minor] [hidden-state] Time stamps: first screen "Last reading 3 Dec, 16:14", after "Start recording" "Last read 3 Dec, 12:46"
    Expected: Same or later time.
    What I saw / thought: The time goes back four hours.
    Why it lost me: I would distrust the status.
19. [minor] [wrong-signal] Tile "Gaps / Old gaps / 682 gaps, longest 21.6 h."
    Expected: A verdict.
    What I saw / thought: A neutral grey chip "Old gaps" with a scary number. The detail says "Nothing to do unless you need that time." With 2 gaps it still says "Old gaps".
    Why it lost me: The label does not match the number.
20. [minor] [jargon] "Take a snapshot ... Saves the current state to a file." / "Also watching: a network service" / "Program version 0.1.0-rc.79"
    Expected: Where the file goes; what "network service" is.
    What I saw / thought: No file location. Terms unexplained.
    Why it lost me: I do not know what I get.
21. [minor] [jargon] "Trust server certificate", "Encrypt: Mandatory / Optional / Strict", "Authentication", "View server state", "latch", "Resource Governor", "memory clerks", "tempdb", "fingerprint" (setup form and "What to record")
    Expected: Plain words or "?" help.
    What I saw / thought: Unexplained database terms.
    Why it lost me: I cannot choose safely.
22. [minor] [disconnected] "Test only" vs "Start recording"
    Expected: Clear difference.
    What I saw / thought: "Test only" has no explanation beside it. The result line "Passed. Connected as ..." appears below the buttons.
    Why it lost me: Minor, but it is unclear what happens next.
23. [minor] [hidden-state] Picking "This PC (SQL Express)" in "Use a saved connection"
    Expected: A change note.
    What I saw / thought: Authentication silently becomes Windows, and the user/password fields vanish ("The recorder signs in with its own Windows login. There is no password to keep.").
    Why it lost me: The form rearranges without notice.
24. [minor] [too-much-text] Prototype "?" panel (4 paragraphs) and the yellow bar (17 buttons)
    Expected: A short note.
    What I saw / thought: Mentions "Place Blackbox wizard", "stand-ins", "nosuch", "wrong or bad". About 50 of the 74 first-screen words are this bar.
    Why it lost me: It dominates the first screen.
25. [minor] [disconnected] Duplicate close controls "×" and "Close", and "Back" vs "×"
    Expected: One.
    What I saw / thought: Two ways out, with different effects when there are unsaved changes.
    Why it lost me: Unclear which discards.
26. [minor] [dead-end] Many problems: "Stopped. The drive is nearly full. Free space on drive D first."
    Expected: A button.
    What I saw / thought: Prose instruction only; no button on the Recorder card.
    Why it lost me: What do I click?
27. [minor] [too-much-text] Recorder "What to record" (Recommended, "37 of 39 figures", about 14 groups with "always on", "when present", "extra step", "new" chips)
    Expected: A small number of choices.
    What I saw / thought: Four stacked chips per row.
    Why it lost me: Chip meanings are unexplained.
28. [minor] [wrong-signal] Another server / Many problems: "Nothing answered at localhost:27017"
    Expected: Address of that server.
    What I saw / thought: "localhost" on a remote server.
    Why it lost me: Which machine?
29. [minor] [no-next-step] "Saved Redis on nosuch:6379. It now shows under Use a saved connection." (Case: add Redis)
    Expected: Where to go next.
    What I saw / thought: No link to that list or to starting recording.
    Why it lost me: Saved, then nothing.

## Balance
too wordy; the three worst places: (1) SQL "What to record" (about 30 rows of description text); (2) the setup forms (every field has a sentence under it); (3) the step screens (Give the login access, the PowerShell step, which stack titles, "Step n of 2" lines, notes and collapsed help).

## Words I could not explain
web: first screen and every panel header
Blackbox: title, breadcrumb and heading, first screen
Old gaps: Gaps card (status chip)
Recorder: card and detail ("Reads every 15 seconds when running")
Also watching / a network service: Recorder detail
Program version: Recorder detail
Take a snapshot: Recorder detail
Standard / Everything / Deep / Custom: What to record
Load: Light / Medium / Heavier: What to record
Windows counters, always-on checks, extra checks: What to record
View server state, latch, tempdb, Resource Governor, memory clerks, fingerprint: What to record
SSMS: Give the login access
Trust server certificate: setup form
Authentication, Encrypt: setup form
Check connection / Test only / Change / Change sign-in: footers
Fixed / Same problem / Another problem: prototype bar

## Outside knowledge used
That "Recorder" and "Gaps" mean a monitoring program, with periodic readings and holes in its recording.
That SQL Server permissions are given by running a script in a database tool (SSMS).
That "Start-Service" and "Open PowerShell as administrator" are Windows service commands.
That "Windows counters" are performance numbers.
That Redis and MongoDB are other database products.
That a dash in a checkbox means "some selected".
