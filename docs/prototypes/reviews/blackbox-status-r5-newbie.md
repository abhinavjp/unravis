Cost: fresh Sonnet (low effort as run), 4 Dec 2026, on the whole-connection build

NEWBIE REVIEW, round 1
Reviewer: claude-sonnet-5-5, effort: low

(Summary of the reply; triage in blackbox-status-triage-r5.md.)

Tasks: Redis refused with a wrong server name: Partly (hint points at the address, but the Redis server cannot change here). SQL / MongoDB: Partly / Yes (Mongo no answer, "Change the address" is clearest). After saving: Partly ("Change connection" beside "Done" is ambiguous; the Save-and-check path ends at "Fixed. Redis is recording." with no Done or choice screen; SQL still says "Press Done" while No access).

## Findings
1. [major] The wrong-address hint shows on password and permission failures and on later steps (SQL step 1, Redis step 2 after the password was accepted), reading as a contradiction, with no pointer to which button fixes it.
2. [major] Redis refused: hint says check the address or port, but the whole form says the server name cannot change here and does not say what to do instead.
3. [major] "Change the whole connection" is a link beside the primary; nothing says when to choose which; "whole" may sound like it discards saved things.
4. [major] "Change connection" next to "Done" is ambiguous; "Save and check" path has no Done or choice screen; SQL says "Press Done to keep it" while still No access.
5. [minor] Mongo no answer: "may be switched off" gives no way to switch it on or who to ask.
6. [minor] "Check connection" is not described on failed cards.
7. [minor] SQL step 1 jargon (SSMS, SELECT @@VERSION, new query window).
8. [minor] Redis step 2 raw ACL SETUSER command is jargon.
9. [minor] Encrypt / TLS fields assume knowledge.
10. [minor] SQL after-save list has about 20 terms (latch, memory clerks, Resource Governor).
11. [minor] Service not running: admin rights not explained; "Same problem" outcome terse.
12. [minor] At 390 the link-styled buttons stack above the green one; Save and check is below the fold on Redis refused.

Wording inconsistencies: four labels for check or test (Save and check, Check connection, Test only, I did it check again); "Change the address" only on Mongo no-answer; "Change the whole connection" vs "Change connection"; password / login / sign-in for the same thing; "user" vs "login", "rights" vs "access"; "Recommended set is ticked" vs "Now: Standard"; "Saved. Redis saved."; "localhost" shown for Another server; "Computer DESKTOP-..." shown in the Another server view.

Words not explained: SSMS, login vs sign-in, port, localhost, ACL SETUSER, GRANT VIEW SERVER PERFORMANCE STATE, Encrypt / Mandatory / Strict, profiler, latch, memory clerks, Resource Governor, admin rights.
