Cost: about 120,000 tokens, about 8 min (fresh Sonnet, medium)

CLUMSY-USER REVIEW, round 1
Reviewer: claude-sonnet-5-5, effort: medium

## Tasks
1. Partly: "Start it" (SQL Server row) does not start anything; it opens a sign-in form. "Back", "‹ All status" and Esc all return to the status list, so I could get back. I could not tell what "Check connection" had done: it wiped every box I had typed in (Finding 1). "Take a snapshot" and "Stop recorder" sit side by side with the same weight. "Stop recorder" asks first ("Stop recording on this PC? Nothing is deleted." / "Yes, stop" / "Keep recording").
2. Partly: Opening "Start it" leads to "HOW THE RECORDER SIGNS IN". Typing in the wrong box is not stopped. Server, Login name and Password have no "required" attribute and no length limit. The Server box accepts "mypassword123" and the Password box accepts "sql01\SQLEXPRESS". The only help is the placeholder "sql01 or sql01\SQLEXPRESS" and the field labels. Check, Save and Start never complain about the swapped boxes.
3. Partly: A mis-click is guarded. "Stop recorder" turns into "Stop recording on this PC? Nothing is deleted." with a red "Yes, stop" and "Keep recording". A double-click on "Stop recorder" did not confirm. The second click landed on plain text. I could not tell that it worked. After "Yes, stop" the screen said "Stopped (simulated)." while the title badge still said "Recording", State still said "Recording" and "Stop recorder" was still offered.

## Findings
1. [blocker] [accident] "Check connection" in the "A saved SQL login" form (also Redis and MongoDB "Check connection")
   What I did: Chose "A saved SQL login", typed Server, Login name and Password, then pressed "Check connection". I repeated this with the keyboard (Enter on the button).
   What happened: All three boxes were emptied, including the password. Focus dropped to the page body. The message was "Failed. The SQL part is switched off, so there is nothing to check yet. Start it first." "Save sign-in" and "Start SQL recording" kept my text.
   Why it hurt: Pressing Check, an ordinary thing to do, silently destroys my typing and my place. I have to retype everything, and the message does not say the boxes were cleared.
2. [major] [no-undo] Radio choice "The recorder's Windows login" and "A saved SQL login"; Esc, "Back", "‹ All status" and "×" on the form
   What I did: Typed into the saved-login boxes, then flipped the radio to Windows login and back. In another run I pressed Esc with text in a box.
   What happened: The typed values were gone after switching the radio. Esc returned to the status list with no warning. When I reopened "Start it", the boxes were empty.
   Why it hurt: Any half-finished sign-in is thrown away without a warning or a way to undo.
3. [major] [lost-place] Browser Back while the status pop-up is open
   What I did: Opened "Open status" and "Start it", typed text, then pressed browser Back.
   What happened: I left the whole page (it went to about:blank). The pop-up and my typing were lost. No history step was kept for the pop-up or the form.
   Why it hurt: "Back" in the browser does not mean "Back" in the pop-up. Two different "Back" behaviours exist, and the browser one throws me out of the screen.
4. [major] [wrong-signal] "Start SQL recording" and "Save sign-in" in the "A saved SQL login" form
   What I did: Pressed "Start SQL recording" with all three boxes empty, and again with the Windows login selected.
   What happened: Nothing validated. The title still said "Stopped". The new line read "In the real app this starts the SQL part and the card turns to Recording." The earlier "Failed. ... Start it first." stayed above it.
   Why it hurt: I cannot tell whether the start worked. The screen gives two lines that contradict each other: "Failed" and "this starts...". It reads as demo text, not a result.
5. [major] [wrong-signal] "Save sign-in" with empty fields or only spaces
   What I did: Pressed "Save sign-in" with empty boxes, then with three spaces in each box. Then I pressed it with 5000 characters in each box.
   What happened: Empty: "In the real app the sign-in is kept on this PC only. Run Check connection to test it." With spaces: "Failed. Type the server name first." from my earlier Check, plus the "kept on this PC" line. With 5000 characters: the old "Failed" line and the "kept" line again. No box showed an error.
   Why it hurt: "Save" claims it kept an empty sign-in. Old messages pile up under new ones. I cannot tell whether anything was saved or what is current.
