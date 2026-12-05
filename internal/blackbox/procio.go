package blackbox

import (
	"sort"
	"strings"
	"time"
)

// BBX-3-03 per-process I/O, pagefile, virtual bytes and elapsed time for the
// owner-selected targets (any runtime). One reused PDH query over the Process
// wildcards; #N instances map to PIDs via ID Process and to a start time derived
// from Elapsed Time, confirmed against the shared per-tick view's (PID, start)
// identity within pdhCreationSlack. English paths only. No text, no attach/dump,
// no goroutine/ticker.

func init() { RegisterGroup("procIO", true, newProcIOGroup) }

// procIOPaths is the ID Process mapping plus the per-process detail counters.
// Windows has NO "Creation Time" Process counter (checked with typeperf -qx), so
// the process start is derived from Elapsed Time: start = tick time minus
// Elapsed Time, compared with the resolver's start within pdhCreationSlack.
// The (PID, start) pair is still the identity; Elapsed Time is also a metric.
func procIOPaths() []string {
	return []string{
		`\Process(*)\ID Process`,
		`\Process(*)\IO Read Bytes/sec`,
		`\Process(*)\IO Write Bytes/sec`,
		`\Process(*)\Page File Bytes`,
		`\Process(*)\Virtual Bytes`,
		`\Process(*)\Elapsed Time`,
	}
}

const procIOPrefix = `\Process(`

// procIOIdentityCounters are read for every process; procIOMetricCounters only
// for the processes that joined a selected target (see procscope.go).
var (
	procIOIdentityCounters = []string{"ID Process", "Elapsed Time"}
	procIOMetricCounters   = []string{"IO Read Bytes/sec", "IO Write Bytes/sec", "Page File Bytes", "Virtual Bytes"}
)

// filetimeUnixEpochDiff is the FILETIME tick count of the unix epoch
// (1970-01-01) relative to the FILETIME epoch (1601-01-01). Shared by every
// per-process group's creation-time join.
const filetimeUnixEpochDiff int64 = 11644473600 * filetimeTicksPerSecond

// pdhCreationSlack bounds the error of the start time derived from Elapsed Time:
// PDH stamps the sample slightly before or after our own clock read, Elapsed Time
// is whole seconds, and the resolver start is truncated to a second. A different
// process that reused the PID started more than this long ago or later, so it is
// rejected; a PID reused inside this window needs sub-3-second process churn on
// the same PID, which Windows (4-byte, slowly recycled PIDs) does not do.
const pdhCreationSlack = 3 * filetimeTicksPerSecond

// unixToFiletime converts a time to FILETIME ticks (100 ns since 1601).
func unixToFiletime(t time.Time) float64 {
	return float64(t.UnixNano()/100 + filetimeUnixEpochDiff)
}

// creationWindow returns the [lo, hi) FILETIME tick range that the resolver's
// unix-second Start represents. The resolver truncates StartTicks to Start, so
// the true creation lies somewhere in this window.
func creationWindow(startUnix int64) (lo, hi int64) {
	lo = startUnix*filetimeTicksPerSecond + filetimeUnixEpochDiff
	return lo, lo + filetimeTicksPerSecond
}

// creationConfirmed reports whether a derived start (FILETIME ticks as float64)
// confirms the target's unix-second Start within pdhCreationSlack. A Start of 0
// (unreadable creation) never confirms. This is the SECONDS-ONLY fallback join;
// targetCreationConfirmed is the join used when the view carries StartTicks.
func creationConfirmed(creationTicks float64, startUnix int64) bool {
	if startUnix <= 0 {
		return false
	}
	lo, hi := creationWindow(startUnix)
	return creationTicks >= float64(lo-pdhCreationSlack) && creationTicks < float64(hi+pdhCreationSlack)
}

