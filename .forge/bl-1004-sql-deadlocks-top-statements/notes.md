# BL-1004 notes

## P-01 shared series fields (2026-12-22, workstream 3, branch external3/bl-1004-p01)

Base: 895ab0221 (branch external3/bl-1003-p02 with develop merged; series-lane predecessor PR 1336 in review). BL-1003 P-03 is parked on a live read; the owner said to go on to the next packet (say so in the PR).

Found on develop before building:
- BL-1172 item 11 already records plan flips: `bbsql.QHash.PlanChange` (`qPlanChange`) and `Plans` (`internal/bbsql/extras_qhash.go`), read back through `bbsql.ValidQHash`. Reused: a row with `qPlanChange` in the window sets `planSeen`/`planSeenAt` (covers a flip whose earlier plan was read before the window); `ValidQHash` guards every row the ranking reads.
- BL-812 (built 9 Dec) is recorder-side (slow statements); nothing on the read side to reuse or skip.
- The deadlock dedupe rule (one instant read twice or in two zones counts once, deadlocks and legacy health samples) is the rule of `addHealthSeries`.
- Counter key: `sqlHost.<instance>.deadlocksPerSec`, default instance `MSSQLSERVER` (`sqlInstanceLabel`, `internal/blackbox/sqlhost.go`).

Built: `blackbox_sqldeadlocks.go`, `blackbox_sqltop.go`, five fields on `bbSeriesSQL`, the marker merge in `blackbox_series.go` (plus one line in the sample loop that hands each host sample's SQL instances to the counter collector, because the reading times are not kept anywhere else), tests `blackbox_bl1004_test.go`, golden, footprint note.

Choices the packet left open: one cap of 50 covers both marker kinds (deadlocksTotal counts both) so markers stay under the MCP cap of 100; the 8 newest plans are kept when a statement has more; planSeenAt is the newest qualifying time.
