# Triage, round 2 (final), whole-connection build (4 Dec 2026)

Reviews: `blackbox-status-r6-clumsy.md` (15) and `-r6-newbie.md` (15). Fresh Sonnet, read-only. No third round. "C" and "N" are the finding numbers.

## Fixed

| Finding | Fix |
|---|---|
| C10, N10 "Saved. Redis saved. Connection works." | The next-step banner drops the repeated "<name> saved." and reads "Saved. Connection works." (SQL: "Saved. It still cannot read the numbers the recorder reads, so recording is off."). |
| N1 Redis Server field looks editable | Label is now "Server (locked: this PC only)"; the note says "To read Redis on another server, install Unravis on that server." |
| N2 "the recorder's password"; password marked optional when it was refused | Step text: "Type the password Redis expects for Unravis." In the whole form a refused Redis or MongoDB password is labelled "Password" (not optional) with "Redis refused the saved password. Type the new password." |
| N3 failed test does not say what was tried | A refused result starts with "Tried 127.0.0.1:6380 with no user name and no password." (host and port, user, password typed, saved or none). |
| N4 SQL No access card unclear which button | The card names the login and the choice: "The login blackbox_reader can sign in but cannot read the health numbers. Give it access, or change the whole connection if the server or login is wrong." |
| N6, C3 saved but still no access reads like a success | Banner text ends "so recording is off". The next line already says "Next: give the login access." |
| C6 whole form accepts a link as the server name | "Use the server name, not a link." (SQL server field). Mongo and Redis shape checks already exist. |

## Rejected or carried

| Finding | Reason |
|---|---|
| C1 typed values missing from the whole form | `carryTyped` reads the guide fields on the screen where the whole button is pressed; the suites cover guide step 1 to whole form for Redis and Mongo. The Many-problems repeat is the intended rule: the saved connection r1 is the one that was refused. |
| C2 untested save then failed check keeps saying saved | Not reproduced; the covered flows (whole2) switch the card to the failed pattern with the whole button. Carried to the real build as a Playwright state (BBCK-12). |
| C4 wrong-address hint on refused states | Owner order of 4 Dec 12:49: the hint is part of the pattern on the Redis refused card. Kept; wording already says "could also be". |
| C5 typed password lost on Esc, Back, x | Draft rules are older and tested in earlier runs; adding a discard prompt on every exit is a new pattern. Carried as a build decision. |
| C7, N7 "Change the address" beside "Change the whole connection" | Owner asked for the whole button on every failed card next to the targeted fix; the targeted one is primary, the whole one outlined. Wording is identical on every card. |
| C8, C9 400 ms click guard, double check | The guard is deliberate against double taps; the check already blocks a second run while busy (`ui.busy`). |
| C11, C13, C14, C15 | Prototype-only control; focus return; fold at 390 (the popup scrolls, button reachable); long names. Not part of this change. |
| C12 empty password passes | Correct for a Redis without a password; the refused case is rejected (round 1 G4). |
| N5 SQL grant step wording | Older guide, tested in earlier runs, not part of this change. |
| N8, N9, N14 Done wording, Last read, overview counts | Existing flow rules; the real build shows Last read from live data. |
| N11, N12, N13, N15 jargon, long picker, phone footer, placeholders | Older screens or terms explained behind help in earlier runs; not part of this change. |

## Honest limits

Redis stays read-only on this PC. Nothing here is verified on live data. CLI, MCP and Code Mode twins are real-build items (BBCK-7, 8, 10, 11).
