# Limit our load, not the server's duration (owner rule, 2026-11-29)

Blackbox and Unravis are performance tools. Two rules, from nachi:

1. **Do not enforce time on things we do not control.** How long a server takes to answer a light read (SQL, Salt, status reads, Unravis pulls, Servers) depends on the server, not on us. Never fail, cancel or time out a pull or read only because it is slow. Show progress, keep waiting, retry only on a real error. A sane network guard (a connection that never opens) is not a duration limit.
2. **Limit the load we put on the host.** CPU, memory and network of Blackbox must stay small so it cannot slow the client's APIs and databases. Reads are light, low priority, serialized (one in flight; if one is still running, the next round skips it), and bounded in bytes and rows, not in time.

## Limit own load, not host-condition recording

The recorder keeps the fixed host counters and busiest-process list, disk and CPU detail, memory pressure, and the existing SQL Server, IIS and Redis counters on the configured cadence. The recorder's own CPU, heap and private-byte windows can widen optional sampling. A busy host or a slow response leaves the cadence alone.

Each source has one read in flight. Other sources keep recording if that read is still pending. A returned provider error, including a provider timeout, counts toward that sampler's retry back-off. A completed slow read remains valid. Back-off and in-flight skips emit rate-limited `throttled` manifest markers. See [BL-813 recorder cadence](bl813/SPEC.md) for the core groups, marker details and footprint.

## The bb:health removal is a load decision, not a timeout rule

`bb:health` (BL-790) is off (`healthEnabled = false`) because it casts the `system_health` ring buffer (up to 4 MB of text) to XML and walks every event with an XQuery on the SQL engine, on every run. That is heavy CPU and memory work on the server being investigated. It ran past 30 s on the live host, but waiting is not why it is off. Do not read it as "statements over N seconds are removed". A cheaper read is BL-810.

## Events group

The Windows event log tailer (`internal/blackbox/events.go`, `events_source.go`, `events_windows.go`) used to run an `EvtQuery` every round with an allowlist plus `EventRecordID > N` filter. The event service evaluates that filter by scanning the whole log: 6.4 to 6.7 s of work per round on BG-SRV-UK-01 (System + Application, every 15 s), the biggest own-load item. The interval stays at 15 s; each round now does less work.

- One persistent pull-mode subscription per channel (allowlist query, no record-ID or time term), opened on the first round at the end of the log (no historical backfill) and closed with the group.
- Idle round: 2 non-blocking reads (one per channel) and no log scan. A drained subscription is checked with a zero-timeout wait on its signal event; `EvtNext` runs again only after the service signals. Once a channel has a cursor above zero, an idle round also does the log-clear probe below: one unfiltered, reverse, one-record read per channel (it starts at the end of the log, no filter, no scan).
- Busy round: at most 256 events attempted across both channels (`maxEventsPerTick`, fair share per channel), read in batches of 64, within a 750 ms cooperative read budget (`eventsReadBudget`). Events not delivered stay queued for the next round and the batch says `truncated`; nothing is lost.
- The one-record newest-ID read that detects a log clear runs only when a round fetched nothing and the channel cursor is above zero.
- A failed read is returned for that round (group omitted, never 0). The next round re-creates the subscription once, from a bookmark at the last acknowledged record (or, while nothing is acknowledged yet, from the newest record the source saw when it opened). Only a "record no longer exists" answer falls back; any other failure is retried next round. If the bookmark cannot be used, the subscription restarts at the end of the log and the batch carries the `reset` and `lost` markers.
- Wire format, caps and the acknowledge-after-store contract are unchanged.

Enforced by `TestEventsIdleRoundIsOneReadPerChannel` (cursor at zero: 50 idle rounds make exactly 100 reads, no re-create, no newest-ID read; the probe with a cursor above zero is covered by `TestEventsLogClearProbe`). The 6.4 to 6.7 s figure is the measured before number; the after number has not been measured on UK-01 yet.

## Rules for new code

- A statement is allowed only with a stated server-load note and a row cap (`internal/bbsql/cost_budget_test.go`). The gate compares nothing with a time.
- A timeout may only exist where cancelling protects the server or stops pile-up. A stuck sampler is never retried every round at full cost: one in flight, skip the next round, back off, and leave a marker in the recording.
- Slow wall time is not a failure and never widens the sampling interval or puts a group on probation (BL-813: back-off depends only on the recorder's own CPU, heap and private bytes).
- Record host conditions. When the host is stressed the recording matters most: core sampling is never thinned or stopped because the host is busy; only optional heavy collectors back off, and only on the recorder's own overspend, always with a visible marker.

## Timeout audit (2026-11-29, read-only; line numbers as of develop 78948547)

WRONG = treats slowness as failure and is safe to change. KEEP = a real load or network guard. NEEDS-DESIGN = cancelling also protects the server, so a load guard comes first. Order is by how likely it hits a busy live server.

| Where | Limit | What slowness does today | Verdict |
|---|---|---|---|
| SQL sampler statements (`bbsql/runner.go:24-26,468-469`) | 3 s quick, 5 s long | `query-timeout` counts as failure, interval doubles, 10 failures latch AutoOff | WRONG (BL-812) |
| SQL rights proof (`bbsql/ceiling.go:27`) | 3 s | one slow check latches "denied" at once | WRONG (BL-812) |
| SQL slow demotion (`bbsql/backoff.go:96`) | over half the limit, 3 strikes | demoted to a 60 s interval by duration | WRONG (BL-812) |
| Recorder groups and host read (`blackbox/groups.go`, `budget.go`) | 1 s | sample dropped, probation 10 min, mandatory slow widens the interval | WRONG (BL-813) |
| Recorder reader / keeper HTTP (`reader.go` 15 s, `keeper/backend.go` 30 s Client.Timeout incl. body) | 15 to 30 s | file read cut as "did not answer" | WRONG (BL-814, connect guard stays) |
| Salt reads (`saltmaster.go` `-t` 30 s, `Invoke-RemoteSalt.ps1` 45 to 60 s) | 30 to 60 s | slow minion shown as offline / "timed out" | WRONG (BL-814) |
| Server reads: probe 8 s, multi-file 40 s, Servers browse and plan 90 s, health checks 20 s / 60 s / 150 s | 8 to 150 s | read fails | WRONG (BL-814) |
| Web read limit (`web/src/lib/requestTimeout.ts`) | 150 s | aborts the client while the server keeps working | WRONG (BL-814) |
| Mongo `maxTimeMS` 10 s / 60 s, keeper `auditReadCap` 90 s, `OperationTimeout` 5 min | | server cancels the query (protects the server) | NEEDS-DESIGN |
| `tickBudget` 5 s (SQL), Event Log read 750 ms | | cap on work per tick; the Event Log cursor continues, nothing lost | KEEP / design for partial tick |
| One read in flight, row and byte caps, `LOCK_TIMEOUT 1000`, dial and handshake timeouts, 25 MB/s pull throttle | | real load or network guards | KEEP |

Unconfirmed in the audit: a Redis timeout, whether the Go Salt master retries `ErrNoMinion`, and whether `sampler.maxReadFailures` counts slow reads.
