// extras_health.go: bb:health, deadlock and long-wait events from the
// system_health session (BL-790).
//
// OFF IN THIS BUILD (healthEnabled, below: a compile-time constant, no config switch): the statement measured too heavy on
// a live production host, so it is not registered and is never sent. The notes in
// this header describe the statement as designed.
//
// Source: the ring_buffer target of the system_health Extended Events session,
// read with sys.dm_xe_session_targets joined to sys.dm_xe_sessions. Names and
// columns taken from the Microsoft documentation, not run against a server here:
// https://learn.microsoft.com/en-us/sql/relational-databases/system-dynamic-management-views/sys-dm-xe-session-targets-transact-sql
// (event_session_address varbinary(8), target_name nvarchar(60), target_data
// nvarchar(max), the ring buffer as XML text) and
// https://learn.microsoft.com/en-us/sql/relational-databases/system-dynamic-management-views/sys-dm-xe-sessions-transact-sql
// (address varbinary(8), name nvarchar(128)). Event shapes (xml_deadlock_report,
// wait_info with a duration data element in ms, timestamp attribute in UTC):
// https://learn.microsoft.com/en-us/sql/relational-databases/extended-events/use-the-system-health-session
// Permission: VIEW SERVER STATE (VIEW SERVER PERFORMANCE STATE on SQL Server 2022
// and later), inside the C8 ceiling.
//
// What leaves SQL: three scalar columns per event, the event name, its UTC
// timestamp text and a duration in ms (0 for a deadlock). No deadlock graph, no
// text, no resource names, no login or host: the XQuery below names only the
// event element, its @name and @timestamp attributes and the duration value.
// Two event kinds are kept: xml_deadlock_report (a deadlock) and wait_info longer
// than 15 s (a long wait; the default system_health session already filters this
// event on duration, the extra filter only makes the bound explicit).
//
// Footprint: one statement every 5 minutes. The cost is the cast of the ring
// buffer (about 4 MB) to xml; the extra's own elapsed time is bounded by the
// runner's item limit and back-off. This is the one extra that needs a derived
// table, so the lint carries one fixed carve-out for it (allowlist.go).
//
// Live check (2026-11-29, SQL Server 2022): with the ring buffer full, the cast
// plus the XQuery ran past 30 s of server work before it was cancelled, so the
// "bounded by the item limit" claim above did not make it cheap enough. The
// reason is the load on the SQL engine (CPU and memory for the XML cast and the
// walk over every event), not the waiting time. The other build-time unknowns
// (N'...' literal form, QUOTED_IDENTIFIER) were never reached.
package bbsql

import (
	"errors"
	"reflect"
	"time"
)

const (
	// CapHealth is the most events one read keeps; the statement fetches TOP 65
	// (newest first), so a 65th row proves the ring buffer held more.
	CapHealth = 64
	// healthFirstLookback is how far back the first read after a start looks.
	healthFirstLookback = time.Hour
	// healthLongWaitMs is the long-wait bound: strictly over 15 s.
	healthLongWaitMs = 15000
	// healthFutureSlack is how far ahead of the service clock an event time may be.
	healthFutureSlack = 5 * time.Minute
	// healthMaxMs bounds a duration to something a number could plausibly be.
	healthMaxMs = 1 << 40
)

// Health event kinds (a fixed enum, the same words as the host recorder's
// SQLHealthEvent kinds, so one chart path serves both).
const (
	HealthDeadlock = "deadlock"
	HealthLongWait = "longwait"
)

const stmtHealth = setPrefix + `SELECT TOP 65 x.n.value(N'@name', N'nvarchar(40)') AS health_event,
  x.n.value(N'@timestamp', N'nvarchar(40)') AS health_time,
  ISNULL(x.n.value(N'(data[@name="duration"]/value)[1]', N'bigint'), 0) AS health_ms
FROM sys.dm_xe_session_targets AS t
JOIN sys.dm_xe_sessions AS s ON s.address = t.event_session_address
CROSS APPLY (SELECT CAST(t.target_data AS xml) AS d) AS c
CROSS APPLY c.d.nodes(N'/RingBufferTarget/event[@name="xml_deadlock_report" or (@name="wait_info" and data[@name="duration"]/value>15000)]') AS x(n)
WHERE s.name = N'system_health' AND t.target_name = N'ring_buffer'
ORDER BY health_time DESC /* unravis:bb:health */`

// healthSource is the FROM source as the lint renders it (derived table replaced
// by its placeholder word); registerExtraStatement approves exactly this.
const healthSource = "sys.dm_xe_session_targets AS t JOIN sys.dm_xe_sessions AS s ON s.address = t.event_session_address CROSS APPLY " +
	lintHealthDerivedWord + " AS c CROSS APPLY c.d.nodes(N'/RingBufferTarget/event[@name=\"xml_deadlock_report\" or (@name=\"wait_info\" and data[@name=\"duration\"]/value>15000)]') AS x(n)"

// HealthEvent is one bb:health or bb:deadlocks payload entry: a fixed kind, the event's UTC time
// and a duration in ms (0 for a deadlock). Never event text.
type HealthEvent struct {
	Kind string    `json:"kind"`
	T    time.Time `json:"t"`
	Ms   uint64    `json:"ms"`
}

