package blackbox

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"api-audit-explorer/internal/dotnetdiag"
)

// BL-799: the runtime, ASP.NET Core and Kestrel counters of each watched .NET Core or .NET 5+ program, read from the
// program's own diagnostic port with no restart. Numbers only: the session asks for three fixed event sources and keeps
// eighteen fixed counters. It is off until the owner switches it on, because it opens a session inside the program.

const (
	netCoreGroupName = "netCore"
	// netCoreCap bounds the programs with a session open at once.
	netCoreCap = 8
	// netCoreRetry is how long a program that refused a session is left alone.
	netCoreRetry = 5 * time.Minute
	// netCoreMissing is how many readings in a row a program must be missing before its session is stopped: one failed
	// process snapshot names no targets at all.
	netCoreMissing = 3
)

// NetCoreGroup is one reading of the watched .NET programs.
type NetCoreGroup struct {
	Rows []NetCoreRow `json:"rows"`
}

// NetCoreRow is one program. A counter that was not received is absent, never 0.
type NetCoreRow struct {
	Name string `json:"name"`
	PID  uint32 `json:"pid"`
	// Problem is why there are no figures (a fixed word of the diagnostic probe), else "".
	Problem string `json:"problem,omitempty"`

	CPUPct              *float64 `json:"cpuPct,omitempty"`
	WorkingSet          *float64 `json:"workingSet,omitempty"`
	GCHeapBytes         *float64 `json:"gcHeapBytes,omitempty"`
	Gen0Bytes           *float64 `json:"gen0Bytes,omitempty"`
	Gen1Bytes           *float64 `json:"gen1Bytes,omitempty"`
	Gen2Bytes           *float64 `json:"gen2Bytes,omitempty"`
	LOHBytes            *float64 `json:"lohBytes,omitempty"`
	PctTimeInGC         *float64 `json:"pctTimeInGC,omitempty"`
	AllocBytesPerSec    *float64 `json:"allocBytesPerSec,omitempty"`
	ExceptionsPerSec    *float64 `json:"exceptionsPerSec,omitempty"`
	ContentionPerSec    *float64 `json:"contentionPerSec,omitempty"`
	Threads             *float64 `json:"threads,omitempty"`
	ThreadQueueLength   *float64 `json:"threadQueueLength,omitempty"`
	RequestsPerSec      *float64 `json:"requestsPerSec,omitempty"`
	RequestsCurrent     *float64 `json:"requestsCurrent,omitempty"`
	RequestsFailedTotal *float64 `json:"requestsFailedTotal,omitempty"`
	CurrentConnections  *float64 `json:"currentConnections,omitempty"`
	RequestsQueued      *float64 `json:"requestsQueued,omitempty"`
}

func (r *NetCoreRow) set(c dotnetdiag.Counter, v float64) {
	fields := [...]**float64{
		dotnetdiag.CounterCPUPct: &r.CPUPct, dotnetdiag.CounterWorkingSetBytes: &r.WorkingSet,
		dotnetdiag.CounterGCHeapBytes: &r.GCHeapBytes, dotnetdiag.CounterGen0Bytes: &r.Gen0Bytes,
		dotnetdiag.CounterGen1Bytes: &r.Gen1Bytes, dotnetdiag.CounterGen2Bytes: &r.Gen2Bytes,
		dotnetdiag.CounterLOHBytes: &r.LOHBytes, dotnetdiag.CounterPctTimeInGC: &r.PctTimeInGC,
		dotnetdiag.CounterAllocBytesPerSec: &r.AllocBytesPerSec, dotnetdiag.CounterExceptionsPerSec: &r.ExceptionsPerSec,
		dotnetdiag.CounterContentionPerSec: &r.ContentionPerSec, dotnetdiag.CounterThreads: &r.Threads,
		dotnetdiag.CounterThreadQueueLength: &r.ThreadQueueLength, dotnetdiag.CounterRequestsPerSec: &r.RequestsPerSec,
		dotnetdiag.CounterRequestsCurrent: &r.RequestsCurrent, dotnetdiag.CounterRequestsFailedPerSec: &r.RequestsFailedTotal,
		dotnetdiag.CounterConnections: &r.CurrentConnections, dotnetdiag.CounterRequestsQueued: &r.RequestsQueued,
	}
	if int(c) >= 0 && int(c) < len(fields) {
		*fields[c] = &v
	}
}

// netCoreSession is an open counter session; dotnetdiag.CounterSession is the real one.
type netCoreSession interface {
	Latest(func(dotnetdiag.Counter, float64)) error
	Close() error
}

// openNetCoreSession is a seam so tests need no .NET program.
var openNetCoreSession = func(ctx context.Context, pid uint32, startTicks int64) (netCoreSession, error) {
	s, err := dotnetdiag.OpenCounters(ctx, dotnetdiag.DefaultDialer(), dotnetdiag.Target{PID: pid, StartTicks: startTicks})
	if err != nil {
		return nil, err
	}
	return s, nil
}

type netCoreProc struct {
	pid   uint32
	start int64
}

// netCoreState is one program's session. It is opened in the background, so a slow program never holds the tick.
type netCoreState struct {
	name    string
	s       netCoreSession
	opening bool
	gone    bool // no longer watched: an open that finishes late closes its session
	missed  int
	problem string
	retryAt time.Time
}

type netCoreGroupReader struct {
	targets func() []ResolvedTarget
	mu      sync.Mutex
	procs   map[netCoreProc]*netCoreState
	closing sync.WaitGroup
	ctx     context.Context // cancelled by Close, so a pending open ends at once
	cancel  context.CancelFunc
}

