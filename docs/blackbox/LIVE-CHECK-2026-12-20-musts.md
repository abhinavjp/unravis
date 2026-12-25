# Live check, 20 Dec 2026: Blackbox Must-haves on this PC's real recording

Where: the owner's development PC (DESKTOP-QQDVSD1, Windows 11, 32 logical processors, en-US system locale), its own running recorder (service `UnravisBlackbox`, interval 15 s, current run started 2026-12-19 11:51 UTC). A real recording, not a fixture, but **not a production server**. Read only: nothing was written to the recording, the recorder settings, a service or a server. The installed CLI is 0.1.0-rc.95; the app was not started (another Unravis instance was running), so the reads below are the offline reader (`unravis blackbox inspect --offline` on a copy) and `unravis ops logs search`. Recorded values are given as aggregates only.

What this PC cannot prove: there is no IIS (no `W3SVC`), no SQL Server instance (no `MSSQL*` service), no Redis or Garnet, and W32Time is stopped. Every check that needs one of those stays open.

## BL-108 disk latency split, IOPS, split IO, processor queue, privileged/DPC/interrupt CPU: PASS

- Presence: in the whole kept recording (169 hour files, 40,491 samples, 13 runs, 13 to 20 Dec) `diskCpu.disks[].readMs`/`writeMs` are in 40,461 samples, `readsPerSec`/`writesPerSec`/`splitIOPerSec` and `cpu.privilegedPct`/`dpcPct`/`interruptPct` in 40,438, `cpu.queueLength` in 40,462. The gap is the first two samples of each run (rates wait for their baselines, BL-121) and a few `diskCpu: busy` rounds.
- Cadence: since 18 Dec, 14,076 of 14,143 consecutive-sample gaps are 15 s (the rest 6 to 18 s).
- Against Perfmon: `typeperf` on the same nine counters (`\PhysicalDisk(0 C: D:)\...`, `\System\Processor Queue Length`, `\Processor(_Total)\...`) every 15 s for 4 minutes (10:55:25 to 10:59:10 UTC) while the recorder ran, against the recorder's 15 samples in the same window, read back through `unravis blackbox inspect --offline --group diskCpu --samples 15`:

| Figure | Perfmon mean | Recorder mean |
|---|---|---|
| read latency ms | 2.180 | 2.203 |
| write latency ms | 0.117 | 0.137 |
| reads/s | 228.0 | 233.6 |
| writes/s | 951.2 | 932.2 |
| split IO/s | 93.1 | 99.0 |
| processor queue | 0.73 | 0.33 |
| privileged % | 17.4 | 16.0 |
| DPC % | 0.44 | 0.43 |
| interrupt % | 0.66 | 0.63 |

The two read the counters at different instants of each 15 s, so small differences are expected; queue length is an instantaneous count.

## BL-121 counter engine rules: PASS on this PC (English-name rule proven in code only)

- Two baselines before a rate: in all 10 runs that reached a third sample, every rate (`privilegedPct`, `dpcPct`, `interruptPct`, `contextSwitchesPerSec`, `readsPerSec`, `writesPerSec`, `splitIOPerSec`, `hardFaultsPerSec`, `pagesPerSec`, `pageFaultsPerSec`, `maxCore*`) first appears at seq 3; seq 1 holds only gauges. The two runs that ended after one and two samples wrote no rate.
- Valid-status check: an invalid reading is left out, not written as 0. In run 82711393ecfa `perfPct` first appears at seq 4, one sample after the other rates; `diskMs` is absent (listed in `missing`) in 6 samples.
- Not capped at 100: `\Processor Information(_Total)\% Processor Performance` reached 169 and `% Processor Utility` 148 (31,722 and 3,631 samples above 100). Per-core `maxCorePct` never exceeded 100 (25,496 samples).
- English names: every add goes through `PdhAddEnglishCounterW` (`internal/blackbox/pdh_windows.go`). This PC is en-US, so a localized Windows is not proven.

## BL-1184 proc10/procIO rates: rates PROVEN, budget condition NOT met (stays open)

- Before the fix (13 to 17 Dec) `proc10` ran about 50 of 240 samples an hour and `cpuPct` was in 0 of them; `tcp` and `http` rates in the same rounds were always written. Since the run of 18 Dec 06:52 UTC, `proc10.targets[].cpuPct` and `procIO.targets[].ioReadBytesPerSec` are in every sample (240 an hour), and optional groups are no longer listed in `missing`.
- `unravis ops logs search --kind blackbox --text "budget window=" --since 2026-12-18T07:00:00Z`: 12 `over reason=own-cpu` windows (cpu 1.0 to 1.9, mean 1.17), 3 `widen 15 to 30` and 3 `stepback 30 to 15` (so the return to 15 s happens), the last over window 2026-12-19 22:56 UTC. The item's condition "no own-cpu over windows" is not met.

## BL-1160 process starts and exits: counts PROVEN, names and budget NOT (stays open)

- Marker: 40 `PING.EXE -n 46` started at 10:55:17 UTC. The next sample (10:55:27) wrote `procStarts` 97 against 8 to 22 around it (40 pings and their 40 console hosts); the sample after they ended (10:56:12) wrote `procExits` 104 against 9 to 24 around it.
- Conservation over the kept recording: for 25,505 consecutive sample pairs, the change in `sysProcesses` equals `procStarts - procExits` exactly in 18,803 and within 2 in 24,002 (the two are read at slightly different instants).
- No false starts after a restart: the first sample of each run carries `procBaseline` and no counts; the second sample's `procStarts` in the 9 runs is 6 to 61, inside the normal spread (median 12, 95th percentile 65), never the whole process list (about 550).
- Not proven: start names (only written with the `all` process scope; this recorder uses the default top-N scope and `blackbox.json` needs elevation), and the recorder's CPU budget (BL-1184 above).

## BL-123 SQL data folder lock: lock in place (item stays open)

As the normal user: listing `D:\UnravisBlackbox\sql` is refused (`UnauthorizedAccessException`) and `icacls` on it is refused, while the parent grants Users read. The SQL service runs as `NT SERVICE\UnravisBlackboxSql`. Still open: the plain-HTTP gap (`docs/research/blackbox-sql-security-review.md`) and any SQL Server instance to record.

## BL-1150 busiest core: reconfirmed (stays open)

`maxCorePct`, `maxCoreDpcPct`, `maxCoreInterruptPct` in 25,496 samples, `maxCorePct` at most 100. Still open: a host with more than 64 processors and the recorder's own CPU.

## Not provable on this PC

BL-101, BL-102, BL-103, BL-107, BL-124, BL-1154, BL-1161 (no SQL Server); BL-104 (HTTP.sys queues are read, but there is no app pool to map them to), BL-105 (the service target `svc:Tailscale` resolves and is read every sample; IIS pool mapping and runtime detection are not exercised), BL-106, BL-1153 (no IIS); BL-1162 (no Redis or Garnet); BL-1152 (W32Time stopped, no `timeSync` block, absent not 0; the `w32tm` comparison needs it running); BL-117 (the selected target is running throughout, so the "not running / not found, never 0" path and the wizard picker are not exercised; `blackbox.json` needs elevation); BL-122 (see BL-1184: over its own-CPU budget in 12 windows since 18 Dec).
