// waits.go holds the bb:waits sampler (BL-102): the per-wait-type DELTA of the
// cumulative sys.dm_os_wait_stats counters, top 20 waits, benign waits already
// filtered in SQL by the allowlisted statement, and on the second line (more.go)
// the total over all of them and the watched types (BL-1591). The payload is a validated wait
// type and two numbers — no query text, no resource description, no session
// data — and the deltas are computed here in Go, never in SQL. Samplers are not
// safe for concurrent use and never are concurrent: the runner serialises every
// tick.
package bbsql

import (
	"slices"
	"sort"
	"time"
)

// readWaits: the reply holds the watched types and the 20 longest others.
const readWaits = 6 + CapWaits

// waitsCumulative is the last cumulative sighting of one wait type, kept apart
// from Waits so the payload struct only ever carries deltas.
type waitsCumulative struct {
	ms    uint64
	tasks uint64
}

// waitsSampler turns the cumulative wait counters into per-cycle deltas. prev is
// bounded by CapWaits and the watched types: it is rebuilt from the (cap-limited) rows of this cycle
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
//   - The second line has the total over all types and the watched types, in
//     every cycle with a baseline, at 0 too. When the total or any type went
//     backwards the statistics were cleared (a restart changes the source epoch
//     instead): the line says so and holds no number.
//   - An empty reply clears every baseline, because a stale snapshot cannot
//     later be subtracted from an unknown interval.
func (s *waitsSampler) Decode(rows []Row) (any, bool, error) {
	// decodeRows lands the CUMULATIVE wait_time_ms / waiting_tasks_count into
	// Waits.DeltaMs / DeltaTasks (the columnKeys mapping); this function is
	// what turns them into deltas. It returns its fixed error untouched.
	more := takeMore("bb:waits", rows)
	var read []Waits
	if _, err := decodeRows(rows, &read, readWaits+1); err != nil {
		return nil, false, err
	}
	if len(read) == 0 {
		// Nothing seen: every baseline is stale, and an empty reply is not a
		// sample.
		s.prev, s.prevAll = map[string]waitsCumulative{}, nil
		s.baselineEpoch = s.obs.Epoch
		return nil, false, nil
	}
	var all *waitsCumulative
	if ms, tasks := wholeUpTo(more[0]["wait_all_ms"], maxWait), wholeUpTo(more[0]["wait_all_tasks"], maxWait); ms != nil && tasks != nil {
		all = &waitsCumulative{ms: *ms, tasks: *tasks}
	}

	// The first line: the 20 longest of all that waited. The watched types came first in the reply, so they go back to their place.
	cur := slices.DeleteFunc(slices.Clone(read), func(w Waits) bool { return w.DeltaMs == 0 })
	sort.SliceStable(cur, func(i, j int) bool { return cur[i].DeltaMs > cur[j].DeltaMs })
	truncated := len(cur) > CapWaits
	cur = cur[:min(len(cur), CapWaits)]

	nextPrev := make(map[string]waitsCumulative, readWaits)
	firstCycle := s.prev == nil || s.baselineEpoch != s.obs.Epoch
	cleared := false
	// change is what a wait type did since the reading before. The baseline is the current sighting, whether or not anything is emitted
	// for it: rebuilding the map from these rows is what bounds it.
	change := func(r Waits) (Waits, bool) {
		nextPrev[r.WaitType] = waitsCumulative{ms: r.DeltaMs, tasks: r.DeltaTasks}
		prev, ok := s.prev[r.WaitType]
		if firstCycle || !ok {
			return Waits{}, false // baseline only: first cycle, or an unseen key (new or re-entered)
		}
		if r.DeltaMs < prev.ms || r.DeltaTasks < prev.tasks {
			cleared = true
			return Waits{}, false // counters reset: baseline replaced, nothing emitted
		}
		return Waits{WaitType: r.WaitType, DeltaMs: r.DeltaMs - prev.ms, DeltaTasks: r.DeltaTasks - prev.tasks}, true
	}
	out := make([]Waits, 0, len(cur))
	for _, r := range cur {
		if d, ok := change(r); ok && (d.DeltaMs > 0 || d.DeltaTasks > 0) { // an idle wait type: nothing to report, no zero rows written
			out = append(out, d)
		}
	}
	sum := WaitsMore{}
	for _, waitType := range WatchedWaits {
		i := slices.IndexFunc(read, func(w Waits) bool { return w.WaitType == waitType })
		if i < 0 {
			sum.Unread = append(sum.Unread, waitType)
		} else if d, ok := change(read[i]); !ok {
			sum.Unread = append(sum.Unread, waitType)
		} else if d.DeltaMs > 0 || d.DeltaTasks > 0 {
			sum.Watched = append(sum.Watched, d)
		}
	}

	var payload any
	if len(out) > 0 {
		payload = out
	}
	if all != nil && s.prevAll != nil && !firstCycle {
		if cleared || all.ms < s.prevAll.ms || all.tasks < s.prevAll.tasks {
			sum = WaitsMore{Cleared: 1}
		} else {
			sum.AllMs, sum.AllTasks = all.ms-s.prevAll.ms, all.tasks-s.prevAll.tasks
		}
		if ValidWaitsMore(sum) {
			payload = WithMore{Payload: payload, More: sum}
		}
	}

	s.prev, s.prevAll = nextPrev, all
	s.baselineEpoch = s.obs.Epoch
	return payload, truncated, nil
}

func init() {
	RegisterSamplerFactory(func() Sampler { return &waitsSampler{} })
}
