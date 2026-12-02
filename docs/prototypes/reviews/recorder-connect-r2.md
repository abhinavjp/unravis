Cost: 126563 tokens, 8 min

GOLDFISH REVIEW, round 2
Reviewer: claude-sonnet-5-5, effort: medium

## Tasks
1. Partly: I can follow it only through the second half. Path: first screen has no Redis wording. Click top "Blackbox", then the card's "Open status" (chip "Redis needs a sign-in"). Dialog warns "The recorder is working normally, but it cannot read Redis yet." Scroll down to "Connect the recorder", "Redis ○ No access". Step "1. Make the recorder's own read-only user / Do this next", press "Show the script", copy, "Open redis-cli on the computer that runs Redis (the Redis command window), sign in as a user who can add users, and paste the script. Change CHOOSE_A_PASSWORD to the password you choose. Keep the > in front." Then "I ran the script" (a button that only appears after "Show the script"). Then "2. Give the recorder the password": type it, "Save for the recorder". It then says "Testing on the server..." and ends with Redis chip "✓ Works", "Access works", "Nothing more to do. The recorder reads Redis now.", banner "✓ The recorder is working normally. Nothing to do about the recorder." What failed me: I do not know what redis-cli is, where to open it, or which user "can add users" (outside knowledge). Nothing says step 2's password must be the same one I put in the script. A "Last reading: 12:04" never changes, so I cannot tell if readings really resumed. The tour pop-up covers the dialog on arrival.
2. Partly. Mongo on this server: same 3 steps. It uses "Script to run in mongosh". The password is not edited in the script: "mongosh asks you for the password; you choose it." Its extra problem state is "✕ Too many rights", where Redis has "too old (before version 6)". Nothing says why the two differ (my guess: different tools). Redis on the other server (UK-01, "other PC"): step 1 is the same script, with "On UK-01:" added. Step 2 has no password box. It says "This server is not this PC, so the password is typed on that server and never sent from here. On UK-01, open a Command Prompt as administrator and run this one command. It asks for the password:" followed by "Copy command". The reason is stated, but there is no "I ran it" button and no step 2 done mark. Mongo on the other server uses a command ending in set-mongo-password. I never learn where that "unravis-blackbox" command comes from (outside knowledge: assumed installed there). I also do not learn why I pick a password in step 1 and then type a password again in step 2.
3. Partly. Words that answered: "You type it here once. Unravis seals it on this PC, in a locked folder only the recorder can read, and never shows it again. It is not sent anywhere." and "?" text "...It is typed here once and sealed on this PC." Missing: which folder, whether other users of this PC can read it, and what "sealed" means. Also, the script step has me type the password in plain text into a box and into the command window, and the screen does not say who can see that. The password box has no show/hide eye and no "type it twice" check. On the other server: "typed on that server and never sent from here" is clear.

## Story test
| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| First screen (1440x900) | "Start an investigation" with three boxes | Nothing; no problem shown | Not shown. Redis is not mentioned. | None | Yes, by silence | Guess: click "Blackbox" (needs the one sentence "Open Blackbox to check a recorder") |
| Blackbox drawer (right side) | "Blackbox" panel with server cards | Chip "Redis needs a sign-in" on both cards | Redis, but the chip does not say "recorder cannot read" | None here | No (chip) | "Open status" (obvious) |
| Server dialog, Redis no access (tour auto-opens) | "BG-SRV-UK-01 Running this PC", status then "Connect the recorder" | Banner: recorder works but cannot read Redis | Redis, below the fold, under 8 rows of unrelated facts | 1-2-3 inside Redis, below | Partly: "working normally" plus warning icon | Scroll down; the tour says "Open one" |
| Script shown | Same dialog, Redis step 1 | Script box and two paragraphs appear | Step 1 | Copy, run elsewhere, edit password, "I ran the script" | Unclear | "I ran the script" |
| After "I ran the script" | Step 2 now "Do this next" | Step 1 "✓ Marked as done" (just my word) | Step 2 | Type password, Save | Unclear | Type and Save |
| After Save | Step 2/3 | "Testing on the server..." then "✓ Works", "Saved. Access works." | None | Done | Yes | Nothing; banner also turns green |
| Refused ("The server refused the password") | Redis "✕ Refused" | "Save the right password in step 2. Then check again." | The password I typed or the one set in the script | Step 2 | No | Type again; no hint what "right" means or how to fix a mismatch |
| Unreachable | Redis "⚠ Unreachable" | "Cannot reach Redis on this server. Start it on the server (Windows: Services; Linux: its service)" | Redis is off or blocked | Start it, then step 3 | No | Check again; the top "Check again" button looks identical |
| Too old | Redis "⚠ Redis is too old for its own user (before version 6)" | Warns the main password "can do more than read" | Redis version | "I have it", then the password | Ends in "Nothing more to do" with no leftover warning | Ask whoever runs the server (outside knowledge) |
| Mongo "Too many rights" | Mongo collapsed ("Show ▸") but red | "signed in as appadmin, which can write." | Mongo, hidden under a collapsed row | Steps 1-3 | Banner says "cannot read Mongo yet", yet it reads (as appadmin) | Open Mongo yourself; nothing says appadmin came from |
| Other PC (UK-01) Redis | Dialog "UK-01 Running other PC" | Same, but step 2 is a command, no password box | Redis | Script, then command on UK-01 | Check works with no "I ran it" step | "Copy command", then "Check again" |
| Nav items (Explain simply, Servers, AI access, Glossary, rc.69, UTC, Theme) | Same first screen | Only a toast at the bottom: "Not part of this prototype. The real app does this." | n/a | n/a | n/a | Dead ends |

