package blackbox

import (
	"slices"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"
)

func TestSQLTroubleMarkers(t *testing.T) {
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	down := SQLStatus{State: bbsql.StateBackingOff, Failures: bbsql.AutoOffFailures, Reason: bbsql.ReasonConnect}
	up := SQLStatus{State: bbsql.StateOn, LastOK: &now}
	var got []string
	var cur SQLStatus
	var past []Event
	start := func() *sqlTroubleWatch {
		w := newSQLTroubleWatch("x", past, func(kind, detail string) {
			got = append(got, kind+" "+detail)
			past = append(past, Event{Kind: kind, Detail: detail})
		})
		w.read = func(string, time.Time) SQLStatus { return cur }
		return w
	}
	w := start()
	for _, s := range []SQLStatus{
		{State: bbsql.StateBackingOff, Failures: 2, Reason: bbsql.ReasonConnect},
		{State: bbsql.StateBackingOff, Failures: 20, Reason: bbsql.ReasonQuery},
		{State: bbsql.StateDenied, Failures: 20, Reason: bbsql.ReasonLogin},
		down, down,
	} {
		cur = s
		w.check(now)
	}
	// A recorder restart keeps the open marker: no repeat, and the end is still written.
	w = start()
	w.check(now)
	cur = up
	w.check(now)
	w.check(now)
	want := []string{"sql-waiting connect", "sql-recovered sql-ok"}
	if !slices.Equal(got, want) {
		t.Fatalf("markers = %v, want %v", got, want)
	}
	for _, e := range past {
		if MarkerWords(e.Kind, e.Detail) == "" {
			t.Errorf("no words for %s %s", e.Kind, e.Detail)
		}
	}
}
