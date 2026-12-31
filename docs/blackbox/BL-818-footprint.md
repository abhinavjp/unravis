# BL-818 footprint: dynamic port range and TIME_WAIT on it

Setting: `"collectors": {"host.tcpports": {"on": true}}` in `blackbox.json`. Off by default; it needs `host.tcp`, which is on by default.

| Resource | Cost when on | Held by |
|---|---|---|
| WMI | one query an hour, every 10 minutes while it fails; at most one in flight for the life of the process | `TestBL818HungReadNeverStallsNorPilesUp` (a day of a hung service: 1 read), `TestBL818HourlyRetryStaleAndPanic` |
| Waiting on the sample | none: the read is in the background and a sample takes the last answer | same tests |
| IPv4 table | no new read: the `tcp` group's own buffer. One more pass over it: 0.14 ms and 0 allocations at the 65,536 row ceiling (measured on Linux, 4 shared cores) | `BenchmarkBL818TimeWaitInRange` |
| IPv6 table | one `GetTcp6Table2` read per sample, 60 bytes a row, refused above 65,536 rows (3.8 MB) before any allocation | `TestBL818TablesAreBoundedAndCutShortSafely` |
| Recording | about 150 bytes a sample before compression | `TestBL818CountsOnlyTimeWaitOnRangePorts` holds the exact text |
| When off | nothing: no COM, no extra table, no field | `TestBL818OffByDefaultAndSwitchedOn` |

Privacy: a local port is compared with the range and never kept; no address, port of a connection or program is recorded.

A range older than 2 hours 10 minutes is dropped, so a change of the setting shows within about an hour and a long WMI failure shows as absent.

Not measured: the cost of the WMI query itself, in the recorder and in `WmiPrvSE.exe`, and whether the recorder's service account may read `Root\StandardCimv2`. No Windows machine was available here. `TestRealDynamicPortRangeMatchesNetsh` logs the time of the first read on a Windows runner.
