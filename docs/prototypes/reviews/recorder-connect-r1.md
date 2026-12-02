Cost: 190000 tokens, 30 min

GOLDFISH REVIEW, round 1
Reviewer: claude-sonnet-5-5 (Sonnet 5.5), effort: medium

## Tasks
1. Partly: "Redis cannot be read" is not visible anywhere until I open "Open status". On Blackbox the card for BG-SRV-UK-01 only says "▶ Running" and "this PC". Inside the status window the top says "✓ The recorder is working normally. Redis or Mongo below needs your attention." Scrolling to "Connect the recorder" I found "Redis ○ No access / No access yet / Do step 1 first. Then step 2." Steps I took: "Show the script", then "Copy script". The button copied nothing and showed "Select the text and copy it by hand." Then I ran it "in redis-cli as an admin user". It contains ">PASTE_A_PASSWORD" that I have to change by hand. Then "I ran it", which showed "✓ Marked as done". Then I typed a password in "Password for the recorder" and pressed "Save for the recorder". That showed "Testing on the server..." then "Saved. Access works." The Redis pill changed to "✓ Works" and the text to "Nothing more to do. The recorder reads Redis now." How I know it worked: only those words. The same words appeared for the junk password "abc" in the "The server refused the password" state, and "I ran it" proves nothing. The screen never tells me how to open redis-cli, what an admin user is, or where to run it. A real first-timer stalls at step 1.
2. Partly: Mongo on this server shows the same three steps with a different script ("Script to run in mongosh", with "createRole" and "passwordPrompt()"). The text under it says "passwordPrompt() makes mongosh ask for the password. You pick it." It never says why Mongo differs from Redis. The Mongo-only error "The account has too many rights" exists, and the fix text ("Make the recorder its own read-only user in step 1") does not say what to do about the account that already exists. Redis on UK-01 (other PC): step 1 shows the same script with no word about which machine to run it on. Step 2 has no password box. Instead it says "This server is not this PC. Run this one command on it and type the password when asked:" with "unravis-blackbox set-redis-password" and "A password is never sent through remote tools." It does not say where "it" is, which window or program to type the command in, or why the password box is gone. "Check again" there only gave "Checked just now. No password is saved yet. Do step 2." I never saw a way to tell the command had been run. The "Not part of this prototype" line appeared when I used top-level "Check again". "Servers" in the top bar is dead, so I found no server-level place for this.
3. Partly: Words that answer it: "Saved once for this server. It is never asked for again, never shown, and no case uses it." and "A password is never sent through remote tools." and, in the "?" help, "The recorder signs in with an account made just for it. That account can only read health figures". Missing: where the password is stored (this PC? which file? encrypted?), who can see it, and whether it leaves this PC. Step 1 says "Unravis never makes or sees it", yet step 2 has me type it into Unravis. The "Clear" button leads to "Remove the recorder's saved password?" and then "Removed. The recorder has no saved password now." That does not say the Redis user still exists on the server. In the "Too old for a limited user (before version 6)" state I am told to give the recorder Redis's "own password" (via "requirepass"), which is not a read-only user, so it contradicts "The recorder only reads."

