Cost: about 132k tokens, about 5 min

GOLDFISH REVIEW, round 2
Reviewer: claude-sonnet-5-5, effort: medium

## Tasks
1. Yes: In the "Slow" state: big "60%", "59.1 MB of 98.5 MB", "31 of 53 files done", "85 KB/s", "about 8 min left", "Last data 2 s ago", banner "↓ Slow connection, still working" and "Slow link. Waiting keeps your progress." In the "Quiet" state (no numbers for speed or time): "◷ Still waiting for data. The link is slow, not broken. Wait up to 3 minutes. If nothing arrives, press Stop, then Resume the copy." In "Stuck": "▲ Copy may be stuck. Nothing has arrived for 3 minutes. Press Resume the copy. Every file already copied is kept." I could answer it, but only because the page changes banners; the three states differ in advice (Quiet: Stop first, Stuck: Resume straight away). In Quiet, "Resume the copy" is not on screen at all, only "Stop".
2. Yes (with a gap): Heading "Copy finished, 1 file failed", banner "▲ 1 file failed. Retry it below.", under Blackbox "× Failed", file "bb-20261128-11.ndjson", reason "The connection dropped while copying.", button "Retry file". The second unfinished item, "SQL Server logs / ▲ Not copied / ERRORLOG · Unravis cannot read this log file yet." (button "Leave it out"), has a reason that gives no cause and no way to fix it. It is not clear that this is also "one file that did not copy".
3. Partly: "■ Stopped. Copied files are kept. You stopped the copy. Press Resume the copy to carry on. Every file already copied is kept." and the green "Resume the copy" button answer the first two. "Steps still to come" are only the greyed tabs along the top ("7 In your timeline"); no sentence says what is left (the 19 files not done, then step 7). The numbers fell after Stop (65.6 MB to 63.6 MB, 66% to 64%) with no explanation, which contradicts "Every file already copied is kept" if you are watching the MB.

## Story test
| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| Step 1 "Where is the data?" (first screen) | P: breadcrumb "Case: Payroll slowdown, 24 Nov / Servers / Get data from a server", "Copy server recordings and logs to your PC." Which case or server this belongs to is unclear | P: nothing yet | N/A | Y: 7-tab stripe, "You are here: step 1 of 7" | Y: nothing looks wrong, though the Password box is blank | Y: fill in, "Connect and check the key", but the button looks dimmed (disabled, no reason given) |
| Step 6 "Copying to your PC" (Slow) | Y: heading + "BG-SRV-UK-01" | Y: "60%, 31 of 53 files done" | Y: "Slow connection, still working" | P: top tabs ticked up to 5; file groups listed, but not what comes next | P: banner says working; the "Can't be read yet" row stays amber | P: no next action needed; "Stop" is available but nothing says whether to use it |
| Step 6 "Still waiting for data" (Quiet) | Y | Y: "Still waiting for data" | P: only "Blackbox" row | P | P: "The link is slow, not broken" is a claim, not a check | P: "Wait up to 3 minutes", but no countdown, only "Last data 48 s ago" |
| Step 6 "Copy may be stuck" (Stuck / Connection drops mid-copy) | Y | Y | P: banner on Blackbox, no file named other than "0 B of 2.1 MB" | P | N: amber | Y: "Resume the copy" button |
| Step 6 "Copy was cut at 20 minutes" (Limited) | Y | Y: "Stopped at the time limit" | N: none | P | P | Y: "Resume the copy" |
| Step 6 "Copying stopped" | Y | Y | N | P | Y | Y: "Resume the copy" |
| Step 6 "Copied to your PC" (Done) | Y | P: "✓ Done", "53 of 53 files done", but SQL row says "– Left out" | P: SQL row only, with no explanation here | P | N: green check and 53 of 53 hide a file that was not copied | Y: "Continue" |
| Step 6 "Copy finished, 1 file failed" (Retry file) | Y | Y | Y: the exact file and reason | Y | Y | Y: "Retry file" |
| Step 6 after pressing "Retry file" in the page | Y | N: screen flipped to "Copy finished", "53 of 53", "▲ Done, some files not copied" within a fraction of a second, no sign of a retry | P: only SQL "Not copied" left | N | P | P: "Continue" or "Leave it out" |
| Step 7 "In your timeline" | P | Y: "What you got 53 files", "What was left out" | Y: ERRORLOG; if retry skipped, the failed file is listed here too, with no retry | P: tab 7 | P | Y: "Use in the timeline" (opens a dialog; "Add to the case") |
| Step 4 "Connecting to your machines" with "app-03 does not answer" | P | P: "× No answer" appears at the far end of the "Other machine checks" row | P: no machine named next to it | P | N | Y: "Continue with 1 machine" |
| "Review copied files" dialog (titled "Files copied to your PC") | P | Y: list of files | N | N | N | Y: "Close" |

