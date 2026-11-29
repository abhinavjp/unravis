Cost: about 140k tokens, about 14 min

GOLDFISH REVIEW, round 1
Reviewer: claude-sonnet-5-5, effort: medium

## Tasks
1. Partly: The 7-step bar ("1 Connect" to "7 In your timeline"), "You are here: step 1 of 7", and the big button "Connect and check the key" gave me the order. It fails at the very start. The big button is dimmed and I got no reason why. Only after I typed in the unlabeled-looking "Password" box did it light up. "Where is the data?" gives three cards, and I could not tell which to pick. "Salt master on Linux" and "Salt master on Windows" both say only "Pick managed machines."; "Straight to one server (later)" is greyed. The form is pre-filled with "salt-master-01.corp.example" and "svc-unravis". Step 3 never says which machines relate to my case ("Payroll slowdown"). Only "BG-SRV-UK-01" is pre-ticked, with no reason. I had to guess the pick. Steps 4 to 7 were clear after that.
2. Partly: Evidence it is working: "↓ Slow connection, still working", "Last data 2 s ago", the MB counter rising, "288 KB/s", "about 22 min left". Evidence against: the big "41%" and later "81%" did not follow the MB figure (205.1 of 432.1 MB is 47%, yet the screen said 81%). "Slow link. Waiting keeps your progress." is a clue but not an instruction. The Quiet state says "Still waiting for data" and "Wait up to 3 minutes for more data." No countdown is shown, and "Last data 48 s ago" does not tick. The Stuck state says "▲ Copy may be stuck / Continue keeps every file already copied." with "Continue" and "Stop" buttons. It never says why or how sure it is. The Slow estimate (about 22 min) is longer than the 20-minute cut-off shown on step 5, and nothing links the two. I had to guess.
3. Partly: Done state: "Copied to your PC", "100%", "53 of 53 files done", "SQL Server logs – Left out", and "Continue". Limited state: "Copy was cut at 20 minutes", "What you got 33 files", "What wasn't copied / ERRORLOG: ▲ Can't be read yet / Unravis cannot read this log file yet." Not got and why: the SQL log, "cannot read this log file yet". That is the only reason given. It never says whether this is permanent or what I can do. Next steps: "Continue" (step 7), then "Use in the timeline", pick a case, "Add to the case", then "Open the timeline". That button did nothing visible; it only closed the box. Where the files sit on my PC is never shown. "Show files" says only "On the server: D:\UnravisBlackbox". I could not look at the data for real.

