package blackbox

import (
	"sort"
	"sync/atomic"
	"time"

	"api-audit-explorer/internal/sampler"
)

// Why an empty round was empty, in words a support reader can act on. They are
// hyphenated so they stay one token in the round log.
const (
	proc10ReasonNoStart   = "no-start-time"       // no selected target has a readable start time: nothing was read
	proc10ReasonNoProcess = "no-matching-process" // the counters list no process with a selected target's PID and start
	proc10ReasonNoFigures = "no-valid-figures"    // a process matched but none of its counters gave a valid value yet
)

// proc10 is the processor and memory of the selected targets, whatever their
// runtime (.NET Framework, .NET Core and later, or unknown): the CLR group has
// Framework GC figures but no per-process processor or memory. The figures come
// from the one system-wide process read (procread.go), never from the PDH
// Process wildcards. Identity is (PID, creation) confirmed against the shared
// per-tick view, never PID alone (W5-01).

func init() { RegisterGroup("proc10", true, newProc10Group) }

type proc10Group struct {
	reader procTargetReader
	// reason is why the last Collect returned nothing ("" when it returned rows).
	// The collector reads it after the read, from another goroutine.
	reason atomic.Pointer[string]
}

// EmptyReason is the plain reason the last round returned nothing, or "".
func (g *proc10Group) EmptyReason() string {
	if p := g.reason.Load(); p != nil {
		return *p
	}
	return ""
}

func (g *proc10Group) setReason(r string) { g.reason.Store(&r) }

func newProc10Group(d GroupDeps) (Group, error) {
	reader, err := newProcTargetReader(d)
	if err != nil {
		return nil, err
	}
	return &proc10Group{reader: reader}, nil
}

func (g *proc10Group) Name() string   { return "proc10" }
func (g *proc10Group) Optional() bool { return true }

func (g *proc10Group) Collect(now time.Time, _ float64) (any, error) {
	g.setReason("")
	targets := g.reader.selected()
	if len(targets) == 0 {
		return nil, nil // nothing selected: nothing sampled, never machine-wide (BL-122)
	}
	// A target without a readable start time can never be confirmed, so when none
	// has one the process read would be wasted work.
	if !anyCreation(targets) {
		g.setReason(proc10ReasonNoStart)
		return nil, nil
	}
	found, err := g.reader.read(now, targets)
	if err != nil {
		return nil, err
	}
	if len(found) == 0 {
		g.setReason(proc10ReasonNoProcess)
		return nil, nil
	}
	var grp Proc10Group
	for _, f := range found {
		row := Proc10Target{Target: f.key}
		have := false
		if f.hasPrev {
			if pct := (f.p.CPUSeconds - f.prev.CPUSeconds) / f.secs * 100; pct >= 0 {
				row.CPUPct = &pct // percent of one core, multi-core: never capped at 100
				have = true
			}
		}
		if f.p.Have&sampler.HaveMemory != 0 {
			ws, pb := f.p.WorkingSet, f.p.PrivateBytes
			row.WorkingSet, row.PrivateBytes = &ws, &pb
			have = true
		}
		if have {
			grp.Targets = append(grp.Targets, row)
		}
	}
	if len(grp.Targets) == 0 {
		g.setReason(proc10ReasonNoFigures)
		return nil, nil
	}
	sort.Slice(grp.Targets, func(i, j int) bool { return grp.Targets[i].Target < grp.Targets[j].Target })
	return &grp, nil
}
