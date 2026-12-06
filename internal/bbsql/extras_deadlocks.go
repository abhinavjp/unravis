// bb:deadlocks (BL-810) reads the fixed system_health event_file wildcard once
// an hour, Deep tier only (measure the file scan before enabling it). SQL Server
// 2017+ exposes the UTC timestamp as a scalar column; before that the statement
// fails with error 207 and the sampler records a fixed "not supported" status.
// The file function scans the matching files, but only the timestamp and a unit
// count are projected.
//
// Victim and resource ids are NOT available: they live in event_data, which
// also holds query text, logins and host names. event_data is never selected,
// cast or parsed here (the lint bans the word in every statement). The XQuery
// over it is exactly what made the BL-790 ring-buffer read too heavy.
//
// Decode reuses the HealthEvent type and the cursor and dedupe logic of
// extras_health.go, so the payload is a list of {kind: deadlock, t} and the
// existing read side needs no change. Two deadlocks at the same instant are one
// event. The SQL has no time filter (newest 33 of the whole file history), so a
// read is truncated only when a cut row could still be new.
//
// https://learn.microsoft.com/sql/relational-databases/system-functions/sys-fn-xe-file-target-read-file-transact-sql
// Uses the existing C8 ceiling: VIEW SERVER STATE, or VIEW SERVER PERFORMANCE
// STATE on SQL Server 2022 and later. See docs/blackbox/BL-810-822-footprint.md.
package bbsql

import (
	"errors"
	"time"
)

const (
	deadlocksKind   = "deadlocks"
	lintDeadlocksID = "bb:deadlocks"
	deadlockSource  = "sys.fn_xe_file_target_read_file(N'system_health*.xel', NULL, NULL, NULL)"
	CapDeadlocks    = 32 // TOP 33 supplies the truncation sentinel
)

const stmtDeadlocks = setPrefix + `SELECT TOP 33 timestamp_utc, CAST(1 AS int) AS deadlock_count
FROM ` + deadlockSource + `
WHERE object_name = N'xml_deadlock_report'
ORDER BY timestamp_utc DESC /* unravis:bb:deadlocks */`

var errDeadlockRow = errors.New("bbsql: invalid deadlock event row")

type deadlockSampler struct {
	obs Observation
	healthCursor
}

func (deadlockSampler) ID() string              { return lintDeadlocksID }
func (deadlockSampler) Kind() string            { return deadlocksKind }
func (deadlockSampler) Interval() time.Duration { return ExtraEveryHr }

func (s *deadlockSampler) Observe(o Observation) { s.obs = o }

func (s *deadlockSampler) checkpoint() func() {
	cursor := s.cursor
	return func() { s.cursor = cursor }
}

func (s *deadlockSampler) Decode(rows []Row) (any, bool, error) {
	truncated := len(rows) > CapDeadlocks
	rows = rows[:min(len(rows), CapDeadlocks)]
	events := make([]HealthEvent, 0, len(rows))
	for _, r := range rows {
		// go-mssqldb returns datetime2 as time.Time and int as int64. Checking
		// the scalar types directly avoids copying or parsing any string reply.
		t, ok := r["timestamp_utc"].(time.Time)
		count, countOK := r["deadlock_count"].(int64)
		if len(r) != 2 || !ok || t.IsZero() || !countOK || count != 1 {
			return nil, false, errDeadlockRow
		}
		t = t.UTC()
		if t.Year() < 1 || t.Year() > 9999 || (len(events) > 0 && t.After(events[len(events)-1].T)) {
			return nil, false, errDeadlockRow
		}
		events = append(events, HealthEvent{Kind: HealthDeadlock, T: t})
	}
	// The SQL has no time filter, so it always returns the newest 33 deadlocks of
	// the whole file history. The rows over the cap are the OLDEST ones: they
	// matter only when the oldest row kept is itself still new. Otherwise every
	// row cut was reported before (or is older than the first-read lookback),
	// and a server with a long deadlock history would never read as complete.
	now := healthObservationTime(s.obs)
	truncated = truncated && len(events) > 0 && events[len(events)-1].T.After(s.since(now))
	return s.filter(events, now), truncated, nil
}

func init() {
	// completeness: api-only recorded for a SQL service on this machine; read back through blackbox series --group sqlDmv.health (CLI, MCP, Code mode)
	registerExtraStatement(lintDeadlocksID, stmtDeadlocks, CapDeadlocks, deadlockSource)
	RegisterExtraFactory(TierDeep, func() Sampler { return &deadlockSampler{} })
}
