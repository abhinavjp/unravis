# BL-790 spec: `bb:health`, deadlock and long-wait events from system_health

> Update 2026-11-29: `bb:health` is OFF in this build (a compile-time constant, no config switch) after the live measurement. On a production host (SQL Server 2022, 24 CPUs) with the ring buffer at its 4 MB cap (8,388,028 bytes of UTF-16 text, about 4 million characters) the statement was heavy work for the SQL engine on every run (an XML cast of that buffer plus an XQuery over every event; it ran for more than 30 s in the live check before it was cancelled). The reason it is off is that server CPU and memory cost, NOT that it was slow: slowness alone is never a reason to cancel or drop a read (`docs/blackbox/LOAD-NOT-DURATION.md`). Deadlocks come from `bb:perfctr` (counter `Number of Deadlocks/sec`, key `lk.deadlocks`) and long waits from the requests and waiting data (`max_wait_ms`, `wt_max_ms`). The XQuery ring-buffer read is not to be used. The statement, sampler registration and profile entry are off (`healthEnabled = false` in `internal/bbsql/extras_health.go`); decoders and the read side stay for old dumps. A later cheaper read is BL-810 (`event_file` target, hard cap, measured cost, owner go). `internal/bbsql/cost_budget_test.go` now fails for any allowlisted statement without a stated server-load note and a row cap (a load gate, not a time gate).

## Behaviour

- New bbsql extra `bb:health`, tier Everything, kind `health`, interval 5 minutes (`DemotedInterval` rules as the other extras: widens under budget, switches off after 10 failures or a permission error).
- One allowlisted statement. It reads the `system_health` session's `ring_buffer` target, selects only: event name (`xml_deadlock_report` or `wait_info`), event timestamp (UTC), and for `wait_info` the duration in ms. No other column leaves SQL. No deadlock graph, no SQL text, no resource names, no login or host.
- Rows capped at 64 (TOP n+1 rule; over the cap sets the truncated flag).
- Go side keeps the latest timestamp seen per instance in memory. A first read after start keeps only events newer than now minus 1 hour. Events at or before the cursor are dropped, so a repeated read adds nothing. A restart can repeat events from the last hour at most once; they carry their own timestamps, so the reader de-duplicates by (kind, time).
- Output payload: a list of `{kind: "deadlock"|"longwait", t, ms}` plus a `truncated` flag. Written in the same hourly SQL file as the other extras.
- Read-back (recorder side): decode `health` lines into the existing `SQLHealthEvent` shape (kind, count, maxMs, t) so one chart code path serves both. A deadlock count lane and a long-wait lane appear in the Blackbox charts and as timeline events in `blackbox-source` (event marks, no new UI screen).
- `HealthUnavailable` ("not available") stays for hosts with no SQL service; the plain-words status says "Deadlock history needs the SQL sampler" (`sqlwords.go` style).

## Footprint (hard rule)

- Under 1% of one core average on the recorder; the SQL read is one statement per 5 minutes, parse in Go, no stored text. The XML cast of the ring buffer is the cost; measure it on a busy server (the sampler's own elapsed time is recorded and the 1 s budget applies). If it costs more than 200 ms on average, move to every 15 minutes.
- No new service, no new file type, no new setting except `sql.extras` accepting the name `health`.

## Safety

- Same ceiling and lint as every extra. Allowlist change: the two XE DMVs added to the source list with the minimum syntax needed. Opus review on the lint change only if the lint is extended; otherwise one fresh Sonnet review.
- No change to server settings, no trace flags, no blocked-process threshold.

## Done means (real data path)

- Unit tests with a fake row source for decode, cursor, de-duplication, cap, permission error.
- Lint tests: the statement passes and a variant selecting any banned word fails.
- Live: on a SQL Server with the sampler granted, force a deadlock on a scratch database (test only, owner's test instance or a local SQL Server), see it in the recording within 6 minutes with the right time. Until a live SQL Server is reachable this item stays unticked and the PR says "NOT verified live".