6. [major] [no-feedback] "Stop recorder" then "Yes, stop" (Recorder card)
   What I did: Pressed "Stop recorder", then double-clicked "Yes, stop".
   What happened: The message said "Stopped (simulated)." The badge near the title stayed "Recording", the State row stayed "Recording", and "Stop recorder" stayed available.
   Why it hurt: I could not tell whether it stopped, and I could press Stop again with no sign it was already stopped. "(simulated)" is not something a hurried user can interpret.
7. [major] [focus] The whole pop-up after any button that swaps the content ("Open status" → status, "Start it", "Stop recorder", "Yes, stop", "Take a snapshot")
   What I did: Used the keyboard, then pressed "Stop recorder".
   What happened: After "Stop recorder" the button disappeared and focus went to the pop-up's top container. After "Check connection" focus went to the page body. After "Back" or "‹ All status", focus went to the heading, not to the row I came from.
   Why it hurt: A keyboard user has to Tab from the start of the pop-up again after every action and loses their place.
8. [major] [dead-end] Many problems, SQL Server "Needs a right" with the button "Fix the right"
   What I did: Pressed "Fix the right". With Windows login chosen, the only buttons were "Check connection" and "Back".
   What happened: "Check connection" says "Failed. The login is not allowed to read server health data." Nothing says what right to grant or who grants it. "Save sign-in" appears only after I switch to "A saved SQL login".
   Why it hurt: The button name suggests a fix and gives none. I end up cycling Check, which fails each time. "Fix the right" reads like a truncated label.
9. [major] [dead-end] Many problems, Disk space "Running low" with the button "See what to do"
   What I did: Pressed "See what to do".
   What happened: It shows facts only (Drive D:, Free 8% (41 GB), Recordings use 100 MB of 2 GB allowed, Stops writing below 10% free, Kept for 7 days). No action and no instruction.
   Why it hurt: The button promises "what to do" and gives none, and the row says "Recording stops" while the header says "Recording".
10. [major] [wrong-signal] Redis "Refused" and MongoDB "No answer": buttons "Fix it", "Change the saved sign-in"
    What I did: Pressed "Fix it" on both, then "Change the saved sign-in" on Redis.
    What happened: "Change the saved sign-in" does nothing visible except the line "Opens the existing Redis sign-in box on top of this pop-up." The Mongo problem is "Nothing answered at that address and port", yet its button is also "Change the saved sign-in" (a password fix for an address problem). Redis says "Refused ... said no to the saved password", but "Check connection" returns "Failed. Nothing answered at that address and port."
    Why it hurt: Two different "Fix it" buttons look the same. A button that looks like it opens a box does not. The Redis check message contradicts the Redis problem.
11. [minor] [accident] Status row "Start it" versus form button "Start SQL recording"
    What I did: Pressed "Start it" expecting it to start.
    What happened: It opened a form. The real "Start SQL recording" button sits left of "Check connection" and "Save sign-in", in the same bright green.
    Why it hurt: "Start it" says it will start but only navigates, and the message "Start it first" in the Check error points at a button that is no longer called "Start it".
12. [minor] [lost-place] Esc with the "?" open ("What is SQL Server?")
    What I did: Opened the "?" help and pressed Esc.
    What happened: The whole pop-up closed, not just the help.
    Why it hurt: Esc is overloaded. In other places it goes back one level, in the help it closes everything, and in the Stop confirm it left the Recorder page for the status list.
13. [minor] [lost-place] Esc during "Stop recording on this PC?"
    What I did: Pressed Esc while "Yes, stop / Keep recording" were showing.
    What happened: I was taken back to the status list ("Recording. Everything works."), not just back to the Recorder card.
    Why it hurt: The prompt vanished with a page jump, and I had to guess whether Stop had been cancelled.
14. [minor] [focus] Keyboard Tab order in the pop-up
    What I did: Tabbed through the status list in the pop-up.
    What happened: Focus left the pop-up after "Close" and went behind it to "This PC", "Another server", and so on. There is no focus trap.
    Why it hurt: I can type into or press controls hidden behind the overlay.
