Cost: not measured (one fresh Sonnet 5.5 reviewer, effort medium, about 12 min)
Prototype: web/prototype/blackbox-status-charts-PROTOTYPE.html (BL-1089, after round 1 fixes)

GOLDFISH REVIEW, round 2
Reviewer: claude-sonnet-5-5, effort: medium

## Tasks
1. Partly: typed ., localhost, web, DESKTOP-QQDVSD1 and kept the Windows account default. Nothing says whether the script must be run before Start recording; Test only passed without it; the script sits below the fold. The 2019-or-older choice silently swaps VIEW SERVER PERFORMANCE STATE for VIEW SERVER STATE.
2. Yes: "That is this PC, so the recorder's own Windows account is used." shows for ., localhost, 127.0.0.1, web, web,1433 and the computer name, not for 10.0.0.5. After picking "My own SQL login" the line vanishes with no explanation.
3. Partly: all three forms pre-tick "Save this connection for next time" with the same footer "Not ticked: used now, not kept." whether ticked or not. Banners say "Kept for next time." or "Not kept in the list." and are the only proof; Redis card says "Sign-in: Saved on this PC" even when unticked; no Forget or Remove that works.

## Findings (story-test table and scan test omitted: first screen scans, setup forms and the post-start page read as walls of text)
1. [major] [hidden-state] Footer text "Not ticked: used now, not kept." is the same ticked or not; it describes only the unticked case.
2. [major] [wrong-signal] Banner "Saved. ... Connection works. Not kept in the list." says saved and not kept together; Redis card says "Saved on this PC" when unticked.
3. [major] [hidden-state] Cards, when reopened, carry no saved or not saved marker; only a new entry in the saved-connection list.
4. [major] [disconnected] "No access" card names blackbox_reader, the script grants NT SERVICE\UnravisBlackboxSql.
5. [major] [dead-end] "Give the login access": Step 1 of 2 with no step 2 or re-check on that screen.
6. [minor] "Copied. Next is now available." with no visible Next.
7. [major] [no-next-step] SQL form: the order of "run the script" and "Start recording" is not stated; the script shows by default on this PC.
8. [minor] Encrypt / Trust server certificate unexplained.
9. [major] [disconnected] "Case: add Redis" and the Redis card are two different Redis forms with different rules.
10-14. [minor] case-screen wording ("Reached" vs "Nothing is read"), prototype-only tiles, "All fine" beside a warning line, two chips pointing opposite ways, two names for the computer (web, DESKTOP-QQDVSD1).
15. [major] [too-much-text] The page after Start recording: about 450 words and 17 option groups.
16. [minor] Dense hints (server hint, Standard-set paragraph).
17. [minor] At 390 px the footer line is cut off.
18-19. [minor] "Check connection" looks like a link; six prototype-only buttons under "More about this recorder".

## Balance
too wordy: the page after Start recording; the SQL setup form; the repeated "Next: choose what to record" lines.

## Outside knowledge used
What SQL Server/Redis/MongoDB are; SSMS; . and localhost; PowerShell as administrator; a service account; that "Not ticked: ..." means the opposite when ticked.