// healthRow is the raw decoded row, before the event name and time are checked.
type healthRow struct {
	Event string `json:"healthEvent"`
	Time  string `json:"healthTime"`
	Ms    uint64 `json:"healthMs"`
}

var (
	errHealthEvent = errors.New("bbsql: invalid health event")
	errHealthTime  = errors.New("bbsql: invalid health time")
)

// healthSampler keeps one in-memory cursor: the newest event time already
// reported. It is not tied to the runner epoch on purpose: events carry their own
// timestamps, so a reconnect cannot make a gap look like zero, and a repeat after
// a restart is removed by the reader (it de-duplicates by kind and time).
type healthSampler struct {
	obs Observation
	healthCursor
}

type healthCursor struct {
	cursor time.Time // zero until the first successful read
}

func (healthSampler) ID() string              { return "bb:health" }
func (healthSampler) Kind() string            { return "health" }
func (healthSampler) Interval() time.Duration { return ExtraEvery5m }

func (s *healthSampler) Observe(o Observation) { s.obs = o }

func (s *healthSampler) Decode(rows []Row) (any, bool, error) {
	var raw []healthRow
	truncated, err := decodeRows(rows, &raw, CapHealth)
	if err != nil {
		return nil, false, err
	}
	now := healthObservationTime(s.obs)
	var events []HealthEvent
	var oldest time.Time // time of the last (oldest) row kept, whatever its kind
	for _, r := range raw {
		var kind string
		switch r.Event {
		case "xml_deadlock_report":
			kind = HealthDeadlock
		case "wait_info":
			kind = HealthLongWait
		default:
			return nil, false, errHealthEvent
		}
		t, err := time.Parse(time.RFC3339Nano, r.Time)
		if err != nil {
			return nil, false, errHealthTime
		}
		t = t.UTC()
		oldest = t
		if r.Ms >= healthMaxMs {
			return nil, false, errHealthEvent
		}
		if kind == HealthDeadlock {
			r.Ms = 0 // a deadlock has no duration
		} else if r.Ms <= healthLongWaitMs {
			continue // not a long wait
		}
		events = append(events, HealthEvent{Kind: kind, T: t, Ms: r.Ms})
	}
	// The ring buffer reports truncation only when the oldest kept row is new.
	truncated = truncated && oldest.After(s.since(now))
	return s.filter(events, now), truncated, nil
}

func healthObservationTime(o Observation) time.Time {
	if o.Time.IsZero() {
		return time.Now().UTC()
	}
	return o.Time.UTC()
}

func (c healthCursor) since(now time.Time) time.Time {
	if c.cursor.IsZero() {
		return now.Add(-healthFirstLookback)
	}
	return c.cursor
}

// filter takes validated events in newest-first order and reuses their slice.
// Time only advances after validation of the whole reply.
func (c *healthCursor) filter(events []HealthEvent, now time.Time) any {
	since, future := c.since(now), now.Add(healthFutureSlack)
	latest := since
	out := events[:0]
	seen := make(map[HealthEvent]bool, len(events))
	for _, e := range events {
		if !e.T.After(since) || e.T.After(future) {
			continue // already reported, too old for a first read, or dated in the future
		}
		if seen[e] {
			continue
		}
		seen[e] = true
		out = append(out, e)
		if e.T.After(latest) {
			latest = e.T
		}
	}
	c.cursor = latest
	if len(out) == 0 {
		return nil
	}
	// Oldest first, the order the other series use.
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

// healthEnabled switches the COLLECTION of bb:health. It is false: the statement
// is not in the send policy and the sampler is not registered, so nothing here
// reaches SQL Server. Measured on a live production host (SQL Server 2022, 24
// CPUs) with the ring buffer at its 4 MB cap (8,388,028 bytes of UTF-16 text, about 4 million characters): the cast of
// target_data to xml plus the XQuery over every event ran past 30 s of server work before it was
// cancelled. What rules it out is the cost to the SQL engine on every run (an
// XML cast of the whole buffer plus an XQuery over every event: CPU and memory
// on the host being investigated), NOT how long it took: slowness alone never
// switches a read off (docs/blackbox/LOAD-NOT-DURATION.md). Blackbox is a
// performance tool with a near-zero footprint rule, so this read is off the
// recording path. Deadlocks are recorded by bb:perfctr (counter "Number of
// Deadlocks/sec", key lk.deadlocks) and long waits show in the requests and
// waiting data (max_wait_ms, wt_max_ms); the deadlock rate and current long waits stay; discrete event times and the over-15 s wait detection are lost until a later read. A later, cheaper read
// is BL-810 (event_file target, hard row and byte cap, measured cost first).
//
// Everything else in this file stays: the types, CapHealth, the sampler's
// Decode, the column map and the row spec, and the read side (readback.go
// ValidHealthEvent, the series, the web labels), so dumps already recorded by
// services that did collect health still read back.
const healthEnabled = false

func init() {
	// Always registered: the decode side only (column keys and the row contract).
	registerExtraColumns(map[string]string{
		"health_event": "healthEvent", "health_time": "healthTime", "health_ms": "healthMs",
	})
	registerExtraRowSpec(reflect.TypeOf(healthRow{}), specAll("healthEvent", "healthTime", "healthMs"))
	if !healthEnabled {
		return
	}
	registerExtraStatement("bb:health", stmtHealth, CapHealth, healthSource)
	RegisterExtraFactory(TierEverything, func() Sampler { return &healthSampler{} })
}
