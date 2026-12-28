package blackbox

import (
	"api-audit-explorer/internal/sampler"
	"errors"
	"fmt"
	"io"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

// ResolvedTarget is one resolved collection target. This packet owns the
// shape; the resolver (BBX-1-08) fills it.
type ResolvedTarget struct {
	Key   string // "pool:<name>" or "svc:<name>"
	PID   uint32
	Start int64 // unix creation SECONDS (display/wire shape), part of the identity
	// StartTicks is the LOSSLESS creation identity (raw FILETIME, 100-ns ticks
	// since 1601), mirroring ProcInfo.StartTicks. When non-zero it is THE join
	// identity for the per-process groups: two same-PID lifetimes created within
	// one unix second stay distinct, which the second-granularity Start window
	// cannot do. 0 means the view carries no lossless identity and the join
	// falls back to the Start second window. Additive: existing consumers that
	// only read Start keep working unchanged.
	StartTicks int64
	Runtime    uint8  // 0 unknown, 1 .NET Framework (clr.dll), 2 .NET 10 (coreclr/hostfxr)
	Pool       string // app pool name when Key is "pool:<name>"
}

// GroupDeps carries what a group factory needs. RunHost wires Targets (nil
// when no targets are selected) and the monotonic inventory Generation from the
// Resolver. ProcessSetChanged keeps its func() bool signature for current
// callers; when Generation is set, BuildGroups derives a per-group
// ProcessSetChanged from it (dirty until that group successfully reconciles the
// newest generation), so a skipped or failed group never loses a change
// (W3-03). A caller that supplies only ProcessSetChanged keeps the shared
// edge-triggered behaviour.
type GroupDeps struct {
	Source  CounterSource
	Engine  *Engine
	Targets func() []ResolvedTarget
	// AmbiguousPools names the selected app pools with several workers this tick (read by the iis group only). Optional.
	AmbiguousPools    func() []string
	Config            Config
	Cores             int
	ProcessSetChanged func() bool
	// Processes reads every process for the per-process groups (proc10, procIO). Optional: nil reads this machine.
	Processes func([]sampler.ProcSample) ([]sampler.ProcSample, error)
	// Generation is the current monotonic inventory generation. Optional; when
	// set, BuildGroups tracks each group's last successfully reconciled
	// generation and acknowledges only on a successful Collect.
	Generation func() uint64
	// SQLProcessSig is a signature of the running sqlservr.exe processes (their
	// PIDs and creation times). Optional; the sqlHost group re-reads the PDH object
	// list only when it changes, not on every process change.
	SQLProcessSig func() uint64
	// Diag is the diagnostics log. Optional: nil writes nothing. The Redis and Mongo groups use it for one line per state change.
	Diag *DiagLog
	// IISLogSites lists the IIS site log folders the iisLog group reads. Optional: nil reads applicationHost.config the way
	// the sources manifest does. A test gives a fake list so nothing reads the machine.
	IISLogSites func() IISLogDiscovery
	// Event records one manifest event (Store.Event). Optional: nil records nothing. The events group uses it to note a
	// fallback subscription query (EventEventsQueryFallback).
	Event func(kind, detail string)
}

// Group is one counter group with at most one read in flight.
type Group interface {
	Name() string
	Optional() bool
	Collect(now time.Time, dt float64) (any, error)
}

// GroupFactory builds a group; each group file registers one from init().
type GroupFactory func(GroupDeps) (Group, error)

type registration struct {
	optional bool
	factory  GroupFactory
}

var (
	registryMu sync.Mutex
	registry   = map[string]registration{}
)

// RegisterGroup adds a factory to the registry (called from init()).
func RegisterGroup(name string, optional bool, f GroupFactory) {
	registryMu.Lock()
	defer registryMu.Unlock()
	registry[name] = registration{optional: optional, factory: f}
}

// BuildGroups instantiates every registered factory in name order.
//
// A factory that fails is NOT dropped for the life of the recorder: it gets a
// bounded retry slot, so a provider that was unavailable at startup (a counter
// object not registered yet, an instance still starting) is picked up later
// without a restart. A factory that reports errNoTargets is intentionally absent
// — nothing is selected, so no source is created and nothing is recorded.
func BuildGroups(d GroupDeps) []Group {
	registryMu.Lock()
	regs := make(map[string]registration, len(registry))
	for name, reg := range registry {
		regs[name] = reg
	}
	registryMu.Unlock()
	names := make([]string, 0, len(regs))
	for name := range regs {
		names = append(names, name)
	}
	sort.Strings(names)
	// With a monotonic generation source, give each group its own dirty/ack
	// state: a group is dirty until it SUCCESSFULLY reconciles the newest
	// generation, so a budget skip or a failed refresh retains the change and
	// the group catches up on resume without a second process change (W3-03).
	var tracker *changeTracker
	if d.Generation != nil {
		tracker = &changeTracker{current: d.Generation, acked: make(map[string]uint64)}
	}
	var groups []Group
	dormantSlots := 0 // the first keeps the plain interval, each next one is one spacing later
	for _, name := range names {
		// "collectors" can switch a source off. A source that must run (the recorder's own health picture) never does:
		// Validate refuses to switch it off, and a Config that skipped Validate is still held to that here.
		info, known := CollectorOfGroup(name)
		if known && !info.Always && !d.Config.CollectorOn(info.ID) {
			continue
		}
		gd := d
		if tracker != nil {
			groupName := name
			gd.ProcessSetChanged = func() bool { return tracker.dirty(groupName) }
		}
		g, err := regs[name].factory(gd)
		var built Group
		switch {
		case errors.Is(err, errNoTargets):
			continue
		case errors.Is(err, errNotApplicable):
			// This host cannot have the group's counters (for example no VMware
			// Tools). The group stays silent and looks again every
			// notApplicableRecheck.
			lg := &lazyGroup{
				name: name, optional: regs[name].optional,
				factory: regs[name].factory, deps: gd,
			}
			lg.dormant.Store(true)
			lg.setWhy(err)
			lg.stagger = time.Duration(dormantSlots) * notApplicableSpacing % notApplicableRecheck
			dormantSlots++
			built = lg
		case err != nil:
			built = &lazyGroup{
				name: name, optional: regs[name].optional,
				factory: regs[name].factory, deps: gd,
			}
		default:
			built = g
		}
		if base := time.Duration(d.Config.IntervalSeconds) * time.Second; known && !info.Always && d.Config.CollectorEvery(info.ID) > base {
			built = &everyGroup{inner: built, every: d.Config.CollectorEvery(info.ID), slack: base / 2}
		}
		if tracker != nil {
			built = &trackedGroup{name: name, tracker: tracker, inner: built}
		}
		groups = append(groups, built)
	}
	return groups
}

// changeTracker publishes the monotonic inventory generation and records each
// group's last successfully reconciled generation. A group is dirty while the
// current generation is newer than its ack; a skipped or failed group never
// acks, so it stays dirty and catches up on resume (W3-03). The mutex makes it
// safe for a late worker from an earlier tick to ack while the tick goroutine
// runs another group.
type changeTracker struct {
	mu      sync.Mutex
	current func() uint64
	acked   map[string]uint64
}

func (c *changeTracker) dirty(name string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.current() > c.acked[name]
}

func (c *changeTracker) ack(name string, gen uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if gen > c.acked[name] {
		c.acked[name] = gen
	}
}

// trackedGroup acknowledges the generation a group reconciled, but ONLY when
// its Collect succeeds. The generation is captured before Collect so a late
// worker acks the generation it actually saw, never a newer one it missed. A
// failed refresh, a panic, a skip or a busy slot leaves the ack untouched, so
// the change stays pending. Name/Optional/Close delegate, preserving the
// worker slot and the close-a-busy-source guard.
type trackedGroup struct {
	name    string
	tracker *changeTracker
	inner   Group
}

func (t *trackedGroup) Name() string   { return t.name }
func (t *trackedGroup) Optional() bool { return t.inner.Optional() }

func (t *trackedGroup) Collect(now time.Time, dt float64) (any, error) {
	gen := t.tracker.current()
	v, err := t.inner.Collect(now, dt)
	if err == nil {
		t.tracker.ack(t.name, gen)
	}
	return v, err
}

func (t *trackedGroup) Close() error {
	if cl, ok := t.inner.(io.Closer); ok {
		return cl.Close()
	}
	return nil
}

// notApplicableRecheck is how often a group that is not applicable on this host
// asks its factory again (a later install, for example VMware Tools, is then
// picked up without a restart).
const notApplicableRecheck = 30 * time.Minute

// notApplicableSpacing keeps the rechecks of different groups apart (BL-1184). Asked together, their factories (each
// opens performance counters) landed in one budget window every 30 minutes and put the recorder over its own limit.
// The spacing is longer than a budget window at the 15 s base interval, so there no window pays for two of them.
const notApplicableSpacing = 90 * time.Second

// dormantGroup is implemented by a group that is "not applicable" on this host
// right now (silent, re-checking on a long interval). The tick uses it so that a
// still-running recheck of such a group remains silent.
type dormantGroup interface{ Dormant() bool }

var (
	errNoTargets     = errors.New("no selected targets")
	errNotApplicable = errors.New("not applicable on this host")
	// errNotDue is a paced group between its periods. It is errNotApplicable to every rule that only asks "did it fail", and is
	// told apart where the sample names what this PC does not have.
	errNotDue           error = &notApplicableWhy{why: "not due yet"}
	errGroupUnavailable       = errors.New("counter group unavailable")
	errFactoryWaiting         = fmt.Errorf("factory waiting: %w", errGroupUnavailable)
)

// dormantNow reports whether g is a not-applicable group at this moment.
func dormantNow(g Group) bool {
	d, ok := g.(dormantGroup)
	return ok && d.Dormant()
}

func (g *lazyGroup) Dormant() bool { return g.dormant.Load() }

func (t *trackedGroup) Dormant() bool { return dormantNow(t.inner) }

// groupRetryMax caps the retry backoff for an unavailable group.
const groupRetryMax = 5 * time.Minute

// groupRetryDelay doubles from 15 s up to groupRetryMax.
func groupRetryDelay(failures int) time.Duration {
	d := 15 * time.Second
	for i := 1; i < failures && d < groupRetryMax; i++ {
		d *= 2
	}
	if d > groupRetryMax {
		return groupRetryMax
	}
	return d
}

// lazyGroup stands in for a factory that could not build at startup. It retries
// on a bounded backoff and reports a fixed unavailable reason meanwhile, so the
// group's absence is visible in Missing instead of silent.
type lazyGroup struct {
	name     string
	optional bool
	factory  GroupFactory
	deps     GroupDeps
	real     Group
	next     time.Time
	failures int
	// dormant is true while the last factory answer was errNotApplicable. A
	// dormant group reports errNotApplicable (silent), not errGroupUnavailable.
	// It is atomic because the tick goroutine reads it (dormantNow) while a worker
	// that is still inside a slow recheck may write it.
	dormant atomic.Bool
	// stagger delays this group's first recheck only, so later ones stay apart from the other groups' (BL-1184).
	stagger time.Duration
	// why is the plain reason of the last not-applicable answer ("" when it gave
	// none or the group is built). Atomic for the same reason as dormant.
	why atomic.Pointer[string]
}

// setWhy keeps the reason carried by a not-applicable answer, or clears it.
func (g *lazyGroup) setWhy(err error) {
	if w := notApplicableReason(err); w != "" {
		g.why.Store(&w)
		return
	}
	g.why.Store(nil)
}

// NotApplicableWhy is the plain reason this group has nothing to record here.
func (g *lazyGroup) NotApplicableWhy() string {
	if p := g.why.Load(); p != nil && g.dormant.Load() {
		return *p
	}
	return ""
}

// whyGroup is implemented by a group that can say why it is not applicable.
type whyGroup interface{ NotApplicableWhy() string }

func (t *trackedGroup) NotApplicableWhy() string { return notApplicableWhyOf(t.inner) }
func (g *everyGroup) NotApplicableWhy() string   { return notApplicableWhyOf(g.inner) }

func notApplicableWhyOf(g Group) string {
	if w, ok := g.(whyGroup); ok {
		return w.NotApplicableWhy()
	}
	return ""
}

// NotApplicableLines lists "name, reason" for every group that is not applicable
// on this host and has said why, in group order. The recorder writes them once
// at start, so a quiet group is explained without any per-round cost.
func NotApplicableLines(groups []Group) [][2]string {
	var out [][2]string
	for _, g := range groups {
		if why := notApplicableWhyOf(g); why != "" {
			out = append(out, [2]string{g.Name(), why})
		}
	}
	return out
}

// dormantAnswer is "this PC has nothing for the group". A quiet or not-yet-due answer is not that.
func dormantAnswer(err error) bool {
	return errors.Is(err, errNotApplicable) && err != errNotDue //nolint:errorlint // the sentinel itself, never a wrapped reason
}

func (g *lazyGroup) Name() string   { return g.name }
func (g *lazyGroup) Optional() bool { return g.optional }

func (g *lazyGroup) Collect(now time.Time, dt float64) (any, error) {
	if g.real != nil {
		v, err := g.real.Collect(now, dt)
		// The built group may itself go not applicable (VMware Tools removed). The
		// tick asks this wrapper, so mirror the answer: a slow re-check of the real
		// group must stay as quiet as one of an unbuilt group.
		g.dormant.Store(dormantAnswer(err))
		return v, err
	}
	if g.dormant.Load() && g.next.IsZero() {
		// BuildGroups already asked the factory and got errNotApplicable: that
		// answer counts as the first check, so wait a full interval.
		g.next = now.Add(notApplicableRecheck + g.stagger)
		return nil, errNotApplicable
	}
	if now.Before(g.next) {
		if g.dormant.Load() {
			return nil, errNotApplicable
		}
		return nil, errFactoryWaiting
	}
	real, err := g.factory(g.deps)
	if err != nil {
		if errors.Is(err, errNotApplicable) {
			g.dormant.Store(true)
			g.setWhy(err)
			g.failures = 0
			g.next = now.Add(notApplicableRecheck)
			return nil, errNotApplicable
		}
		g.dormant.Store(false)
		if !errors.Is(err, errNoTargets) {
			g.failures++
		}
		g.next = now.Add(groupRetryDelay(g.failures + 1))
		return nil, errGroupUnavailable
	}
	g.dormant.Store(false) // before g.real: the tick reads dormant without a lock
	g.real, g.failures = real, 0
	v, cerr := real.Collect(now, dt)
	g.dormant.Store(dormantAnswer(cerr))
	return v, cerr
}

// Close releases the real group once it exists; the placeholder owns nothing.
func (g *lazyGroup) Close() error {
	if cl, ok := g.real.(io.Closer); ok {
		return cl.Close()
	}
	return nil
}

// GroupRegistration is one registered recorder group's name and whether a host lacking its technology may go
// without it. Exported for internal/blackbox/matrix, which lists every registered group as a row of the generated
// collection matrix (docs/blackbox/collection-matrix.json).
type GroupRegistration struct {
	Name     string
	Optional bool
}

// RegisteredGroups lists every registered recorder group, sorted by name.
func RegisteredGroups() []GroupRegistration {
	registryMu.Lock()
	defer registryMu.Unlock()
	out := make([]GroupRegistration, 0, len(registry))
	for name, reg := range registry {
		out = append(out, GroupRegistration{Name: name, Optional: reg.optional})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// registeredNames lists the registered group names, sorted (for tests).
func registeredNames() []string {
	registryMu.Lock()
	defer registryMu.Unlock()
	names := make([]string, 0, len(registry))
	for name := range registry {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// assignIf sets *dst only when v holds the matching pointer type: a wrong
// type must leave the field untouched (missing, never zero-filled).
func assignIf[T any](dst **T, v any) {
	if g, ok := v.(*T); ok {
		*dst = g
	}
}

// applyGroup writes a group result to its Sample field. Unknown names and
// wrong types are ignored, never a panic.
func applyGroup(s *Sample, name string, v any) {
	// Groups whose block has a type of its own are placed by that type, so the list of names below does not grow.
	switch block := v.(type) {
	case *ServicesGroup:
		s.Services = block
		return
	case *NetCoreGroup:
		s.NetCore = block
		return
	case *IISSitesGroup:
		s.IISSites = block
		return
	case *HTTPErrGroup:
		s.HTTPErr = block
		return
	case *SaltLogGroup:
		s.SaltLog = block
		return
	case *DBLogGroup:
		if block.source == RedisLogName {
			s.RedisLog = block
		} else {
			s.MongoLog = block
		}
		return
	}
	switch name {
	case "http":
		assignIf(&s.HTTP, v)
	case "iis":
		assignIf(&s.IIS, v)
	case "diskCpu":
		assignIf(&s.DiskCPU, v)
	case "sqlHost":
		assignIf(&s.SQLHost, v)
	case "clr":
		assignIf(&s.CLR, v)
	case "proc10":
		assignIf(&s.Proc10, v)
	case "procIO":
		assignIf(&s.ProcIO, v)
	case "events":
		assignIf(&s.Events, v)
	case "tcp":
		assignIf(&s.TCP, v)
	case "aspnet":
		assignIf(&s.ASPNET, v)
	case "memPressure":
		assignIf(&s.MemPressure, v)
	case "vm":
		assignIf(&s.VM, v)
	case "dumps":
		assignIf(&s.Dumps, v)
	case "iisLog":
		assignIf(&s.IISLog, v)
	case "sqlLog":
		assignIf(&s.SQLLog, v)
	case "extraCounters":
		assignIf(&s.ExtraCounters, v)
	case "paths":
		assignIf(&s.Paths, v)
	case "facts":
		assignIf(&s.Facts, v)
	case "redis":
		assignIf(&s.Redis, v)
	case "mongo":
		assignIf(&s.Mongo, v)
	case "mongoOps":
		assignIf(&s.MongoOps, v)
	}
}

// dedupMissing keeps the first occurrence of each name, in order.
func dedupMissing(names []string) []string {
	if len(names) < 2 {
		return names
	}
	seen := make(map[string]bool, len(names))
	out := names[:0]
	for _, name := range names {
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}

// emptyReasoner is implemented by a group that can say, in one hyphenated word,
// why its last read returned nothing (for example "no-matching-process"). The
// round log appends it to the "empty" outcome so an empty round is explained.
// Wrappers pass the question to the group they hold.
type emptyReasoner interface{ EmptyReason() string }

// emptyReasonOf asks g, or the group it wraps, why its last read was empty.
func emptyReasonOf(g Group) string {
	if r, ok := g.(emptyReasoner); ok {
		return r.EmptyReason()
	}
	return ""
}

func (t *trackedGroup) EmptyReason() string { return emptyReasonOf(t.inner) }

func (g *lazyGroup) EmptyReason() string {
	if g.real == nil {
		return ""
	}
	return emptyReasonOf(g.real)
}
