// waits.go holds the bb:waits sampler (BL-102): the per-wait-type DELTA of the
// cumulative sys.dm_os_wait_stats counters, top 20 waits and the watched ones,
// benign waits already filtered in SQL by the allowlisted statement, and the total
// over all of them (BL-1591). The payload is a validated wait
// type and two numbers — no query text, no resource description, no session
// data — and the deltas are computed here in Go, never in SQL. Samplers are not
// safe for concurrent use and never are concurrent: the runner serialises every
// tick.
package bbsql

import (
	"math"
	"time"
)

// waitsCumulative is the last cumulative sighting of one wait type, kept apart
// from Waits so the payload struct only ever carries deltas.
type waitsCumulative struct {
	ms    uint64
	tasks uint64
}

// waitsSampler turns the cumulative wait counters into per-cycle deltas. prev is
// bounded by CapWaits: it is rebuilt from the (cap-limited) rows of this cycle
// every time, so keys that left the top 20 cannot accumulate.
type waitsSampler struct {
	prev          map[string]waitsCumulative
	prevAll       *waitsCumulative // the total over all types; nil when not read
	obs           Observation      // last observation time + source epoch (W11-05)
	baselineEpoch uint64           // epoch the current baselines were taken under
}

func (waitsSampler) ID() string   { return "bb:waits" }
func (waitsSampler) Kind() string { return "waits" }

// Interval is the 60 s the security review allowed BL-102 at (and BACKLOG.md
// BL-102 repeats): the deltas are per-interval, so a 15 s cadence would write
// four times the lines for the same information.
func (waitsSampler) Interval() time.Duration { return DemotedInterval }

// Observe records the runner's observation time and source generation. A change
// of epoch (reconnect, failure, pause, partial tick, clock jump) invalidates the
// baselines: the next Decode rebaselines and emits no delta over the unobserved
// interval (W11-05). Deltas are raw counter differences, never divided by the
// nominal cadence.
func (s *waitsSampler) Observe(o Observation) { s.obs = o }

// Decode emits, per wait type, the increase since the previous sighting of that
// same type. The rules that keep the series honest:
//
//   - The first cycle after startup (or after a source-epoch change: reconnect,
//     failure, pause, partial tick, clock jump) only records the baseline and
//     emits nothing: a delta with nothing to subtract would be a lie, and
//     "unreadable means missing, never 0".
//   - bb:waits is TOP 20 ORDER BY wait_time_ms DESC, so the row SET changes
//     between ticks. A wait type with no baseline — new, or one that fell out of
//     the top 20 and has come back — is recorded as a baseline and emits
//     nothing this cycle: the gap spans an unobserved interval, so any number
//     computed over it would be a false delta.
//   - A counter that went backwards (instance restart, DBCC SQLPERF(...,RESET))
//     replaces that wait type's baseline and emits nothing for it this cycle.
//     The following cycle is measured against the reset value.
//   - A wait type whose deltas are all zero is dropped: an idle wait carries no
//     information, and the 20-row cap makes payload the scarce resource.
//   - The total over all types is one more row, WaitTypeAll (BL-1591), in every
//     cycle with a baseline, at 0 too. When it or any kept type went backwards, the
//     statistics were cleared (a restart changes the source epoch instead): the row
//     says so and holds no total.
//   - An empty reply clears every baseline, because a stale snapshot cannot
//     later be subtracted from an unknown interval.
func (s *waitsSampler) Decode(rows []Row) (any, bool, error) {
	// decodeRows lands the CUMULATIVE wait_time_ms / waiting_tasks_count into
	// waitsRaw (the columnKeys mapping); this function is what turns them into
	// deltas. It returns its fixed error untouched.
	dropOutOfRange(rows, waitsOptional)
	var cur []waitsRaw
	truncated, err := decodeRows(rows, &cur, CapWaits)
	if err != nil {
		return nil, false, err
	}
	if len(cur) == 0 {
		// Nothing seen: every baseline is stale, and an empty reply is not a
		// sample.
		s.prev, s.prevAll = map[string]waitsCumulative{}, nil
		s.baselineEpoch = s.obs.Epoch
		return nil, false, nil
	}

	nextPrev := make(map[string]waitsCumulative, len(cur))
	firstCycle := s.prev == nil || s.baselineEpoch != s.obs.Epoch
	out := make([]Waits, 0, len(cur)+1)
	var all *waitsCumulative
	if r := cur[0]; r.AllMs != nil && r.AllTasks != nil {
		all = &waitsCumulative{ms: *r.AllMs, tasks: *r.AllTasks}
	}
	cleared := false
	for _, r := range cur {
		cum := waitsCumulative{ms: r.Ms, tasks: r.Tasks}
		// The baseline is the current sighting, whether or not anything is
		// emitted for it: rebuilding the map from these rows is what bounds it.
		nextPrev[r.WaitType] = cum
		if firstCycle {
			continue
		}
		prev, ok := s.prev[r.WaitType]
		if !ok {
			continue // unseen key (new or re-entered): baseline only, no delta
		}
		if cum.ms < prev.ms || cum.tasks < prev.tasks {
			cleared = true
			continue // counters reset: baseline replaced, nothing emitted
		}
		deltaMs := cum.ms - prev.ms
		deltaTasks := cum.tasks - prev.tasks
		if deltaMs == 0 && deltaTasks == 0 {
			continue // idle wait type: nothing to report, no zero rows written
		}
		out = append(out, Waits{WaitType: r.WaitType, DeltaMs: deltaMs, DeltaTasks: deltaTasks})
	}

	if all != nil && s.prevAll != nil && !firstCycle {
		row := Waits{WaitType: WaitTypeAll}
		if cleared || all.ms < s.prevAll.ms || all.tasks < s.prevAll.tasks {
			row.Cleared = 1
		} else {
			row.DeltaMs, row.DeltaTasks = all.ms-s.prevAll.ms, all.tasks-s.prevAll.tasks
		}
		out = append(out, row)
	}

	s.prev, s.prevAll = nextPrev, all
	s.baselineEpoch = s.obs.Epoch
	if len(out) == 0 {
		return nil, truncated, nil
	}
	return out, truncated, nil
}

// The figures added by BL-1591 and the values accepted for each.
var waitsOptional = map[string]valueRange{"wait_all_ms": {0, math.MaxInt64}, "wait_all_tasks": {0, math.MaxInt64}}

func init() {
	RegisterSamplerFactory(func() Sampler { return &waitsSampler{} })
}
