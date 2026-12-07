Cost: 107,848 tokens, about 5 min (a NEW fresh Sonnet, medium effort). Round 2 ran because round 1 had 6 majors. No third round (stop rule).

GOLDFISH REVIEW, round 2
Reviewer: claude-sonnet-5-5, effort: medium

## Tasks
1. Yes: Status list > "Disk space" row > blue link "Watch other drives too" (or the closed section "Which drives to watch / Now: D: only") > untick box next to "C:" > "2 of 2 drives ticked." > "Save" > "Saved. Now: All drives (2)." and the top says "DRIVES WATCHED 2". Worked, but only if I tried the box next to C:. The line "Only D: is watched" does not say how to change that. Before I ticked, the ticks looked like a plain list, not a form.
2. Yes: "Only D: can stop the recording, when it is below 10% free. The other drives are only watched and shown here." Also the top line "C: is nearly full, 5% free. Recording keeps going, because it writes to D:." When D: itself is full (Many problems): "Recording stopped: less than 10% free on drive D." plus "WHAT TO DO". The answer is clear once the section is open. The closed header and the first view only say "Stops writing below 10% free", with no drive named until after Save ("10% free on D:").
3. Yes: Open "Which drives to watch", type the path in "Add a path" (a path is a folder address; I only knew the format from the grey example), press "Test" ("Reached. 1.6 TB free of 3.6 TB (43%).") then "Add" ("Added \\fileserver\backups. Press Save to start watching it."), then "Save". After Save the list shows "PLACES WATCHED 3 ... \\fileserver\backups All fine". With slashes typed the wrong way (//fileserver/backups): only after pressing Test or Add I get "Use backslashes (\), not slashes (/). For example \\fileserver\backups." Nothing while typing. It does not fix it for me. With "banana": "Use a full path: a share such as \\fileserver\backups, or a folder such as E:\Archive." Works, but "whether it works" is only shown by Test (a made-up result); after Save there is no new "Checked" confirmation.

## Story test
| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| First screen "Blackbox" card "web, this PC" | P (Blackbox, a list with one card; what it is for is not said) | "SQL needs you" and "Recording": the two chips disagree | Chip "SQL needs you" only; it does not say what for | none | P: red chip and green chip side by side, which wins is unclear | "Open status" |
| Status list (after Open status) | Y ("web / This PC") | "1 thing needs you: SQL Server" | "SQL Server / Not recording" | none | P: Gaps row says "Old gaps 682 gaps, longest 21.6 h." with no signal if bad | Click a row (rows do not look clickable) |
| "Disk space / All fine" (default) | Y | "63% free. Recording stops below 10% free." | none | none | Y | "Watch other drives too" |
| "Which drives to watch" open, nothing changed | P | I can see C: 23.0 GB free (5%) while the page says "All fine" | C: (5%) is not mentioned as a problem | Tick, Add, Test, Save | P: Top says "All fine" next to a drive at 5% | tick / Add |
| Same, after I tick C: | Y | "Not saved yet", "2 of 2 drives ticked." | none | tick, Save or Discard | N: unsaved | "Save" |
| Press Back with unsaved changes | Y | "Not saved yet. Answer the question at the bottom." and "Save your changes?" at the bottom of a scrolled drawer | none | Save / Discard / Keep editing | N | Decision at the bottom; easy to miss, the page does not scroll there |
| Disk space after Save ("Too full") | Y | "C: is nearly full, 5% free. Recording keeps going, because it writes to D:." | C: row "Too full" | Saved | P: "Too full" headline while "Recording keeps going" | "Check again" (but it gives no clear result) |
| Share not reachable | Y | "\\fileserver\backups is not reachable. Recording is not affected." | share row "Not reachable, Nothing answered. It is tried again every minute." | auto-retry | P | "Check again" or Remove (Remove only inside the section) |
| Many problems / D: full | Y | "Recording stopped: less than 10% free on drive D." | D: at 8% | "WHAT TO DO" 3 lines | N | "Free space on drive D until more than 10% is free" (needs me to go to Windows), then "open Recorder and press Start recording" |
| Another server / View only | Y ("Another server, View only") | Same stop message | D: | none | N | "Copy a note for the server admin" |
| Case: add Redis screen | P | none; "Nothing added yet" | none | "Nothing is read until the last button" | P | "Find on this PC" |

## Scan test
Takeaway in one sentence: A recorder called web on this PC is recording but SQL needs me, and I should open its status.
Scan or read: scan (first screen is small); the Disk space screen is read.
Visual or wall of text: First screen scans well (coloured chips, one button). The Disk space drawer with the section open is a long list of text; the saved view with the red/green chips scans well.
Rough words on first screen: about 100 (page) plus about 60 in the yellow bar.

## Findings
1. [major] [wrong-signal] "Check again" button at the bottom of Disk space (E: nearly full, Same problem, Another problem)
   Expected: the status to change or to say it did.
   What I saw / thought: I pressed it in every Check-again state of the yellow bar. The screen still says "Too full". The only change is a small line "Still needs a look. 3 drives watched. E: 4% free, lowest. Recording keeps going. Checked 3 Dec, 06:55" somewhere else on the screen. The yellow-bar choices "Fixed / Same problem / Another problem" made no visible difference.
   Why it lost me: I could not tell if the check ran or whether it worked. "Checked 3 Dec, 06:55" disagrees with "Last read 3 Dec, 16:14" elsewhere.
2. [major] [wrong-signal] Disk space headline "All fine" with a drive at 5% in the open section (default, before Save)
   Expected: a drive at 5% free flagged before I watch it.
   What I saw / thought: C: shows "23.0 GB free (5%)" under "All fine". After I save, the same C: becomes "Too full". Before Save, the screen hides that.
   Why it lost me: Reassurance that is wrong until I act; I would not know why I should watch C:.
3. [major] [hidden-state] "Not saved yet" chip beside "Which drives to watch" appears as soon as I type into "Add a path", before anything was added
   Expected: nothing changes until Add.
   What I saw / thought: Typing a letter marks the whole section unsaved, with Save and Discard at the very bottom; an unfinished path is not in the list. If I forget to press Add and press Save, my typed path is lost silently (the list shows "None added yet").
   Why it lost me: I cannot tell whether what I typed will be saved.
4. [major] [no-next-step] Wrong-slash message "Use backslashes (\), not slashes (/). For example \\fileserver\backups." under the "Add a path" box
   Expected: the message while typing, or the path corrected.
   What I saw / thought: It shows only after Test or Add. The field keeps my wrong text. The message says "Use backslashes" but a goldfish does not know which key that is; a "\" in the text is hard to tell from "/". Also the grey placeholder looks like real content.
   Why it lost me: I had to retype by guessing.
5. [major] [disconnected] Add then Save: "Added \\fileserver\backups. Press Save to start watching it." with two "Save" areas
   Expected: Add finishes the job.
   What I saw / thought: The path appears in the list at once, looking done, but only Save makes it real. The "Save / Discard" is far below, past "How much to keep" is not visible, below "Reading 2 places adds under 1 ms...". The text "Added ..." appears twice (once beside the box, once beside Save).
   Why it lost me: Add looks like the final button; the real one is a screen below.
6. [major] [other] Path "E:\Archive" accepted and "Reached. 612.4 GB free" while E: is not one of "Drives in this PC" (only C: and D:)
   Expected: warning that E: does not exist on this PC.
   What I saw / thought: It said Reached and added it.
   Why it lost me: Contradiction between what the screen lists and what it accepts.
7. [major] [too-much-text] Three overlapping sentences about what is watched: "Only D: is watched. Watch other drives too", "Which drives to watch / Now: D: only", and "Only D: can stop the recording, when it is below 10% free. The other drives are only watched and shown here."
   Expected: one place, with a short word (for example a stop icon on D: and an eye icon on others).
   What I saw / thought: Three places say nearly the same thing.
   Why it lost me: Where do I change it: the blue link or the closed section; the link and the section header do the same thing.
8. [minor] [jargon] "Reading 1 drive adds under 1 ms and no extra disk writes." and "A share is read on its own and never holds up recording."
   Expected: nothing about timing.
   What I saw / thought: "ms", "disk writes", "read" mean nothing to me.
   Why it lost me: A line I skip. "Share" is never explained; "Network shares and folders" and "drive" are used without a word on what they are.
9. [minor] [jargon] "Drive D" vs "D:" vs "NonWindows" / "Windows" labels under C: and D: (and "holds the recordings" green chip)
   Expected: a plain name such as "Main disk".
   What I saw / thought: "NonWindows" reads like an error or a status, not a disk name.
   Why it lost me: I guessed it was the volume label.
10. [minor] [wrong-signal] Status rows in the list (Recorder, SQL Server, Redis, Disk space...) look like text but are buttons; "Open status" and "More about this recorder" (a faint grey line)
   Expected: an arrow or chevron on rows.
   What I saw / thought: Nothing says I can press a row; I found it only by trying.
   Why it lost me: I would stop on the list.
11. [minor] [wrong-signal] Large blank icon buttons at the bottom of the first card (seven buttons with no label: Apply settings, Snapshot, Remove, Charts, Diagnostics, Use in a case, Check connection appear only under "More about this recorder")
   Expected: visible labels.
   What I saw / thought: Icons only until opened; "Remove" sits right next to harmless buttons with no confirm seen.
   Why it lost me: Risk of pressing the wrong one.
12. [minor] [dead-end] Many problems, "WHAT TO DO": "Free space on drive D until more than 10% is free. Or move the recordings to a bigger drive. Then open Recorder and press Start recording."
   Expected: a button.
   What I saw / thought: Nothing to press here; I must go to Windows, then back to a different row ("Recorder"). The Another-server state offers only "Copy a note for the server admin".
   Why it lost me: Next steps are text, not clickable.
13. [minor] [other] Mobile (390 px): yellow bar shrinks to a "Prototype controls" button; the long section and the footer "Copy the path / Open the folder / Back" cover the bottom, so the "Add a path" Add button and "Save" are hidden behind the fixed footer until I scroll.
   Expected: the buttons I need.
   What I saw / thought: "Add" was off screen to the right of "Test"/under the footer.
   Why it lost me: Save is unreachable at first glance.
14. [minor] [disconnected] Chips "SQL needs you" and "Recording" on the first card, and "Recording stopped" top headline vs "Also needs you: SQL Server, Redis, MongoDB, Disk space." in Many problems; the card says only "Stopped. The drive is nearly full. Free space on drive D first." with no word for what "drive D" is.
   Expected: the same word everywhere ("D:" vs "drive D").
   What I saw / thought: Mixed wording.
   Why it lost me: Small mismatch.
15. [minor] [too-much-text] Opening the "?" on Disk space: "The recorder keeps its files on one drive and stops writing before that drive fills up. It can also watch other drives." and the "Recordings use 100 MB of 2 GB allowed / Recordings use 100 MB, and may use up to 2 GB. The drive has 349.6 GB free." repeats the row above it.
   Expected: one line.
   What I saw / thought: The sentence under the numbers repeats the numbers.
   Why it lost me: Text that repeats the layout.
16. [minor] [other] Back/Escape/× with unsaved changes: Escape opens "Save your changes?" at the bottom (Save / Discard / Keep editing) only in the unseen bottom of a long scrolled panel; pressing Escape twice does nothing visible. Adding the same path twice says "That path is already in the list." (clear). Adding empty says "Type a path, such as \\fileserver\backups." (clear).
   Expected: a pop-up in view.
   What I saw / thought: I did not know why my Escape "did nothing" until I scrolled.
   Why it lost me: Prompt away from where I was looking.

## Balance
too wordy; the three worst places: (1) the three repeated "which drives are watched / only D: can stop" lines in Disk space, (2) the helper lines under "Add a path" ("A network share, such as...", "Use a full path...", "Reading 2 places adds under 1 ms...") stacked together, (3) the "WHAT TO DO" and "Recordings use 100 MB..." repeats.

## Words I could not explain
drive letter / "D:" / "drive D": Disk space screen
share / "Network shares and folders": section title and "A network share, such as \\fileserver\backups"
path / "Add a path": section
"NonWindows" / "Windows": labels under C: and D:
"1 of 2" / "2 of 2" next to "All drives": checkbox row
"Stops writing below 10% free": row
"ms" and "disk writes": "Reading 1 drive adds under 1 ms"
"Apply settings", "Snapshot", "Diagnostics", "Check connection": under "More about this recorder"
"Gaps / Old gaps / 682 gaps": status row
"View only": Another server state
"Query Store"/"IIS": Case: add Redis screen

## Outside knowledge used
That C: and D: are disk letters, and that "\\fileserver\backups" is a network folder address.
That the one-line path example must be typed with backslashes.
That "Test" only checks and does not save, and that "Save" is a separate step (the screen says it only after Add).
That "Check again" would re-measure (the screen never confirms).
That "Start recording" lives in the "Recorder" row, not on Disk space.

## Triage (author, 6 Dec). Words on first screen: 96 (unchanged). Stop rule: no round 3.

| # | Handling | What changed or why not |
|---|---|---|
| 1 | Rejected | Check again and its footer result line are the existing pattern on every Disk card; the clock is the old stand-in clock. Not part of this change. |
| 2 | Fixed | The picker row now carries a "Getting full" or "Too full" tag when a drive is under 20% free, so C: at 5% shows before it is watched. The "All fine" chip stays: it is true for the one drive watched. |
| 3 | Rejected | Typed text is unsaved by design, and Save refuses with "You typed a path but did not add it. Press Add, or clear the box." (shown to the reviewer as nothing lost silently). |
| 4 | Rejected | The slash message is shown at Test or Add, next to the box, and names the example. Live checking while typing would flag every half-typed path. |
| 5 | Rejected | Same Add then sticky Save and Discard bar as the approved "What to record" picker; the Add message already says "Press Save to start watching it" and the bar sits at the bottom of the viewport (checked at 390 and 1440). |
| 6 | Fixed | A path on a letter that is not in this PC (E: in the real C: and D: state) now answers "Not reachable". |
| 7 | Rejected | The link outside the fold, the fold label and the rule next to the ticks serve three places: discovery, state, and the rule where it is needed. |
| 8 | Rejected | The 1 ms line was asked for by the owner; it is the footprint line. |
| 9 | Rejected | "NonWindows" is the real volume label read from this PC (live data rule). |
| 10, 11, 14 | Rejected | Existing list row, card and recorder wording, outside this change. |
| 12 | Rejected | Existing "What to do" steps of the Many problems state. |
| 13 | Rejected | Checked at 390: Add sits full width under the box and Save is in view; nothing is hidden behind the footer. |
| 15 | Rejected | Existing Disk space hint and help text. |
| 16 | Rejected | Existing Esc and Back behaviour of all Open status panels. |
