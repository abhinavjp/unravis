Cost: about 166k tokens, 12.5 min (fresh reviewer, Sonnet, medium). Round 1 of the BL-1089 wizard-answers change (Windows default on another server, account block, calm What to record).

GOLDFISH REVIEW, round 1
Reviewer: claude-sonnet-5-5, effort: medium

Notes on method: the yellow "PROTOTYPE, not Unravis" bar is rendered on screen, so I clicked its buttons to reach states. Its "?" button opens a long author-notes panel. I read it once and did not use it to answer any task. I viewed 8 screenshots. I took about 5 more that I did not open. States visited: This PC, Another server, All fine, Many problems, SQL permission missing, Redis password refused, MongoDB sign-in refused, Service not running, Three drives, Has readings, None yet, Dark, Light, Check again gives Fixed, Same problem and Another problem, the "Case: add Redis" screen, Open charts, and every row in the status panel. At 390x844 I looked at the home screen and the SQL form.

## Tasks
1. Yes (with a guess): Home shows only "web / this PC / Nothing needs you / Recording". It says nothing about SQL. I had to guess "Open status", then the "SQL Server – Off – Optional. You have not turned this on." row, then "Set up SQL recording". The form defaults to "Windows account of the recorder (suggested)" with "Account NT SERVICE\UnravisBlackboxSql", "What it is: … It has no password.", and "What it can do: Read SQL Server's health numbers … cannot change anything." So no password is needed and the account is named. I only knew what to type in "Server name" because the card header says "web This PC" and the hint says "type its name, a dot (.) or localhost". Typing "web" gave "That is this PC, so the recorder's own Windows account is used." Test only then gave "Passed. Connected as the recorder's Windows login…".
2. Partly: After Start recording I get "Saved. SQL recording started. Connection works." and "Next: choose what to record. The Recommended set is ticked. Press Done to keep it". The card says "Reads: Health numbers only" and "Standard … The 13 Windows counters and the 7 always-on checks." "Standard is a good start. You can leave it as it is." tells me I can leave it, and Done confirms that. What exactly is recorded is only a count ("13 of 13 counters, 7 checks"), and the terms are explained only inside the collapsed "Pick items one by one". The banner says "Recommended set" but the card calls it "Standard". For one extra thing I would open the collapsed "Pick items one by one" (or pick Everything/Deep/Custom), then Save. I got there by clicking, not by being told.
3. Partly: The ticked box "Save this connection for next time – It will be in your saved list next time." and the later "Kept in your saved list." say the connection is remembered. They do not say whether recording itself continues after a restart. With "My own SQL login" there is a second control, "Remember password – Off: the password is not kept at all", and I could not tell what happens to the connection if it is Off.

## Story test
(table as returned; abbreviated rows kept in the original order)
- Home "Blackbox" card: chips "Nothing needs you", "Recording"; SQL not mentioned; next: "Open status" or "Open charts".
- Open status panel: rows Off / Not set up / All fine / Old gaps; rows do not look clickable.
- SQL Server row (Off): "Optional… Nothing is broken."; next: "Set up SQL recording".
- SQL setup form: no step list; next: type a server name, then "Test only" or "Start recording".
- Test only: "Passed. Connected as the recorder's Windows login…" in small text under the buttons.
- After Start recording: "Saved. SQL recording started."; "Next: choose what to record"; header time goes back (finding 18).
- What to record, pick Everything: chip still "Now: Standard"; "Not saved yet. Answer the question at the bottom."; stale chip.
- SQL permission missing: chip "SQL needs you"; row "No access"; "The login blackbox_reader … cannot read the health numbers"; next "Give the login access" (Step 1 of 2: Copy script, then Next, then Step 2 "Ask a SQL Server admin").
- Check again gives Same problem: "Still not fixed…"; loop. Fixed: "Fixed. SQL Server is recording."
- Many problems: "Recording has stopped. Also needs you: SQL Server, Redis, MongoDB, Disk space."; Recorder row "Stopped, drive below its limit"; "Open Disk space".
- Service not running: "Start the Blackbox service"; admin PowerShell command; "Copy command", then "I did it, check again".
- Redis Refused: "Step 1: Enter the Redis password"; MongoDB No answer: "Nothing answered at localhost:27017".
- Another server (View only): same rows; "Optional. Not turned on at this server."; "Copy a request for the server admin".
- None yet: "No reading yet"; "Open charts" disabled; Files shows 25,759 readings.
- Open charts: "PROTOTYPE: sample curves". Case: add Redis: "Saved Redis on localhost:6379. Reached localhost:6379."
- More about this recorder: six buttons, each "Prototype only. X does nothing here."

## Scan test
Takeaway in one sentence: A box called "web / this PC" says "Nothing needs you" and "Recording", with Open status and Open charts buttons, and says nothing about SQL.
Scan or read: scan (the home card). The SQL form had to be read.
Visual or wall of text: The home card is clean, with chips and two buttons. The SQL setup form is a wall of text. Its heaviest blocks are the Account / What it is / What it can do panel and the SSMS script block.
Rough words on first screen: about 30 in the product, about 100 including the yellow prototype bar.

