# Testing checklist: Blackbox "Check this PC" journey prototype (v2.1)

File: `C:\Users\Abhinav\Desktop\Unravis-Blackbox-Check-This-PC-journey.html` (double-click; no network). Everything is SIMULATED; nothing touches a real server or token.

## Short version (8 lines)
1. Open the file. Press "Prototype guide" (bottom-left) only to set a situation; the product is everything else.
2. Guide state "Healthy": Blackbox, web-a card "Open status", footer "Check this PC". The skipped-check box has one button, "Run the full check with approval". Press it, answer the simulated Windows prompt, watch the skipped rows turn into results.
3. Guide state "Recorder stopped", reach the check: press "Ask Windows, then run it" instead of pasting anything.
4. Guide state "SQL service missing": reach the check. Do the steps and do NOT press Check now: the screen re-checks itself every 10 s and ticks the steps.
5. In that list the SQL grant has no consent button: Unravis cannot run it (by design). Read why, copy the note for the SQL admin.
6. Guide state "SQL login refused", then "Change the sign-in": the SQL sign-in choices (dummy `unravis_reader` / `Dummy-Pass-123`).
7. Break it: say No at the Windows prompt, tick "Windows approval unavailable" or "Fix commands fail", close the dialog mid-run.
8. Judge: do you trust it, is it seamless, and answer the decisions at the bottom.

## Numbered steps

**Start:** open the file. Press "Prototype guide".

1. **Skipped checks, consent (your SS1).** Guide 2 "Healthy", then guide 1 "Reach it on purpose" (Blackbox, web-a Open status, footer Check this PC). Expect: "No problems found in what could be checked" and a box "2 checks were skipped: SQL install record and Program folder rights" with "Unravis will ask Windows for administrator approval and run a read-only check. It changes nothing." and ONE button. Press it. Expect the simulated Windows prompt (tagged simulated), then "Nothing wrong found on this PC" and the two rows under Fine, "Checked as administrator". Evaluate: is consent clear, is nothing hidden? Try guide state "Wide folder rights": the full check reveals a warning ("a warning, not a problem"), never a block.
2. **Fix a step with consent.** Guide 2 "Recorder stopped", reach the check (Find out why). Step 1 shows the exact command (`unravis-blackbox start`), "When it worked", a consent line and "Ask Windows, then run it". Copy stays. Press it, Yes. Expect an in-place re-check (the list stays, no new screen) and "Fixed". The same button covers "create the recordings folder" (guide state "Recordings folder missing": the real fix is start).
3. **SQL service missing, no "Check again" rounds (your SS2).** Guide 2 "SQL service missing", reach the check. Expect ONE list "SQL recording": add the SQL service, run the grant, turn SQL on ("3 of 3 left. This list ticks itself"). Press "Ask Windows, then run it" on step 1, Yes. Wait: the step ticks by itself. Grant: open the guide, section 4, tab "SSMS", paste the step's copied script, Run. In the product press "I ran it. Go on to the next step", then "Ask Windows, then run it" on "Turn SQL recording on". Expect success with no Check now press and a "Continue with Collect SQL data" button. SIMULATED: the detection (a quiet re-check of the same read-only check every 10 s; guide section 3 can turn it off).
4. **The grant cannot be applied for you.** The grant step has no consent button. Expect: a plain line that it is for whoever looks after SQL Server, "Unravis cannot run this one for you", and "Copy a note for the SQL administrator". Why: the real Blackbox only prints the grant and never signs in to SQL Server as an administrator (verified in code). "I ran it" exists because the check cannot see the grant until SQL is on; if you press it without running the grant, the next check reopens the step with "SQL Server still refuses the recorder" (no false tick).
5. **Two problems (real payload).** Guide 2 "Two problems". Expect the SQL list with the port step first (help text, box "number from step 1"), then the grant, then turn on. Type 1433, copy, paste in the guide's admin window, Run: the port step ticks by itself.
6. **SQL sign-in choices.** Guide 2 "SQL login refused", reach the check, in the grant step press "Change the sign-in" (or Collect SQL data, "Use a different sign-in"). Form with real labels: Use a saved connection, Server name, Authentication (Windows Authentication / SQL Server Authentication), Encrypt (Mandatory / Optional / Strict), Trust server certificate, User name, Password with Show, Remember password, Database (optional), Connection name (optional), Test only, Save and check. Try empty fields, a wrong password, `unravis_reader` / `Dummy-Pass-123` (connected; Save and check; then Check this PC), Encrypt Optional (refused: the recorder always encrypts), server `bad` (cannot reach). SIMULATED: test and save.
7. **Reach it on purpose and by trouble.** Guide 1: status headline "Find out why", shell strip and header dot, after a failed Turn on, first run after install (optional link), remote server (copyable note for the server admin; no consent buttons for another server, ever).
8. **Failure of the check itself.** Guide section 3 "The check behaves like": slow, time out, cannot be verified, unreadable, too old, unavailable, rate limit reached. Each says it is about the check, not the recorder. In an open result, an automatic re-check that fails keeps the list and says so quietly.