## Scan test
Takeaway in one sentence: A 7-step wizard, I'm on step 1, I have to pick between a Linux and a Windows "Salt master" and type an address, port, user and password.
Scan or read: scan (on step 1). On step 6 the large "60%" and green bar scan, but the banner meaning has to be read.
Visual or wall of text: Visual on both step 1 and step 6. Heaviest block of text: the "Show files" file lists (up to 52 file names in a row), and on the "Check access" panel a paragraph plus command lines (about 100 words).
Rough words on first screen: ~125 (about 100 without the preview bar).

## Findings
1. [major] [wrong-signal] Step 6 "Done" state: heading "Copied to your PC", "100%", "53 of 53 files done", "✓ Done" on top, while the SQL Server logs row says "– Left out"
   Expected: A clear "all files copied" or a clear "1 left out".
   What I saw / thought: Everything is green; I would have thought everything copied. Only on step 7, "What was left out: ERRORLOG", did I learn otherwise.
   Why it lost me: The result sentence contradicts the row below it, and the reason is on a later screen.
2. [major] [hidden-state] Step 6 "Retry file" button in the "Copy finished, 1 file failed" state
   Expected: Some sign the file is being re-copied (percent, spinner, "Retrying...").
   What I saw / thought: About 0.3 s later the heading, banner and numbers all changed ("Copy finished", "Done, some files not copied"), with no sign a retry ran or succeeded. The failed-file text vanished.
   Why it lost me: I can't tell if my press did anything or if this is a new result.
3. [major] [no-next-step] SQL Server logs row: "▲ Can't be read yet" / "ERRORLOG · Unravis cannot read this log file yet." and "Leave it out" button
   Expected: Why it cannot be read and what I can do (or confirmation that nothing can be done).
   What I saw / thought: "yet" suggests it will become readable; "Leave it out" is the only action and it does not say what leaving out costs.
   Why it lost me: Unclear whether I should wait, fix something, or ignore. Same row also says "▲ Not copied" at the end, and "Size unknown" at step 5.
4. [major] [disconnected] Step 6 "Copying stopped": progress drops after Stop (65.6 MB / 66% down to 63.6 MB / 64%), while the text says "Every file already copied is kept."
   Expected: Numbers stay or go up.
   What I saw / thought: Percent and MB fell with no message about the half-copied file being thrown away.
   Why it lost me: Makes me doubt the "kept" promise.
5. [major] [no-next-step] Step 6 Stopped / Limited / Stuck: "steps still to come"
   Expected: A line like "19 files left, then step 7".
   What I saw / thought: Only the tab strip at the top ("7 In your timeline") hints at what is left. In Limited and Stopped states the Blackbox row shows no remaining file or count.
   Why it lost me: I cannot say what the rest of the copy will do.
6. [major] [other] Step 6 buttons "Stop" and "Resume the copy" (Quiet vs Stuck)
   Expected: One consistent path.
   What I saw / thought: Quiet text says "press Stop, then Resume the copy" but Resume is not visible until I press Stop. Stuck says "Press Resume the copy" while a red "Stop" is next to it. "Stop" has no confirmation and no explanation of what it will do (nothing says Stop keeps files).
   Why it lost me: Two different instructions for nearly the same situation; the red Stop button reads as destructive.
7. [major] [hidden-state] Step 6 "Back" while copying
   Expected: A warning or confirmation.
   What I saw / thought: "Back" took me to step 5 ("What these machines have"). Jumping back to step 6 showed the copy at 60% again from an earlier point (it seemed to restart).
   Why it lost me: I cannot tell whether leaving cancelled the copy.
8. [minor] [disconnected] "Review copied files" (step 6, 7): opens a dialog "Files copied to your PC", listing "bb-20261126-09.ndjson" ... with no status, no failed file, no way to open one
   Expected: A list matching "Show files".
   What I saw / thought: A second list with less information than "Show files" (which has Done/Copying/Waiting).
   Why it lost me: Two buttons for similar lists; the dialog also has no hint what to do with it.
9. [minor] [too-much-text] Step 6 per-group "Show files" lists, Blackbox 52 rows of "bb-2026…ndjson ✓ Done 2.1 MB"
   Expected: Short summary or just non-Done rows.
   What I saw / thought: A wall of near-identical lines, all "✓ Done".
   Why it lost me: Hard to find the one that matters. Could be "show only problems / waiting" or a count.
10. [minor] [jargon] "Last data 2 s ago", "Salt master", "Key file (optional)", "Password (like PuTTY)", "ERRORLOG", ".ndjson", "Blackbox", "IIS logs", "SQL Server logs", "Jump host", "UTC"
    Expected: Plain words or a '?' help.
    What I saw / thought: I understood none of these without outside knowledge.
    Why it lost me: Words I could not explain are listed below.
11. [minor] [too-much-text] Same sentence repeated: "Every file already copied is kept." (Stuck, Limited, Stopped), "Copied files are kept" (Stopped banner AND the Blackbox row), "Big copies stop after 20 minutes. Press Resume the copy…" (step 5)
    Expected: Said once.
    What I saw / thought: Banner and row repeat the same status three times in the Stopped state.
    Why it lost me: Noise; the Blackbox row text wraps into three lines.
