# UI gate, light theme, round 1: mongo (read-only Sonnet reviewer, answer saved unchanged)

Cost: $0.23

### Verdict
The Mongo popup is readable in the light theme. Text, the red error box, the green "Connected" box and the green primary buttons all have enough contrast, and I saw no dark-theme leftovers. The weak points are controls that don't look like buttons, a disabled-looking User name field, and a few wording and clipping problems. On the 390 tiles I opened 12 of the 32 phone tiles, and the ones I looked at showed no new light-only defects.

### Findings
| # | Severity | Where (file names) | What you see | Smallest fix |
|---|---|---|---|---|
| 1 | major | UIT-CONN-22a, 23, 24, 25a, 25b, 26, 27b, 28a, 29, 32a, 32b (1440); the same shots at 390 (22b, 24, 29 tiles) | "Show password" is bare bold text with no border or fill. It reads as a caption, not a button. In UIT-CONN-30 (1440) it has a border and fill, so it is inconsistent. | Give it the same bordered style as "Test and list databases" in every state. |
| 2 | major | UIT-CONN-22a, 22b, 24, 25a, 25b, 26, 27b, 28a, 29, 30, 32a, 32b | The User name field ("unravis-bb") has grey text on a grey fill. It looks disabled or read-only, yet it is the field the investigator must edit. In UIT-CONN-23 and 29, "monitor-user-77" is dark and looks editable. | Show a prefilled value in the normal text colour, or make it clear it is a suggestion. |
| 3 | minor | UIT-CONN-22a, 22b, 23, 24, 25a, 25b, 26, 27b, 28a, 29, 30, 32a, 32b | "More options" is plain bold text with no arrow, border or underline. Nothing shows that it can be opened. In 22b, "Undo later" does have an arrow. | Add the same arrow and border treatment that "Undo later" has. |
| 4 | minor | UIT-CONN-28b (1440 and 390 p1) | The "Manage" links and "Check again" under the Mongo and Redis cards are bare grey text. They don't look clickable and are low contrast. | Style them as links (underline or colour) or as small bordered buttons. |
| 5 | minor | UIT-CONN-29 (1440 and 390 p1) | The "Checking…" button is pale grey text on a white fill, hard to read. The line behind the notice "One moment. The recorder is still answering." is cut off ("Next unlocks after a successful test. Press "Test and list databases" first." shows only "databases" first." at 390). The grey notice with its brown bar looks washed out. | Keep the disabled button's text readable. Give the notice its own row, or hide the hint while checking. |
| 6 | minor | UIT-CONN-23 (1440) | The Address box holds `monitor-user-77:S3cret-Pw-Zq9!@localhost:27017`. The password is shown in clear text, next to a red warning. This is the intended error case, but the secret stays readable and may be saved in screenshots and logs. | Mask or blank the address text once the warning shows. At minimum, don't use a real-looking password in the test data. |
| 7 | minor | UIT-CONN-22a, 24, 25a, 25b, 26, 29, 30, 32a, 32b ("Next"); 22a ("Make the read-only user"); 25a | The disabled "Next" button is pale green with white text and low contrast. It is different from the enabled one, but it is hard to read. The reason is only given as a hint in some shots ("Next unlocks after a successful test…" in 29 and 30) and missing in 24 and 26. | Darken the disabled label a little. Show the "Next unlocks…" hint in every error state. |
| 8 | minor | UIT-CONN-32a, 32b (1440) | The long host name "very-long-host-name-with-no-spaces-abc…" wraps under the title. In 32a it also runs out of the page on the right ("…ith-no-spaces-" cut off at the edge of the panel behind the popup). In 32b the address box shows "hhhhhh…" cut at the right edge, with no ellipsis. The popup itself is fine. | Truncate with an ellipsis. This is a stress case. |
| 9 | minor | UIT-CONN-22b (1440) | The script box has a resize grip at its lower right corner. The script text is small mono type. Both are readable. | None needed. |
| 10 | minor | Jargon in UIT-CONN-22b, 23, 25a, 25b (wording) | "serverStatus", "clusterMonitor" and "createUser" are unexplained. The sentence "That Mongo user may not run the commands the recorder needs (serverStatus)" will confuse a first-time investigator. "Mongo" alone is never defined ("MongoDB" appears only in one sentence). | Replace "(serverStatus)" with "(a status command)", or add a short "ask your Mongo admin" line. |
| 11 | minor | UIT-CONN-27c (1440 and 390) | The state badge says "Needs access" in brown on cream. It is low contrast but readable. The "Removed…" message is green-bordered but plain black text, so it doesn't look like a success message. | Add a green tint or tick. |
| 12 | minor | 390 tiles (22b, 24, 29, 32b, 28b, 21, 27c, 22c p1) | The page behind the popup, with its chart and the red "5.0x the earlier period", shows un-dimmed under the popup's footer. This may be a screenshot artefact. | Check that the backdrop covers the full height on phones. |

### Not judged
- I opened 12 of the 32 phone tiles (22b p1/p2, 24 p1/p2, 29 p1/p2, 32b p1/p2, 28b p1, 21 p1, 27c p1, 22c p1). The other tiles are not judged. They show the same states as the wide shots.
- The `-390-light.png` full-page files in ui-shots/ were not opened. I used the tiles instead.
- Keyboard focus rings: I saw the dark focus border on the red and green message boxes. I saw no focus ring on buttons or fields, so I can't judge them.
- The dimmed page behind the popups is too dim to read, so it is not judged.
- I can't tell from a still image whether the "Checking…" state animates.
