Cost: 121,859 tokens, about 8 min (fresh Sonnet, medium effort)

GOLDFISH REVIEW, round 1
Reviewer: claude-sonnet-5-5, effort: medium

## Tasks
1. Yes, but only by hunting. Steps: Open status, click the "Disk space" row, then the small link "Watch other drives too" (or the collapsed "Which drives to watch  Now: D: only"), tick the "C:" checkbox, then press "Save". The result reads "Saved. Now: All drives (2)." and the header becomes "Now: All drives (2)". The row says "Only D: is watched." and nothing tells me this is where to change it. Before Save, a "Not saved yet / Save / Discard" bar appears at the bottom of the scrolled panel. A "Disk space" row looks like a read-only fact, not a place to change settings.
2. Yes. "Only D: can stop the recording, when it is below 10% free. The other drives are only watched and shown here." Also "Stops writing below 10% free on D:". When another drive is too full, the red chip says "Too full" with "C: is nearly full, 5% free. Recording keeps going, because it writes to D:." For an unreachable share: "\\fileserver\backups is not reachable. Recording is not affected." This answer is hidden until I opened a collapsed section or reached a problem state. The default view with the section closed does not say it. Only "Stops writing below 10% free" is visible, with no drive named.
3. Yes, with friction. Disk space row, then "Watch other drives too", then type the share in the "Add a path" box, then Add, then Save. If I type \\fileserver\backups, Test says "Reached. 1.6 TB free of 3.6 TB (43%)." and Add says "Added \\fileserver\backups. Press Save to start watching it." Typing a wrong path gives "Use a full path: a share such as \\fileserver\backups, or a folder such as E:\Archive." The same text appears for forward slashes //fileserver/backups. The message never says the slashes are the problem. I only found that a share "works" after Save. In the made-up Share not reachable state it shows "Not reachable. Nothing answered. It is tried again every minute." With a typed-but-not-added path, Save is refused: "Not saved. Check the message under the box." The explanation "You typed a path but did not add it. Press Add, or clear the box." is in a different place.

## Story test
| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| First screen "Blackbox" (card "web / this PC / SQL needs you / Recording") | P: "Blackbox" and "web" are clear. What the card belongs to is not. | N: nothing happened yet. Two chips, red "SQL needs you" and green "Recording", do not say whether it is fine. | P: "SQL needs you" is named but where to fix it is not. | N | N: red and green together. A guess is needed. | Yes: "Open status" button. |
| Status panel "1 thing needs you: SQL Server" (Open status) | P: "web / This PC". | Partly: "1 thing needs you: SQL Server". | Yes, the SQL Server row says "Not recording, Found on this PC, not recorded yet." | N: there are 8 rows with no order or numbers. | Partly: green "All fine" tags on most rows. | Partly: the rows are clickable but nothing says so. The row names the problem but offers no button. |
| Disk space detail, default (All fine) | Y: "web / This PC / Disk space". | Y: "All fine", 63% free. | Y: none. | N | Y: "All fine" chip. | Partly: "Watch other drives too", a small link. The green button "Open the folder" is the loudest and unrelated. |
| After "Watch other drives too", tick C: | P | P: header chip still says "Now: D: only" while "2 of 2" shows ticked. "Not saved yet" is far below. | N | N | N: the disagreement between "Now: D: only" and "2 of 2" is not explained. | Yes: Save, but I had to scroll to find it. |
| After Save (C: ticked) | P | Y: "Saved. Now: All drives (2)." at the very bottom of the panel, with the chip turned red "Too full". | Y: "C: is nearly full, 5% free. Recording keeps going, because it writes to D:." | N | N: the "Saved" message is at the bottom, but the new result is at the top. | Partly: "Check again" in the footer. |
| E: nearly full (made up), Disk space | Y | Y: "Too full" red chip. | Y: "E: is nearly full, 4% free." | N | N | Partly: "Check again". After pressing it, "Still needs a look. 3 drives watched..." appears below the fold, and the time reads "Checked 3 Dec, 06:46" even though the last reading was at 16:14. |
| Share not reachable (made up) | Y | Y: "\\fileserver\backups is not reachable. Recording is not affected." | Y | Y: "It is tried again every minute." | Partly | Y: "Check again". It answers "Checked. \\fileserver\backups answers now." below the fold. |
| Another server (View only) | P: "View only" is unexplained until the Disk space row. | Y: "Nothing needs you now." | N | N | Y | N: the detail ends with "View only. Open it on that server." and only "Copy a note for the server admin". No next step is spelled out. |
| "More about this recorder" buttons | N | N: each click of Apply settings, Snapshot, Remove, Charts, Diagnostics, Use in a case, Check connection says "Prototype only. X does nothing here." | N | N | N | N: dead ends. |
| Unsaved changes, press "Back" | Y | Y: the question "Save your changes?" with Save, Discard and Keep editing, shown at the bottom of the scrolled panel. | N | N | N: the text above says "Answer the question at the bottom." and the question is out of view. | Yes: three buttons. |