// targetHasCreation reports whether the captured target carries any creation
// identity at all: the lossless ticks when present, otherwise unix seconds.
// A target with neither is unreadable and never joins (missing, never 0).
func targetHasCreation(t ResolvedTarget) bool {
	return t.StartTicks != 0 || t.Start > 0
}

// targetCreationConfirmed reports whether a derived start (FILETIME ticks as
// float64) confirms the captured target's creation identity.
//
// When the view carries the lossless StartTicks, the derived start must match
// those ticks within pdhCreationSlack. When StartTicks is absent (a seconds-only
// view), it falls back to the unix-second window (creationConfirmed). Two
// same-PID lifetimes closer than the slack cannot be told apart; Windows does not
// recycle a PID that fast.
func targetCreationConfirmed(creationTicks float64, t ResolvedTarget) bool {
	if t.StartTicks != 0 {
		d := creationTicks - float64(t.StartTicks)
		return d >= -float64(pdhCreationSlack) && d <= float64(pdhCreationSlack)
	}
	return creationConfirmed(creationTicks, t.Start)
}

// procIOCounter binds one expanded detail path to its instance and counter name;
// key is the engine output key (NUL cannot occur in an instance name).
type procIOCounter struct {
	key   string
	inst  string
	field string
}

type procIOGroup struct {
	src      CounterSource
	engine   *Engine
	counters []procIOCounter
	targets  func() []ResolvedTarget
	changed  func() bool
	cores    int
	owned    bool // factory created the source: Close owns it
	scope    *procScope
}

func newProcIOGroup(d GroupDeps) (Group, error) {
	src, owned := d.Source, false
	if src == nil {
		if d.Targets == nil {
			// Nothing selected: do not create a machine-wide detail query at all
			// (W2-04). The per-tick short-circuit alone still expanded, added and
			// primed every Process instance before filtering the output.
			return nil, errNoTargets
		}
		p, err := NewPDHSourceScoped(procIOPaths(), procIOIdentityCounters)
		if err != nil {
			return nil, err // no PDH (non-Windows): group skipped
		}
		src, owned = p, true
	}
	g := &procIOGroup{src: src, targets: d.Targets, changed: d.ProcessSetChanged, cores: d.Cores, owned: owned, scope: newProcScope(src)}
	g.rebuild(procIOPathsOf(src))
	return g, nil
}

func (g *procIOGroup) Name() string   { return "procIO" }
func (g *procIOGroup) Optional() bool { return true }

func procIOPathsOf(src CounterSource) []string {
	if p, ok := src.(interface{ Paths() []string }); ok {
		return p.Paths()
	}
	return nil
}

// procIOKind: IO bytes/sec are PDH rates (two-baseline gated); rest gauges.
func procIOKind(counter string) (CounterKind, bool) {
	switch counter {
	case "ID Process", "Page File Bytes", "Virtual Bytes", "Elapsed Time":
		return KindGauge, true
	case "IO Read Bytes/sec", "IO Write Bytes/sec":
		return KindPDHRate, true
	}
	return 0, false
}

// procIOMapping reports whether a counter is an identity-mapping counter read
// straight from the raw sample (never engine detail): ID Process maps the
// instance to a PID. (Elapsed Time also feeds the start derivation, but procIO
// keeps it as a metric too.)
func procIOMapping(counter string) bool {
	return counter == "ID Process"
}

