Reviewer: first-time user (fresh agent)
Date: 2026-12-21
Findings: 7
Status: open items
html-sha256: afb6185192d459bbae0daa3e8b731f4ca396645caa09ca932e35a585b42332c4

Method: Playwright at 1366x768 and 1280x720, dark and light; SQL typed and pasted, MongoDB typed and pasted, all four test outcomes, Review, Place (Done and No admin approval), leave dialog. No script errors.

Previous round: fixed are the hidden admin box (now at the top of Review), the chevron turning, the Next trap wording, "Last check failed" on the Review card, "Cannot reach" and "I accept" wording, Back keeps data, leave warning. Still open: the "Sign in with" label (finding 4).

1. Silent loss (important). Mongo address and user typed but no password: Review says "No connection added." Nothing warned me. Suggest: "MongoDB is not added: type the password first." on Next, or keep the card and show "Not tested".
2. After "Read it into the boxes" focus jumps to Password and the "Used / Not used" note scrolls out of view (y=93, body starts y=241). Suggest scrolling the note into view, or saying "Done. Type the password below." beside the button.
3. The note reads "Used: server db2.example.com,1433, SQL login app, your string asked to skip the certificate check. ...Turn it off there.." (lowercase, double full stop, not a "used" item). Suggest: "Warning: your string skips the certificate check. This is not safe. Turn it off in More options."
4. "Windows sign-in / SQL login" still has no visible label (legend is screen-reader only). Suggest a visible "Sign in with".
5. Review, MongoDB: "localhost:27017, sign-in database admin, off (no tls)." No test result (SQL shows one) and jargon. Suggest: "localhost:27017. Not encrypted. Checked: works." (or "Not checked.")
6. "Ignored for safety: TrustServerCertificate: needs a SQL login." is a code word. Suggest: "Ignored: skipping the certificate check needs a SQL login."
7. Buttons differ: "Check connection" (SQL) vs "Test and list databases" (MongoDB). Use "Check connection" for both. "Skip to review with recommended settings" still sounds like it drops my entries; suggest "Go to review".

Still heavy: step 4 body is 1000-1600px in a 328-376px window; results land by auto-scroll, but I lose sight of the fields. Not blocking.

VERDICT: FAIL