## Story test
| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| Start an investigation (first screen) | P | Nothing; three boxes: "Your cases on this computer", "Open with a case code", "Start with your logs" | N/A, nothing says Redis is a problem here | N | Y/P (no signal either way) | Unclear; "Blackbox" in the top bar is not marked as the route for Redis |
| Blackbox drawer (list of recorders) | Y | Two recorders, both "▶ Running"; no Redis hint | Not shown; card gives no warning | N | P (looks fine, is not) | "Open status" (only if I already suspect) |
| BG-SRV-UK-01 status, Redis "No access" | Y | Header says recorder fine but "Redis or Mongo below needs your attention" | "Connect the recorder" > "Redis ○ No access" | Y (1 make user, 2 password, 3 check) | N | "Show the script" |
| Same, after "I ran it" | Y | "Step 1 is done. Now do step 2." | Step 2 | Y | P | Type the password, "Save for the recorder" |
| Same, after Save | Y | "Saved. Access works." | None | Y | Y (but can't verify, since "abc" gives the same) | None shown (no way to see Redis data) |
| Same, after "Clear" | Y | "Remove the recorder's saved password?" then "Removed..." | Redis user left on server, not mentioned | P | P | None |
| Redis "Refused" | Y | "The server refused the password" | Step 2 password | P (step 1 shows "✓ Marked as done") | N | "Save the right password in step 2. Then check again." |
| Redis "Unreachable" | Y | "Cannot reach Redis" | Redis itself, not the recorder | P (badge "Next" is on step 3) | N | "Make sure Redis is running." (how?) |
| Redis "Too old" | P | "Too old for a limited user (before version 6)" | Redis version | P (step 1 retitled "Use Redis's own password") | N | "set it with requirepass in the Redis settings" (where?) |
| Redis "Not found (section hidden)" | P | Whole Redis block disappears; header reads "Nothing to do about the recorder." | n/a | N | Y | None; fine but I can't tell if Redis is missing or just hidden |
| Mongo "No access" / "Refused" / "Unreachable" | Y | Same layout as Redis, mongosh script | Mongo step 1 or 2 | P | N | Same as Redis |
| Mongo "Too many rights" | Y | "✕ Too many rights" | Existing account | P | N | "Make the recorder its own read-only user in step 1" (existing account? unclear) |
| UK-01 (other PC) status, Redis | P | Same as this PC but step 2 shows a command | Step 2 | P | N | Run "unravis-blackbox set-redis-password" somewhere |
| Tutorial pop-up "1 of 1 Connect Redis or Mongo" | P | Covers the Redis header and step 1 | n/a | N | n/a | "Done" |
| "Open charts" | Y | Another full window opens over the status window | n/a | N | n/a | "×" or "Close" |
| Servers / AI access / Glossary / Explain simply / rc.69 / UTC / Theme / Open / Create a new case / Scan this PC / Place a Blackbox / Add one by folder... | N | "Not part of this prototype. The real app does this." | n/a | N | N | None |

## Scan test
Takeaway in one sentence: A page that says "Start an investigation" with three boxes and a "Start the tutorial" button, nothing about servers or Redis.
Scan or read: scan on the first screen (short headings, three boxes). The Redis part itself is read, not scanned.
Visual or wall of text: first screen is clean but the yellow "Prototype controls" bar (when opened) is a wall of text. In the Redis status window the pills ("○ No access", "✓ Works", "✕ Refused", "⚠ Unreachable") are scannable, the numbered step text is not.
Rough words on first screen: 56 (1440x900, bar closed); 299 with "Prototype controls" open.

## Findings
1. [major] [wrong-signal] Blackbox drawer, card "BG-SRV-UK-01 ▶ Running this PC"
   Expected: a warning on the card that Redis or Mongo cannot be read.
   What I saw / thought: only "Running", "Last reading", "Open status". Nothing hinted at the problem.
   Why it lost me: I would not have opened the status window; "Running" reads as all good.
2. [major] [wrong-signal] Status window, top, "✓ The recorder is working normally." followed by "Redis or Mongo below needs your attention."
   Expected: one answer: fine or not fine.
   What I saw / thought: a green tick and "needs attention" in one place; "below" is far down and does not say which (Redis or Mongo).
   Why it lost me: I couldn't tell if the recorder was OK. After success the line turns to "Nothing to do about the recorder."; I was never told that line changed.
3. [blocker] [outside-knowledge] "Script to run in redis-cli" / "Run it in redis-cli as an admin user." (step 1, Redis); "Script to run in mongosh" (Mongo)
   Expected: where and how to open this tool.
   What I saw / thought: no hint of what redis-cli, mongosh or an "admin user" is, which window to open, or on which computer.
   Why it lost me: I cannot do step 1.
4. [major] [no-next-step] ">PASTE_A_PASSWORD" inside the grey script box (step 1, Redis)
   Expected: a plain note: "replace this with your password".
   What I saw / thought: the box is read-only; I have to copy it and edit it somewhere else. The ">" before the word looks like part of the password.
   Why it lost me: I might paste it as is, or type "PASTE_A_PASSWORD" as the password.
5. [major] [wrong-signal] "Copy script", "Copy undo script", "Copy command" buttons
   Expected: text goes to my clipboard.
   What I saw / thought: only "Select the text and copy it by hand." appeared.
   Why it lost me: a button named Copy that does not copy is the first thing I touch.
6. [major] [disconnected] Step 1 text "Pick the password yourself; Unravis never makes or sees it." versus step 2 "Password for the recorder" box and "Save for the recorder"
   Expected: consistent story about who sees the password.
   What I saw / thought: I type the password into Unravis, so Unravis sees it.
   Why it lost me: Task 3 (is it safe) cannot be answered; the two sentences contradict.
7. [major] [outside-knowledge] "Saved once for this server. It is never asked for again, never shown, and no case uses it." (under both password boxes, repeated for Redis and Mongo)
   Expected: where it is stored and who can read it.
   What I saw / thought: "never shown" is not "who can see it"; "no case uses it" uses the word "case" with no meaning here.
   Why it lost me: no answer to "where does it go".
8. [major] [no-next-step] "I ran it" button (step 1)
   Expected: a check that the user exists.
   What I saw / thought: I can click it without running anything; it shows "✓ Marked as done". "Check again" later only says "No password is saved yet", nothing about step 1.
   Why it lost me: I cannot tell if step 1 worked.
9. [minor] [wrong-signal] Redis in "The server refused the password" state; typed "abc" then "Save for the recorder" gave "Saved. Access works." and "✓ Works".
   Expected: still refused, or told it failed.
   What I saw / thought: any text works.
   Why it lost me: I can't trust the green tick (possible prototype simulation).
10. [major] [disconnected] "Clear" button next to "Check again" (step 3), then "Remove it" / "Keep it"
   Expected: "Clear" to clear the check message; it opens "Remove the recorder's saved password?" instead.
   What I saw / thought: three words for one thing (Clear, Remove, Keep); sits under step 3 but undoes step 2. "Removed. The recorder has no saved password now." says nothing about the Redis user left on the server; the removal script is in step 1 under a collapsed "Hide the script".
   Why it lost me: I do not know what I removed, or how to fully undo.
11. [blocker] [no-next-step] UK-01 status, step 2: "Run this one command on it and type the password when asked:" and "Command to run on UK-01" with "unravis-blackbox set-redis-password"
   Expected: where (which window, which login) to run it.
   What I saw / thought: "it" is unclear; "unravis-blackbox" is not explained and I do not know if it is installed there.
   Why it lost me: I cannot do step 2 for the other server.
12. [major] [disconnected] UK-01 status, step 1 "Script to run in redis-cli" (same text as this PC)
   Expected: a note saying run it on UK-01.
   What I saw / thought: nothing says which computer; "Run it ... as an admin user" is identical to the local text.
   Why it lost me: the Redis step is ambiguous and the other server needs "UK-01" in step 1.
13. [minor] [jargon] "A password is never sent through remote tools." (UK-01 step 2)
   Expected: plain reason for why there is no box.
   What I saw / thought: "remote tools" is unexplained; it also hints the local one is sent somewhere.
   Why it lost me: Task 2 asks why it differs; this is the only reason and it is vague.
14. [major] [jargon] "Too old for a limited user (before version 6)", "set it with requirepass in the Redis settings", "Use Redis's own password" (Redis too-old state)
   Expected: plain steps.
   What I saw / thought: "limited user", "requirepass" and "Redis settings" mean nothing; it also means giving the recorder the main password.
   Why it lost me: a different task with no steps, and it contradicts "The recorder only reads."
15. [major] [no-next-step] Redis "Cannot reach Redis" state: "Make sure Redis is running. Then press Check again."
   Expected: how to check or start it.
   What I saw / thought: nothing says where or how; steps 1 and 2 still show "✓ Marked as done" so I cannot tell if the user was created.
   Why it lost me: I would stop here.
16. [minor] [no-next-step] Mongo "The account has too many rights"
   Expected: say which account.
   What I saw / thought: step 1 says make the recorder its own user, but the old one is not mentioned and "Next" is on step 1.
   Why it lost me: do I delete something, or just add a user?
17. [major] [disconnected] "Step 9: Host and network", "Step 9: choose the windows to read", "Incident window", "Reference window", "Read the host for these windows" at the bottom of the status window
   Expected: nothing, or something about Redis.
   What I saw / thought: a second numbering ("Step 9") under my 1-2-3; "Was the web server or the SQL server short of CPU, memory or disk?" has nothing to do with Redis.
   Why it lost me: I stopped to check whether this was part of connecting.
18. [minor] [wrong-signal] Pills "Next" and "Not available yet" on step headers; grey "Next" outlined like a button
   Expected: "Next" is clickable or a badge only.
   What I saw / thought: "Next" is not clickable. "Not available yet" on step 2 appears before step 1 is done and the password box is greyed.
   Why it lost me: looks like a control; in the "Unreachable" state "Next" sits on step 3.
19. [minor] [wrong-signal] Top "Check again" (under the recorder facts) vs step 3 "Check again"
   Expected: same action.
   What I saw / thought: top one printed "Not part of this prototype. The real app does this."; the step 3 one worked.
   Why it lost me: two same-named buttons, one dead.
20. [minor] [hidden-state] Pop-up "1 of 1 Connect Redis or Mongo" opens by itself over the Redis header and step 1
   Expected: help beside the text, not over it.
   What I saw / thought: it covers what I need to read; "Open one to give the recorder its own read-only sign-in." (what is "one"?).
   Why it lost me: the first view of the problem is hidden behind help.
21. [major] [dead-end] Top bar "Servers", "AI access", "Glossary", "Explain simply", "rc.69", "UTC", theme button; "Open", "Create a new case", "Scan this PC", "Place a Blackbox", "Add one by folder..."
   Expected: pages or actions.
   What I saw / thought: each shows only "Not part of this prototype. The real app does this." for a few seconds. "Glossary" could have explained Redis.
   Why it lost me: no server-level view; I could not check light/dark or the glossary.
22. [minor] [hidden-state] After Save, the header line changes ("Redis or Mongo below needs your attention." gone), the pill changes, and a one-line "Saved. Access works." appears under the Save button, all in different places.
   Expected: one clear result.
   What I saw / thought: three places changed at once; the page does not scroll to the result.
   Why it lost me: easy to miss that it worked, or that it was only a test ("Testing on the server..." vanishes in about 2 seconds).
23. [minor] [too-much-text] Yellow "Prototype controls" bar, opened: about 240 words ("Start the tutorial shows all 8 steps, or 9 when ..." and similar)
   Expected: short note.
   What I saw / thought: wall of text with example-day and per-server dropdowns that look like part of the product ("Pretend the first time").
   Why it lost me: I couldn't tell product from test scaffolding.
24. [minor] [too-much-text] "Saved once for this server. It is never asked for again, never shown, and no case uses it." (23 words, shown twice), "Run it in redis-cli as an admin user. Pick the password yourself; Unravis never makes or sees it."
   Expected: shorter, or behind a "?".
   What I saw / thought: repeated under every password box and says three things in one line.
   Why it lost me: I had to read it twice.
25. [minor] [too-much-text] Tutorial steps (9) for a thing I did not ask for, e.g. "Spot normal gaps", "Why readings are held back"
   Expected: tour about Redis only.
   What I saw / thought: only step 4 of 9 is about it; the "1 of 1" tour in the status window is the right size.
   Why it lost me: I skipped it.
26. [minor] [other] 390x844: status window works, no sideways scroll, but the "Start the tutorial" button and the title/pill wrap to 3 lines, taking about a quarter of the screen before step 2 shows.
   Expected: compact header.
   What I saw / thought: step 2 field and button fine.
   Why it lost me: the header eats the screen.
27. [minor] [jargon] "Redis ✓ Works" and "Redis ○ No access" in a collapsed row: word and symbol run together; "Mongo ✓ Works" collapsed row has no hint it can be opened except a small ▶.
   Expected: space and a clear "open" cue.
   What I saw / thought: I didn't know Mongo could be opened, so I couldn't check if it worked.
   Why it lost me: hidden state.

## Balance
too wordy; three worst places: (1) step 1 + step 2 helper text for Redis and Mongo (repeated sentences about who sees the password), (2) the yellow "Prototype controls" note, (3) the two-line status header ("✓ The recorder is working normally. Redis or Mongo below needs your attention." plus "This is about the recorder only...").

## Words I could not explain
Redis: status window, "Connect the recorder", all states
Mongo: same
redis-cli: "Script to run in redis-cli"
mongosh: "Script to run in mongosh"
admin user: "Run it in redis-cli as an admin user."
read-only user / sign-in: step 1 title, tutorial pop-up
requirepass: "Too old" state
limited user: "Too old for a limited user (before version 6)"
passwordPrompt(): Mongo script note
unravis-blackbox set-redis-password: UK-01 step 2
remote tools: "A password is never sent through remote tools."
"no case uses it": password help line
"Step 9" / "Incident window" / "Reference window": bottom of status window
recorder: "Connect the recorder", "Saved for the recorder"
"Check again": status window and step 3
"Marked as done": step 1
"Clear": step 3
"Next" / "Not available yet": step headers
UTC, rc.69: top bar
ACL DELUSER / db.dropUser: undo boxes

## Outside knowledge used
- What Redis and Mongo are, that they are databases that can have users and passwords.
- That redis-cli and mongosh are command-line programs I must open myself, and how.
- That ">" in ">PASTE_A_PASSWORD" is Redis syntax and the word after it is replaced by my password.
- That "this PC" is the computer in front of me and UK-01 is another machine I must log into.
- That "Run this one command on it" means a command-line window on UK-01.
- That "limited user (before version 6)" means an old Redis without per-user accounts.
- That "Windows events" and "charts" are other screens for the server itself.
