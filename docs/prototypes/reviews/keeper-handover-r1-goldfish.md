Cost: ~110000 tokens, 14 min

GOLDFISH REVIEW, round 1
Reviewer: claude-sonnet-5-5, effort: medium

## Tasks
1. Partly: After I pressed "Start recording" the form's buttons were replaced by a blue box: "Windows is asking for your approval. Choose Yes in the Windows window. On a remote desktop the window can appear on the server's screen. Nothing is saved until you do." The chip changed from "Not read" to "Needs you", and a "Waiting 20 s" counter (it did count down) with a "Cancel" button appeared. So I know I must answer a Windows window and that there are 20 seconds. I could not tell why Windows asks (nothing says "administrator" or "starts a helper" until the separate "This account cannot approve administrator changes" state), what that Windows window will look like, or what "recording" will do after I say Yes. The form above stayed fully editable while waiting.
2. Partly: Two lines say different things. Under the password: "Windows will ask you to approve this once. Unravis does not save this password." The "How is it handled?" text says: "Unravis does not save it. It is never written to a file, a log or a command line." and then "The Blackbox keeps its own sealed copy on this PC, so recording continues after you close this window." The Done state repeats "The Blackbox keeps its own sealed copy of the login." So it is "not saved" and also "kept sealed on this PC by the Blackbox". I understood it goes through a "one-time private channel" to the "Blackbox helper" and is kept in a "sealed copy" on this PC, but the headline "does not save" contradicts that. The last bullet ("other programs running as you could read the password while you type it. That is the same as for your saved connections.") left me unsure whether my saved connections keep passwords in the clear.
3. Yes: After "No" in the pretend Windows panel the chip stayed "Needs you" and the box said "The Windows permission prompt was cancelled. Nothing was changed. Press the button again and choose Yes." The button is now "Try again". Nothing saved: "Nothing was changed" (the earlier box said "Nothing is saved until you do"). I had to infer that "Nothing was changed" means "nothing saved", and that "the button" means "Try again" (there is also "Test only" and "Back"). My typed password stayed in the field with dots and the screen never said whether it is still held anywhere.

## Story test
| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| Ready (first screen, "LocalPC / This PC / MongoDB / Not read") | P: a dialog to give a MongoDB login; "LocalPC" and "Not read" are not explained; page behind is only "Start an investigation" | N: nothing yet | none | no steps shown | P: nothing is wrong, but "Not read" reads like a fault | Y: fill in, press "Start recording" (or "Test only") |
| Blocked today | P | Y: "Not saved. The key keeper is not set up on this machine, so the Mongo password cannot be handed over safely. Set it up first. Use the Unravis installer that sets up the key keeper." | P: "key keeper" is unknown; no button for the installer | N | N | P: "Set it up first" but no link or button; the buttons shown (Start recording) still look usable |
| Ready, "How is it handled?" opened | Y | Y: four lines on how the password travels | none | P: describes a route, not steps | P | Y: close it again by clicking the same link; no sign it is a toggle |
| Waiting (after "Start recording") | Y | Y: Windows is asking for approval | P: the Windows window itself is not on this screen; nothing says where it is on a normal PC | P: "Needs you", "Waiting 20 s" | P: I cannot see that the Windows window really appeared | Y: "Choose Yes in the Windows window"; also "Cancel" |
| Declined ("No") | Y | Y: "The Windows permission prompt was cancelled." | none, but chip still "Needs you" and warning | N | P: "Nothing was changed" | Y: "Try again" |
| No admin | P | Y: "This account cannot approve administrator changes." | P | N | N | N: "use the pack and set the Blackbox up on the server by hand" has no link; main button still "Start recording" which would fail again |
| Helper changed | P | Y: "The Blackbox program is not the one that came with Unravis, so it was not started." | P: nothing says which file or where | N | N | P: "Reinstall Unravis" is not a button; "Try again" button beside it |
| Timed out | Y | Y: "Windows was not answered in time." | none | N | P: "Nothing was saved." | Y: "Try again" |
| Test failed | Y | Y: "Mongo refused this login." | P: does not say which of user name, password or login database | N | P: "Nothing was saved." | P: "Check the user name, password and login database, then try again" (no field is marked) |
| Test only success (clicked "Test only" in Ready) | Y | Y: "Mongo accepted this login. Nothing was started and nothing was saved." | none | N | Y | P: "Start recording" is there but not pointed to; no word that Windows will still ask later |
| Done | P: dialog now says "Recording" with the form still above it | Y: "Recording started on this PC. The Blackbox keeps its own sealed copy of the login." | none | N | Y: chip "Recording" | Y: "Open status" (goes to a "Blackbox status" stub in this prototype) |
| Redis / Server over remote desktop | P | P: only a hint line ("redis://host:6379") and "This server" label differ | none | N | N | Y |

