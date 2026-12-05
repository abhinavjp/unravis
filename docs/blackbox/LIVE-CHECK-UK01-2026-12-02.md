# Live check, BG-SRV-UK-01, 2 December 2026

Source: three screenshots nachi took on the server (remote session, no copy and paste) between 16:12Z and 16:59Z: the tail of `manifest.json`, the beat and budget lines of `diagnostics.log`, and `D:\UnravisBlackbox\sql\status.json` in Notepad++. Read by eye; nothing was changed on the server. A fourth set of screenshots at 17:04-17:05Z shows `status --json` and `sql-status --json`: recorderVersion 0.1.0-rc.77, service running, ok true, interval 15, 34,468 samples, 153 files, 270 MB, 41.8% free, gaps 2, last sample 17:01:09Z.

## What the screenshots show

| Fact | Evidence | Reading |
|---|---|---|
| Interval 15 s, 24 cores | beat lines `interval=15`, `cores=24` | The owner's interval is kept. |
| No missed rounds | `missed=0` in every beat shown; `lagmax` 1 (31 once) | Recording holds under load. |
| No recorder errors | `errs=0` in every beat shown | No sampler is failing in the window seen. |
| Round cost | `avg` 87-122 ms, `max` 365-875 ms | Well inside the 15 s round. |
| Memory | heap about 5 MB, private 82-91 MB, handles about 656 | Flat. |
| Own CPU | beat `cpu` 0.7-2.0% of one core; nine budget windows: 1.3, 1.0, 1.2, 2.0, 2.0, 1.2, 1.3, 1.2, 1.1 (mean about 1.4%) | Over the 1.0% budget in eight of nine windows. |
| Budget lines | every one `window=over reason=own-cpu action=- from=60 to=60` | The optional interval is already at its 60 s ceiling, so back-off has nothing left to give. The cost is in groups that run every round. |
| Slowest readers | `slow=sqlHost:365-668 ms x1`, `dumps:111-164 ms x1` per window | The two largest single costs. |
| Throttled markers | `throttled` markers with detail `own-cpu:<group>` for aspnet, clr, dumps, events, http, proc10, procIO, sqlLog and tcp, about every 10 minutes, 12:39Z-16:53Z | Visible throttling is live (BL-813 wording of the marker). |
| Scheduled markers | `scheduled` markers `facts:3600`, `paths:3600`, `sqlLog:60` at 16:36:24Z | Declared cadences are written on a start (BL-842, recording side). |
| Other | `probe enabled:false`, `sources entries=30` | As configured. |
| SQL runner | `status.json` = `{"enabled":false,"state":"denied","failures":1}` at 16:59Z | Same word as 30 Nov. See "SQL latch" below. |

## What this does and does not prove

- BL-842: the markers are in the manifest on UK-01. The BACKLOG item also needs them shown on the timeline, so it is not ticked.
- BL-813: throttled markers and the own-CPU numbers are live, but the item asks for before and after numbers and the recorder is still over budget (mean about 1.4%). Not ticked; next pass is the footprint work below.
- BL-691 / BL-604 (why `aspnet` and `events` fail): `errs=0` in the window seen and both appear only as own-CPU throttled, not as failing. No event data was seen, so this is a lead, not a close.
- Redis and Mongo: a search of `diagnostics.log` for `redis|mongo` printed nothing (four tries at 17:04Z). That proves neither that the collectors are off nor that they work.
- Not seen: per-group CPU split, timeline lanes.

## SQL latch (why `denied failures 1` stays)

The latch fix (commit 85ee380a, in rc.75 to rc.77) stops a slow or dropped rights-check query from latching `denied`. It does not clear a latch already saved on disk: `denied` is sticky and only the owner's `enable-sql` clears it (`internal/bbsql/backoff.go`, `EnableSQL` in `internal/blackbox/sqlservice.go`). The 30 Nov pull shows the latch set at 08:27Z with reason `query` (connected, a check failed) after an earlier good read; the fix was committed three minutes later. `status --json` and `sql-status --json` at 17:04-17:05Z (rc.77) still say needs-grant, runner denied, failures 1, and print no reason word. Next step is `enable-sql` (panel button or admin command), then `sql-status --json` and a look at `sql\status.json`. If it latches again, the reason word says whether the grant is incomplete.

## SQL latch: found and cleared (17:09-17:13Z)

- 17:09Z: `enable-sql` on UK-01 printed "enabled and running", but `sql-status --json` right after still said needs-grant, runner `denied`, failures 1, enabled false, no reason. Same after a repeat.
- Cause (code): the SQL runner reads `state.json` only at service start (`NewRunner`). `EnableSQL` clears the saved latch on disk but does not restart a service that is already running, so the running process keeps the latch in memory and keeps writing `denied`. The grant was not the problem.
- 17:13Z: after `Restart-Service UnravisBlackboxSql`, `sql-status --json` says state `ok`, "SQL is being recorded.", runner enabled true, state `on`, failures 0, `lastOK` 2026-12-02T17:13:16Z. So the grant and the ceiling pass on UK-01 and SQL recording works on the live path.
- Follow-up fixes (each its own PR): `enable-sql` restarts a latched running service; a `rights` reason word, `failedAt` and `code` in the status, and an honest denied sentence; `config show` prints the sql probe settings.
- Not proven yet: that SQL samples reach the timeline and the dump rows (only the runner status was read); no BACKLOG item is ticked on this alone.
