package blackbox

import (
	"testing"
	"time"
)

// BL-1184: groups that do not apply on this PC must not all ask their factory again in the same round.
func TestNotApplicableRechecksAreSpread(t *testing.T) {
	start := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	var asked []time.Time
	var now time.Time
	factory := func(GroupDeps) (Group, error) {
		asked = append(asked, now)
		return nil, errNotApplicable
	}
	var groups []*lazyGroup
	for i := 1; i <= 3; i++ {
		g := &lazyGroup{name: "g", factory: factory, stagger: time.Duration(i) * notApplicableSpacing}
		g.dormant.Store(true)
		groups = append(groups, g)
	}
	for now = start; now.Before(start.Add(2 * time.Hour)); now = now.Add(15 * time.Second) {
		for _, g := range groups {
			_, _ = g.Collect(now, 15)
		}
	}
	if len(asked) < 6 {
		t.Fatalf("factories were asked %d times", len(asked))
	}
	for i := 1; i < len(asked); i++ {
		if gap := asked[i].Sub(asked[i-1]); gap < budgetWindowSeconds*time.Second {
			t.Fatalf("two rechecks %s apart at %s", gap, asked[i].Format("15:04:05"))
		}
	}
}

// BL-1184: without a SQL Server engine and without a known instance the 30-minute safety net has nothing to find.
func TestSQLDiscoveryNetNeedsAnEngine(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	sig := uint64(0)
	g := &sqlHostGroup{sqlSig: func() uint64 { return sig }, haveSig: true}
	if g.discoveryWanted(now, true, false) {
		t.Fatal("discovery with no engine and no instance")
	}
	sig = 7
	if !g.discoveryWanted(now, true, false) {
		t.Fatal("a new engine must be discovered at once")
	}
}
