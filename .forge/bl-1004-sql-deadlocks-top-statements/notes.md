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

## Review fixes (2026-12-22, branch external3/bl-1004-p01)

- HIGH planSeen false positives: the recorder drops a pair's row in any interval where it did not run (`bbsql` qhashSampler.Decode), so an old cached plan that ran again counted as new. Now a newly seen plan counts only with `qPlanChange` or a `qPlanCreated` inside the BL-1172 window of the previous sample: `freshPlan` exported as `bbsql.FreshPlan` and reused, not copied. TestBL1004PlanSeenNeedsAFreshPlan (failed before: the 72 h old plan gave planSeen). TestBL1004PlanSeen's flip row now carries a creation time.
- MEDIUM MCP marker cap: `capSlice` kept the oldest 100 markers, so 120 recorder notes dropped the deadlock. `bbPickMarkers` keeps deadlock, then deadlock-seen (newest first), then the rest; `markersTruncated` added to blackbox_get_events and its description (catalog digest and unravis.d.ts regenerated). TestBL1004EventsKeepDeadlockMarkersUnderTheCap (internal/mcp).
- MEDIUM REQ-024 amended, not enforced: the recorder's first cycle after a restart gives no rows (it emits no deltas), so no made-up row can appear; a window with one later sample shows that sample's real deltas. TestBL1004FirstQHashCycleAfterARestartGivesNoRows (internal/bbsql, pins existing behaviour).
- LOW deadlocksTotal counts markers: documented on the field and in REQ-010 (field name kept, the spec fixes it).
- LOW a file time suppressed every instance's counter marker: now only the instance the SQL service reads (`bbSQLFileInstance(m.Probe)`; port only = unknown = all). TestBL1004FileTimeSuppressesOnlyTheSameInstance.
- LOW a statement with only qPlanChange rows ranked with CPU 0: left out of the ranking (REQ-020 amended). TestBL1004FlipOnlyStatementIsNotRanked; TestBL1004PlanSeen's flagged statement got a next row with figures.
- LOW a byte-limited or failed SQL read said rows: it says `cut` (REQ-023/REQ-043 words: totals are lower). TestBL1004LimitedReadSaysCut.
