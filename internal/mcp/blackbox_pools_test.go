package mcp

import (
	"fmt"
	"strings"
	"testing"
)

// R-05: with 12 app pools at 10 lines each, the 40-line answer for the http group keeps the pool that stopped even though its
// name sorts last, and the http group's own lines stay first. This input is built pool by pool; the server's own field-by-field
// order is tested over the real route in internal/server (TestBL1003MCPKeepsEveryPoolSize).
func TestBBSeriesStoppedPoolSortingLastIsKept(t *testing.T) {
	f := newBBFake(t)
	fields := []string{"currentQueueSize", "maxQueueItemAge", "rejectedRequests", "arrivalRate", "poolState", "workerProcesses", "workerFailures", "workerStartupFailures", "poolRecycles", "workerPingFailures"}
	f.seriesFn = func(map[string]any) map[string]any {
		s := f.series()
		lines := []any{map[string]any{"key": "http.applicationQueueRequests", "group": "http", "label": "Requests waiting", "unit": "count", "points": [][]float64{{1.7e12, 0, 0, 0}}}}
		for p := 0; p < 12; p++ {
			pool := fmt.Sprintf("Pool%02d", p)
			for _, fl := range fields {
				v := 1.0
				if fl == "poolState" {
					v = 3
				}
				pts := [][]float64{{1.7e12, v, v, v}, {1.7e12 + 60000, v, v, v}}
				if p == 11 && fl == "poolState" {
					pts = [][]float64{{1.7e12, 3, 3, 3}, {1.7e12 + 60000, 5, 5, 5}} // stopped by rapid-fail protection
				}
				lines = append(lines, map[string]any{"key": "http." + pool + "." + fl, "group": "http", "label": fl, "unit": "count", "points": pts})
			}
		}
		s["lines"] = lines
		return s
	}
	out := bbCallMap(t, f.bridge(), "blackbox_get_series", bbSeriesArgs(map[string]any{"groups": []string{"http"}}))
	got := out["lines"].([]any)
	if len(got) != 40 || out["truncated"] != true {
		t.Fatalf("lines %d truncated %v, want 40 and true", len(got), out["truncated"])
	}
	keys := make([]string, 0, len(got))
	for _, l := range got {
		keys = append(keys, l.(map[string]any)["key"].(string))
	}
	if keys[0] != "http.applicationQueueRequests" {
		t.Errorf("the group's own line is not first: %v", keys[:3])
	}
	stopped := 0
	for _, k := range keys {
		if strings.HasPrefix(k, "http.Pool11.") {
			stopped++
		}
	}
	if stopped != len(fields) {
		t.Errorf("the stopped pool has %d of %d lines in the answer: %v", stopped, len(fields), keys)
	}
	// Every pool's size first, the stopped pool's first (BL-1003 REQ-002), then the rest of the stopped pool's lines.
	want := []string{"http.Pool11.currentQueueSize"}
	for p := 0; p < 11; p++ {
		want = append(want, fmt.Sprintf("http.Pool%02d.currentQueueSize", p))
	}
	want = append(want, "http.Pool11.maxQueueItemAge")
	if got := strings.Join(keys[1:14], ","); got != strings.Join(want, ",") {
		t.Errorf("want every size (the stopped pool's first) right after the group lines, then the stopped pool's other lines: %v", keys[:14])
	}
}

// A pool whose failure total stepped up in the window also comes first; a flat total does not.
func TestBBPoolsNeedingAttentionFirstFailureStep(t *testing.T) {
	line := func(key string, pts ...[]float64) BlackboxLine {
		return BlackboxLine{Key: key, Group: "http", Points: pts}
	}
	in := []BlackboxLine{
		{Key: "cpu", Group: "host"},
		line("http.A.workerFailures", []float64{1, 37, 37, 37}, []float64{2, 37, 37, 37}),
		line("http.B.workerFailures", []float64{1, 37, 37, 37}, []float64{2, 38, 38, 38}),
		line("http.C.poolState", []float64{1, 3, 3, 3}),
	}
	out := bbPoolsNeedingAttentionFirst(in)
	var keys []string
	for _, l := range out {
		keys = append(keys, l.Key)
	}
	if strings.Join(keys, ",") != "cpu,http.B.workerFailures,http.A.workerFailures,http.C.poolState" {
		t.Fatalf("order %v", keys)
	}
}
