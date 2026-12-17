Cost: not measured (one fresh Sonnet 5.5 reviewer, effort medium, about 12 min)
Prototype: web/prototype/blackbox-status-charts-PROTOTYPE.html (BL-1089: Windows-account default for SQL on This PC, own name/IP note, "Save this connection for next time")

GOLDFISH REVIEW, round 1
Reviewer: claude-sonnet-5-5, effort: medium

## Tasks
1. Partly: reached the form by Open status > SQL Server card > Set up SQL recording. Empty "Server name", the hint names another computer's address ("192.168.4.2,1655 ... or db1"). Nothing says what to type for this computer; learned that localhost, "." and "(local)" work only after the green line "That is this PC, so the recorder's own Windows account is used." appeared.
2. Yes: after typing localhost the green line and "The recorder signs in as NT SERVICE\UnravisBlackboxSql. No user name or password to type." appear. Problems: the second line was already there before typing; after choosing "My own SQL login" the "That is this PC..." line stays next to the User name and Password boxes and contradicts it.
3. Partly: SQL/Redis/MongoDB all say "Saved. ... Connection works." whether "Save this connection for next time" is ticked or not. The explanation sits at the very bottom of a long scrolling form. Only "Change connection" > "Use a saved connection" proves it (ticked: entry appears; unticked: not). MongoDB list identical either way.

## Findings (numbered as returned; the story-test table and the scan test are omitted here, the verdict was: first screen scans, inner screens read as walls of text)
1. [major] [hidden-state] Result strip "Saved. SQL recording started. Connection works." (also Redis, MongoDB): same wording whether the box is ticked or not.
2. [major] [hidden-state] SQL/Redis/MongoDB cards after setup show no server or address and no "kept" label.
3. [major] [hidden-state] "Save this connection for next time" and its "Unticked: ..." hint sit below the fold; "Test only" and "Start recording" stay pinned, so Start recording can be pressed without seeing it.
4. [major] [no-next-step] Server name hint gives another computer's address; nothing tells what to type for this PC.
5. [major] [disconnected] "That is this PC, so the recorder's own Windows account is used." stays after choosing "My own SQL login".
6. [major] [disconnected] "No access" card names blackbox_reader, the script grants NT SERVICE\UnravisBlackboxSql.
7. [major] [dead-end] Blackbox tile on "Case: add Redis" and six "Prototype only" buttons do nothing.
8. [major] [disconnected] Case page "Save connection" says "Reached 127.0.0.1:6379" against the footer "Nothing is read until the last button."
9. [major] [wrong-signal] Cards ignore clicks for about the first second after "Open status".
10. [major] [too-much-text] SQL setup form: about 250 words and 10 fields before Start recording.
11. [minor] Saved-connection lists have sample entries before anything is saved.
12. [minor] "Test only" result strip sits under the footer buttons.
13. [minor] "Copied." appears three times; "Next" shows only after Copy script.
14. [minor] Truncated text on the "No access" card; banner without a sentence.
15. [minor] "Still not fixed..." shown twice.
16. [minor] "Old gaps" chip is neutral next to "Nothing needs you now".
17. [minor] "Last reading 3 Dec, 16:14" vs "Checked 3 Dec, 14:15".
18. [minor] "Recommended" vs "Standard".
19. [minor] "Also watching: a network service" names no service.
20. [minor] Redis "Server (locked: this PC only)" vs case page wording.

## Balance
too wordy: What to record list after Start recording (about 300 words); the SQL setup form (about 250 words); the "Give the login access" steps.

## Outside knowledge used
localhost / "." / (local) mean this computer; login vs Windows Authentication; SSMS; administrator PowerShell; standard ports; which saved entries are samples.