## Story test
| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| First screen "Where is the data?" (step 1 of 7) | Y (breadcrumb "Case: Payroll slowdown, 24 Nov / Servers / Get data from a server") | N: nothing yet | Dimmed "Connect and check the key"; no reason shown | Y: 7-step bar | P: no way to tell if the pre-filled address is right | P: type the password; not told |
| Step 2 "Is this really your server?" | Y | N | The "I compared..." tick box gates the button; "Trust it and list the machines" is dimmed with no message | Y | N: fingerprint check needs a person I have to contact | P: tick the box. A goldfish ticks it without comparing anything |
| Step 2, "How to check the key" open | P | N | none | Y | N | P: two commands to run or send to an admin |
| Step 3 "Which machines do you want data from?" | Y | N | Offline and Waiting rows have disabled tick boxes, no reason | Y | P | Y: "Connect to 1 machine" (clicking a name does not tick; only the small box works) |
| Step 4 "Connecting to your machines" | Y | P: "Ready" per machine | none | Y: four check lines | Y: "Ready" | Y: "Continue with 3 machines" |
| Step 4, "Try a problem: app-03 does not answer" | P | P: header still says "Connecting to your machines" | Hidden in collapsed "Other machine checks × No answer"; open it for "No answer in 20 seconds. Nothing was changed on the machine." | P | N | P: "Try again" or "Continue with 1 machine", both visible only after expanding |
| Step 5 "What these machines have" (closed) | P | N | "Can't be read yet" on SQL logs; button says 432.1 MB but only 98.5 MB is visible | N: other machines are hidden | P | Y: "Copy 432.1 MB to my PC" |
| Step 5, "Copy options" open | P | N | none | N | N | Y but heavy |
| Step 6 "Copying to your PC" (Slow) | Y | Y: "Slow connection, still working" | none | P: rows lack machine names | P: % does not match MB | N: no instruction |
| Step 6 Quiet | Y | P | none | P | P | N: only "Wait up to 3 minutes" |
| Step 6 Stuck / "Connection drops mid-copy" | Y | P: "Copy may be stuck"; the words "connection dropped" never appear | Blackbox row "0 B of 1.2 MB" | P | N | P: "Continue" (does it resume? unclear) |
| Step 6 Stopped | Y | Y: "Copying stopped / Copied files are kept." | none | P | P | P: "Continue" |
| Step 6 Limited "Copy was cut at 20 minutes" | P: footer says "step 7 of 7", the highlighted tab is "7 In your timeline" while the screen is the copy screen | Y | SQL not read | P | P | Y: "Continue" |
| Step 6 Done "Copied to your PC" | P: shows "BG-SRV-UK-01" only, though I chose 3 machines | Y | SQL "Left out" while the headline says Done | Y | P | P: "Continue" |
| Step 6 Retry file ("Copy finished") | P | N: headline "Copy finished" and "✓ Done" sit above a "× Failed" row | The "bb-20261128-11.ndjson" row | P | N | Y: in-row "Retry file" |
| Step 7 "In your timeline" | P: tab and title repeat each other | Y: "What you got 53 files" | none | Y | P | Y: "Use in the timeline" |
| "Use in the timeline" box, then "Added to Payroll slowdown, 24 Nov" | Y | Y | none | P | Y | Y but dead end: "Open the timeline" opened nothing |
| Route "Jump host" (preview strip) | P: "You are here: step 1 of 5" | N | none | P | P | P |

## Scan test
Takeaway in one sentence: A 7-step wizard to copy server files, I am on step 1 asking where the data is, with three choice cards and a login form.
Scan or read: scan on step 1; read on steps 5 and 6.
Visual or wall of text: Step 1 and step 3 scan well (cards, table with coloured status). Step 5 "Copy options" and the "Check access" and "How to check the key" panels are walls of text. Step 6 scans well (big percentage, bar, coloured states).
Rough words on first screen: about 115 (at 1440x900, preview strip included).
Heaviest block: "Copy options" on step 5, roughly 450 words of per-machine tables, "How to send it", "Sent through Salt", the 8-hour explanation and the background-fetch text. Next heaviest: "Check access", the sudo command list.

## Findings
1. [blocker] [hidden-state] Step 5, collapsed "Copy options" section
   Expected: the machines I chose (web-01, app-03) listed next to the machine already shown.
   What I saw / thought: only "BG-SRV-UK-01" is visible. web-01 and app-03 appear only after opening "Copy options". The button says "Copy 432.1 MB to my PC" while the visible rows add to about 98.5 MB.
   Why it lost me: I would copy 4 times more data than I can see. The what-to-copy choices for two machines are hidden under an options label.
2. [blocker] [no-next-step] Step 7 box "Added to Payroll slowdown, 24 Nov", button "Open the timeline"
   Expected: the timeline opens with the data.
   What I saw / thought: the box closed and nothing else changed.
   Why it lost me: I cannot "look at it", which is the goal of task 3. There is also no word on where the files sit on my PC.
3. [major] [wrong-signal] Step 6 "Retry file" state: headline "Copy finished", green "✓ Done", "98%"
   Expected: a clear "one file failed" headline.
   What I saw / thought: the headline and green tick say finished and done; the failure "× Failed ... The connection dropped while copying." sits inside the Blackbox row.
   Why it lost me: I would trust the headline and walk away with a missing file.