## Scan test
Takeaway in one sentence: A box named "web" on this PC is Recording, but something about SQL needs me, and I can press "Open status".
Scan or read: scan. The first screen is small. The yellow prototype bar is the noise.
Visual or wall of text: the app card is sparse and light on text. The yellow prototype bar above it is a wall of 20 buttons. The detail panel is closer to a read: the "Which drives to watch" section is long.
Rough words on first screen: about 90 words with the yellow bar, about 28 words in the card.

## Findings
1. [major] [outside-knowledge] First screen card "web / this PC": what is the "web" recorder? Which drives does it watch? Nothing on the card tells me this, so the drives idea is invisible.
   Expected: a hint that a recorder reads drive space, before I open anything.
   What I saw / thought: "Last reading 3 Dec, 16:14. 100 MB of 2 GB used." The card shows nothing about drives.
   Why it lost me: task 1 needs me to guess "Disk space" is the place, then notice a small link inside it.
2. [major] [no-next-step] "Disk space" detail: "Only D: is watched. Watch other drives too". Task 1 is hidden behind a tiny link on a read-only looking row.
   Expected: a clear button like "Choose drives" on the row.
   What I saw / thought: the green button "Open the folder" is the loudest thing and has nothing to do with the task. The way to change what is watched is a small underlined link plus a collapsed section.
   Why it lost me: I had to try the link and the section.
3. [major] [hidden-state] Header chip "Now: D: only" beside the ticked "2 of 2" after I tick C:.
   Expected: the chip changes or says "unsaved".
   What I saw / thought: the old value stays. "Not saved yet / Save / Discard" appears at the bottom edge.
   Why it lost me: I thought it was already done and pressed Back. Back then asks "Save your changes?" at the bottom of the scroll, and the text above says "Answer the question at the bottom."
4. [major] [hidden-state] Results of "Check again" and "Save": "Saved. Now: All drives (2)." and "Checked. ... answers now." appear at the very bottom of a long panel.
   Expected: the answer next to the button I pressed or at the top.
   What I saw / thought: nothing seemed to happen. The panel stays open after Save.
   Why it lost me: I could not tell anything happened, so I pressed twice.
5. [major] [disconnected] Forward-slash path error: "Use a full path: a share such as \\fileserver\backups..."
   Expected: "Use backslashes (\) not slashes (/)".
   What I saw / thought: I typed //fileserver/backups, which looks like the same path, and got the same message, and Add and Test did nothing else.
   Why it lost me: a person who does not know a path from a share cannot see what is wrong.
6. [major] [too-much-text] Prototype note "Press ?": in the yellow bar. It carries many paragraphs, including "Parity: CLI ...". It opens on the screen and reads as part of the product.
   Expected: a short note.
   What I saw / thought: much of it is code words, not product help. It names the secret test words (nosuch, down, offline).
   Why it lost me: it takes minutes to read. It replaces the page. Escape closes it.
7. [minor] [wrong-signal] "Disk space  All fine" chip when C: sits at 5% free (before ticking) or when the box says "Only D: is watched".
   Expected: some sign the unwatched C: is low.
   What I saw / thought: "All fine" is true only for D:, so C: at 5% is invisible until I watch it.
   Why it lost me: the green chip says "fine" for the whole PC.
8. [minor] [jargon] The first-screen chip "SQL needs you" and rows "SQL Server / Redis / MongoDB / Gaps".
   Expected: what each one is. "Gaps: Old gaps, 682 gaps, longest 21.6 h." gives me no way to judge whether that is bad. I could not tell what a "gap" is.
   Why it lost me: unexplained terms, also "Snapshot", "Diagnostics", "Apply settings".
9. [minor] [wrong-signal] Panel row buttons: the status rows (Recorder, Disk space, Gaps, Files, Time zone) look like plain rows. Only "Disk space" opened anything useful in my test.
   Expected: an arrow or "details" marker.
   What I saw / thought: I found they were buttons only by clicking.
   Why it lost me: unclear which rows are clickable.
10. [minor] [dead-end] "More about this recorder": Apply settings, Snapshot, Remove, Charts, Diagnostics, Use in a case, Check connection. All say "Prototype only. ... does nothing here." Several, such as "Remove", sound dangerous.
   Expected: a way to tell which buttons are real.
   What I saw / thought: dead ends.
   Why it lost me: seven buttons with no state.
