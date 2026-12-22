package server

import (
	"encoding/json"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// BL-1045 builds the queue label from the recording; with no sites recorded the label still names the pool and the counter
// (BL-1003 P-02, which also gave the oldest-age line its own label).
func TestBL1045QueueSeriesLabels(t *testing.T) {
	const key = "http.OrdersPool.currentQueueSize"
	start := time.Unix(1000, 0).UTC()
	win := bbWindow{Start: start, End: start.Add(time.Minute)}
	for _, tc := range []struct {
		name     string
		metadata string
		want     string
	}{
		{"no known sites", `,"sites":[],"sitesMore":0`, "Requests waiting in the queue (CurrentQueueSize), pool OrdersPool. 0 means nothing was waiting."},
		{"one site", `,"sites":["Shop (W3SVC2)"]`, "Requests waiting in the queue (CurrentQueueSize). 0 means nothing was waiting (pool OrdersPool, used by site Shop (W3SVC2))"},
		{"two sites", `,"sites":["A (W3SVC1)","B (W3SVC2)"]`, "Requests waiting in the queue (CurrentQueueSize). 0 means nothing was waiting (pool OrdersPool, used by sites A (W3SVC1) and B (W3SVC2))"},
		{"four sites", `,"sites":["A (W3SVC1)","B (W3SVC2)","W3SVC3"],"sitesMore":1`, "Requests waiting in the queue (CurrentQueueSize). 0 means nothing was waiting (pool OrdersPool, used by sites A (W3SVC1), B (W3SVC2), W3SVC3 and 1 more)"},
		{"overflow wording", `,"sites":["A (W3SVC1)","B (W3SVC2)"],"sitesMore":3`, "Requests waiting in the queue (CurrentQueueSize). 0 means nothing was waiting (pool OrdersPool, used by sites A (W3SVC1), B (W3SVC2) and 3 more)"},
		{"old reading", "", "Requests waiting in the queue (CurrentQueueSize), pool OrdersPool. 0 means nothing was waiting."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var sample blackbox.Sample
			raw := `{"http":{"queues":[{"pool":"OrdersPool","currentQueueSize":3,"maxQueueItemAge":10` + tc.metadata + `}]}}`
			if err := json.Unmarshal([]byte(raw), &sample); err != nil {
				t.Fatal(err)
			}
			sample.T = start
			ans := buildBBSeries(blackbox.Manifest{IntervalSeconds: 15}, []blackbox.Sample{sample}, blackbox.ReadReport{}, blackbox.StateInfo{}, win, 4)
			if len(ans.Lines) != 2 {
				t.Fatalf("expected only the two counter lines, got %+v", ans.Lines)
			}
			line := lineOf(ans, key)
			if line == nil || line.Label != tc.want || len(line.Points) != 1 || line.Points[0][1] != 3 {
				t.Errorf("queue series = %+v, want label %q and value 3", line, tc.want)
			}
			const ageKey, ageLabel = "http.OrdersPool.maxQueueItemAge", "Oldest waiting request (MaxQueueItemAge), pool OrdersPool. No value while nothing is waiting."
			if age := lineOf(ans, ageKey); age == nil || age.Label != ageLabel {
				t.Errorf("unexpected queue age line %+v", age)
			}
		})
	}
}

// BL-1045 uses the most recent queue-size reading in the window when recorded names change.
func TestBL1045QueueSeriesUsesLatestReading(t *testing.T) {
	start := time.Unix(1000, 0).UTC()
	win := bbWindow{Start: start, End: start.Add(time.Minute)}
	var samples []blackbox.Sample
	for i, queue := range []blackbox.HTTPQueue{
		{Pool: "Orders.Pool", CurrentQueueSize: f64(3), Sites: []string{"Before (W3SVC2)"}},
		{Pool: "Orders.Pool", CurrentQueueSize: f64(4), Sites: []string{"Shop (W3SVC2)"}},
		{Pool: "Orders.Pool", MaxQueueItemAge: f64(10), Sites: []string{"Later (W3SVC2)"}},
	} {
		samples = append(samples, blackbox.Sample{T: start.Add(time.Duration(i) * 15 * time.Second), HTTP: &blackbox.HTTPGroup{Queues: []blackbox.HTTPQueue{queue}}})
	}
	ans := buildBBSeries(blackbox.Manifest{IntervalSeconds: 15}, samples, blackbox.ReadReport{}, blackbox.StateInfo{}, win, 4)
	line := lineOf(ans, "http.Orders.Pool.currentQueueSize")
	const want = "Requests waiting in the queue (CurrentQueueSize). 0 means nothing was waiting (pool Orders.Pool, used by site Shop (W3SVC2))"
	if line == nil || line.Label != want || len(line.Points) != 2 {
		t.Errorf("queue series = %+v, want label %q and two points", line, want)
	}
}