4. [major] [wrong-signal] Step 6 progress block, Slow state: "41%" then "81%" while "58.8 MB of 432.1 MB" rose to 205.1 MB
   Expected: percent consistent with MB.
   What I saw / thought: the percentage froze at 81% while MB and "about 14 min left" changed. "Last data 2 s ago" was shown for a long time.
   Why it lost me: I cannot trust any figure, which defeats task 2.
5. [major] [no-next-step] Step 6 "↓ Slow connection, still working" and "◷ Still waiting for data / Wait up to 3 minutes for more data."
   Expected: what to do and when.
   What I saw / thought: no countdown, and the Quiet and Stuck lines do not tell me what causes it. No threshold for "stuck" is given on the screen.
   Why it lost me: I still do not know if I should wait or press "Stop".
6. [major] [jargon] Step 6 buttons "Continue" in Stopped, Stuck, Limited and Done
   Expected: one meaning.
   What I saw / thought: in Done it moves to step 7; in Stuck, Stopped and Limited it resumes the copy. The text beside Limited says "Continue to pick up where it stopped."
   Why it lost me: same word, two actions. I could not predict whether I leave the page or resume.
7. [major] [hidden-state] Step 4 problem state "app-03 does not answer"
   Expected: the headline or the row shows the failure.
   What I saw / thought: headline stays "Connecting to your machines"; BG-SRV-UK-01 is green "Ready"; the only hint is "× No answer" beside a collapsed "Other machine checks". "Try again" shows only when expanded.
   Why it lost me: I could click "Continue with 1 machine" and not notice app-03 was dropped.
8. [major] [outside-knowledge] Step 2 "Is this really your server?", tick box "I compared this with the fingerprint from my server admin"
   Expected: what a fingerprint is and why it matters.
   What I saw / thought: "SHA256:Zk3Hn1c0..." with a two-line command block (ssh-keyscan, ssh-keygen).
   Why it lost me: I would tick it without comparing. The commands say "In PowerShell" and "on the server itself", and I know neither.
9. [major] [disconnected] Step 1 first screen: "Salt master on Linux" and "Salt master on Windows"
   Expected: a way to choose.
   What I saw / thought: both say "Pick managed machines." Switching changed nothing on the form (the port stays 22). No word explains "Salt master". "Straight to one server (later)" is greyed, yet the preview "Jump host" button opens that route with "step 1 of 5".
   Why it lost me: I guessed. The "(later)" card looks disabled but is not dead.
10. [major] [no-next-step] Step 1 "Connect and check the key" (dimmed) and step 2 "Trust it and list the machines" (dimmed)
   Expected: a hint on what is missing.
   What I saw / thought: no message; clicking does nothing.
   Why it lost me: looks broken until I guess the password or the tick box. On the 390px screen the dimmed button looks the same bright green as an active one.
11. [major] [too-much-text] Step 5 "Copy options", incl. "How to send it", "Sent through Salt 263.1 MB", "zstd level 1", "Text is sent as base64, which adds about a third.", "Assumes 1.5 MB/s. Not measured yet."
   Expected: a few choices.
   What I saw / thought: a spec sheet. Text like "Auto / Always squeeze / Never squeeze" is unexplained.
   Why it lost me: too heavy; hides the machines (see 1).
12. [major] [disconnected] Step 6 Done and step 7, header "BG-SRV-UK-01"
   Expected: the 3 machines I chose.
   What I saw / thought: only one machine appears in Done, Limited, Stopped and step 7, though step 4 and 6 say "3 machines".
   Why it lost me: I do not know if the other machines' data arrived. Rows read "Blackbox 98.5 MB" with no machine name.
13. [major] [wrong-signal] Step 3 machine rows (e.g. "web-01")
   Expected: clicking a row ticks it.
   What I saw / thought: only the small box works; "edge-03 Offline" and "new-04 Waiting" boxes are disabled with no explanation.
   Why it lost me: looks clickable, is not; no reason for disabled rows.