11. [minor] [other] "Checked 3 Dec, 06:46" under the check message vs "Last reading 3 Dec, 16:14". The check time is earlier than the last reading, and the "Check again gives: Fixed" bar choice still returned "Still needs a look" for E: nearly full.
   Why it lost me: the clock contradicts itself.
12. [minor] [other] Clumsy-user cases: typing a path and pressing Save is refused with "You typed a path but did not add it. Press Add, or clear the box." This is shown but not near Save. Adding the same path twice says "That path is already in the list." Escape in the panel steps one level back, not closing, with no warning. The same applies on Back with unsaved changes (a question, good). Pressing "Test" on an empty box did nothing visible I could tell.
13. [minor] [other] Phone width (390): the whole yellow bar collapses to one "Prototype controls" button. Not part of the product, but the first screen at 390 is the bar plus the panel only. "Back" and "Open the folder" stack, "Back" is under the primary button.
14. [minor] [too-much-text] "Which drives to watch" expanded: "Only D: can stop the recording, when it is below 10% free. The other drives are only watched and shown here." sits above "Choose what to watch", "All drives: Every drive in this PC, including ones you add later.", and "Reading 2 drives adds under 1 ms and no extra disk writes." The "1 ms / disk writes" line means nothing to a newbie. "always watched" and "holds the recordings" are two chips on D: that say much the same.
15. [minor] [outside-knowledge] "NonWindows" as the drive label for D: and "Windows" for C: next to the letter. A newbie reads these as names of operating systems.

## Balance
too wordy. Worst places: (1) the "?" prototype-note text; (2) the expanded "Which drives to watch" section, which stacks three explanations before the checkboxes; (3) the Disk space detail table and sentence that repeat "Recordings use 100 MB of 2 GB allowed" and "Recordings use 100 MB, and may use up to 2 GB."

## Words I could not explain
Recorder / Blackbox: the page title and card.
SQL needs you: first-screen chip.
Gaps / Old gaps / "682 gaps": status row.
Snapshot, Diagnostics, Apply settings, Check connection: the More menu.
Stops writing below 10% free: Disk space table.
Kept for 7 days: Disk space table.
"2 GB cap": "How much to keep" chip.
NonWindows / Windows: drive labels.
View only: Another server.
Drive letter, share, path (\\fileserver\backups), UNC: the "Add a path" box and its hint.
Time zone "Arabian Standard Time": status row.
FID-22, Parity, CLI, MCP, "Code mode": the "?" prototype note.

## Outside knowledge used
That C: and D: are drives, and that \\server\folder is a network share written with backslashes. That "Free" means free space. That a prototype switch bar is not part of the product, and which setting names mean what ("Check again gives"). That "SQL Server / Redis / MongoDB" are databases the recorder may record.

## Triage (author, 6 Dec)
Words on first screen (precheck, 1440x900): 96 before and after (budget 120). Round 1 had 6 majors, so round 2 runs.

| # | Handling | What changed or why not |
|---|---|---|
| 1 | Rejected | The list row ("web / this PC") is an existing screen, not this change; the Disk space card and its line sit one click away. |
| 2 | Fixed | "Watch other drives too" and "Change what is watched" are now outlined buttons, not underlined links. |
| 3 | Fixed | The fold chip changes to "Not saved yet" (warning colour) as soon as a tick or path changes, and back to "Now: ..." after Save or Discard. |
| 4 | Partly fixed | After Save the status line is scrolled into view beside the bar. Rejected for Check again: its result line in the footer is the existing pattern on every card. |
| 5 | Fixed | A path with slashes and no backslash now says "Use backslashes (\), not slashes (/). For example \\fileserver\backups." |
| 6 | Rejected | The yellow note is the prototype's own, not the product; the Parity line is required by pipeline step 12. |
| 7 | Rejected | One drive watched is today's behaviour; the card line and the detail already say "Only D: is watched" and offer the change. |
| 8 | Rejected | Existing Gaps, SQL and More wording, deferred to the Blackbox copy pass. |
| 9 | Rejected | Existing card list; not changed by this prototype. |
| 10 | Rejected | Prototype-only buttons of the existing list row. |
| 11 | Rejected | The stand-in clock of the existing prototype; no part of this change. |
| 12 | Rejected | Verified in a Playwright run: Test and Add on an empty box show "Type a path, such as ..." under the box; the others are existing behaviour (Esc steps back, Back asks to save). |
| 13 | Rejected | Existing footer stacking at 390. |
| 14 | Partly fixed | The duplicate chip "always watched" is gone (lock icon plus "holds the recordings" remain). The 1 ms line stays: the owner asked for it. |
| 15 | Rejected | "NonWindows" is the real volume label read from this PC (live data rule). |
