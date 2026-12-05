Cost: not reported by the tool (fresh Sonnet, medium effort, read-only)

NEWBIE REVIEW, round 2 (final), 4 Dec 2026, whole-connection build. Condensed from the reviewer's reply; triage in blackbox-status-triage-r6.md.

Tasks: (1) Redis password refused: Partly (found "Save and check" and "Change the whole connection"; the Server box is locked, so a wrong server cannot be fixed there). (2) SQL permission missing, MongoDB refused, Many problems: Partly (MongoDB clear; SQL card nearly empty with four buttons; MongoDB No answer has two near-identical buttons). (3) After saving: Partly (green Saved, then "Next: choose what to record"; unsure what Done does).

## Findings
1. [major] Redis whole form: Server field looks editable but is locked; the install-on-that-server advice is small print under the field.
2. [major] Redis step 1 "Type the recorder's password": which recorder? Password marked "(optional)" while the failed test says "Type the new password".
3. [major] Redis Test only / Save and check show "Not saved. Redis still refuses the saved password" while typing a different form; unclear whether the new values were tried.
4. [major] SQL No access: nearly empty card, four buttons, "the login" and "the numbers the recorder reads" unexplained; unclear whether to use Change the whole connection or Give the login access.
5. [major] SQL "Give the login access": step 1 says run it in SSMS, step 2 says ask an admin; "Step 1 of 2 done: you copied the script" feels like fake progress.
6. [major] After saving a SQL sign-in that still cannot read: "Saved" with a warning icon, Test only says "Failed", and the full What to record panel shows although recording stays off.
7. [major] MongoDB No answer: "Change the address" and "Change the whole connection" look the same.
8. [minor] Done after Save: "Press Done to keep it" although already saved; two green buttons when a choice changed.
9. [minor] After Redis Save the card says Recording at once with no Last read time.
10. [minor] Wording clashes: "Saved. Redis saved. Connection works."; tile text vs Standard; "Now: Standard" beside "Everything set".
11. [minor] SQL and Mongo whole forms: Authentication, Encrypt, Trust server certificate are expert words.
12. [minor] SQL What to record is very long.
13. [minor] Phone: SQL card has a big empty screen and a four-button footer; "Check connection" is a text link; script box squeezed; "Copied" shown twice.
14. [minor] Overview: "2 things need you" when SQL is only not set up; "Old gaps 682" alarming.
15. [minor] Redis whole form: placeholder "unravis-bb" looks filled; port hint does not update; Mongo with empty user and password still says "Connection works".

Words not understood: Blackbox, the recorder, login, SSMS, View server state, Windows counters vs checks, Resource Governor, latch waits, memory grants, availability group, profiler, latency monitoring, Trust server certificate, Encrypt Strict, Authentication, Standard/Everything/Deep, sealed to your Windows account, first argument of slow commands, gaps, Not set up.