## Alternative, edge and failure paths
- **Consent declined:** No (or Esc) at the Windows prompt. Expect "You did not approve it. Nothing changed." plus "Ask again" and the copy fallback; for the full check the copy command appears only now.
- **Approval unavailable:** guide section 3 "Windows approval unavailable". No consent buttons; the steps say so; Copy is the way; the full-check box shows the copy command.
- **Command refused:** "Fix commands fail", Ask Windows, Yes: "Windows ran it, but the change was refused. Nothing changed."
- **Remote person:** guide 1 "Remote server unreachable": only the note to copy.
- **Step done out of order:** run turn-on before the grant: the check says SQL refused the recorder and the grant step reopens.
- **User does nothing:** leave the check open: it re-checks quietly every 10 s, never stacks runs, pauses while the page is hidden, stops when you close it. "Skip 10 minutes", close and reopen shows a fresh check; a result held longer shows the stale banner.
- **Window closed mid-run:** Yes at the prompt, then Esc. The command still ran; a toast says so.
- **Auto re-check while typing:** type in the port box; the quiet re-check waits until you leave the box (the same rule protects any password box).
- Also: double-click, Esc backs out one level, Clipboard blocked (select-by-hand), light theme, widths 1440, 1280, 1024.

## What to evaluate
One verdict and one next thing; whether consent buttons feel safe (exact command shown first, Copy always there); whether the SQL list is seamless; whether "skipped" ever reads as "passed"; whether quiet re-checks feel calm; the sign-in choices.

## Simulated vs real
Real: shell look and tokens, check sentences and steps (internal/blackbox/doctor.go), payload shape, SQL form labels, the real escalation command. Simulated (marked in the guide): timing, PC state, clock, clipboard, the other window, the Windows prompt and approval, quiet detection, the sign-in test and save.

## Consent actions: what the real app can do today
| Action | Status |
|---|---|
| Start the recorder; create the recordings folder (start) | REAL-APP-SUPPORTED (OpStart through the Windows approval prompt) |
| Install the recorder | REAL-APP-SUPPORTED (OpInstall) |
| Add the SQL service; turn SQL on | REAL-APP-SUPPORTED (OpSQLSetup with Windows sign-in) |
| Apply the SQL grant for you (SQL administrator login typed once) | NOT POSSIBLE BY DESIGN: the grant is only ever printed; no one-time administrator login path exists. Not offered. |
| Full check with administrator approval | NEEDS-NEW-BACKEND (small: the doctor route runs un-elevated; no elevated operation) |
| Set the SQL port with approval | NEEDS-NEW-BACKEND (apply operation not wired to one setting) |
| Quiet re-check every 10 s | REAL-APP-SUPPORTED, but a full 12-check pass each time (about 1.5 s) sharing the 30-per-window probe limit; a cheaper "re-check only these checks" mode is NEEDS-NEW-BACKEND |
| SQL encryption or reachability in the same list | Not in the doctor (it lives in the SQL connection test); stays in the sign-in form |

## What the real SQL implementation offers (verified in code)
Recorder: Windows Authentication = the recorder's own login `NT SERVICE\UnravisBlackboxSql` (default here per BL-1089) and SQL Server Authentication (user, password, Remember password, sealed to the Windows account). Also saved connections, server name with port after a comma, Encrypt Mandatory/Optional/Strict (the recorder refuses Optional), Trust server certificate, Database, Connection name. NOT offered for the recorder: the Windows identity of whoever is logged in (service; the backend refuses it: "Only a SQL login can be saved for the Blackbox"). Mongo: address, user, password, login database, Encryption and server trust (five choices). Redis: this PC only, port, user, password. Mongo and Redis are not modelled.

## Decisions needed from nachi (genuine)
- **D1 Consent buttons** ("Ask Windows, then run it") for start, folder, install, install-sql, enable-sql. The real app supports them today. Copy stays as the fallback. Approve?
- **D4 Windows identity of the logged-in user for the recorder's SQL sign-in:** not offered (service; backend refuses). Keep, or build (changes the security model)?
- **D8 The grant stays copy-only:** the app cannot and will not run the SQL grant, even with a SQL administrator login typed once (that would be a new, security-reviewed capability). Keep as is?
- **D9 Full check with administrator approval:** needs a small new backend operation and asks for approval each use. Build?
- **D10 Quiet re-check every 10 s:** confirm the interval and the load (one full check each time); optionally build a cheaper "re-check only these checks" mode.
- **D11 Set the SQL port with approval:** build (new backend wiring) or keep copy-only?

## Routine, decided by me (tell me to revisit)
- D2 Verdict wording when checks were skipped ("No problems found in what could be checked"), now backed by the consent button instead of a pasted command.
- D3 The check lives inside the Blackbox status pop-up (no menu entry).
- D5 Windows Authentication is the default on the sign-in form (your BL-1089 ask).
- D6 Row-by-row progress needs a backend change; one continuous in-place progress is shown instead.
- D7 The verdict word is derived in the UI (the backend says "degraded" even when fine).
- D12 After an approved full check, quiet re-checks keep the last administrator-only results (a normal check cannot see them).
- D13 Wording comes from the real registry; consolidating "needs you / cannot find / refused" phrases is left for the build.