// parseProcIOPath splits an expanded Process path into instance and counter.
func parseProcIOPath(path string) (inst, counter string, ok bool) {
	if !strings.HasPrefix(path, procIOPrefix) {
		return "", "", false
	}
	rest := path[len(procIOPrefix):]
	// Split on ")\", not the first ')': an image name may contain ')'
	// (e.g. "Svc (x86)"), same separator pattern as parseCLRPath.
	end := strings.Index(rest, `)\`)
	if end < 0 {
		return "", "", false
	}
	return rest[:end], rest[end+2:], true
}

// rebuild derives per-(instance,counter) DETAIL specs and a fresh engine from
// the expanded paths. The identity-mapping counters (ID Process, Elapsed Time)
// are read from the raw sample, not the engine, so unselected instances never
// enter engine history (W5-03). New instances start their two-baseline gate
// again.
func (g *procIOGroup) rebuild(paths []string) {
	paths = g.scope.specPaths(paths, procIOMetricCounters)
	counters := make([]procIOCounter, 0, len(paths))
	specs := make([]CounterSpec, 0, len(paths))
	for _, path := range paths {
		inst, counter, ok := parseProcIOPath(path)
		if !ok || inst == "_Total" || inst == "Idle" {
			continue // the aggregate / idle pseudo-process is not a process row
		}
		if procIOMapping(counter) {
			continue // mapping is consumed from the raw sample, not engine detail
		}
		kind, ok := procIOKind(counter)
		if !ok {
			continue
		}
		key := inst + "\x00" + counter
		// Volatile: a Process instance name is not a process identity.
		specs = append(specs, CounterSpec{Path: path, Field: key, Kind: kind, Volatile: true})
		counters = append(counters, procIOCounter{key: key, inst: inst, field: counter})
	}
	g.counters = counters
	g.engine = reconcileEngine(g.engine, specs, g.cores)
}

// refreshSource re-expands the wildcards without rebuilding the engine.
func (g *procIOGroup) refreshSource() error {
	if r, ok := g.src.(interface{ RefreshInstances() error }); ok {
		return r.RefreshInstances()
	}
	return nil
}

// refresh re-expands the wildcards on the same query handle — only when the
// process set changed, never per tick.
func (g *procIOGroup) refresh() error {
	if r, ok := g.src.(interface{ RefreshInstances() error }); ok {
		if err := r.RefreshInstances(); err != nil {
			return err
		}
	}
	g.rebuild(procIOPathsOf(g.src))
	return nil
}

func (g *procIOGroup) Collect(now time.Time, _ float64) (any, error) {
	// Capture the ONE shared per-tick view before collecting and never re-resolve
	// afterwards (W5-01): a process that exits and is replaced mid-collect must
	// not have its old readings emitted under a new identity.
	var targets []ResolvedTarget
	if g.targets != nil {
		targets = g.targets()
	}
	if len(targets) == 0 {
		return nil, nil // nothing selected: nothing sampled, never machine-wide (BL-122)
	}
	setChanged := g.changed != nil && g.changed()
	if setChanged {
		if err := g.refresh(); err != nil {
			return nil, err
		}
	}
	readings, err := g.src.Collect()
	if err != nil {
		return nil, err
	}
	// Identity mapping from the raw sample: instance -> PID and instance ->
	// derived start FILETIME. A PID reported by more than one instance is
	// ambiguous and fails closed (W5-01), never first-wins.
	instPID, instCreation := procIOIdentity(readings, now)
	pidCount := make(map[uint32]int, len(instPID))
	for _, pid := range instPID {
		pidCount[pid]++
	}
	// Bind each captured target to the one instance whose (PID, creation)
	// confirms it. Creation is read from the process itself, so a delayed read
	// of the same generation still confirms (W5-04). The join uses the lossless
	// StartTicks identity when the view carries it, so two same-PID lifetimes
	// within one second are never conflated.
	instOfTarget := make(map[string]string, len(targets))
	selected := make(map[string]bool)
	for _, t := range targets {
		if !targetHasCreation(t) {
			continue // creation unreadable: identity unconfirmed
		}
		for inst, pid := range instPID {
			if pid != t.PID || pidCount[pid] != 1 {
				continue // no mapped PID, a different process, or an ambiguous PID
			}
			cr, ok := instCreation[inst]
			if !ok || !targetCreationConfirmed(cr, t) {
				continue // creation unreadable or a different generation
			}
			instOfTarget[t.Key] = inst
			selected[inst] = true
			break
		}
	}
	// Metric handles follow the joined instances. A failed change goes back to the
	// all-instance read; this round keeps what it read.
	if err := g.scope.apply(selected, setChanged); err != nil {
		if ferr := g.scope.fallback(g.refreshSource); ferr != nil {
			return nil, ferr
		}
	}
	if len(selected) == 0 {
		return nil, nil // nothing confirmed: group omitted, never zero-filled
	}
	// Only selected instances' detail reaches the engine: unselected detail is
	// never formatted into output nor retained in rate history (W5-03). PDH
	// cannot narrow a wildcard query, so this is the earliest possible filter.
	filtered := make([]CounterReading, 0, len(readings))
	for _, r := range readings {
		inst, counter, ok := parseProcIOPath(r.Path)
		if !ok || !selected[inst] || procIOMapping(counter) {
			continue
		}
		filtered = append(filtered, r)
	}
	out := g.engine.Process(now, filtered)
	if len(out) == 0 {
		return nil, nil // nothing valid: group omitted, never zero-filled
	}
	byInst := make(map[string]map[string]float64)
	for _, c := range g.counters {
		v, ok := out[c.key]
		if !ok {
			continue // missing stays nil, never 0
		}
		m := byInst[c.inst]
		if m == nil {
			m = make(map[string]float64)
			byInst[c.inst] = m
		}
		m[c.field] = v
	}
	var rows []ProcIOTarget
	for _, t := range targets {
		inst, ok := instOfTarget[t.Key]
		if !ok {
			continue
		}
		rows = append(rows, procIOTarget(t.Key, byInst[inst]))
	}
	if len(rows) == 0 {
		return nil, nil
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Target < rows[j].Target })
	return &ProcIOGroup{Targets: rows}, nil
}

// procIOIdentity reads the instance -> PID and instance -> creation FILETIME
// maps from the raw sample; the start is at minus Elapsed Time. _Total/Idle and
// non-positive PIDs never map.
func procIOIdentity(readings []CounterReading, at time.Time) (instPID map[string]uint32, instCreation map[string]float64) {
	nowTicks := unixToFiletime(at)
	instPID = make(map[string]uint32)
	instCreation = make(map[string]float64)
	for _, r := range readings {
		if !r.OK || !CounterStatusOK(r.Status) {
			continue
		}
		inst, counter, ok := parseProcIOPath(r.Path)
		if !ok || inst == "_Total" || inst == "Idle" {
			continue
		}
		switch counter {
		case "ID Process":
			if r.Value > 0 {
				instPID[inst] = uint32(r.Value)
			}
		case "Elapsed Time":
			if r.Value >= 0 {
				instCreation[inst] = nowTicks - r.Value*float64(filetimeTicksPerSecond)
			}
		}
	}
	return instPID, instCreation
}

// procIOTarget folds one instance's values into a row: absent fields stay
// nil (missing, never 0); byte gauges must be non-negative. Elapsed Time is a
// metric here, never the identity (W5-04).
func procIOTarget(key string, vals map[string]float64) ProcIOTarget {
	row := ProcIOTarget{Target: key}
	if v, ok := vals["IO Read Bytes/sec"]; ok {
		row.IOReadBytesPerSec = &v
	}
	if v, ok := vals["IO Write Bytes/sec"]; ok {
		row.IOWriteBytesPerSec = &v
	}
	if v, ok := vals["Page File Bytes"]; ok && v >= 0 {
		u := uint64(v)
		row.PageFileBytes = &u
	}
	if v, ok := vals["Virtual Bytes"]; ok && v >= 0 {
		u := uint64(v)
		row.VirtualBytes = &u
	}
	if v, ok := vals["Elapsed Time"]; ok {
		row.ElapsedSec = &v
	}
	return row
}

// Close releases the query handle only when the factory created the source.
func (g *procIOGroup) Close() error {
	if g.owned {
		return g.src.Close()
	}
	return nil
}
