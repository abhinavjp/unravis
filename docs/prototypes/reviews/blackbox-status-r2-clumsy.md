Cost: not reported by the harness (fresh Sonnet, medium)

CLUMSY-USER REVIEW, round 2
Reviewer: claude-sonnet-5-5, effort: medium

Method note: rendered screen only, via Playwright with innerText and element state checks. I did not read the page source. I viewed 4 screenshots. Where I say "stub" below, the screen gave no way to tell whether the stub or the real product caused it.

## Tasks
1. Partly: Start SQL recording with a SQL login worked ("Started. SQL recording is on. Now: saved SQL login." and the card became On / Recording). I did lose typed text: Back, Esc and a click on the dimmed area all threw away the typed Server, Login and Password with no warning. Check connection answered "Passed" for garbage and kept saying "Passed" after I changed the fields.
2. Yes, with caveats: Stop asks "Stop recording on this PC? Nothing is deleted." Focus lands on "Keep recording". Esc cancels the confirm. Double-clicking "Yes, stop" stopped it once. After that it says "Stopped by you" and offers Start recording, and a second Stop is impossible. The caveats are the stale and contradictory words around it (findings 3, 4, 5, 9).
3. Partly: Esc steps back one level sensibly (help, then confirm, then sub-screen, then home, then close, with focus returned to "Open status"). Clicking the dimmed area closes the whole pop-up from any level, and double-clicking Back opens things I did not ask for.

## Findings
1. [major] [accident] Dimmed area outside the pop-up, on the SQL sign-in form with text typed
   What I did: Chose "A saved SQL login", typed a server name, clicked the dimmed area.
   What happened: The whole pop-up closed. Reopening and pressing "Set up SQL" showed an empty form. No confirm.
   Why it hurt: One stray click lost the typed login details and took me out two levels. The same happens on the stop confirm, where the pop-up closed without stopping. That one is safe.

2. [major] [lost-place] "Back" button, Esc key, and the sign-in form (SQL; same for Redis and MongoDB)
   What I did: Typed Server, Login name and Password, then pressed Back, or pressed Esc.
   What happened: Both went back to the status list. Coming back showed empty fields. Nothing said the text was dropped. Switching between "Windows login" and "SQL login" did keep the text, which is good.
   Why it hurt: Silent loss of typed work. It also differs from the radio switch, so I could not predict which actions keep my text.

3. [major] [wrong-signal] SQL form result line "Passed. Connected and read the server version only. Nothing was changed."
   What I did: Pressed Check connection, then changed the Server and Password boxes.
   What happened: The line still said "Passed" for values I had not checked. Starting then went ahead with the new values.
   Why it hurt: A green result that no longer matches the form. I would trust a login that was never tested.

4. [major] [wrong-signal] Check connection result on the SQL form
   What I did: Put "Hunter2!pass" in Server and "sql01" in Password (swapped), then tried 5000 "x" characters in all three boxes.
   What happened: Both said "Passed. Connected and read the server version only." Spaces-only was correctly refused with "Type the server name." and the like. This looks like a stub, but nothing on screen says so.
   Why it hurt: Obviously wrong values give a pass, so the check tells me nothing. MongoDB with swapped values did catch the bad port.

5. [major] [wrong-signal] Recorder card after "Yes, stop" (state "Stopped")
   What I did: Stopped the recorder and read the card.
   What happened: Two stacked messages say the same thing: "Stopped by you. Nothing was deleted." and "Stopped. The recorder is not recording. Nothing was deleted." The table still says "Saves a reading every 15 seconds" and "Last reading 3 Dec, 16:14 (2 min ago)". The page behind the pop-up still shows "1 to fix" and "Last reading 2 min ago", not a stopped state. On the status list, "Recorder Not recording / Stopped" sits under "THE REST" and not under "NEEDS YOU", although the heading says "Recording is stopped".
   Why it hurt: I cannot tell whether it stopped, because the page behind it never changed.

6. [major] [wrong-signal] Status list headline and the card row "Recorder: Recording, Last reading 2 min ago" (every state)
   What I did: Looked at the list after Start, and in the "Everything works" state.
   What happened: The Recorder says it saves a reading every 15 s but the last reading is always 2 min ago, even after Start recording and after a snapshot. After I set up SQL, the headline became "Everything works" while Redis and MongoDB still read "Not set up" and Gaps reads "Long gap, Longest 21.6 hours with no readings". The page behind the pop-up stays at "1 to fix" even after SQL is On.
   Why it hurt: The headline contradicts the cards beneath it and the badge behind it. A gap of 2 minutes against a 15 s interval looks broken.

7. [major] [wrong-signal] Redis "Save" button and message "Saved. Press Check connection to test it."
   What I did: Entered a port and a password, pressed Save, went Back twice.
   What happened: The Redis card still reads "Not set up / Nothing found here" and "Redis is not set up". "Saved" is therefore not reflected anywhere. The form also refuses an empty Password ("Type the password."), so a Redis with no password cannot be saved.
   Why it hurt: I cannot tell whether anything was saved. I am stuck if my Redis has no password.

