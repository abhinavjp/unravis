# Triage, design revision 3, review round 3 (third round, run on the owner's "don't skip review")

Sources: goldfish (`-r3c-goldfish.md`), first-time (`-r3c-first-time.md`), clumsy (`-r3c-clumsy.md`, added below), and the owner's early feedback of 3 Dec 17:25 and 17:26 UTC with the research note `research/blackbox-status-owner-feedback-r3.md`.

## Owner feedback (genuine, wins over every review finding)

| # | Owner words | Fix |
|---|---|---|
| N1 | "If I expand Custom shouldn't I be able to see what specific can be recorded? ... it can be for anything, like Winperf ... select deselect the things. Check the Place Blackbox wizard and keep consistent." | Every "How much to record" panel is the Place Blackbox wizard's Record step pattern: a Recommended / Light / Custom starting point, then rows with a tick, one-line meaning, "N of M" and a fold "What is recorded" listing the figures as marks; locked rows show the green tick. Recorder card = the wizard's 12 rows with its exact words (real ticks: Processes, Log catalogue, Log copies, Server facts, Extra Windows counters with its textarea, Log and config file paths) plus "How often" 5/15/30/60 s. SQL card = Starting point Standard / Everything / Deep, fold "Show the 13 figures that are read", Deep-only tick "Also keep the text of the heaviest queries". Redis card = the wizard's Redis rows (Slow commands, Latency spikes, Client counts, first argument). Mongo card = "Operations running now" and "Slow operations MongoDB's profiler saw" (real config knobs `mongo.ops`, `mongo.slow`, no wizard step today). The old Light/Normal/Detailed 60/15/5 s presets go. |
| N2 | "Need a dropdown to use saved connections ... SQL connections should show in SQL and so on. Passwords in redis and mongo can be optional too." | "Use a saved connection" select on the SQL and Mongo forms, first option "Type a new connection", option text label plus " (password saved)". SQL lists only `/api/sql-connections`, Mongo only `/api/connections/recent`. Choosing fills the fields; the password is never shown; editing the server clears the pick. Redis: the app has NO saved Redis store, so the Redis form shows no dropdown (the case wizard adds Redis by address only). Open question for the owner. Redis and Mongo password fields read "Password (optional)"; a blank password is allowed and the check says "Connected without a password." The real build must relax `redisBodyOk` and `mongoBodyOk` (Go/web validation). |
| N3 | "SQL wizard of Unravis should be referenced ... similarly for mongo." | Forms use the real field sets and wording (list in the research note). SQL saved login: Server name, Authentication, Encrypt, Trust server certificate, User name, Password, Remember password, Database (optional), Connection name (optional). Mongo: Connection address, Encryption and server trust, User name (optional), Password (optional), Login database (optional); the audit-collection field is left out because the recorder does not use it. Redis: Server, Port, User name (optional, Redis 6+), Password (optional). |

## Fixed from the reviews

