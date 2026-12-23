package server

import (
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// A Redis or MongoDB reading that was skipped is counted against its group, so the chart can say why there is
// nothing to draw (BL-1178). Before, those groups had no cover row and the reason was dropped.
func TestServiceGroupsSayWhyTheyWereNotRead(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	groups := []string{"redis", "mongo", "mongoOps", "extraCounters"}
	s := blackbox.Sample{T: at, Run: "r", Seq: 1}
	for _, g := range groups {
		s.Missing = append(s.Missing, g+": slow")
	}
	win := bbWindow{Start: at.Add(-time.Minute), End: at.Add(time.Minute)}
	ans := buildBBSeries(blackbox.Manifest{}, []blackbox.Sample{s}, blackbox.ReadReport{}, blackbox.StateInfo{}, win, 60)
	got := map[string]int{}
	for _, c := range ans.Groups {
		got[c.Group] = c.Slow
	}
	for _, g := range groups {
		if got[g] != 1 {
			t.Errorf("group %s: slow = %d, want 1", g, got[g])
		}
	}
}
