package blackbox

import (
	"testing"
	"time"
)

// Readings used by the budget tests. Each is one tick at a 15 s cadence.
var (
	rdCalm = SelfReading{CPUPct: 0.1, WallSeconds: 15, HeapInUse: 10 << 20, Private: 50 << 20}
	rdBand = SelfReading{CPUPct: 0.8, WallSeconds: 15, HeapInUse: 28 << 20, Private: 100 << 20}
	rdOver = SelfReading{CPUPct: 2.0, WallSeconds: 15, HeapInUse: 10 << 20, Private: 50 << 20}
)

// budgetRig drives a Budget with a fake clock. A window at a 15 s step is exactly
// four ticks (4 ticks and 60 s).
type budgetRig struct {
	t   *testing.T
	b   *Budget
	now time.Time
}

func newBudgetRig(t *testing.T, base int) *budgetRig {
	t.Helper()
	r := &budgetRig{t: t, b: NewBudget(base), now: time.Date(2026, 11, 17, 9, 0, 0, 0, time.UTC)}
	// The warm-up cycles take no part in a window.
	for i := 0; i < budgetWarmupCycles; i++ {
		r.tick(rdOver)
	}
	return r
}

func (r *budgetRig) tick(rd SelfReading) {
	r.now = r.now.Add(15 * time.Second)
	r.b.Cycle(r.now, rd, true)
}

// window runs one full window (four ticks) of the reading.
func (r *budgetRig) window(rd SelfReading) {
	for i := 0; i < budgetWindowTicks; i++ {
		r.tick(rd)
	}
}

func (r *budgetRig) windows(n int, rd SelfReading) {
	for i := 0; i < n; i++ {
		r.window(rd)
	}
}

func (r *budgetRig) want(interval int, why string) {
	r.t.Helper()
	if got := r.b.OptionalInterval(); got != interval {
		r.t.Fatalf("%s: effective = %d, want %d", why, got, interval)
	}
}

// widenBudget feeds b over-budget readings from start until it has widened by
// the given number of rungs, and returns the time of the last cycle.
func widenBudget(b *Budget, start time.Time, rungs int) time.Time {
	now := start
	for i := 0; i < budgetWarmupCycles+budgetWindowTicks*budgetOverWindows*rungs; i++ {
		now = now.Add(15 * time.Second)
		b.Cycle(now, rdOver, true)
	}
	return now
}

func TestBudgetStartsAtBase(t *testing.T) {
	for _, base := range []int{5, 15, 30, 60} {
		b := NewBudget(base)
		if got := b.OptionalInterval(); got != base {
			t.Fatalf("base %d: effective = %d, want %d", base, got, base)
		}
		if b.reason != "" {
			t.Fatalf("base %d: unexpected reason %q", base, b.reason)
		}
	}
}

// The first readings carry the cost of the first tick (opening every counter);
// they must not count against the budget.
func TestBudgetWarmupCyclesAreIgnored(t *testing.T) {
	r := newBudgetRig(t, 15) // two over-budget warm-up ticks inside
	r.windows(1, rdCalm)
	if k := r.b.LastWindow().Kind; k != WindowCalm {
		t.Fatalf("first window after warm-up = %v, want calm", k)
	}
	r.want(15, "warm-up ignored")
}

// One over window is not enough: it takes two in a row.
func TestBudgetWidensAfterTwoOverWindows(t *testing.T) {
	r := newBudgetRig(t, 15)
	r.window(rdOver)
	r.want(15, "after one over window")
	r.window(rdOver)
	r.want(30, "after two over windows")
	r.windows(2, rdOver)
	r.want(60, "after four over windows")
	r.windows(6, rdOver)
	r.want(60, "capped at 60")
}

// With a base of 5 the ladder is still 15/30/60.
func TestBudgetLadderStartsAt15FromSmallBase(t *testing.T) {
	r := newBudgetRig(t, 5)
	r.windows(2, rdOver)
	r.want(15, "5 widens to the first rung")
	r.windows(2, rdOver)
	r.want(30, "then 30")
}

func TestBudgetStepsBackAfterFiveCalmWindows(t *testing.T) {
	r := newBudgetRig(t, 15)
	r.windows(4, rdOver)
	r.want(60, "widened")
	r.windows(4, rdCalm)
	r.want(60, "four calm windows are not enough")
	r.windows(1, rdCalm)
	r.want(30, "five calm windows step back one rung")
	r.windows(5, rdCalm)
	r.want(15, "five more step back to the base")
	r.windows(10, rdCalm)
	r.want(15, "never below base")
}

