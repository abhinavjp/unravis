# Live check, 23 December 2026: what the recorder records and reads back (this PC, read-only)

Recorder rc.99, installed CLI rc.95, code compared at develop d286f3a9f. Window: the 24 hours to 11:06 UTC. The PC has no SQL Server, IIS, Redis or MongoDB and is not a virtual machine.

## Result

Of 63 built collections, 10 read back with real values, 52 need something this PC does not have and 1 (extra counters) is not configured. None was recorded but unreadable. The list is in `live-verified.json`.

## Found

| Finding | State |
|---|---|
| BL-1119: the CLI gives two recorder notes of one kind and instant the same id (30 shared ids among 127 events) | fixed with a test; not yet re-read on the PC |
| Hourly groups (`facts`, `paths`) are written as "absent from this PC" whenever they are not due | fixed with a test; not yet re-read on the PC |
| BL-805: a bare `sqlHost` never appears in Missing, but `sqlHost: busy` appears on this PC with no SQL Server (3 times in 24 h) | open |
| `dumps`, `http`, `proc10`, `procIO` and `tcp` are Missing in about 17% of kept samples (about 3% in the last 24 h). Own-CPU throttling is a likely cause, not proven | open |
| `events` is listed as Missing when there are simply no new events | open |
| `ops blackbox --summary` gives min, max and average of cumulative network byte counters, which misleads | open |
| `logs tail --kind crash` with no crash files exits 0 with an empty list; its help says NOT_FOUND | open |

Not run: the doctor (the app on the PC was not reachable from the command line), MCP and Code Mode for BL-1022.
