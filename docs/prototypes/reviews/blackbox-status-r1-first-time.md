Cost: about 115,000 tokens, about 7 min (fresh Sonnet, medium)

FIRST-TIME USER REVIEW, round 1
Reviewer: claude-sonnet-5-5, effort: medium

## Tasks
1. Partly: Before opening anything the page shows "web", "this PC", "1 to fix" and "Last reading 3 Dec, 16:14. 100 MB of 2 GB used." After "Open status" the headline is "Recording. 1 thing needs you." with a "NEEDS YOU 1" card "SQL Server - Stopped". So it is not fully OK, and that takes two screens and a click. I could not tell whether the recorder is current: the date has no "x minutes ago" (only SQL has "Last read 2 min ago" in the "Everything works" data state). The "Recorder" card says "Recording" in green while "Gaps: 682 gaps, Longest 21.6 hours" has no colour or warning.
2. Partly: I got there by guessing. Open status > SQL Server card > "Start it" > radio "A saved SQL login" > fields "Server", "Login name", "Password" > "Save sign-in". Nothing says "Start it" leads to sign-in settings. I could not see the current sign-in method or saved values. "Check connection" fails with "The SQL part is switched off... Start it first" and empties the three fields. I could not confirm that anything was saved: "Save sign-in" and "Start SQL recording" only print "In the real app ..." messages and the card never changed.
3. Partly: After "Another server" I saw the pill "Another server" and the buttons "Details" and "Copy one note for the server admin" instead of "Start it". The reason appears only after clicking: "Details" > "This SQL Server is on another server. Its recorder holds the sign-in, so only the server admin can change it." and Recorder card > "This Blackbox is on another server. Unravis only reads it, so Start and Stop are not offered here." What I can do: look at every card, and copy a note. What I can't do: start, stop, or change sign-in. Contradiction: the "Time zone" card on another server still shows the button "Change the time zone".

## Scan test
Takeaway in one sentence: The recorder is running, but SQL Server is stopped and "Start it" is the fix.
Rough words on first screen: about 22 (the page behind the popup); about 95 once "Open status" is open.
Heaviest block of text: The "Many problems" popup, with four problem cards (name, state chip, sentence, button) plus "THE REST", about 110 words. In the normal state it is the sign-in screen: "HOW THE RECORDER SIGNS IN" with its two radio descriptions.

## Findings
1. [major] [hidden-state] "Check connection" on the sign-in screen (SQL stopped, "A saved SQL login" selected)
   Expected: It tests the server, login and password I typed.
   What I saw / thought: With server, login and password filled in, I got "Failed. The SQL part is switched off, so there is nothing to check yet. Start it first." Afterwards all three fields were empty. Clicking Check again said "Failed. Type the server name first."
   Why it lost me: I cannot test a sign-in before starting. The failure message reads as a bad login. I lose what I typed.
2. [major] [no-next-step] "Start it" button on the "SQL Server - Stopped" card
   Expected: One click starts SQL recording.
   What I saw / thought: It opens a "HOW THE RECORDER SIGNS IN" screen with the Windows login radio already chosen and no current setting shown. "Start SQL recording", "Check connection" and "Save sign-in" are three separate buttons with no order given.
   Why it lost me: "Start it" does not say it opens sign-in settings. I could not tell what the current sign-in is or which button to press first. When the Windows radio is chosen, "Save sign-in" is not shown.
3. [major] [wrong-signal] "Start SQL recording" and "Save sign-in" on the sign-in screen
   Expected: A visible result, or a validation message for empty fields.
   What I saw / thought: With empty fields, "Start SQL recording" gave "In the real app this starts the SQL part and the card turns to Recording." The card did not change. "Save sign-in" gave only "In the real app the sign-in is kept on this PC only."
   Why it lost me: I cannot tell that anything was saved or started. Empty fields are not rejected.
4. [major] [hidden-state] Task 2 when SQL is running (data state "Everything works", SQL Server card)
   Expected: Current sign-in shown, as on the Redis and MongoDB cards ("Sign-in: Saved on this PC", "Change").
   What I saw / thought: The SQL card opens the same radio chooser with only "Check connection" and "Back". No current method, no "Change", no Save.
   Why it lost me: I cannot tell how it signs in now, and I see no way to change it. It behaves differently from Redis and MongoDB.