15. [minor] [small-target] "What is SQL Server?" ("?") button and "×" Close button
    What I did: Tried to hit them at 390 px.
    What happened: "?" measures 24x24 px and "×" 36x36 px.
    Why it hurt: Easy to miss with a thumb, and a miss on "×" hits the heading or the row behind.
16. [minor] [lost-place] Form and messages when the sign-in form is tall (1440x900 and 390x844)
    What I did: Selected "A saved SQL login" and pressed Check or Save.
    What happened: The pop-up is taller than the window. The title and "×" scroll off the top. The result message lands at the very bottom edge (about 877 of 900 px; 793 of 844 px on a phone), so the line may be missed.
    Why it hurt: I see no result unless I scroll, and I lose the "×" and the title while working.
17. [minor] [no-feedback] Click outside the pop-up (backdrop)
    What I did: Clicked outside the pop-up while on the list and on the form.
    What happened: Nothing happened.
    Why it hurt: I expected it to close. It did not and gave no hint, so I hunted for "×" or "Close".
18. [minor] [other] Another server: "Copy one note for the server admin" and "Copy a note for the server admin"
    What I did: Pressed "Copy one note for the server admin".
    What happened: "A short note was copied. Send it to the server admin to run once." The note is not shown.
    Why it hurt: I cannot check what I copied, and the two screens word the button differently ("one note" / "a note").
19. [minor] [other] "Fix it" (Redis) and "Fix it" (MongoDB) in "Many problems"
    What I did: Looked for the right button for the right row.
    What happened: Both buttons have the same label and sit under different items.
    Why it hurt: Without row context, a screen-reader or keyboard user hears only "Fix it".

## Accidents the screen allowed
- Pressing "Check connection" wiped all typed Server, Login name and Password text. Not undoable. Retyping is the only recovery.
- Pressing Esc or the Windows login radio with typed text discarded it silently. Not undoable.
- Browser Back with the pop-up open left the page and the typing. Not undoable inside the pop-up.
- Pressing "Start SQL recording" or "Save sign-in" with empty or space-only boxes was accepted as if saved or started. Not harmful here, but I cannot tell what happened.
- "Stop recorder" then "Yes, stop" is two clicks, so an accident needs two deliberate clicks. "Keep recording" and "Back" undo the first step. After "Yes, stop" there is no visible "Start" to undo it, and the screen still says "Recording".
- Double-click on "Open status": the second click fell harmlessly inside the pop-up (it selected the word "Stopped"). No wrong action.
- Double-click on "Start it" opened the form once and landed on the form without side effects.
- Double-click on "Stop recorder": did not confirm.

## Keyboard-only run
Finished the "open status and reach Start it" part with Tab and Enter: Tab to "Open status: web", Enter, then Tab twice to "Start it", Enter. I could not finish "fix the recorder" without the mouse for two reasons. Pressing Enter in a text field did nothing, and "Check connection" cleared the boxes and sent focus to the page body. Arrow keys on the radios switched the choice at once. Focus after each action landed on the pop-up heading, not on the control I had used. Tab left the pop-up after "Close" and went behind it to "This PC", "Another server" and the other prototype controls. Esc goes back one level (form to status to closed), except from the "?" help or the Stop prompt where it jumps further.

## Words I could not explain
- "Needs a right" / "Fix the right": SQL Server row in "Many problems"
- "Fix it": Redis and MongoDB rows in "Many problems"
- "Change the saved sign-in": Redis and MongoDB detail pages
- "Info": badge on Gaps, Time zone and Files cards (the aria label "Gaps: 682 gaps, Info")
- "Plenty": Disk space card
- "(simulated)": "Snapshot saved (simulated)." and "Stopped (simulated)."
- "In the real app this starts the SQL part and the card turns to Recording.": Start message
- "the SQL part": "The part of the recorder that reads SQL Server is switched off."
- "Nothing found here": Redis and MongoDB "Not set up" cards
- "682 gaps / Longest 21.6 hours": Gaps card (what a gap is, and why it matters, is not said)
- "Recording. 1 thing needs you." next to "Stopped": the header says "Recording" while SQL Server is "Stopped"
