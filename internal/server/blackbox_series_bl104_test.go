package server

import (
	"slices"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// BL-104/105/107/117: two workers of one pool are summed (ping: the slowest), arrivalRate is per second, an unreadable
// SQL instance is named, and a selected target without figures is listed with its word.
func TestBBSeriesWorkersUnitsUnreadAndTargetStates(t *testing.T) {
	start := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	win := bbWindow{Start: start, End: start.Add(time.Minute)}
	down := blackbox.TargetState{Kind: "service", Name: "Orders", State: "not-running"}
	samples := []blackbox.Sample{{
		T: start, Run: "r",
		IIS: &blackbox.IISGroup{Workers: []blackbox.IISWorker{
			{Pool: "api", PID: 1, ActiveRequests: f64(3), ActiveThreads: f64(10), PingLatencyMs: f64(2)},
			{Pool: "api", PID: 2, ActiveRequests: f64(4), ActiveThreads: f64(20), PingLatencyMs: f64(8)},
		}},
		HTTP:         &blackbox.HTTPGroup{Queues: []blackbox.HTTPQueue{{Pool: "api", ArrivalRate: f64(5)}}},
		SQLHost:      &blackbox.SQLHostGroup{Instances: []blackbox.SQLHostInstance{{Instance: "A", UserConnections: f64(1)}}},
		Missing:      []string{"sqlHost:SQL2"},
		TargetStates: []blackbox.TargetState{down},
	}}
	a := buildBBSeries(blackbox.Manifest{IntervalSeconds: 30}, samples, blackbox.ReadReport{}, blackbox.StateInfo{}, win, 2)
	for key, want := range map[string]float64{"iis.api.activeRequests": 7, "iis.api.activeThreads": 30, "iis.api.pingLatencyMs": 8} {
		l := lineOf(a, key)
		if l == nil || len(l.Points) != 1 || l.Points[0][1] != want {
			t.Errorf("%s = %+v, want %v", key, l, want)
		}
	}
	if l := lineOf(a, "iis.api.activeRequests"); l != nil && l.Label != "Requests running (pool api): (Active Requests)" {
		t.Errorf("label = %q", l.Label)
	}
	if l := lineOf(a, "http.api.arrivalRate"); l == nil || l.Unit != "perSec" {
		t.Errorf("arrivalRate = %+v", l)
	}
	for _, c := range a.Groups {
		if c.Group == "sqlHost" && (!slices.Equal(c.Unread, []string{"SQL2"}) || c.Missing != 0 || c.Read != 1) {
			t.Errorf("sqlHost cover = %+v", c)
		}
	}
	if len(a.TargetStates) != 1 || a.TargetStates[0].Name != "Orders" || a.TargetStates[0].State != "not-running" || a.TargetStates[0].Samples != 1 {
		t.Errorf("target states = %+v", a.TargetStates)
	}
}