5. [minor] [wrong-signal] Another-server popup > "Time zone" card > "Change the time zone" button
   Expected: Read-only, like Start/Stop, as the Recorder card says.
   What I saw / thought: The button is offered on another server.
   Why it lost me: The "Unravis only reads it" claim looks false here. It is unclear whether I would change this PC's or that server's time zone.
6. [major] [hidden-state] Another-server popup, rows "Details" and "Copy one note for the server admin"
   Expected: The reason I can't act is visible on the card.
   What I saw / thought: Only a small "Another server" pill. The reason sits behind "Details" or the Recorder card. The note's content is never shown, only "A short note was copied. Send it to the server admin to run once."
   Why it lost me: I do not know what I am sending or what the admin must "run". In "Many problems" there is one note for four problems, so I cannot tell which it covers.
7. [minor] [other] Another-server popup > "Redis" card ("Not set up") detail
   Expected: Nothing to fix.
   What I saw / thought: "The recorder on that server holds this login, so only its admin can change it." plus "Copy a note for the server admin".
   Why it lost me: Redis was "Nothing is broken". The note suggests a login exists.
8. [minor] [wrong-signal] The stat cards in "THE REST" (Recorder, Redis, MongoDB, Disk space, Gaps, Time zone, Files)
   Expected: Some sign that they open.
   What I saw / thought: They look like plain tiles with no arrow or hover text. I only found they open by clicking each.
   Why it lost me: Disk space, Gaps and Files open screens with only "Back", so clicking them felt like a dead end.
9. [major] [missing-capability] "Gaps" card: "682 gaps / Longest 21.6 hours"
   Expected: A flag or explanation if this matters, since I investigate slow calls.
   What I saw / thought: The detail gives "Gaps over 1 minute 682", "Longest 21.6 hours" and "Counted over last 7 days" with no dates and no cause.
   Why it lost me: The headline says "Recording" while a 21.6 hour gap exists. I cannot tell whether the data I'm about to rely on is missing.
10. [minor] [dead-end] Popup close: "Escape" key and clicking outside the popup
    Expected: The popup closes.
    What I saw / thought: Neither does anything. Only "×" or "Close" works.
    Why it lost me: Small friction.
11. [minor] [jargon] "Needs a right" with button "Fix the right" ("Many problems" state, SQL Server card)
    Expected: Plain words.
    What I saw / thought: "The login works but is not allowed to read SQL health data." The "Fix the right" screen has only a chooser and "Check connection".
    Why it lost me: I do not know which right, nor how to grant it here.
12. [minor] [no-next-step] "Fix it" on the Redis and MongoDB cards ("Many problems" state)
    Expected: The problem stays on screen.
    What I saw / thought: It opens a screen with only "Change the saved sign-in", "Check connection" and "Back". The reason ("Redis said no to the saved password.") is gone.
    Why it lost me: I lose the context of what I am fixing.
13. [minor] [too-much-text] "Redis" and "MongoDB" cards ("Not set up")
    Expected: Say it once.
    What I saw / thought: "Not set up" appears twice, then "Nothing found here".
    Why it lost me: Three lines for one fact.
14. [minor] [other] 1440x900, sign-in screen with "A saved SQL login" selected
    Expected: The action buttons visible.
    What I saw / thought: "Start SQL recording", "Check connection" and "Save sign-in" sit on the bottom edge of the viewport, cut off. "Close" in the main popup is also at the fold.
    Why it lost me: I had to scroll to find the buttons.
15. [minor] [hidden-state] "Last reading 3 Dec, 16:14" (card behind the popup, and Recorder card)
    Expected: How old it is.
    What I saw / thought: An absolute time only. SQL shows "2 min ago" in the "Everything works" state, so the formats differ.
    Why it lost me: I cannot tell in five seconds whether the recording is live.

## Balance
right. The first screen is lean and the popup is readable. If anything is too wordy: the three worst places are the "Many problems" popup, the sign-in radio descriptions, and the repeated "Not set up" lines.

## Words I could not explain
Gaps / Gaps over 1 minute: Gaps card and its detail
Readings / "Saves a reading": Files and Recorder details
Needs a right / Fix the right: "Many problems" SQL card
"The recorder's Windows login": sign-in screen radio
"health numbers": "?" help text on SQL Server
Also watching "Tailscale (service)": Recorder detail
Take a snapshot: Recorder detail
Program version 0.1.0-rc.79: Recorder detail
Files are saved in UTC: Time zone detail
Blackbox and "web": page title and card name
