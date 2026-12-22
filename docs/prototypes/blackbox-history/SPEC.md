# Blackbox "Look back" (BL-1211 packet H9) - prototype spec

Status: prototype for owner approval. The real screen is not built.
HTML: blackbox-history-PROTOTYPE.html
Changes existing screen: yes

One line: pick a date and time range in a chosen zone, see what every server recorded, what is missing and why, then read it in time order.

Entry: a third button, "Look back", on each Blackbox card, beside "Open status" and "Open charts". "Back to Blackbox" returns.

## Screen
1. Range row: From, To, Time zone, Servers (1 to 16), Look back. Under it the same range in UTC, end not included. Typed values are kept until Look back; old results dim and say to press it.
2. One button per server, with a one-phrase headline. A server that fails does not hide the others.
3. "What was recorded": Windows machine, Web (IIS), SQL Server, Redis, MongoDB on one hour axis (days past 36 hours, weeks past 62 days). Problem groups first. Open a group for its parts; a recorded part opens its readings. When every part has the same gap they show as one line. A part hidden by rule always has its own line.
4. "Readings, oldest first": closed until asked, or until an hour is picked (axis or coverage block). One list for all servers, with a filter by server. Views: Machine, Redis, MongoDB, SQL.

## States
- results - two servers, real hours from This PC
- web server - second server, Redis missed for two hours
- sql locked - SQL folder locked; statement text hidden by rule
- everything recorded - nothing missing
- older than kept - before recording began and deleted by the keep time
- not read yet - answer stopped at the byte limit; Read the rest
- not reachable - one server fails, the others are still read
- too many reads - another look back is running
- bad range - To is before From
- loading - reading servers one at a time, with Stop
- first visit - nothing asked yet
- blackbox list - where the screen is opened from

## Status words (history.v1)
| contract | shown | next step |
|---|---|---|
| data | Recorded | none |
| no_events | Nothing happened | none |
| never_recorded | Before recording began | Start where recording began |
| collector_off | Not switched on | Change what is recorded (other server: how to switch it on) |
| collector_off, SQL | Not switched on | Set up SQL recording |
| collector_off, not-applicable | Not on this server | none |
| collection_failed | Missed | Check this recorder |
| data and collection_failed in one group or server | Partly recorded | Check this recorder |
| expired | Deleted, too old | Keep recordings longer |
| restricted, locked folder | Locked | How to unlock |
| restricted, statement text | Hidden by rule | Why? |
| server coverageTo | Not read yet | Read the rest |
| server unreachable | Not reachable | Try again, Change the whole connection |

## Simulated vs Verified
- Real: This PC hour statuses for a 20 hour window and a 7 day window, and Processor, Memory used, Disk delay, Web queue readings (about 6 per hour), from a read-only `unravis ops history` read on 2026-12-22. Host name removed.
- Made up: every part reading (Process list, Windows events and so on, including process names); This PC readings shown under other dates are the 22 Dec ones repeated; the hours before, after and between the two real windows (the day pattern repeated); readings for the four hours the day does not reach; UK-WEB-01 and UK-SQL-01; every Redis, MongoDB and SQL reading; the "before recording began" start time and the expired hours in "older than kept" (no expired stretch was in the real window).
- Not built: any call from this page to the recorder. Fix buttons explain where they would go.
- Clock-change handling uses the browser's zone data; not checked against a zone database in the product.

## Acceptance tests
- results: both servers show a headline; problem groups sit first; UTC line matches the inputs.
- web server: the two missed Redis hours are hatched and offer a check.
- sql locked: parts read Locked with an unlock step; statement text says Hidden by rule.
- any range: hours with no sample never read as Complete; typed dates survive opening Servers or changing zone.
- keyboard: focus lands on a control after every action; the hour axis takes arrow keys.
- everything recorded: headline says Complete and no fix button shows.
- older than kept: deleted and before-recording stretches look different; a button narrows the range.
- not read yet: says how far it read; Read the rest is the only strong button.
- not reachable: the reachable server's data stays one click away.
- too many reads: says one runs at a time; Try again.
- bad range: Look back is disabled and the reason is shown with a fix.
- loading: a Stop button is shown.
- first visit: says to pick a time.
- blackbox list: Look back opens the screen.
