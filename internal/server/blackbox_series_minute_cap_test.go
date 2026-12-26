package server

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// bl1009CapSamples is a busy web and SQL server: 30 application pools, 20 IIS sites and one SQL Server instance.
func bl1009CapSamples(t *testing.T, pools, sites int) []blackbox.Sample {
	t.Helper()
	samples := capSamples(t, pools, 8)
	for i := range samples {
		s := &samples[i]
		s.T = samples[0].T.Truncate(time.Minute).Add(time.Duration(i) * 15 * time.Second)
		s.TCP = &blackbox.TCPGroup{RetransmitsPerSec: f64(1), States: []blackbox.TCPStateCount{{State: 5, Count: 12}, {State: 8, Count: 2}, {State: 11, Count: 3}}}
		s.Volumes = []blackbox.VolumeFree{{D: "C", P: 40, F: 50 << 30}, {D: "D", P: 70, F: 90 << 30}}
		s.Services = &blackbox.ServicesGroup{Items: []blackbox.ServiceRow{{Name: "W3SVC", State: 4, Restarts: 1}, {Name: "WAS", State: 4}}}
		s.IIS, s.IISLog, s.IISSites = &blackbox.IISGroup{}, &blackbox.IISLogGroup{CoverSec: 15}, &blackbox.IISSitesGroup{}
		for p := range pools {
			s.IIS.Workers = append(s.IIS.Workers, blackbox.IISWorker{Pool: fmt.Sprintf("Pool%02d", p), PID: uint32(p + 1), ActiveRequests: f64(4), ActiveThreads: f64(5), PingLatencyMs: f64(12)})
		}
		for w := range sites {
			s.IISLog.Sites = append(s.IISLog.Sites, blackbox.IISLogSite{Name: fmt.Sprintf("W3SVC%d", w+1), IISLogCounts: &blackbox.IISLogCounts{Requests: 120, Status5xx: 2}, IISLogTimes: &blackbox.IISLogTimes{Timed: 120, P95Ms: 90, MaxMs: 2500}})
			s.IISSites.Rows = append(s.IISSites.Rows, blackbox.IISSiteRow{Name: fmt.Sprintf("Site %02d", w), CurrentConnections: f64(3), RequestsPerSec: f64(9), ReceivedBytesPerSec: f64(100), SentBytesPerSec: f64(200), NotFoundPerSec: f64(1), UptimeSec: f64(1000)})
		}
	}
	return samples
}

// TestBL1009TheLineLimitKeepsTheSameLinesAsRaw: above the limit of 400 lines a minute answer gives up the lines the raw answer
// gives up (application pools last by name), never the SQL Server, TCP or drive lines, and the IIS request log and the
// services have their own limits in both.
func TestBL1009TheLineLimitKeepsTheSameLinesAsRaw(t *testing.T) {
	samples := bl1009CapSamples(t, 30, 20)
	raw := capSeries(samples)
	start := samples[0].T
	rollup := blackbox.FoldRollup(samples)
	rep := blackbox.MinuteReport{From: start, To: start.Add(2 * time.Minute), CoveredFrom: start, SummaryHours: 1}
	min := buildBBSeriesMinute(blackbox.Manifest{IntervalSeconds: 15}, rollup, rep, 60, 1)
	if len(rollup) <= bbSeriesMaxKeys || !raw.Truncated || !min.Truncated {
		t.Fatalf("%d figures, raw cut %v, minute cut %v: the test is not above the limit", len(rollup), raw.Truncated, min.Truncated)
	}
	rawKeys, minKeys := lineKeys(raw), lineKeys(min)
	slices.Sort(rawKeys)
	slices.Sort(minKeys)
	if !slices.Equal(rawKeys, minKeys) {
		var lost, extra []string
		for _, k := range rawKeys {
			if !slices.Contains(minKeys, k) {
				lost = append(lost, k)
			}
		}
		for _, k := range minKeys {
			if !slices.Contains(rawKeys, k) {
				extra = append(extra, k)
			}
		}
		t.Fatalf("raw keeps %d lines, minute %d; only raw %v; only minute %v", len(rawKeys), len(minKeys), lost, extra)
	}
	if !slices.Equal(raw.Dropped, min.Dropped) {
		t.Fatalf("raw drops %+v, minute %+v", raw.Dropped, min.Dropped)
	}
	for _, prefix := range []string{"sqlHost.PAYROLL.", "tcp.states.", "volumes.D.", "services.W3SVC.", "iisLog.W3SVC20.", "memPressure.", "diskCpu."} {
		if !slices.ContainsFunc(minKeys, func(k string) bool { return strings.HasPrefix(k, prefix) }) {
			t.Errorf("no %s line in the minute answer", prefix)
		}
	}
	// The same after a merge to wider steps: the rank goes with the figure.
	wide := lineKeys(buildBBSeriesMinute(blackbox.Manifest{IntervalSeconds: 15}, rollup, rep, 60, 5))
	slices.Sort(wide)
	if !slices.Equal(wide, minKeys) {
		t.Fatalf("5-minute steps keep %d lines, 1-minute steps %d", len(wide), len(minKeys))
	}
}

// TestBL1009TheIISLogLinesHaveTheRawSizeLimit: the request-log lines of many sites over many points are cut to the size the raw
// answer allows them, the last sites and the least important fields first.
func TestBL1009TheIISLogLinesHaveTheRawSizeLimit(t *testing.T) {
	points := make([]bbSeriesPoint, 600)
	for i := range points {
		points[i] = bbSeriesPoint{1.7e12 + float64(i)*60000 + 0.123, 1234.56789, 1000.12345, 9876.54321}
	}
	var lines []bbSeriesLine
	for site := 1; site <= 32; site++ {
		for _, f := range bbIISLogFields {
			lines = append(lines, bbSeriesLine{Key: fmt.Sprintf("iisLog.W3SVC%d.%s", site, f.suffix), Group: bbIISLogPrefix, Points: points})
		}
	}
	lines = append(lines, bbSeriesLine{Key: "cpu", Group: "host", Points: points})
	dropped := 0
	got := bbMinuteIISLogBudget(lines, func(string) { dropped++ })
	size := 0
	keys := map[string]bool{}
	for _, l := range got {
		keys[l.Key] = true
		if l.Group == bbIISLogPrefix {
			size += bbIISLogLineBytes(l)
		}
	}
	if dropped == 0 || dropped != len(lines)-len(got) || size > bbIISLogByteBudget {
		t.Fatalf("%d of %d lines dropped, %d bytes kept", dropped, len(lines), size)
	}
	for _, k := range []string{"cpu", "iisLog.W3SVC8.behindBytes", "iisLog.W3SVC32.requests"} {
		if !keys[k] {
			t.Errorf("%s was dropped", k)
		}
	}
	if keys["iisLog.W3SVC32.behindBytes"] {
		t.Error("the least important line of the last site was kept")
	}
}