| # | Finding (who) | Fix |
|---|---|---|
| L1 | SQL red "Switched off" beside grey Redis/Mongo "Not set up"; "Nothing found here" (goldfish F1, F2) | SQL tile: "Found on this PC, not recorded yet." Redis/Mongo: "Not found on this PC. Set it up only if you use it." Same words, same colours rule: red only when found and needing you. |
| L2 | "Switch on" / "Set up" / "Start" for one action (goldfish F3) | The tile says "Set up SQL recording." The last button says "Start recording". |
| L3 | Green Recording with "Read 2 min ago" that never changes (goldfish F4, first-time F9) | Remove the made-up "N min ago" everywhere; show only the snapshot's real time. |
| L4 | Test only passes with an empty password (goldfish F10, first-time F5) | With optional passwords the result says exactly what was checked: "Connected without a password." or "Connected and signed in as <name>." |
| L5 | Redis password ownership and "This user" (goldfish F5) | Step 1: "Type the recorder's password. Ask whoever runs Redis if you do not have one." Step 2: "Give this to whoever runs Redis. It makes a read-only user named unravis-bb." |
| L6 | Password accepted then asked again (goldfish F6) | The accepted password is kept (masked) when the step changes. |
| L7 | SSMS, @@VERSION on the wrong step (goldfish F7, first-time F7) | Step 1 reads "Run it in SSMS (SQL Server Management Studio), in a new query window." The version line sits on step 1 next to the script. |
| L8 | PowerShell help hidden behind "?" (first-time F3) | A visible link "How do I open PowerShell as administrator?". The missing "try to start" button stays an open owner decision. |
| L9 | Another server, Redis page only Back (goldfish F9) | "Copy a note for the server admin" on every card page when view only. |
| L10 | Second check gives no sign it ran (goldfish F15) | Result line ends "Checked 17:42" (clock time). |
| L11 | "Check connection" says Fixed when nothing changed; login name vanishes (goldfish F16, first-time F10) | Name kept; the stand-in answer follows the yellow bar. |
| L12 | Disk and Recorder point at each other; "see Disk space" is plain text (goldfish F17, first-time F8) | The text becomes a button "Open Disk space". Disk says what the recordings use versus the drive. |
| L13 | Different heading and units on each "How much to record" (goldfish F12) | One heading "What to record" and one layout (N1). |
| L14 | Banner red circled x looks like close (goldfish F13) | An exclamation mark icon. |
| L15 | "Blackbox", "web" unexplained (goldfish F18) | One line in the card's "?": "Blackbox records this server's health numbers so you can look back at a slow time. web is the server's name." |
| L16 | "Recording is stopped" worded like an error (goldfish F23) | "Paused by you" when you stopped it. |
| L17 | Snapshot result has no action (goldfish F11, first-time F16) | "Copy the path" and "Open the folder" on the result. |
| L18 | Redis still-refused loops (first-time F6) | After a second refusal: "Still refused. The password may have changed. Ask whoever runs Redis, or copy the admin note." |
| L19 | Mongo No answer repeats 27017 (first-time F14) | One mention. |
| L20 | Repeated facts (first-time F15) | Remove the repeated "Now: switched off" and "Fixed" lines. |
| L21 | Home card behind the pop-up stale (first-time F11) | The card behind updates at once. |
| L22 | 13 px radios at 390 (first-time F18) | The whole option card is the target, at least 44 px at 390. |
| L23 | SQL has no "less" than Normal (first-time F4) | Heading "What to record"; text "Standard is the least. SQL host counters are always recorded." |

## Rejected

| Finding | Reason |
|---|---|
| Service fix is a PowerShell command, no button (goldfish F8, first-time F2) | Open owner decision from round 2; the visible help link (L8) is the change. |
| "Save anyway" only when unreachable (first-time F12) | The rule: only for an unreachable server, with the reason. |
| Gaps and Time zone tiles look clickable but inform (first-time F17), "Old gaps" grey (goldfish F20) | The Gaps page says "Nothing to do unless you need that time." Earlier ruling stands. |
| Program version rc, "a network service" (goldfish F19) | Earlier ruling stands. |
| Yellow bar buttons look like tiles (goldfish F22) | Prototype scaffolding only. |

## Clumsy review (added)

| # | Finding | Fix |
|---|---|---|
| L24 | Test only passes with any password and Save says started while access is missing (F1, major) | The stand-in follows the yellow bar. While the made-up problem is "SQL permission missing", Test only says "Signed in, but this login still cannot read the health numbers. Run the access script first." and Save keeps the card at "No access". Test only text says exactly what was checked. |
| L25 | Caption under the wrong button (F3) | Each caption sits under its own button. |
| L26 | Unsaved pick dropped silently (F5) | A small "Not saved yet" cue beside a changed choice; a pasted newline in Login name is trimmed. Drafts stay kept (round 2 ruling). |
| L27 | Focus after a wrong password (F6) | The field keeps focus and is selected; the error is next to it. |
| L28 | Disk space dead end (F7, major) | "Check again" on Disk space; the Recorder refusal "Open Disk space" is a button. (Extends L12.) |
| L29 | "Opened. ... is open" false (F8) | Prototype says "In the real app this opens D:\UnravisBlackbox in File Explorer." On Another server the missing button says why: "View only. Open it on that server." |
| L30 | 390 px inputs (F10) | Inputs at least 44 px tall with 16 px text, whole option rows clickable. (Extends L22.) |
| L31 | SQL script version choice (F11) | Two options on step 1: "SQL Server 2022 or newer" / "SQL Server 2019 or older" picks the script text. The button is "Copy script" (not "Copy and next"); a separate "Next" is allowed only after "Copied.". |
| L32 | Stale aria-live (F12) | Cleared on Back. |
| L33 | "Show the script" looks like text (F15) | Styled as a visible button with an arrow. |
| L34 | Jargon "health data" (words) | "the numbers the recorder reads". |
| L35 | Recorder stale reading (F2) | Covered by L3: no made-up "N min ago". After "Fixed" the stand-in last reading becomes the check time. |

Rejected: F4 clicks in first 500 ms (round 2 ruling, double-click guard); F9 scroll cue (normal panel scroll); F13 browser Back (standalone file has no routes); F14 yellow bar at 200% zoom (scaffolding only).