## Scan test
Takeaway in one sentence: Unravis is a page for starting or opening an investigation, with nothing telling me anything is wrong with a Redis recorder.
Scan or read: scan (first screen); the server dialog was read, not scanned.
Visual or wall of text: First screen is visual. The server dialog is a wall: Heaviest block is the status paragraph plus the 7-row fact table plus "Connect the recorder" with the repeated "You type it here once. Unravis seals it on this PC..." paragraph (repeated in the "?" popup and in every Redis/Mongo block). With the script shown, the "Open redis-cli on the computer that runs Redis..." paragraph (36 words) is the densest.
Rough words on first screen: ~60 (about 280 once the dialog and tour are open)

## Findings
1. [major] [no-next-step] First screen at 1440x900 (no mention of Redis or the recorder problem)
   Expected: Some pointer to where the unreadable Redis is.
   What I saw / thought: Only "Blackbox records how servers are doing. Open Blackbox to check a recorder or see what happened." I clicked "Blackbox" by luck, then "Open status".
   Why it lost me: The path starts from a guess.
2. [major] [hidden-state] Server dialog, "Connect the recorder" is below the fold
   Expected: The warning to point to the fix.
   What I saw / thought: Banner "cannot read Redis yet" has "Open charts" but no link to the fix. I had to scroll past 8 rows of facts. On a 390px screen the tour pop-up sits over step 2.
   Why it lost me: The fix is not near the warning.
3. [major] [outside-knowledge] Step 1 paragraph "Open redis-cli on the computer that runs Redis (the Redis command window), sign in as a user who can add users, and paste the script."
   Expected: Where to click, what to type.
   What I saw / thought: "redis-cli", "sign in as a user who can add users" and "computer that runs Redis" are assumed. For other PC, "Command Prompt as administrator" is also assumed.
   Why it lost me: A first-timer cannot do step 1.
4. [major] [disconnected] Step 1 "Change CHOOSE_A_PASSWORD to the password you choose" versus step 2 "Password for the recorder"
   Expected: "Use the same password in both."
   What I saw / thought: I type a password twice, in two places, with no statement that they must match. On Mongo it is the other order (mongosh asks), and on the other PC step 2 is also a prompt.
   Why it lost me: A mismatch gives "The server refused the password".
5. [major] [wrong-signal] Banner and chips, "⚠ The recorder is working normally, but it cannot read Mongo yet." with Mongo "✕ Too many rights" and drawer chip "Mongo needs a sign-in"
   Expected: "It reads Mongo using an account that can write; make it its own."
   What I saw / thought: The text says it cannot read, but the red row says it signs in as appadmin. "appadmin" has no origin.
   Why it lost me: Banner, chip and row disagree; wrong action risk.
6. [major] [hidden-state] Mongo row "✕ Too many rights" with "Show ▸" (collapsed)
   Expected: The one with the problem to be open.
   What I saw / thought: Redis (fine) was open, Mongo (red) collapsed.
   Why it lost me: I missed the problem until I opened it.
7. [major] [wrong-signal] "I ran the script" button and "✓ Marked as done"
   Expected: A real check.
   What I saw / thought: The button marks step 1 done on my say-so. Step 2 stays "Waiting for step 1", with a disabled password box, until I press it. The button is hidden until I press "Show the script".
   Why it lost me: Someone who runs the script and never clicks stays stuck.
8. [major] [outside-knowledge] Other PC, step 2: "unravis-blackbox set-redis-password" / "Copy command"
   Expected: Where this command comes from.
   What I saw / thought: Assumed installed on that server. There is no "I ran it" mark, and step 3 "Check again" gives "Access works" in the prototype. Whether anything else must be done is not stated.
   Why it lost me: I do not know if the command ran.