func init() { RegisterGroup(netCoreGroupName, true, newNetCoreGroup) }

func newNetCoreGroup(d GroupDeps) (Group, error) {
	if d.Targets == nil {
		return nil, errNoTargets
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &netCoreGroupReader{targets: d.Targets, procs: map[netCoreProc]*netCoreState{}, ctx: ctx, cancel: cancel}, nil
}

func (g *netCoreGroupReader) Name() string   { return netCoreGroupName }
func (g *netCoreGroupReader) Optional() bool { return true }

// netCoreName is the pool or service name of a target key.
func netCoreName(t ResolvedTarget) string {
	if _, name, ok := strings.Cut(t.Key, ":"); ok {
		return name
	}
	return t.Key
}

// watched lists the .NET programs among the selected targets, at most netCoreCap, in name order.
func (g *netCoreGroupReader) watched() map[netCoreProc]string {
	var ts []ResolvedTarget
	for _, t := range g.targets() {
		// Runtime 2 is CoreCLR. Without a creation time the program cannot be told apart from a later one with its PID.
		if t.Runtime == 2 && t.PID != 0 && t.StartTicks != 0 {
			ts = append(ts, t)
		}
	}
	sort.Slice(ts, func(i, j int) bool { return ts[i].Key < ts[j].Key })
	out := map[netCoreProc]string{}
	for _, t := range ts {
		k := netCoreProc{t.PID, t.StartTicks}
		if _, seen := out[k]; !seen && len(out) < netCoreCap {
			out[k] = netCoreName(t)
		}
	}
	return out
}

func (g *netCoreGroupReader) Collect(now time.Time, _ float64) (any, error) {
	want := g.watched()
	g.mu.Lock()
	defer g.mu.Unlock()
	for k, st := range g.procs {
		if _, ok := want[k]; ok {
			st.missed = 0
		} else if st.missed++; st.missed >= netCoreMissing {
			g.drop(k, st)
		}
	}
	rows := make([]NetCoreRow, 0, len(want))
	for k, name := range want {
		st := g.procs[k]
		if st == nil {
			st = &netCoreState{}
			g.procs[k] = st
		}
		st.name = name
		row := NetCoreRow{Name: name, PID: k.pid}
		if st.s != nil {
			got := false
			if err := st.s.Latest(func(c dotnetdiag.Counter, v float64) { got = true; row.set(c, v) }); err != nil {
				g.closeLater(st.s)
				st.s, st.problem, st.retryAt = nil, netCoreProblem(err), now.Add(netCoreRetry)
			} else if got {
				st.problem = ""
				rows = append(rows, row)
				continue
			}
		}
		if st.s == nil && !st.opening && !now.Before(st.retryAt) {
			st.opening = true
			g.closing.Add(1)
			go g.open(k, st, now)
		}
		if st.problem != "" {
			row.Problem = st.problem
			rows = append(rows, row)
		}
	}
	if len(rows) == 0 {
		return nil, nil // nothing watched, or the first figures are not in yet
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Name != rows[j].Name {
			return rows[i].Name < rows[j].Name
		}
		return rows[i].PID < rows[j].PID
	})
	// Two programs of one name would be one chart line; the later ones say which process they are.
	for i := len(rows) - 1; i > 0; i-- {
		if rows[i].Name == rows[i-1].Name {
			rows[i].Name += " #" + strconv.FormatUint(uint64(rows[i].PID), 10)
		}
	}
	return &NetCoreGroup{Rows: rows}, nil
}

func (g *netCoreGroupReader) open(k netCoreProc, st *netCoreState, now time.Time) {
	defer g.closing.Done()
	ctx, cancel := context.WithTimeout(g.ctx, dotnetdiag.DefaultOptions().ReplyTimeout)
	defer cancel()
	s, err := openNetCoreSessionSafe(ctx, k.pid, k.start)
	g.mu.Lock()
	gone := st.gone
	st.opening = false
	switch {
	case err != nil:
		st.problem, st.retryAt = netCoreProblem(err), now.Add(netCoreRetry)
	case !gone:
		st.s = s
	}
	g.mu.Unlock()
	if err == nil && gone {
		_ = s.Close()
	}
}

// netCoreProblem keeps only the fixed reason word of an error.
func netCoreProblem(err error) string {
	var de *dotnetdiag.Error
	if errors.As(err, &de) {
		return string(de.Reason)
	}
	return string(dotnetdiag.ReasonOther)
}

// openNetCoreSessionSafe turns a panic while attaching to one program into a failed attach; it must not end the recorder.
func openNetCoreSessionSafe(ctx context.Context, pid uint32, start int64) (s netCoreSession, err error) {
	defer func() {
		if recover() != nil {
			s, err = nil, errGroupPanic
		}
	}()
	return openNetCoreSession(ctx, pid, start)
}

// closeLater stops a session without holding the tick: a stop can take seconds. g.mu is held.
func (g *netCoreGroupReader) closeLater(s netCoreSession) {
	g.closing.Add(1)
	go func() {
		defer g.closing.Done()
		defer func() { _ = recover() }()
		_ = s.Close()
	}()
}

func (g *netCoreGroupReader) drop(k netCoreProc, st *netCoreState) {
	st.gone = true
	if st.s != nil {
		g.closeLater(st.s)
		st.s = nil
	}
	delete(g.procs, k)
}

// Close stops every session and waits for the stops to finish.
func (g *netCoreGroupReader) Close() error {
	g.cancel()
	g.mu.Lock()
	for k, st := range g.procs {
		g.drop(k, st)
	}
	g.mu.Unlock()
	g.closing.Wait()
	return nil
}
