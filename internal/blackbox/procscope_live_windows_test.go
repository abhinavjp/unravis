//go:build windows

package blackbox

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

// TestProcScopeLiveParity runs the all-instance read (two ordinary PDH sources)
// and the target-only read (two scoped sources) side by side against real PDH
// for this test process and a running svchost.exe, and logs both emitted rows
// per round for a human to compare. Opt-in: UNRAVIS_PROC_PARITY=1. The values
// are two separate PDH queries read microseconds apart, so rates and CPU differ
// slightly; gauges (working set, private bytes, virtual and page file bytes)
// should match closely; the target-only read has no figures for its first round.
func TestProcScopeLiveParity(t *testing.T) {
	if os.Getenv("UNRAVIS_PROC_PARITY") != "1" {
		t.Skip("set UNRAVIS_PROC_PARITY=1 (opt-in: real PDH, about 10 s)")
	}
	procs, err := snapshotProcessList(true)
	if err != nil {
		t.Fatal(err)
	}
	self := uint32(os.Getpid()) //nolint:gosec // a PID is never negative
	var targets []ResolvedTarget
	haveSvc := false
	for _, p := range procs {
		switch {
		case p.PID == self:
			targets = append(targets, ResolvedTarget{Key: "svc:self", PID: p.PID, Start: p.Start, StartTicks: p.StartTicks, Runtime: p.Runtime})
		case !haveSvc && p.Start > 0 && strings.EqualFold(p.Name, "svchost.exe"): // one whose start time is readable
			haveSvc = true
			targets = append(targets, ResolvedTarget{Key: "svc:svchost", PID: p.PID, Start: p.Start, StartTicks: p.StartTicks, Runtime: p.Runtime})
		}
	}
	if len(targets) != 2 {
		t.Fatalf("need this process and a running svchost.exe, got %d targets of %d processes", len(targets), len(procs))
	}
	t.Logf("%d processes, targets %+v", len(procs), targets)
	deps := func(src CounterSource) GroupDeps {
		return GroupDeps{Source: src, Cores: CoreCount(), Targets: func() []ResolvedTarget { return targets }}
	}
	build := func(scoped bool) (Group, Group, func()) {
		open := func(paths, identity []string) *PDHSource {
			// PDH_MORE_DATA: the process list changed between the size and the
			// read call; the recorder retries a failed build the same way.
			var p *PDHSource
			var err error
			for try := 0; try < 5; try++ {
				if scoped {
					p, err = NewPDHSourceScoped(paths, identity)
				} else {
					p, err = NewPDHSource(paths)
				}
				if err == nil || !strings.Contains(err.Error(), "0x800007d2") {
					break
				}
			}
			if err != nil {
				t.Fatal(err)
			}
			return p
		}
		s10 := open(proc10Paths, proc10IdentityCounters)
		sIO := open(procIOPaths(), procIOIdentityCounters)
		g10, err := newProc10Group(deps(s10))
		if err != nil {
			t.Fatal(err)
		}
		gIO, err := newProcIOGroup(deps(sIO))
		if err != nil {
			t.Fatal(err)
		}
		return g10, gIO, func() { _ = s10.Close(); _ = sIO.Close() }
	}
	oldA, oldB, closeOld := build(false)
	defer closeOld()
	newA, newB, closeNew := build(true)
	defer closeNew()

	row := func(v any) string {
		b, _ := json.Marshal(v)
		return string(b)
	}
	for r := 1; r <= 7; r++ {
		time.Sleep(time.Second)
		now := time.Now()
		o10, e1 := oldA.Collect(now, 1)
		oIO, e2 := oldB.Collect(now, 1)
		n10, e3 := newA.Collect(now, 1)
		nIO, e4 := newB.Collect(now, 1)
		if e1 != nil || e2 != nil || e3 != nil || e4 != nil {
			t.Fatalf("round %d errors: %v %v %v %v", r, e1, e2, e3, e4)
		}
		t.Logf("round %d\n  proc10 OLD %s\n  proc10 NEW %s\n  procIO OLD %s\n  procIO NEW %s", r, row(o10), row(n10), row(oIO), row(nIO))
	}
}
