package blackbox

import (
	"context"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"api-audit-explorer/internal/dotnetdiag"
)

type fakeNetCore struct {
	err    error
	closed atomic.Int32
}

func (f *fakeNetCore) Latest(fn func(dotnetdiag.Counter, float64)) error {
	if f.err != nil {
		return f.err
	}
	fn(dotnetdiag.CounterRequestsPerSec, 12)
	fn(dotnetdiag.CounterThreads, 7)
	return nil
}
func (f *fakeNetCore) Close() error { f.closed.Add(1); return nil }

func fakeNetCoreOpen(t *testing.T, f func(pid uint32) (netCoreSession, error)) {
	t.Helper()
	old := openNetCoreSession
	openNetCoreSession = func(_ context.Context, pid uint32, _ int64) (netCoreSession, error) { return f(pid) }
	t.Cleanup(func() { openNetCoreSession = old })
}

// collectUntil runs Collect until a reading appears (sessions open in the background).
func collectUntil(t *testing.T, g Group, ok func(*NetCoreGroup) bool) *NetCoreGroup {
	t.Helper()
	for range 500 {
		v, err := g.Collect(time.Now(), 5)
		if err != nil {
			t.Fatal(err)
		}
		if grp, is := v.(*NetCoreGroup); is && ok(grp) {
			return grp
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("no reading")
	return nil
}

func TestNetCoreGroupWatchesOnlyNetCoreTargets(t *testing.T) {
	sess := &fakeNetCore{}
	var mu sync.Mutex
	var opened []uint32
	fakeNetCoreOpen(t, func(pid uint32) (netCoreSession, error) {
		mu.Lock()
		defer mu.Unlock()
		opened = append(opened, pid)
		return sess, nil
	})
	targets := []ResolvedTarget{
		{Key: "pool:api", PID: 10, StartTicks: 1, Runtime: 2},
		{Key: "pool:old", PID: 11, StartTicks: 1, Runtime: 1},
		{Key: "svc:noid", PID: 12, Runtime: 2},
	}
	g, err := newNetCoreGroup(GroupDeps{Targets: func() []ResolvedTarget { return targets }})
	if err != nil {
		t.Fatal(err)
	}
	grp := collectUntil(t, g, func(*NetCoreGroup) bool { return true })
	if len(grp.Rows) != 1 || grp.Rows[0].Name != "api" || *grp.Rows[0].RequestsPerSec != 12 || *grp.Rows[0].Threads != 7 || grp.Rows[0].CPUPct != nil {
		t.Fatalf("rows = %+v", grp.Rows)
	}
	targets = nil
	if v, _ := g.Collect(time.Now(), 5); v != nil {
		t.Fatalf("an unwatched program is still recorded: %+v", v)
	}
	// One reading without it (a failed process snapshot) keeps the session; the third stops it.
	if sess.closed.Load() != 0 {
		t.Fatal("the session was stopped after one reading")
	}
	_, _ = g.Collect(time.Now(), 5)
	_, _ = g.Collect(time.Now(), 5)
	_ = g.(*netCoreGroupReader).Close()
	mu.Lock()
	defer mu.Unlock()
	if len(opened) != 1 || opened[0] != 10 || sess.closed.Load() != 1 {
		t.Fatalf("opened %v closed %d", opened, sess.closed.Load())
	}
}

func TestNetCoreGroupSaysWhyThereAreNoFigures(t *testing.T) {
	var calls atomic.Int32
	fakeNetCoreOpen(t, func(uint32) (netCoreSession, error) {
		calls.Add(1)
		return nil, &dotnetdiag.Error{Reason: dotnetdiag.ReasonDenied}
	})
	g, err := newNetCoreGroup(GroupDeps{Targets: func() []ResolvedTarget {
		return []ResolvedTarget{{Key: "svc:worker", PID: 9, StartTicks: 1, Runtime: 2}}
	}})
	if err != nil {
		t.Fatal(err)
	}
	grp := collectUntil(t, g, func(*NetCoreGroup) bool { return true })
	if grp.Rows[0].Problem != "diag-denied" || grp.Rows[0].Threads != nil {
		t.Fatalf("row = %+v", grp.Rows[0])
	}
	collectUntil(t, g, func(*NetCoreGroup) bool { return true })
	if calls.Load() != 1 {
		t.Fatalf("a refused program was asked %d times within the retry time", calls.Load())
	}
}

// Set UNRAVIS_DOTNET_PID to a running .NET program to read it through the real group.
func TestNetCoreGroupLive(t *testing.T) {
	pid, err := strconv.ParseUint(os.Getenv("UNRAVIS_DOTNET_PID"), 10, 32)
	if err != nil {
		t.Skip("UNRAVIS_DOTNET_PID not set")
	}
	old := openNetCoreSession
	defer func() { openNetCoreSession = old }()
	// Linux start keys are not the recorder's creation ticks: the live test leaves the start unchecked.
	openNetCoreSession = func(ctx context.Context, p uint32, _ int64) (netCoreSession, error) { return old(ctx, p, 0) }
	g, err := newNetCoreGroup(GroupDeps{Targets: func() []ResolvedTarget {
		return []ResolvedTarget{{Key: "pool:live", PID: uint32(pid), StartTicks: 1, Runtime: 2}} //nolint:gosec // parsed as 32 bits
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = g.(*netCoreGroupReader).Close() }()
	time.Sleep(100 * time.Millisecond)
	_, _ = g.Collect(time.Now(), 5)
	time.Sleep(12 * time.Second)
	grp := collectUntil(t, g, func(n *NetCoreGroup) bool { return n.Rows[0].Threads != nil })
	r := grp.Rows[0]
	t.Logf("cpu=%.2f workingSet=%.0f heap=%.0f threads=%.0f req/s=%v", *r.CPUPct, *r.WorkingSet, *r.GCHeapBytes, *r.Threads, *r.RequestsPerSec)
}
