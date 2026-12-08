Cost: ~65000 tokens (estimate), 9 min

# Keeper handover prototype, clumsy-user review r1

Tested at 1440x900 and 390x844 with Playwright. Mouse, keyboard only, both themes, Mongo/Redis, This PC/server. No blockers; four majors.

## Major

1. **Two answers at once.** Open "Test failed" (or "No admin"), press Test only. The dialog shows "Mongo refused this login" and "Mongo accepted this login" together. In "Blocked today", Test only says "accepted" while the red strip says the password cannot be handed over safely.
2. **Start recording does nothing when blocked.** State "Blocked today", press Start recording: no change, no sound, no message. The strip is not announced either. The button looks live, so a hurried person presses it again.
3. **Fields lost.** Type a user, password and address, then click "Mongo" (already selected), "Redis", or Mongo again: everything resets to the defaults. Done mid-wait it also silently drops the wait and restarts it at 20 s. Toggling This PC / server mid-wait restarts the countdown at 20 s with no hint.
4. **Password carried to the wrong place.** Pick "Type a new connection": address, user and database clear, but the old password stays. Tick "Show password", press Start recording: the password stays in plain text in the greyed fields for the whole wait. Close with Esc and reopen: "Show password" is still ticked and the password is still visible.

## Minor

5. **Double-click Start recording at 390 wide.** The Cancel button lands under the second click, so the wait is cancelled at once. At 1440 it stays waiting, but the footer jumps about 66 px, so the cursor ends up on empty space.
6. **Empty address and empty password both start.** Clear both, press Start recording: it goes straight to "Windows is asking". The password is marked optional, but an empty address should say so before Windows is bothered.
7. **Close (X) mid-wait only cancels.** The dialog stays open. Only a second X, Esc or Back closes it. Back in the ready state also closes the whole dialog, not "go back".
8. **Header reads "LocalPC This server".** The fixed word "LocalPC" contradicts the server variant. The waiting text for This PC mentions "the server's screen"; the server text says "in this session". The two disagree about where the Windows window appears.
9. **Keyboard focus is lost.** At page load focus is on nothing: the first Tab goes through 15 bar buttons before reaching the dialog (F6 does work). After Test only, and during the 0.9 s "Approved" moment, focus drops to the page body. Enter in the password field does nothing, so keyboard users must Tab to the button.
10. **Esc on a closed select does nothing.** It does not close the dialog, which is inconsistent with every other field.
11. **Phone layout.** The Dark theme button sits off-screen to the right, reachable only by scrolling the state row. In Waiting and Test failed the form shrinks to about 250 px and the red-bordered password field is half hidden behind the messages. No text overflow or horizontal page scroll was found in any state, in either theme.
12. **Reopened Done dialog.** Close in Done, then "Open the Mongo dialog": it shows "Recording started" with a blank password and greyed fields, as if nothing had changed.
13. **Password typed into the address.** The hint says to leave it out, but "mongodb://user:secret@host" is accepted silently and shown in plain text. A short warning would help.

## Checked and fine

- Cancel then Start again works. Esc mid-wait returns to ready; a second Esc closes.
- Timeout after 20 s shows "Try again" and moves focus to it.
- Dark theme is readable in every state. Redis hides the Mongo-only fields.
- Nothing in the page writes the password anywhere. The only password text is the placeholder "not-secret", which is also in the page source.
