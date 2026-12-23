# Live check 2026-12-23: backlog ticks, recorder batch

Real data only. Source: this PC's installed Blackbox recorder (0.1.0-rc.98, 15 s interval), read read-only from its recording
folder and through an isolated copy of the app built from develop (631fad3d8). The check build differs from develop in two
places, both only so it can run beside the installed app: its single-instance name, and the run folder its CLI reads.
Counts, shapes and ids only: no names, paths, addresses or payloads.

This PC has one physical disk, no IIS, no SQL Server and no Redis. Nothing here is a server recording.

| Item | What was read | Result |
|---|---|---|
| BL-112 | 6,520 samples over two days: TCP retransmits, resets, outbound queue and state counts (states 2 to 11); per-owner rows hold pid and counts only; no IPv4 address anywhere in the TCP block | PASS |
| BL-115 | 480 samples of 2 hours: hard page faults, paged and non-paged pool bytes, pagefile usage and peak all present and non-zero | PASS |
| BL-116 | 6,411 samples with the selected target: read and write bytes per second, pagefile bytes, virtual bytes, elapsed seconds | PASS |
| BL-120 | 64,110 catalogue entries with name, size, time and target only, no content field | PASS |
| BL-111 | `blackbox events` over 24 h: ids, levels and counts for a volume check (Ntfs 98), port exhaustion (Tcpip 4231), crash report (1001), application hang (1002), clock change; no message text | PASS; commit exhaustion and WAS recycle did not happen here (ids are in the allow list, covered by tests only) |
| BL-1230 | `blackbox history` for one hour: aspnet, clr, iis, iisLog, mongo, mongoOps, redis, sqlHost and vm read `not-applicable`, not `collection_failed`; new samples list them under `absent` | PASS |

Found while checking BL-1230, a different defect (not fixed): the `events` group writes itself into `missing` when there was
simply no new event, so history says `collection_failed` for a quiet hour. Filed as BL-1253.

## Checked, not ticked

- BL-1017: perfPct is real in 468 of 480 samples and the series answer labels it, but no Record step text in the web app
  mentions processor speed.
- BL-1019: total read and write times are real and labelled, but the "Is the disk slow?" quick question does not put the
  total first (per-disk `readMs` sorts before `total.readMs`). One disk here, so total equals that disk.
- BL-125: list holds at most 15 rows, no duplicates, no Idle; its "Step 5 still finds the web-server row" clause needs IIS.
- BL-105: needs IIS.