12. [minor] [disconnected] File counts: step 5 "Blackbox 52 files, IIS 1 file, SQL 1 file" (54 in total) vs step 6 "of 53 files"; Retry state "52 of 53" then "53 of 53" after retry; step 7 "53 files" in the Done state but "52 files" after Leave it out; Retry state shows "Blackbox × Failed 98.5 MB" while 98.0 MB is copied
    Expected: Numbers that add up.
    What I saw / thought: I could not reconcile them.
    Why it lost me: I can't tell if a file is missing.
13. [minor] [other] Step 1 and the "Try a problem" toggles: bottom bar buttons "app-03 does not answer" and "Connection drops mid-copy" did nothing on step 1 and gave no feedback (I only saw an effect on step 4 and 6)
    Expected: A sign that something changed.
    What I saw / thought: "Connection drops mid-copy" just becomes the same screen as "Stuck". "Copy state" buttons also jump me to another step (e.g. "SQL left out" took me to step 7; "Done" can flip back).
    Why it lost me: I could not tell what a toggle changes or whether it applied.
14. [minor] [wrong-signal] Step 1 "Connect and check the key" (dimmed) while the Password field is empty; "Straight to one server (later)" card (greyed, not clickable); "Password (like PuTTY)" / "Key file (optional)" toggle
    Expected: A reason for dimming; a clear "not available".
    What I saw / thought: Disabled button gives no message; the toggle looks like a progress bar on mobile (green half-bar).
    Why it lost me: Unclear what is missing and what is clickable.
15. [minor] [hidden-state] Step 4: I chose 2 machines (BG-SRV-UK-01 and app-03) but step 4 listed only BG-SRV-UK-01 and said "Continue with 2 machines"; with the problem on, "× No answer" appeared and the button changed to "Continue with 1 machine" after a few seconds
    Expected: One row per chosen machine.
    What I saw / thought: A machine I picked was not on the list.
    Why it lost me: Unclear which one failed.
16. [minor] [other] Mobile 390x844: the preview bar and the "Jump" buttons fill about half the screen, hiding the lower part (Password field on step 1; the Retry file button on the failed-file screen)
    Expected: The Retry file button visible.
    What I saw / thought: In the "Copy finished, 1 file failed" state the Blackbox row is cut by the bar; I would not find "Retry file".
    Why it lost me: Cannot reach the one action. The header also drops "Case: Payroll slowdown" on mobile.
17. [minor] [no-next-step] Step 7 "In your timeline": a failed file (if you press Continue without retry) is listed under "What was left out" as "bb-20261128-11.ndjson · × Failed", but with no retry button and no hint to go back; "Use in the timeline" opens a dialog titled the same as the button, with "Add to the case", then a toast "Added to Payroll slowdown, 24 Nov" with "Open the timeline"
    Expected: A way to retry from here, and clear wording.
    What I saw / thought: Retry only exists on step 6.
    Why it lost me: "In your timeline" is both the step name and the page title, but nothing is yet in the timeline until the dialog.
18. [minor] [hidden-state] Step 6 Resume from Stuck/Limited/Stopped: the page jumps to "↓ Slow connection, still working" with no "resumed" message
    Expected: A short confirmation of what resumed (which file).
    What I saw / thought: Looks the same as the first state.
    Why it lost me: I could not tell my press did something.

## Balance
Too wordy; the three worst places: (1) step 6 file lists under "Show files" (52 rows) and the "Review copied files" dialog; (2) the repeated "kept" sentences across banner, row and body in the Stopped/Stuck/Limited states; (3) the "Check access" panel on step 3 (commands plus a long "What good looks like" paragraph). Step 6 itself otherwise is readable (large percent, bar, banner).

## Words I could not explain
Salt master: step 1 cards and address field
Managed machines: step 1 card ("Pick managed machines.")
PuTTY: "Password (like PuTTY)"
Key file / Fingerprint / ssh-ed25519 / SHA256: step 1 and 2
Jump host: preview bar (and step 1 route)
Blackbox: step 5, 6, 7 group name (what it records is never said)
IIS logs, SQL Server logs, ERRORLOG: step 5, 6, 7
.ndjson, manifest.json: file names
UTC: "last sample 28 Nov, hour 11 UTC"
Last data 2 s ago: step 6 chip
Pulled copy: step 7
"Can't be read yet" / "Not copied" / "Left out": three words for the SQL row
"Leave it out": button on SQL row
Accepted / salt-key / manage.status / test.ping: Check access panel
Waiting (machine status): step 3, "new-04 Not known yet"

## Outside knowledge used
- That "Stop then Resume" means pausing a copy that can pick up where it left off (the Stuck/Quiet banners implied it but never said whether Resume restarts the file or continues it).
- That a "Salt master" is a central server that other servers are listed under; that "Linux" vs "Windows" refers to that machine, not mine.
- That a percentage drop after stopping probably meant a half file was discarded (not stated).
- That "fingerprint" means a server's ID, and that comparing it with an admin's is a safety check (partly explained at step 2).
- That ".ndjson" and "ERRORLOG" are log files and that "IIS" and "SQL Server" are Microsoft products.
- What "Case" and "timeline" are, partly from the dialog line "A case is where you keep one investigation".