## Findings
1. [major] [no-next-step] Home card, first screen. Nothing mentions SQL; "Open status" is vague; a 3-click path had to be guessed.
2. [major] [wrong-signal] Status panel rows: each row opens a detail page; nothing, such as an arrow, shows that.
3. [major] [disconnected] "Everything / Deep / Custom" choice with the chip "Now: Standard": the chip stays "Now: Standard" while Everything shows; "Done" is replaced by "Save / Discard / Keep editing"; two states on screen at once.
4. [major] [hidden-state] "Change the whole connection" while changes are unsaved: asks "Save your changes?"; no "saved" message; bottom line still says "SQL recording started…".
5. [major] [jargon] "Standard … The 13 Windows counters and the 7 always-on checks", "Everything: Adds 14 extra checks", "Load: Light": the definitions are hidden inside the collapsed "Pick items one by one"; the visible cards use the terms anyway.
6. [major] [other] "Recommended set is ticked" in the green banner versus the cards "Standard / Everything / Deep / Custom"; the Recorder card has its own "Recommended / Light / Custom".
7. [major] [outside-knowledge] SQL form, "Your SQL Server version: SQL Server 2022 or newer / 2019 or older – Not sure? Run SELECT @@VERSION in SSMS." SSMS is defined only in the Copy script line; it sits before the permission script.
8. [major] [too-much-text] SQL setup form, between "Authentication" and "Database (optional)": about 9 fields and 3 explainer blocks; the permission script is visible even when the Test passed; it could be a collapsed "If Test fails" section; the Account / What it is / What it can do table could be one line plus a "?".
9. [major] [jargon] "Encrypt: Mandatory / Optional / Strict" and "Trust server certificate": no explanation.
10. [major] [disconnected] SQL permission-missing text "The login blackbox_reader can sign in…" versus the script "NT SERVICE\UnravisBlackboxSql".
11. [major] [dead-end] "Check again gives: Same problem" loop, "I did it, check again", step 2 of 2: no different next step after repeated failure.
12. [major] [too-much-text] Local hint under "Server name": three ways of writing "this computer", and what the port is.
13. [major] [hidden-state] Saved dropdown "Use a saved connection": entries "Orders reporting (password saved)", "Billing server (password saved)", "This PC (SQL Express)" that the person never created.
14. [major] [disconnected] "Remember password" (SQL login) versus "Save this connection for next time": two similar switches.
15. [minor] [no-next-step] Failed Test: "SQL Server refused this login." gives no suggestion.
16. [minor] [other] The Test result text is small grey text under the action buttons; easy to miss.
17. [minor] [other] Mobile (390x844) SQL form footer: "Save this connection for next time  It will be in your saved l" is cut off.
18. [minor] [disconnected] Home line "Last reading 3 Dec, 16:14…" changes to "3 Dec, 15:43" after Start recording; time goes backward.
19. [minor] [disconnected] "None yet" readings state: Files row still shows 25,759 readings.
20. [minor] [wrong-signal] Row status "Old gaps" with "682 gaps, longest 21.6 h." under "Nothing needs you now".
21. [minor] [dead-end] "More about this recorder" buttons each show "Prototype only. X does nothing here."
22. [minor] [dead-end] Wizard cards "Find on this PC", "MongoDB", "Files", "Blackbox" on "Case: add Redis" are not drawn.
23. [minor] [disconnected] Wizard "SQL Server – Slow calls, Query Store" versus the Blackbox "SQL Server".
24. [minor] [jargon] Recorder card "Also watching: a network service".
25. [minor] [too-much-text] Disk space, "Which drives to watch": button names repeated as sentence starts.
26. [minor] [no-next-step] Many problems, home card: "Free space on drive D first." with no button.
27. [minor] [too-much-text] Redundant status lines: "SQL recording started. Connection works. Kept in your saved list. Next: choose what to record." shown both as the green banner and at the very bottom.
28. [minor] [outside-knowledge] Five different words for "not working" (Off / Not set up / No access / Refused / No answer); amber and red chips depend on colour alone.
29. [minor] [other] Light/Dark switch works; small grey help text (13px) is hard to read in dark mode.

## Balance
too wordy. The three worst places: (1) the SQL setup form, where account, encryption, version and script explanations all show before a server name is typed; (2) the "What to record" section, which repeats the same preset sentence three times ("Standard set… / Standard is a good start… / counts in the Pick-one-by-one header"); (3) the Disk space screen "Which drives to watch" panel with its repeated button explanations. The home screen is not wordy.

## Words I could not explain
Counters / checks / "always-on checks"; Load: Light / Medium / Heavier; Query Store; Strict / Mandatory / Trust server certificate; View server state / VIEW SERVER PERFORMANCE STATE; SSMS; "Also watching: a network service"; Old gaps; Standard / Recommended / Light / Everything / Deep; Snapshot; Apply settings; Check connection; Gaps over 45 seconds; Program version 0.1.0-rc.79.

## Outside knowledge used
- Knowing that SQL Server is a database and that "login" means username + password.
- Knowing that a Windows service account such as "NT SERVICE\..." is a built-in system account.
- Knowing what SSMS is and how to run a query, to answer "Your SQL Server version".
- Knowing that "web" or localhost means this computer.
- Guessing that an unlabeled row in the status list is clickable.