9. [minor] [other] Server names "BG-SRV-UK-01 (this PC)" and "UK-01 (other PC)"
   Expected: Clearly different names.
   What I saw / thought: Both end UK-01; the dialog subtitle says "Found on UK-01".
   Why it lost me: I wasn't sure which server the message applied to.
10. [minor] [no-next-step] Refused state: "Save the right password in step 2. Then check again."
    Expected: Why it was refused and how to find the right one.
    What I saw / thought: It says the password is wrong, but not which one or how to fix the user from step 1.
    Why it lost me: A loop with no exit.
11. [minor] [other] Two "Check again" buttons (top status, step 3)
    Expected: One, or different labels.
    What I saw / thought: Same label; I could not tell if they do the same.
    Why it lost me: Ambiguous.
12. [minor] [too-much-text] Step 2 paragraph "You type it here once. Unravis seals it on this PC, in a locked folder only the recorder can read, and never shows it again. It is not sent anywhere." (shown in every block) and the "?" popup saying the same
    Expected: Say once.
    What I saw / thought: Repeated, 30+ words each time.
    Why it lost me: Noise; "sealed", "locked folder" not explained or located.
13. [minor] [wrong-signal] "Copy script" / "Copy undo script" with no confirmation
    Expected: "Copied" (the other PC's "Copy command" shows "Copied.").
    What I saw / thought: No sign anything happened.
    Why it lost me: Inconsistent.
14. [minor] [disconnected] "Step 9: Host and network" and "Step 9: choose the windows to read" at the foot of the same dialog; "Open charts"
    Expected: Related content only.
    What I saw / thought: Unrelated date pickers and a "Step 9" label colliding with steps 1-3. Open charts goes to a different screen with a "Got it" help.
    Why it lost me: I wondered if Redis needed those too.
15. [minor] [dead-end] Top nav "Explain simply", "Servers", "AI access", "Glossary", "rc.69", "UTC", sun icon (theme)
    Expected: Something.
    What I saw / thought: Only a toast "Not part of this prototype. The real app does this." The icon-only buttons in the yellow "Prototype controls" bar have no labels. The theme button did not switch light/dark.
    Why it lost me: Looks clickable; does nothing (I could not test dark).
16. [minor] [wrong-signal] Too-old state ending "Nothing more to do. The recorder reads Redis now." and banner "✓ ... Nothing to do about the recorder."
    Expected: A reminder it uses an account that can write.
    What I saw / thought: The earlier warning vanishes.
    Why it lost me: False all-clear.
17. [minor] [too-much-text] Tour pop-up "Redis or Mongo was found on this server. Open one to give the recorder its own read-only sign-in (Redis 6 or newer). You choose the password. Until then the recorder cannot read it." (49 words)
    Expected: A shorter nudge.
    What I saw / thought: It dims the dialog on arrival, "1 of 1" with "Back" disabled, and the pop-up opens before I have read anything; on a phone it covers step 2.
    Why it lost me: Blocks the view.
18. [minor] [hidden-state] Step 3 "Testing on the server..." and "Last reading 12:04, 30 Nov"
    Expected: A visible result and time.
    What I saw / thought: After "Works" the Last reading did not change, and Save runs the test itself, so what "Check again" adds is unclear.
    Why it lost me: Cannot confirm readings really resumed.
19. [minor] [other] "Unravis reads your servers. It never changes them." and "The recorder only reads. It never changes anything." versus step 1 asking me to add a user to my Redis
    Expected: One consistent statement.
    What I saw / thought: Slightly contradictory.
    Why it lost me: Mild doubt about safety.

## Balance
too wordy; three worst places: (1) the Step-2 safety paragraph repeated in every block plus the "?" popup; (2) the status panel and 7-row fact table above the fix; (3) the step 1 instruction paragraph and the tour pop-up.

## Words I could not explain
Redis / Mongo: dialog heading and rows
redis-cli, mongosh: step 1 paragraphs
"user who can add users": step 1 paragraph
ACL (in the script box), +slowlog|get, createRole, serverStatus, inprog: script text boxes
"Keep the > in front": Redis script paragraph
sealed / locked folder: step 2 paragraph
Too many rights, appadmin: Mongo row
requirepass: too-old state
"Redis's main password": too-old state
share: "Add one by folder, share or address"
Step 9: label in the same dialog
rc.69: nav chip

## Outside knowledge used
What Redis and Mongo are; what a command window / Command Prompt as administrator is; that a script is pasted into a different window than this app; that the password must match in two places; that Redis 6 introduced separate users; where Windows "Services" is.