8. [minor] [accident] "Back" button, double-clicked, on the Recorder card
   What I did: Double-clicked Back on the Recorder card.
   What happened: The first click went back to the list. The second landed on the "Gaps" card, which opened. Double-clicking Back on the Redis form ended with the whole pop-up closed. Double-clicking "Set up SQL" or "Set up Redis" lands the second click on the form at that spot (it focused the Redis password box).
   Why it hurt: The second click lands on whatever is now under the pointer. Not destructive, but surprising.

9. [minor] [accident] "Start recording" button on the Recorder card, double-clicked
   What I did: Double-clicked "Start recording" on a stopped recorder.
   What happened: Recording started. The second click hit the button in the same spot, which had become "Stop recorder", and opened "Stop recording on this PC?". I saw no "Started" message at all.
   Why it hurt: A double-click on Start ends at a stop confirm. Safe, because the confirm must be accepted, but alarming.

10. [minor] [focus] "Start SQL recording" / "Save sign-in", and "Start recording" / "Stop recorder" (keyboard and mouse)
    What I did: Pressed the button, or pressed Enter in a field (Enter submits the form).
    What happened: The button's label changed and focus went to the page body. The next Tab went to the top of the pop-up. The sign-in forms and the Recorder card both keep the footer buttons but not my place.
    Why it hurt: I lost my place and had to Tab again from the top. Only a polite live region announces the result.

11. [minor] [wrong-signal] Recorder card "Take a snapshot"
    What I did: Pressed it while recording, and again while stopped.
    What happened: While recording it said "Snapshot saved" with no path. While stopped it said "Snapshot saved to D:\UnravisBlackbox\snapshots\status-2026-12-03-1616.json". The "Last reading" line did not change. Double-clicking gave no sign of a second snapshot.
    Why it hurt: I cannot tell where it went or whether I made two.

12. [minor] [small-target] "?" help buttons and the "×" close button at 390x844
    What I did: Measured them.
    What happened: "×" is 40x40 and the "?" next to the heading is 32x32. The prototype bar's "?" is 28x28. The radio inputs are 13x13 (their label cards are large). Footer buttons are 44 high and full width. No text was cut off or covered at 390x844, apart from an overlong Server value that scrolls inside its box.
    Why it hurt: Below the 44 px mobile-friendly size, so a hurried thumb misses.

13. [minor] [other] Tab order inside the pop-up
    What I did: Tabbed through the sign-in form.
    What happened: "×" comes last (after the footer buttons) although it sits at the top. Focus is trapped inside the pop-up correctly and wraps. The pop-up has no dialog role or label that a screen reader would pick up.
    Why it hurt: A keyboard user cannot predict where Close is.

14. [minor] [other] "Many problems" state, Recorder card
    What I did: Opened the Recorder card with the drive nearly full.
    What happened: It says "Stopped because D: has less than 10% free". Start recording is refused with "Not started. D: has less than 10% free. Open Disk space to see what to do." That is good. But the Recorder is listed under "THE REST", while the headline says "Recording has stopped", with "4 things need you".
    Why it hurt: The most serious problem is not in the "needs you" list.

## Accidents the screen allowed
- Click on the dimmed area while typing: closes the whole pop-up and the typed text is lost. Undoable by reopening and retyping.
- Esc or Back on a half-filled form: the typed text is lost. Undoable only by retyping.
- Double-click on Back / Start recording / Set up: the second click hits the next screen. Undoable (Back, Keep recording, Esc).
- Starting SQL recording without pressing Check connection (it is not required). Undoable? I found no Stop for SQL on its own card.
- Stopping the recorder: guarded by a confirm with "Keep recording" focused, Esc cancels it, and Start recording restores it. Starting again is single and clear. Fully undoable.
- Another server: no Stop, Start, Save or Set up button appears anywhere. Every card shows "Back" only, and the details say "This Blackbox is on another server. Unravis only reads it, so only the server admin can change it." The only action is "Copy a note for the server admin", which copied the note text to the clipboard and showed "Copied. Send the note below to the server admin." Double-clicking it did nothing worse. Nothing could change the other server by mistake.

## Keyboard-only run
Yes. I could Tab to "Open status", press Enter, reach "Set up SQL", Enter, ArrowDown to the login radio, Tab to the three fields, type, Tab to "Start SQL recording" and press Enter. Start worked.
Where focus went wrong:
- After Start (or Save sign-in), focus fell to the page body, and the next Tab began at "×".
- Enter inside a field submits Start without a confirm.
- Esc backs out one level each time and returns focus to the button I came from. After Esc closed the pop-up, focus went back to "Open status".

## Words I could not explain
- Blackbox: page title ("Blackbox web this PC") and "This Blackbox is on another server". There is no plain-words definition.
- Gaps / "Long gap" / "Gaps over 1 minute": status list and the Gaps card.
- "Take a snapshot": Recorder card (what is saved, where, and for what).
- "Stops writing below 10% free", "Recordings use 100 MB of 2 GB allowed": Disk space card.
- "health numbers" / "health data" / "VIEW SERVER STATE": SQL help and Many problems state.
- "Also watching Tailscale (service)": Recorder card.
- "Program version 0.1.0-rc.79": Recorder card.
- "Files are saved in UTC", "Readings 25,759": Time zone and Files cards.
- "Saved ... Press Check connection to test it": Redis (what was saved, and why the card still says Not set up).
