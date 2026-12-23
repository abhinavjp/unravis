# Live check 2026-12-23, ticks-2 (Windows PC, not elevated)

State: in progress. Nothing is ticked yet.

Setup: isolated check build of develop e74c724c2 (own single-instance name, run folder and config folder with a copy of the saved Blackbox list; none of those edits committed), reading the installed recorder 0.1.0-rc.99.

## BL-1119 (marker record ids)

CLI `blackbox events`, one call per UTC day, on the recorder's own folder:

| Day | Markers | Distinct record ids | Note |
|---|---|---|---|
| 12-20 | 25 | 25 | one group of 24 same-kind rows |
| 12-21 | 31 | 31 | 7 throttled markers at one instant, 7 ids |
| 12-22 | 90 | 90 | several instants with 2 to 9 markers |
| 12-23 | 54 | 54 | several instants with 2 to 7 markers |

No marker list was cut. Still to run before a tick: the same window through MCP `blackbox_get_events` and Code Mode, and a repeat call showing the ids are stable.

## Other claims

BL-1117 and BL-1107 released: BACKLOG.md says they stay unticked while group `blackbox-reliability` is partly merged.
