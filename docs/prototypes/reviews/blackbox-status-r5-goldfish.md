Cost: ~130k tokens, ~11 min

GOLDFISH REVIEW, round 1 (fresh Sonnet, medium effort), 4 Dec 2026, whole-connection build. Condensed from the reviewer's reply; triage in blackbox-status-triage-r5.md.

Tasks: (1) Redis refused with a wrong server name: Partly (hint is plain text, button had to be guessed; Redis server cannot change, only port). (2) SQL and MongoDB: Partly (both reach "Change the whole connection"; Another server only offers a copy-note). (3) After Save: Partly (SQL still No access but "Next: choose what to record" shows; Done reacts after about 1 s).

Scan test: scan. First screen about 25 words (75 with the prototype bar). Balance: too wordy in the SQL whole form, the SQL What-to-record block, and the repeated wrong-address line on every refused card.

## Findings
1. [major] disconnected: grey line "This could also be the wrong address or port." is plain text with no action beside it.
2. [major] no-next-step: status cards only show a small arrow; the banner is not clickable.
3. [major] wrong-signal: SQL No access shows three equal buttons (Check connection, Change the whole connection, Give the login access) with no recommendation.
4. [BLOCKER] wrong-signal: Redis whole form, Test only with an empty password says "Passed. Connected without a password." while the card says the password was refused.
5. [major] wrong-signal: "Save (still no access)" then "Not saved. Could not reach Redis at 127.0.0.1:80." (label and result disagree).
6. [major] hidden-state: "Copy a note for the server admin" appears on the Redis form only after a failed test.
7. [major] hidden-state: Done reacts only after about 1 s.
8. [major] hidden-state: SQL whole form, empty-password message sits under the field, far from Save.
9. [major] disconnected: SQL saved but still No access, yet "Next: choose what to record" and Done appear.
10. [major] no-next-step: Copy a note for the server admin only copies.
11. [major] dead-end: Service not running and Many-problems states show no start or fix button (existing guided fix lives in the card; reviewer did not find it).
12. [minor] wrong-signal: first screen shows "SQL needs you" and "Recording" chips side by side.
13. [minor] jargon: Blackbox, web, recorder.
14. [minor] jargon: SSMS, View server state, SELECT @@VERSION, GRANT, Windows counters.
15. [minor] too-much-text: SQL whole form (12 fields, long Remember password sentence).
16. [minor] Step numbering "Step 1" vs "Step 1 of 2".
17. [minor] jargon: Refused, No login, No answer, Old gaps (682 sounds bad).
18. [minor] After Mongo Save, Sign-in shows "No password" although the old login was expected.
19. [minor] Redis Same problem: message changes only in small text.
20. [minor] Mobile: made-up controls behind one Prototype controls button.
21. [minor] Prototype "?" help reveals stand-in rules.
22. [minor] Redis Not set up has no visible set-up button on the card.

Words not explained: Blackbox, web, Recorder, Refused / No access / No login / No answer, Old gaps, Standard / Everything / Deep / Custom, Counters and Checks, SSMS, redis-cli, ACL SETUSER, Encrypt / Trust server certificate, Latch waits, Memory grants, Profiler.