func TestBudgetStepBackNeverBelowBase(t *testing.T) {
	r := newBudgetRig(t, 30)
	r.windows(2, rdOver)
	r.want(60, "30 widens to 60")
	r.windows(5, rdCalm)
	r.want(30, "back to base")
	r.windows(10, rdCalm)
	r.want(30, "stays at base 30, not 15")
}

// A window between the calm and over limits is the hysteresis band: it resets
// both counts and changes nothing.
func TestBudgetHysteresisBand(t *testing.T) {
	r := newBudgetRig(t, 15)
	r.window(rdOver)
	r.window(rdBand)
	r.window(rdOver)
	r.want(15, "over, band, over is not two in a row")
	if k := r.b.LastWindow().Kind; k != WindowOver {
		t.Fatalf("last window kind = %v", k)
	}

	r = newBudgetRig(t, 15)
	r.windows(4, rdOver)
	r.want(60, "widened")
	r.windows(4, rdCalm)
	r.window(rdBand)
	r.windows(1, rdCalm)
	r.want(60, "a band window resets the calm count")
	r.windows(4, rdCalm)
	r.want(30, "five calm windows after the band window step back")
}

// A spike on one tick does not widen: the window mean is judged.
func TestBudgetCPUIsAWindowMean(t *testing.T) {
	r := newBudgetRig(t, 15)
	spike := rdCalm
	spike.CPUPct = 3.0 // one tick at 3 percent, three at 0.1: mean 0.8
	for w := 0; w < 4; w++ {
		r.tick(spike)
		r.tick(rdCalm)
		r.tick(rdCalm)
		r.tick(rdCalm)
	}
	r.want(15, "a spike averaged over the window stays in the band")
	if k := r.b.LastWindow().Kind; k != WindowBand {
		t.Fatalf("kind = %v, want band", k)
	}
}

func TestBudgetHeapAndPrivateLimits(t *testing.T) {
	heap := rdCalm
	heap.HeapInUse = 40 << 20 // over 32 MiB
	r := newBudgetRig(t, 15)
	r.windows(2, heap)
	r.want(30, "heap over 32 MiB widens")

	priv := rdCalm
	priv.Private = 140 << 20 // over 128 MiB
	r = newBudgetRig(t, 15)
	r.windows(2, priv)
	r.want(30, "private bytes over 128 MiB widen")

	// 28 MiB heap is under the limit and over the calm value: band, not over.
	r = newBudgetRig(t, 15)
	r.windows(4, rdBand)
	r.want(15, "heap in the band does not widen")
}

// A missing reading counts as calm: it never widens and it helps step back.
func TestBudgetMissingReadingCountsAsCalm(t *testing.T) {
	r := newBudgetRig(t, 15)
	for i := 0; i < budgetWindowTicks*4; i++ {
		r.now = r.now.Add(15 * time.Second)
		r.b.Cycle(r.now, SelfReading{}, false)
	}
	r.want(15, "missing readings never widen")

	r = newBudgetRig(t, 15)
	r.windows(4, rdOver)
	r.want(60, "widened")
	for i := 0; i < budgetWindowTicks*budgetCalmWindows; i++ {
		r.now = r.now.Add(15 * time.Second)
		r.b.Cycle(r.now, SelfReading{}, false)
	}
	r.want(30, "five windows of missing readings step back")
}

func TestBudgetPersistedStateRestores(t *testing.T) {
	r := newBudgetRig(t, 15)
	r.windows(4, rdOver)
	st := r.b.Persisted()
	if st.Base != 15 || st.Effective != 60 || st.Reason != throttleOwnCPU || len(st.Probation) != 0 {
		t.Fatalf("persisted = %+v", st)
	}
	for _, tc := range []struct {
		name  string
		base  int
		state BudgetState
		want  int
	}{
		{"own overspend", 15, st, 60},
		{"base changed", 30, st, 30},
		{"legacy slowness", 15, BudgetState{Base: 15, Effective: 60, Probation: []GroupProbation{{Group: "tcp", Until: r.now.Add(time.Hour)}}}, 15},
		{"outside ladder", 15, BudgetState{Base: 15, Effective: 600, Reason: throttleOwnCPU}, 15},
		{"outside allowed reasons", 15, BudgetState{Base: 15, Effective: 60, Reason: throttleFailing}, 15},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := NewBudget(tc.base)
			b.Restore(tc.state)
			if got := b.OptionalInterval(); got != tc.want {
				t.Fatalf("restored cadence = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestBudgetCycleAllocatesNothing(t *testing.T) {
	r := newBudgetRig(t, 15)
	now := r.now
	n := testing.AllocsPerRun(200, func() {
		now = now.Add(15 * time.Second)
		r.b.Cycle(now, rdOver, true)
	})
	if n != 0 {
		t.Fatalf("Cycle allocated %v per call, want 0", n)
	}
}