## Scan test
Takeaway in one sentence: A dialog titled MongoDB to enter a connection and login with a "Start recording" button and something about Windows approval and a password not being saved.
Scan or read: read
Visual or wall of text: A form with many labels and hint lines; groups are clear but nearly every field has a grey sentence under it, and the approval and password explanation are sentences, not shapes. The status chip is the only quick signal and "Not read" means nothing.
Rough words on first screen: about 210 at 1440x900 (about 185 in the dialog plus the prototype's state buttons). Heaviest block: the "Waiting" box and the four-line "How is it handled?" list.

## Findings
1. [major] [disconnected] "Windows will ask you to approve this once. Unravis does not save this password." (under the Password field, Ready) against "The Blackbox keeps its own sealed copy of the login." (How is it handled? and Done)
   Expected: one clear answer to "where does my password live".
   What I saw / thought: It is not saved, and it is saved in a sealed copy. I do not know which is true.
   Why it lost me: Task 2 can only be answered by guessing which sentence wins; I might believe my password is gone when it is kept on this PC.
2. [major] [no-next-step] "This account cannot approve administrator changes. Sign in as an administrator, or use the pack and set the Blackbox up on the server by hand." (No admin state)
   Expected: a button or link for the next action.
   What I saw / thought: "the pack" is not explained and nothing is clickable. The primary button is still "Start recording", which looks like it will work.
   Why it lost me: I would press Start recording again and fail again, or stop.
3. [major] [disconnected] "Press the button again and choose Yes." (Declined state, box above "Try again")
   Expected: wording that matches the screen ("Press Try again").
   What I saw / thought: There are "Test only", "Back" and "Try again"; also I pressed "No" but the box says "cancelled".
   Why it lost me: Small, but it is the exact moment of Task 3; I had to guess which button.
4. [major] [hidden-state] Typed password field after any failure or "No" (Declined, Test failed, Timed out, Helper changed)
   Expected: a sentence saying whether the password I typed is still there or has been forgotten.
   What I saw / thought: The dots stay in the field after every failure, but are cleared after success (checked: empty in Done) without being said. The box only says "Nothing was changed".
   Why it lost me: Task 2 and 3 are about exactly this; I cannot tell whether the password is still held anywhere after a "No".
5. [major] [jargon] "How is it handled?" fourth bullet: "On a PC set up only for you, other programs running as you could read the password while you type it. That is the same as for your saved connections."
   Expected: plain risk statement or nothing.
   What I saw / thought: Alarming, unexplained ("set up only for you", "running as you"), and ties to "saved connections" which I never learned about.
   Why it lost me: It makes me doubt the safety claim in the line above it and raises a question I cannot answer.
6. [major] [jargon] "Not read" chip next to "MongoDB" (Ready) and the "?" beside it
   Expected: a word I can explain (e.g. "Not recording").
   What I saw / thought: "Not read" - read what? The "?" opens "The Blackbox records how this MongoDB is doing. Ask whoever runs it which login to use." which does not explain the chip at all.
   Why it lost me: The first thing on the screen is a status I cannot decode, and the help is about something else.
7. [major] [no-next-step] "Not saved. The key keeper is not set up on this machine ... Use the Unravis installer that sets up the key keeper." (Blocked today)
   Expected: a plain statement and a button or link; "key keeper" is never defined anywhere else.
   What I saw / thought: I do not know what a key keeper is or where "the Unravis installer" is. The form beside it still shows an active "Start recording".
   Why it lost me: I cannot act; I would still press Start recording.
8. [major] [too-much-text] "Waiting" box: "Windows is asking for your approval. Choose Yes in the Windows window. On a remote desktop the window can appear on the server's screen. Nothing is saved until you do."
   Expected: three short lines (what, do this, how long).
   What I saw / thought: The remote-desktop sentence is shown even on "This PC" where it does not apply; on a normal PC it still does not say where the window appears. I never find out why Windows asks.
   Why it lost me: Task 1: the key instruction is buried; the "why" is missing.
9. [minor] [wrong-signal] Chip "Needs you" with a warning triangle in Declined, No admin, Helper changed, Timed out and Test failed
   Expected: a chip that matches the new situation (e.g. "Not started").
   What I saw / thought: Same chip as while waiting. After a refusal or a fault it still says "Needs you".
   Why it lost me: I cannot tell waiting from failed by the chip.
10. [minor] [wrong-signal] "Test only" (Ready) versus "Start recording"
   Expected: a hint that "Test only" does not need Windows approval and that Start recording still will.
   What I saw / thought: Test only returns "Mongo accepted this login." at once, no Windows window. Then "Back" closes the dialog and the result is gone.
   Why it lost me: I thought the login was now saved or approved; "Back" quietly wipes the success message.
11. [minor] [disconnected] "Use a saved connection" list and the fields below (Ready)
   Expected: picking "Type a new connection" clears everything I typed for the previous one.
   What I saw / thought: Address, user name and database cleared but the password stayed filled in.
   Why it lost me: A password from one connection can go to another without notice.
12. [minor] [hidden-state] Approved interim: "Approved. Starting the Blackbox on this PC." (after Yes in the Windows panel)
   Expected: a spinner and some sign of progress; Cancel.
   What I saw / thought: Half a second of text with no button and no counter, then "Recording started" replaces it.
   Why it lost me: Fine in the prototype but if it takes longer I would have no way to tell it is working; the form fields still look editable.
13. [minor] [jargon] "LocalPC" dialog title (top left, beside "This PC")
   Expected: a plain title.
   What I saw / thought: "LocalPC" looks like a name or a code, then "This PC" looks like a duplicate.
   Why it lost me: Minor noise at the very top.
14. [minor] [wrong-signal] Helper changed: "The Blackbox program is not the one that came with Unravis, so it was not started. Nothing was changed. Reinstall Unravis to restore the program, then try again."
   Expected: a button for the one real action (Reinstall) instead of "Try again".
   What I saw / thought: "Try again" is the primary button, but it cannot work until I reinstall.
   Why it lost me: I would press Try again and loop.
15. [minor] [too-much-text] Mongo hint "For example: mongodb://host:27017. If you type the user name and password below, leave them out of the address." and "Choose On unless your MongoDB uses its own certificate. Ask whoever runs it." (under Connection address and Encryption)
   Expected: a placeholder in the field and a "?" for the certificate line.
   What I saw / thought: Twenty-word sentences under two fields on the first screen; "certificate" and "server trust" are not explained.
   Why it lost me: Adds to the pile before the one step that matters (the password line).
16. [minor] [other] Mobile 390x844, Waiting (dark theme)
   Expected: the Waiting box and Cancel visible together with the form.
   What I saw / thought: Works, and the pretend-Windows buttons scroll sideways; the Waiting box sits at the bottom and covers the Login database and password fields while I wait.
   Why it lost me: I cannot see or change the password while the box covers it.

## Balance
too wordy. Three worst places: (1) the "How is it handled?" four-bullet list and the sentence under the password field; (2) the Waiting box with the remote-desktop sentence; (3) hint sentences under Connection address and Encryption.

## Words I could not explain
Blackbox: used in "How is it handled?", Done, Helper changed, No admin
key keeper: Blocked today state
sealed copy: "How is it handled?" and Done
one-time private channel: "How is it handled?"
helper program: Helper changed, "How is it handled?"
the pack: No admin state
administrator changes: No admin state
Not read: chip next to MongoDB
LocalPC: dialog title
Encryption and server trust / certificate: Ready form

## Outside knowledge used
I understood "Windows window" as the Windows admin-approval pop-up (UAC) only because I know Windows shows one; the screen never says so. I understood "Mongo" and "MongoDB" as the database from the dialog title. I read "login database (optional)" and the connection address form only from general computer knowledge.
