# Triage, design revision 3, review round 2 (last round)

Reviews: `-r3b-goldfish.md`, `-r3b-first-time.md`, `-r3b-clumsy.md`. No third round without nachi. One in, one out: each fix replaces or removes text.

## Fixed (apply all; verify in the file where marked)

| # | Finding (who) | Fix |
|---|---|---|
| K1 | SQL "Switched off" is red and "needs you" with no reassurance; Redis/Mongo say "Nothing is broken" (goldfish, first-time) | SQL Switched off text: "SQL recording is switched off. Switch it on to record SQL Server." Keep the red state (it is the real data). |
| K2 | Mongo empty Save says only "Type the password." (first-time) | "Type the login name and password." Redis keeps "Type the password." Passed line reads "Passed. Connected and signed in." The empty or made-up password passing is a stand-in, named in the yellow bar. |
| K3 | Result line below buttons, off view (goldfish F4) | Every result line (not only after a fail) scrolls into view and takes focus. |
| K4 | Recorder tile stopped by a full drive offers "Start recording" and points nowhere; Disk says "lower the size cap or days kept" for a full drive (goldfish, first-time) | Recorder tile text: "Stopped. The drive is nearly full. Free space on drive D first (see Disk space)." Remove the cap/days line from the Disk steps when the cause is the drive. |
| K5 | SQL No access shows three equal buttons (goldfish) | "Give the login access" is the filled primary; "Check connection" and "Change sign-in" are quiet links. |
| K6 | Three names for the good state (all) | Headline: "Nothing needs you now" in every good state. Card word: "All fine". "Everything works" is removed. |
| K7 | Gaps "over 1 minute" vs "3 missed readings in a row" (goldfish, first-time) | Use the definition the snapshot field counts. Builder reads the data field and writes one line to match it. |
| K8 | Green outline on the Recorder tile looks like state (goldfish) | The outline is the neutral focus ring; only red marks "needs you". |
| K9 | SQL "Now: Standard" vs "Normal"; after Deep the card says "Health numbers only" (first-time, clumsy) | The SQL line reads "Now: Normal / Detailed / Custom"; the "Reads:" line follows the saved level. |
| K10 | Deep has no cost (first-time) | "Deep uses the most disk and CPU. Try it for a short time." No invented figures. |
| K11 | SQL "How much to record" row hides what it is (first-time) | Row label: "Record more or less detail" with "Now: Normal". |
| K12 | Refused password has no hint where to find it; no show option (first-time) | Add "Ask whoever runs Redis (or MongoDB) for the recorder's password." and a "Show password" checkbox on both forms. |
| K13 | Mongo "No answer" has no hint (first-time) | "MongoDB may be switched off, or the port is different. The usual port is 27017." |
| K14 | Duplicate lines in the SQL steps (goldfish, first-time) | Remove "Safe to run twice." under the script (it stays in the script comment) and the visible duplicate "Step 2 of 2" line. |
| K15 | Version branch unexplained (first-time) | A help line outside the script: "To see your version, run SELECT @@VERSION." The script text is not changed. |
| K16 | Redis step 2 "PASTE_A_PASSWORD", "admin" (goldfish) | Line above the command: "Replace PASTE_A_PASSWORD with the password you typed in Unravis. Give this to whoever runs Redis." Tailscale reads "a network service". |
| K17 | "Stops below 10%" (goldfish) | "Recording stops below 10% free." |
| K18 | Redis/Mongo "Save" also starts recording (goldfish) | Button "Save and start recording". |
| K19 | Card after Stop recorder loses the SQL problem (goldfish) | Card keeps a second line "Also needs you: SQL Server". |
| K20 | Esc or x during "Checking..." (clumsy C1, C2, C3) | Same on every screen: the check finishes, the shared state updates, and the overview shows a one-line notice "Check finished: <result>" until the next action. The detail card shows "Checked just now: <result>". No jump of the screen by itself. |
| K21 | Unsaved "How much to record" pick stays after Back or close (clumsy C5) | Back, Esc, close and Cancel discard the draft; the panel shows the saved value. |
| K22 | "Save anyway" counts as fine (clumsy C6) | After "Saved, not tested": headline "SQL saved, not tested", the card chip reads "Not tested" (no green Recording for SQL). The Server field refuses a multi-line paste: "That looks like a script, not a server name." |
| K23 | Clipboard rejected still says Copied and marks the step done (clumsy C8) | "Could not copy. Select the script and copy it by hand." The step is not marked done. |
| K24 | Focus: after close to BODY; after a step change to H3 or H4 inconsistently; stale status region (clumsy C11, C12, C14) | Close returns focus to "Open status". Every step change focuses the new step's heading. The status region is cleared on close. |
| K25 | Typed sign-in text lost on Esc/Back, against the round 2 ruling that drafts are kept (clumsy C10) | Builder verifies: server, login and address are kept for the session; the password is cleared. If not, fix. |
| K26 | "Step 1 done" gone after close and reopen (clumsy C4) | Builder verifies the remembered-step rule; fix if broken. |
| K27 | Targets at 1440: x 40, ? 32, Close 36 (clumsy C17); bottom bar covers last tiles at 390 (goldfish) | x, ? and Close are at least 40 px at 1440; add bottom padding so the last tile clears the bar. |

## Rejected

| Finding | Reason |
|---|---|
| "Read 2 min ago" with a 15 s recorder; last-read time does not change after a fix (goldfish, first-time, clumsy) | Stand-in time, named in the yellow bar; the real build reads the real last reading. |
| Test only passes with empty or made-up password (all) | The check is a stand-in in the prototype (yellow bar switch). The real check is the real sign-in. |
| Gaps card grey with 682 (goldfish, first-time) | Real data: old gaps, nothing to fix now. Chip stays "Old gaps". |
| Service-stopped fix needs PowerShell, no "try to start" button (goldfish) | Open owner decision, already in the report: Unravis never starts a service. |
| Clicks ignored in the first 0.4 s (first-time, clumsy) | Rejected in round 1, same reason. |
| Redis/Mongo "Step 1" with no total (goldfish) | Step 2 appears only if needed. |
| Another server looks the same; View only unclear (goldfish) | One real machine in the snapshot. |
| Three ways out x / Close / Back (goldfish) | Each does a different, labelled thing. |
| Yellow bar heaviest block; "owner's OK" wording (goldfish, first-time) | Prototype only, collapses at 390. |
| Program version, Computer, snapshot path (all) | Real facts; unchanged. |
| Blackbox never defined (clumsy) | "?" on the card explains it. |
