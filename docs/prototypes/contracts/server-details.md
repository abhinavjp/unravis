# Server details: build contract (BL-1325)

Approved by the owner on 2026-12-24 (cmsg_01VVUHoHEyyvssnDwyqE3iAc3xjCVwh7NCryzRNNTRjsNx) through the four-question round in
`docs/prototypes/server-details/approval-round.html`: PLACE next to "Open charts"; NAME "Server details"; SCOPE "show the current
setup and then, below, have a scalable changes section"; BUILD.

- Container: a modal pop-up over the status window. Esc and Close leave it; the status window stays.
- Head: "Server details", the Blackbox name, "Read once an hour", the time of the last reading, Refresh.
- "Show changes from": Last 24 hours (default), Last 7 days.
- A warning line when Windows is waiting for a restart.
- "Current setup": Windows, IIS, .NET, SQL Server, time zone, last restart; services; certificates; Windows updates (folded),
  and the item counts of scheduled tasks, firewall rules, DNS servers, IIS addresses and IIS app pools.
- "What changed", below it: newest first, grouped by day, filtered by kind, 20 at a time with "Show n more".
- States: loading, read failed with "Try again", no reading in the window, one reading (nothing to compare), no changes.
- Not on the screen: watched paths, certificate subjects, which scheduled task or firewall rule changed (not recorded).

Prototype file: `docs/prototypes/server-details/approval-round.html`

## Amendments

### 26 Dec 2026: Logs and settings files (BL-1178)

A minor, reversible addition under the owner's standing authority of 26 Dec 2026, drawn in
`docs/prototypes/blackbox-investigate/index.html` (screen "Server details") and described in its SPEC.md. It replaces "watched paths"
in the "Not on the screen" line above; certificate subjects and the changed task or rule stay off the screen.

- Where: the last part of "Current setup", under the heading "Logs and settings files".
- Folded by default. The fold's own line gives the counts: "N found, N could not be read, N not found".
- Open: "Unravis never opens these files." and "Changed" above the found paths, each with its everyday name, the path as plain
  text (never a link), when it last changed and, for a folder of logs, "On the server, open the newest file.". "N could not be
  read" (a link that is not followed, or an unreadable path) and "N not found" are folds inside it. A path that could not be
  read is never listed as not found.
- A path added in the settings is listed as "Extra path N" with "Path kept private."; its text is not shown.
- No paths reading in the window: "Not read", then "Tick “Log and config file paths” under What to record." (one hint line,
  as the blackbox-investigate prototype draws it; the line about a recorder from before this was added was removed on 27 Dec 2026).
- Data: `paths` and `pathsAt` of `POST /api/blackbox/{id}/facts`, the answer `unravis blackbox facts` and `blackbox_get_facts` read.
- Not built here: the "Where are the logs?" doorway from Charts and "Back to Charts" (they belong to "Find the cause").

Owner-Cite: cmsg_01VVUHoHEyyvssnDwyqE3iAcFv6zjSs96dWFW5QLkGHn2L
