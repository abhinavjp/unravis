package server

import (
	"encoding/json"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// TestBL818ShareReachesTheSeries: the share is worked out when a recorded line is read, so the series route (MCP and Code
// mode read it) shows it next to the counts it comes from, and draws no line for a range that was not read.
func TestBL818ShareReachesTheSeries(t *testing.T) {
	line := `{"v":1,"run":"r","seq":1,"t":"2026-12-26T10:00:00Z","tcp":{"dynamicPorts":{"v4":{"rangeStart":49152,"rangePorts":16384,"timeWait":9000,"timeWaitInRange":8192},"v6":{"noRange":"ipv6-range-not-published","timeWait":3}}}}`
	var s blackbox.Sample
	if err := json.Unmarshal([]byte(line), &s); err != nil {
		t.Fatal(err)
	}
	start := s.T
	win := bbWindow{Start: start, End: start.Add(time.Minute)}
	ans := buildBBSeries(blackbox.Manifest{IntervalSeconds: 30}, []blackbox.Sample{s}, blackbox.ReadReport{}, blackbox.StateInfo{}, win, 2)
	units := map[string]string{}
	for _, l := range ans.Lines {
		units[l.Key] = l.Unit
	}
	if units["tcp.dynamicPorts.v4.timeWaitPctOfRange"] != "pct" || units["tcp.dynamicPorts.v4.timeWaitInRange"] != "count" || units["tcp.dynamicPorts.v6.timeWait"] != "count" {
		t.Fatalf("lines = %v", units)
	}
	for _, k := range []string{"tcp.dynamicPorts.v6.timeWaitPctOfRange", "tcp.dynamicPorts.v6.rangePorts"} {
		if _, ok := units[k]; ok {
			t.Errorf("%s is drawn, but no IPv6 range was read", k)
		}
	}
}
