# Testing checklist: Blackbox "Check this PC" journey prototype

File: `C:\Users\Abhinav\Desktop\Unravis-Blackbox-Check-This-PC-journey.html` (double-click; no network). Everything is SIMULATED; nothing touches a real server or token.

## Short version (8 lines)
1. Open the file. Dark theme. Click the "Prototype guide" button (bottom-left) only to set a situation; the product is everything else.
2. Guide, "Reach it on purpose", then click through: Blackbox button, web-a, "Check this PC". Judge: do you know where you are and what happens next?
3. Guide, "Trouble shows in the status headline", press "Find out why". Do the one command, paste it in the guide's admin window, press Check again.
4. Guide state "Two problems (real payload)": judge the order and the port step.
5. Guide state "SQL login refused", then "Change the sign-in": judge the sign-in choices (dummy login `unravis_reader` / `Dummy-Pass-123`).
6. Try "Run this for me..." (guide section 5 toggles it) and answer decision D1 below.
7. Break it: tick "Fix commands fail", "Clipboard blocked", press Esc, double-click, skip 10 minutes.
8. Judge: where it lives, how you reach it, what happened after, and whether you trust the "Fixed" message.

## Numbered steps

**Start:** open the file. The Unravis shell with the data page is behind; the guide is closed. Press "Prototype guide".

1. **Deliberate route.** Guide 1 "Reach it on purpose (card, status, footer)". Click header "Blackbox", the "web-a this PC" card "Open status", footer "Check this PC". Expect: a 2 s "Checking this PC" screen (SIMULATED timing), then "Nothing wrong found" or "No problems found in what could be checked" with a "Could not check" note and the full-check command. Evaluate: is the home right (inside the status pop-up, no new menu entry)? Alternative: header dot, or the drawer card "Find out why".
2. **Trouble route.** Guide 1 "Trouble shows in the status headline". Expect "Recording is stopped" with a "Find out why" button. Click. Expect "The recorder is not running", step 1 "Start the recorder", command `unravis-blackbox start`, Copy, "When it worked". Evaluate: one verdict, one next thing.
3. **Do the fix.** Click Copy. Open the guide, section 4, tab "PowerShell (admin)", paste with Ctrl+V into the box, press Run. Expect "Started UnravisBlackbox." Close the guide, press Check again. Expect "Fixed. Everything that could be checked is fine", "Fixed since the last check", a Done button, and the recorder card behind turns green. SIMULATED: the other window and the PC state.
4. **Wrong window.** Repeat but paste into the plain "PowerShell" tab. Expect "Access is denied...". Press Check again: "Nothing changed since the last check". Press it twice more: calmer text and a "Still stuck?" block with `unravis-blackbox bundle --since 2h` (real command).
5. **Two problems.** Guide 2 "Two problems (real payload)", then reach the check. Expect "The recorder cannot find SQL Server", "2 things need fixing. Do them in this order.", step 1 find the port (no command, help text), step 2 `config set probe.port` with a box. Type `1433`; Copy enables only for 1 to 65535. Evaluate: order by what unblocks what; the third step (turn SQL on) is under "Then".
6. **SQL service missing, then continue the task.** Guide 1 "After a failed action: Collect SQL data". Click "Turn on with the recorder's Windows login". Expect "It could not be turned on. Nothing was left half done." plus "Find out why". Follow the steps (install-sql, grant in the SSMS tab, enable-sql, Check again). Expect "Fixed" with "Continue with Collect SQL data"; click it. Expect to land on What to record with Standard preselected.
7. **SQL sign-in choices.** Guide 2 "SQL login refused", reach the check, in the SSMS step press "Change the sign-in" (also reachable from Collect SQL data, "Use a different sign-in"). Evaluate the form: Use a saved connection, Server name, Authentication (Windows Authentication / SQL Server Authentication), Encrypt (Mandatory / Optional / Strict), Trust server certificate, User name, Password with Show, Remember password, Database (optional), Connection name (optional), Test only, Save and check. Try: Windows, Test only; SQL Server Authentication with empty fields (real messages); user `unravis_reader`, password `Dummy-Pass-123`, Test only (connected) then Save and check, then "Check this PC" (fixed); a wrong password (refused); Encrypt Optional (refused: the recorder always encrypts); server `bad` (cannot reach). SIMULATED: the connection test and save.
8. **Another server.** Guide 1 "Remote server unreachable". Expect "The check has to run on web-e" and a copyable note for the server admin. No write to another server, ever.
9. **First run and strip.** Guide 1 "First run after install" (optional link, no auto-run) and "Shell strip and header dot" (strip dismisses until the state changes).
10. **Failure of the check itself.** Guide "The check behaves like": timeout (15 s), program cannot be verified, unreadable, too old, unavailable. Each says it is about the check, not the recorder, and gives the real next step. Many Check again presses show "Too many tries in a minute" and keep your steps.
11. **Edge and clumsy.** Esc backs out one level; double-click runs once; "Clipboard blocked" shows a select-by-hand box; "Fix commands fail" with "Run this for me" shows "Windows ran it, but the change was refused"; "Skip 10 minutes" shows the stale banner; light theme via the header toggle.

## What to evaluate
Where it lives and why; how you reach it; the 6 entry points use the same two words; honest progress; skipped checks never read as pass; copy-only fixes; "When it worked"; recheck proof (check N); the Windows/SQL sign-in choices; light and dark; 1280 and 1024 widths.

## Simulated vs real
Real: shell look, tokens, fonts, status-dialog layout, all check sentences and steps (from `internal/blackbox/doctor.go`), the real payload shape, the SQL form labels, the real escalation command. Simulated (marked "Simulated" in the guide): timing, PC state, clock, clipboard, the other window, Windows approval, the sign-in test and save, "Run this for me".

## What the real SQL implementation offers (verified in code, not assumed)
For the recorder (Collect SQL data and the whole-connection form): (a) Windows Authentication = the recorder's own service login `NT SERVICE\UnravisBlackboxSql`, no password, needs the read-only grant script (the default in the prototype, per BL-1089); (b) SQL Server Authentication with user, password, Remember password (sealed to the Windows account). Also: saved connections picker, server name with port after a comma, Encrypt Mandatory/Optional/Strict (the recorder refuses Optional), Trust server certificate, Database, Connection name. NOT offered for the recorder: "Windows login of whoever is logged in". The Add files SQL form has Windows Authentication meaning the Unravis app's own account; the recorder is a service and the backend refuses it ("Only a SQL login can be saved for the Blackbox"). Mongo: address, user, password, login database, Encryption and server trust (system / custom file / skip verification / as set in address / off). Redis: this PC only, port, user, password. Not modelled here.

## Decisions needed from nachi
- D1 "Run this for me": offer it for steps that already have a status button (Start, Install, Turn on SQL)? Copy stays the default; never for another server. It adds one-click convenience; you lose nothing if refused (copy-only).
- D2 Verdict wording when checks were skipped: "No problems found in what could be checked" plus the full-check command (the app's check runs un-elevated, so two checks are always skipped). Alternative: run the check elevated (needs a UAC prompt every time).
- D3 Doctor lives inside the Blackbox status pop-up (no menu entry). Alternative: a header menu item.
- D4 Windows login of the current user for SQL: not offered for the recorder (service, backend refuses). Keep as is, or build it? It would change the security model.
- D5 Windows Authentication as the default on the sign-in form (BL-1089, not built yet today): confirm.
- D6 Row-by-row progress needs a backend change (today one answer at the end).
- D7 The verdict word is derived in the UI (the backend says "degraded" even when fine).
