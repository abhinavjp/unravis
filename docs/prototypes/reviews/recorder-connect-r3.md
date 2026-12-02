Cost: not recorded (claude -p text mode prints no token counts); about 20 min, started 19:40Z

```
GOLDFISH REVIEW, round 2
Reviewer: claude-sonnet-5-5, effort: medium

## Tasks
1. Partly: The "Blackbox" panel card for each server has a "Connect Redis" button, which opens a 4-step window ("Connection, Read-only user, Recorder access, Recording"). Success is shown on step 4 as "Redis: recording / Last reading 19:54 UTC / Where you will see it: Blackbox charts: Redis row / Open charts". A "Check" button on step 1 tests the connection. The card only offers "Connect Redis", not "Connect Mongo", and that is the program I'd need if mine isn't Redis. I could finish only by walking the steps. I could not tell what "recorded" means before I started. I got to the success screen only in the "Old version" state. In the default state the test kept answering "refused". With the yellow-bar control set to "Works", the Connect button vanished and I saw no confirmation.
2. Partly: The card never shows Connect Mongo. I found Mongo only inside "Open status", on a row with "Password refused / Fix sign-in". It opens "Connect Mongo to the recorder", with the same 4 steps. The differences I could see:
   - The button is "Test and list databases", not "Check".
   - There is a "Connection address" field and a "More options" link.
   - The script is run in "mongosh", not "redis-cli".
   - The Redis-only "old version / I accept this" path does not appear.
   Nothing on screen says the process is the same or what differs.
3. Partly: "Unravis reads your servers and does not change them. The only change you make is the read-only user you add so the recorder can read Redis or Mongo." This answers the question. Where readings show up: step 4 says "Blackbox charts: Redis row" and "In an investigation, these readings join the timeline as a Redis lane". But "Open charts" is a button I could not tell the result of, and the other text on the card hedges the "no change" claim: "On this PC it can start, stop, change or remove its own Blackbox, and Windows asks you first." Step 3 also says the password is "stored encrypted on this PC". That is a change on the server I had not been told about.

## Story test
| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| First screen: "Start an investigation" with the "Blackbox" panel open at right | P (the panel says "Blackbox", but the page behind says "Start an investigation", "Your cases on this computer", "No cases yet.") | N (nothing is stated; "Running" appears next to "Redis: needs access") | P ("Redis: needs access" chip on each server; what it means is not explained) | N | N ("Running" green, "needs access" brown, no overall verdict) | P ("Connect Redis" is visible; "Place a Blackbox", "Scan this PC" and "Add one by folder…" compete with it) |
| "Scan this PC" button | N | N (a small "Not part of this prototype. The real app does this." message; I saw it only after hunting for a change) | N | N | N | N (dead end) |
| "Add one by folder, share or address" | N | N (no visible change at all) | N | N | N | N (dead end; looks like a link) |
| "Connect Redis to the recorder", step 1, default state ("Refused") | Y | P (after "Check": "The server refused this user or password.") | P ("Either they are not right, or the read-only user does not exist yet." gives two causes; I typed no password) | P (progress bar 1 to 4 shown; no explanation of what step 2 means) | N | Y ("Make the read-only user"), but "Next" is greyed out with no reason |
| Step 1, "Cannot reach" state | Y | Y ("Cannot reach Redis at that address.") | Y | P | N | Y ("Test again"). The advice "Start it on the server (Windows: Services; Linux: its service)" is vague. |
| Step 1, "Old version" state | Y | Y | Y ("older than version 6… one main password") | P | N | P (a checkbox "I accept this" unlocks a greyed "Next"; the checkbox is the only unlocking element and it is not styled like a required step) |
| Step 2 "Read-only user" | Y | N | N | P ("Step 2 of 4"; "Show the script", "Undo later") | P | Y ("I ran the script. Test it"). The script is hidden behind "Show the script". |
| Step 2, after "I ran the script. Test it" in the default state | Y | P (an inline "refused" message that looks the same as before) | P | N | N | N (no way to tell whether I did it wrong or the test is faked) |
| Step 3 "Recorder access" (Old path) | Y | N | N | Y | P | Y ("Save for the recorder") |
| Step 4 "Recording" (Old path) | Y | Y ("Redis: recording") | P (a warning: "The recorder uses an account that can write. It only reads, but a read-only user is safer.") | Y (four ticks) | P (success plus a warning) | Y ("Open charts" / "Done") |
| "Open status" for BG-DEV-01 | P (title "BG-DEV-01 (this PC)"; a second "Start the tutorial" button; an auto-opening tour bubble "Got it / Skip tour") | Y ("The recorder is working normally, but it cannot read Redis and Mongo yet.") | Y (rows "Redis / Needs access / Connect", "Mongo / Password refused / Fix sign-in") | N | P | Y ("Connect Redis and Mongo"). Four more buttons compete with it. |
| "Connect Mongo" wizard | Y | P (same "refused" message as Redis) | P | P | N | Y |
| Redis control set to "Works" | N (card changes silently: the Redis chip and Connect button disappear) | N | N | N | N | N (no "recording" message on the card) |

## Scan test
Takeaway in one sentence: "Blackbox" records server health, I have two servers, both are running, and both need Redis connected.
Scan or read: read
Visual or wall of text: mostly text. The only visual parts are the green "Running" chip and the brown "needs access" chip. The first screen is a stack of grey paragraphs plus a left page behind the panel that says something different ("Start an investigation"). The heaviest block is the paragraph "Unravis reads your servers and does not change them. The only change you make is the read-only user you add so the recorder can read Redis or Mongo. On this PC it can start, stop, change or remove its own Blackbox, and Windows asks you first." (about 50 words).
Rough words on first screen: 260 (about 190 in the panel, about 70 behind it)

## Findings
1. [major] [no-next-step] Server card, "Redis: needs access" chip with "Connect Redis" button, panel first screen
   Expected: a button for each database on the card ("Connect Mongo" next to it).
   What I saw / thought: only "Connect Redis". Mongo problems (e.g. "Redis: needs access, Mongo: password refused") are named in the chip but have no button on the card. I found Mongo only inside "Open status".
   Why it lost me: Task 2 (my second program) looks impossible from the first screen.
2. [major] [wrong-signal] "Next" button at the bottom right of every step-1 window (greyed out)
   Expected: a hint on why it's disabled.
   What I saw / thought: "Next" is faded and does not respond. No text says "press Check first" or "tick I accept this". After "Check" fails, a different primary button ("Make the read-only user") replaces it, so "Next" and the main action swap places without comment.
   Why it lost me: I tried "Next" first and thought the window was broken.
3. [major] [hidden-state] "Connect Redis" window, step 1, "Address" and "User name" fields
   Expected: empty fields.
   What I saw / thought: "localhost:6379" and "unravis-bb" were already filled in. I did not type them. The help line under Address also says "For example: redis-host:6379".
   Why it lost me: I could not tell whether the app guessed these or they were samples, and whether I should overwrite them. In the "Refused" test I pressed "Check" without typing a password and got "refused".
4. [major] [disconnected] Step 1 "Check" result: "The server refused this user or password. Either they are not right, or the read-only user does not exist yet."
   Expected: a message that matches what I did.
   What I saw / thought: I typed nothing wrong and the user did not exist yet, but the app can't say which. It also appeared before I did anything on step 2.
   Why it lost me: it reads as my mistake. The solution (the button "Make the read-only user") is a different colour at the far right of the footer, not next to the message.
5. [major] [outside-knowledge] Step 2, "Type redis-cli (a command window program that comes with Redis) and press Enter. Then paste the script." and the script panel ("ACL SETUSER unravis-bb on >CHOOSE_A_PASSWORD -@all +ping +info +slowlog|get…")
   Expected: a button that does this for me, or at least a plain description.
   What I saw / thought: I must open a command window on another computer, run a program, paste ~100 characters of code, and edit "CHOOSE_A_PASSWORD" by hand. The instruction says "replace CHOOSE_A_PASSWORD with the password from step 1", but the password on step 1 was marked "(optional)" and I left it empty.
   Why it lost me: this is the step I cannot do without prior developer knowledge. I would not know if I got it right, and the script shows the password in the clear.
6. [major] [hidden-state] Step 2, "I ran the script. Test it" in the default state
   Expected: a pass or a different message.
   What I saw / thought: the same "refused" text as before. No timestamp, no "tested just now".
   Why it lost me: I couldn't tell whether the test ran again. This is the "how do you know it works" moment (Task 1).
7. [major] [hidden-state] Yellow bar "Redis" select set to "Works", card behind the panel
   Expected: "Redis: recording".
   What I saw / thought: the Redis chip and the "Connect Redis" button simply vanish and the wizard closes. "Redis: recording" appears nowhere on the card. The card only says "Running".
   Why it lost me: I cannot tell success from "feature removed".
8. [major] [disconnected] "Last reading: 12:04, 30 Nov" on the card vs "Last reading 19:54 UTC" on step 4
   Expected: the same time.
   What I saw / thought: two different times for the same server, one with a timezone and one with a date.
   Why it lost me: it makes the "recording" claim look untrustworthy.
9. [major] [too-much-text] Paragraph under the buttons on the first screen: "Unravis reads your servers and does not change them. The only change… Windows asks you first."
   Expected: the answer to "does this change my server?".
   What I saw / thought: three claims in one block: "does not change", "the only change is a user", "start, stop, change or remove its own Blackbox". Step 3 adds "stored encrypted on this PC".
   Why it lost me: Task 3 ends up "Partly". Better as a short "Changes: 1 read-only user" line with a "?" for details.
10. [minor] [jargon] "Redis", "Mongo", "ACL", "mongosh", "redis-cli", "requirepass", "read-only user", "Blackbox", "recorder", "lane"
   Expected: a plain name for the program.
   What I saw / thought: "Redis" and "Mongo" are never described as database programs on the first screen. "Blackbox" and "the recorder" look like two things.
   Why it lost me: I understood the task wording ("database program") only from the task, not from the screen.
11. [minor] [wrong-signal] "Add one by folder, share or address" (grey text link next to "Scan this PC")
   Expected: a form.
   What I saw / thought: clicking it did nothing visible. "Scan this PC" shows a small "Not part of this prototype" message.
   Why it lost me: two of the three top-level actions are dead ends, and "Place a Blackbox" next to them is unexplained.
12. [minor] [dead-end] Header: "Explain simply", "Servers", "AI access", "Glossary", "rc.69", "UTC", and an unlabelled icon button
   Expected: a help or glossary screen.
   What I saw / thought: they sit behind the dimmed overlay and I could not use them while the panel was open. After closing the panel I saw no text change for "Explain simply" or "Glossary". The unlabelled theme icon failed for me.
   Why it lost me: "Glossary" is where the unknown words should be explained and it is out of reach.
13. [minor] [too-much-text] "Start the tutorial" appears three times (header, panel, status window), and "Got it / Skip tour" bubbles open on their own
   Expected: one entry point.
   What I saw / thought: a bubble pops up on "Open status" ("Connect Redis: Redis was found on this server and the recorder cannot read it yet. Press Connect Redis.").
   Why it lost me: unasked popups cover the buttons I want.
14. [minor] [other] "Open status" window: the bottom shows "Step 9: Host and network / Was the web server or the SQL server short of CPU, memory or disk? / Step 9: choose the windows to read / Incident window / Reference window / Read the host for these windows"
   Expected: only recorder status.
   What I saw / thought: investigation-step content appears inside a recorder status window.
   Why it lost me: I don't know what "Step 9" belongs to, or why it is here.
15. [minor] [jargon] Status window facts: "Recorded 4 files and 928 readings", "Gaps none", "Time between readings 15 seconds", "Check again", and the "SQL Server / Recording / Manage" row
   Expected: whether this is good.
   What I saw / thought: numbers with no "normal" range. "SQL Server" is a third database I had not been told about, with "Manage" instead of "Connect".
   Why it lost me: no way to tell if 928 is good, and "Check again" gives no visible result.
16. [minor] [too-much-text] Step 4 warning in the "Old version" path: "The recorder uses an account that can write. It only reads, but a read-only user is safer."
   Expected: either "fine" or "problem".
   What I saw / thought: both at once, with no action to fix it.
   Why it lost me: I could not tell if I should redo something.
17. [minor] [other] Step 1 error placed under "Check" at the very bottom of the window, partly under the footer on 1440x900
   Expected: to see it right after pressing.
   What I saw / thought: the message was cut off at the footer in the screenshot; I scrolled to read it. On 390x844 the "Check" button itself was hidden behind the footer.
   Why it lost me: I pressed "Check", saw nothing change, and only scrolling revealed the result.

## Balance
too wordy. Worst three places: (1) the paragraph "Unravis reads your servers and does not change them…" on the first screen; (2) step 2's script instruction and the hidden-until-clicked script; (3) the "Open status" window, which holds a banner, three database rows, 8 facts and an unrelated "Step 9" block.

## Words I could not explain
Blackbox: panel title, header, "Place a Blackbox"
Recorder: "Connect Redis to the recorder", "the recorder cannot read it yet"
Redis / Mongo: card chips, buttons
Read-only user: step 2 title, first paragraph
ACL SETUSER, redis-cli, mongosh, requirepass, CHOOSE_A_PASSWORD: script and step 2 text
Lane: "Redis lane" on step 4
Recorder access: step 3 title
Needs access / old version / too many rights / password refused: chips on the card
Incident window, Reference window: bottom of the status window
rc.69: header
Explain simply, AI access: header
Unravis: top left

## Outside knowledge used
- That Redis and Mongo are database programs.
- That a "command window" runs on the other computer, and that pasting the script there creates a user.
- That "refused" means a sign-in problem and not a network problem.
- That "Old version" below 6 means shared password access.
- That "UTC" in the header and on step 4 is a timezone.
- That the yellow bar is not part of the product (it says "Prototype only: the real test runs on the server.").
- That "Place a Blackbox" is probably "install a recorder".
```
