Cost: fresh Sonnet (low effort as run), 4 Dec 2026, on the whole-connection build

CLUMSY REVIEW, round 1
Reviewer: claude-sonnet-5-5, effort: low

(Reply saved from the reviewer; see triage in blackbox-status-triage-r5.md.)

## Findings (summary of the reply, 11 items)
1. [major] Another-server cards (SQL No access, Redis Refused, MongoDB Refused/No answer): no targeted fix, no "Change the whole connection", no wrong-address hint except MongoDB No answer.
2. [major] MongoDB Refused: typed user and password dropped when opening the whole form.
3. [minor] MongoDB: drafts kept for some fields (address) and not others (user, password) after Back and reopen.
4. [minor] Redis Refused: typed password lost after Back, x or Esc; port draft kept.
5. [minor] Made-up buttons replace the open form (prototype artifact).
6. [minor] SQL whole form: pick saved, edit server resets the dropdown; "Type a new connection" afterwards keeps old values.
7. [minor] Junk server "!!@@##" or a 3000-character name saved as "Connection works"; Mongo shows Port 27017 for junk.
8. [minor] SQL whole-form save with "Same problem" lands on "Next: choose what to record" although still No access.
9. [minor] Another-server MongoDB No answer says "localhost:27017".
10. [minor] "Change the whole connection" is a link, less prominent than primary; whole-form button reads "Save" not "Save and check"; recorded step reads "Change connection" not "Change".
11. [minor] Redis and MongoDB whole forms do not repeat the wrong-address hint.