14. [minor] [disconnected] Limited state: footer "You are here: step 7 of 7" and highlighted tab "7 In your timeline" on the copy screen
   Expected: step 6.
   What I saw / thought: mismatch between bar and screen.
   Why it lost me: I thought I had moved on.
15. [minor] [disconnected] Step 7 box "Use in the timeline" with a "Case" dropdown
   Expected: the case from the header ("Payroll slowdown, 24 Nov").
   What I saw / thought: asked to pick the case again; step 5 also asked "What is this for? For a case / Not for a case".
   Why it lost me: repeated choice, unsure whether they differ.
16. [minor] [too-much-text] Step 7 "In your timeline" heading plus the step-bar label "7 In your timeline", and "Blackbox saves each machine separately. Logs stay under Files."
   Expected: one title.
   What I saw / thought: repeated title; the second sentence needs outside terms ("Files").
   Why it lost me: noise.
17. [minor] [too-much-text] Step 4 "Check access" and step 2 "How to check the key": up to 11 lines of commands, plus "What good looks like..." paragraphs of 40+ words
   Expected: a short note.
   What I saw / thought: sudo salt, test.ping, Get-ChildItem, ls -l.
   Why it lost me: unreadable to me; fine as a hidden panel, but nothing says to whom to send them beyond "Copy a note for your IT admin".
18. [minor] [jargon] Step 6 "Review copied files" dialog "Files copied to your PC"
   Expected: where on my PC.
   What I saw / thought: 53 filenames and sizes. No path, no "open folder". Also available during copying, with no explanation of what it shows then.
   Why it lost me: does not help me look at the files.
19. [minor] [hidden-state] Step 6 "Stop" button
   Expected: confirmation.
   What I saw / thought: it stops instantly, no warning that "Continue" will bring it back.
   Why it lost me: unsure if the choice is reversible; I only learned from the new text "Copied files are kept."
20. [minor] [other] 390x844 first screen
   Expected: case name and full form.
   What I saw / thought: header drops "Case: Payroll slowdown, 24 Nov"; "How you sign in" toggle is cut; the Password box is under the sticky "Connect and check the key" bar.
   Why it lost me: I cannot see the field I must fill.
21. [minor] [jargon] "Pulled copy, last sample 28 Nov, hour 11 UTC" in step 7
   Expected: plain time.
   What I saw / thought: "Pulled copy", "sample", "hour 11 UTC".
   Why it lost me: I cannot tell what this means for my data.

## Balance
too wordy; worst places: (1) step 5 "Copy options" panel, (2) "Check access" and "How to check the key" command panels with long "What good looks like" paragraphs, (3) step 6 status lines duplicated in headline, row and note (e.g. Stopped, Slow). Step 1 and step 3 are about right.

## Words I could not explain
Salt master: step 1 card titles and address label
Managed machines: step 1 card body
Fingerprint / ssh-ed25519 / SHA256: step 2
Blackbox: step 5, 6, 7 (never said what it is)
IIS logs, SQL Server logs, ERRORLOG, Redis logs: step 5 and 6
Windows event logs: step 5
squeeze / zstd / base64: "How to send it", step 5
Pulled for each item / Investigation window / Reference range: step 5
Pulled copy, last sample, hour 11 UTC: step 7
Accepted / ping answers True: "Check access" note
Jump host: preview strip and route
Files from other machines: step 6 collapsed section
.ndjson / manifest.json: file lists
Password (like PuTTY): sign-in toggle
Left out vs Not copied vs Can't be read yet: three words for the SQL log across states

## Outside knowledge used
That a fingerprint is checked against a trusted source before accepting. That Salt is a server-management tool. That PowerShell and sudo commands are run by an admin, not me. That IIS and SQL Server are Microsoft server software. That "ndjson" files are recordings. That a copy that cuts at 20 minutes can be resumed (told only in small text on step 5).
