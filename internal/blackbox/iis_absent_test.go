package blackbox

import (
	"errors"
	"testing"
	"time"
)

// BL-1230 follow-up: the CLR and ASP.NET groups say "not applicable" (so the sample's absent list names them, not missing) only when this PC
// has no IIS; with IIS present an empty round stays an empty round (missing), and a real read failure is always its own error.

type clrFailingSource struct{ clrFakeSource }

func (f *clrFailingSource) Collect() ([]CounterReading, error) {
	return nil, errors.New("pdh read failed")
}

func newCLRGroupOver(t *testing.T, src CounterSource, targets func() []ResolvedTarget, changed func() bool) *clrGroup {
	t.Helper()
	g, err := newCLRGroup(GroupDeps{Source: src, Cores: 4, Targets: targets, ProcessSetChanged: changed})
	if err != nil {
		t.Fatal(err)
	}
	return g.(*clrGroup)
}

type failingASPNETSource struct{ aspnetFakeSource }

func (f *failingASPNETSource) Collect() ([]CounterReading, error) {
	return nil, errors.New("pdh read failed")
}

func TestCLRNoIISIsNotApplicable(t *testing.T) {
	src := &clrFakeSource{paths: clrInstancePaths("w3wp")}
	g := newCLRTestGroup(t, src, func() []ResolvedTarget { return nil }, nil)
	g.iisAbsent = func() bool { return true }
	if _, err := g.Collect(time.Unix(1000, 0), 15); !errors.Is(err, errNotApplicable) {
		t.Fatalf("no IIS, no targets: err = %v, want errNotApplicable", err)
	}
	// Only non-Framework targets, still no IIS: the same answer.
	g2 := newCLRTestGroup(t, src, func() []ResolvedTarget { return []ResolvedTarget{{Key: "a", PID: 1, Runtime: 2}} }, nil)
	g2.iisAbsent = func() bool { return true }
	if _, err := g2.Collect(time.Unix(1000, 0), 15); !errors.Is(err, errNotApplicable) {
		t.Fatalf("no IIS, non-Framework target: err = %v, want errNotApplicable", err)
	}
}

func TestCLRWithIISEmptyStaysMissing(t *testing.T) {
	src := &clrFakeSource{paths: clrInstancePaths("w3wp")}
	g := newCLRTestGroup(t, src, func() []ResolvedTarget { return nil }, nil)
	g.iisAbsent = func() bool { return false }
	if v, err := g.Collect(time.Unix(1000, 0), 15); err != nil || v != nil {
		t.Fatalf("IIS present, empty round: (%v, %v), want (nil, nil)", v, err)
	}
}

func TestCLRRealReadFailureStaysAnError(t *testing.T) {
	src := &clrFailingSource{clrFakeSource{paths: clrInstancePaths("w3wp")}}
	g := newCLRGroupOver(t, src, func() []ResolvedTarget { return []ResolvedTarget{{Key: "a", PID: 1, Runtime: 1}} }, nil)
	g.iisAbsent = func() bool { return true }
	if _, err := g.Collect(time.Unix(1000, 0), 15); err == nil || errors.Is(err, errNotApplicable) {
		t.Fatalf("real failure: err = %v, want a plain error", err)
	}
}

func TestASPNETNoIISIsNotApplicableButFailureIsNot(t *testing.T) {
	g := newASPNETTestGroup(t, &aspnetFakeSource{})
	g.iisAbsent = func() bool { return true }
	if _, err := g.Collect(time.Unix(1000, 0), 15); !errors.Is(err, errNotApplicable) {
		t.Fatalf("no IIS, nothing read: err = %v, want errNotApplicable", err)
	}
	g.iisAbsent = func() bool { return false }
	if v, err := g.Collect(time.Unix(1000, 0), 15); err != nil || v != nil {
		t.Fatalf("IIS present, nothing read: (%v, %v), want (nil, nil)", v, err)
	}
	bad := &aspnetGroup{src: &failingASPNETSource{}, eng: NewEngine(nil, 4), iisAbsent: func() bool { return true }}
	if _, err := bad.Collect(time.Unix(1000, 0), 15); err == nil || errors.Is(err, errNotApplicable) {
		t.Fatalf("real failure: err = %v, want a plain error", err)
	}
}

// Through the real collector: no IIS names the group in Absent and not Missing; a real failure names it in Missing and not Absent.
func TestCollectorNamesAbsentClrNotMissing(t *testing.T) {
	for _, tc := range []struct {
		name        string
		err         error
		wantAbsent  int
		wantMissing int
	}{{"no IIS", errNotApplicable, 1, 0}, {"real failure", errors.New("pdh read failed"), 0, 1}} {
		t.Run(tc.name, func(t *testing.T) {
			f := &naFactory{answer: func(int) (Group, error) { return &errGroup{name: "clr", err: tc.err}, nil }}
			swapRegistry(t)
			RegisterGroup("clr", true, f.build)
			groups := BuildGroups(GroupDeps{})
			c := NewGroupCollector(&stubCollector{}, groups, NewBudget(15)).(*groupCollector)
			s, err := c.Collect(time.Unix(1_000_000, 0))
			if err != nil {
				t.Fatal(err)
			}
			if len(s.Absent) != tc.wantAbsent || len(s.Missing) != tc.wantMissing {
				t.Fatalf("Absent = %v, Missing = %v", s.Absent, s.Missing)
			}
		})
	}
}

type errGroup struct {
	name string
	err  error
}

func (g *errGroup) Name() string                            { return g.name }
func (g *errGroup) Optional() bool                          { return true }
func (g *errGroup) Collect(time.Time, float64) (any, error) { return nil, g.err }
