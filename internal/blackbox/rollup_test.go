package blackbox

import (
	"maps"
	"slices"
	"testing"
	"time"
)

func rollupFixture() (time.Time, []Sample) {
	start := time.Date(2026, 1, 2, 4, 0, 0, 0, time.FixedZone("UTC+4", 4*60*60))
	var samples []Sample
	for i := range 3 * 60 * 4 {
		if i >= 5 && i < 12 || i >= 13 && i < 16 {
			continue
		}
		run, base := "first", i
		switch {
		case i >= 12:
			run, base = "second", i+100
		case i >= 4:
			base = i - 4
		}
		in, out := uint64(base*30), uint64(base*45) //nolint:gosec // small non-negative test counters
		cpu := float64(i)
		sample := Sample{T: start.Add(time.Duration(i) * 15 * time.Second), Run: run, CPU: &cpu, NetIn: &in, NetOut: &out}
		if i < 4 {
			sample.TCP = &TCPGroup{States: []TCPStateCount{{State: 5, Count: 6}, {State: 99, Count: 2}}}
		}
		samples = append(samples, sample)
	}
	return start.UTC(), samples
}

func TestBL1009Fold(t *testing.T) {
	start, samples := rollupFixture()
	for i := range samples {
		samples[i].V, samples[i].Seq = 1, uint64(i+1)
		samples[i].Procs = []ProcRow{{Name: "worker", PID: 42, CPUPct: samples[i].CPU}}
	}
	samples[0].TCP.OutboundQueueInterfaces = 3
	samples[0].TCP.DiscardedInterfaces = 4
	samples[0].TCP.OutErrorsInterfaces = 5
	samples[0].IIS = &IISGroup{Workers: []IISWorker{{Pool: "Demo", PID: 42, StartTicks: 123, ActiveRequests: samples[0].CPU}}}
	samples[0], samples[3] = samples[3], samples[0]

	folded := FoldRollup(samples)
	wantKeys := []string{"cpu", "iis.Demo.activeRequests", "netInBps", "netOutBps", "tcp.states.established", "tcp.states.state-99"}
	if keys := slices.Sorted(maps.Keys(folded)); !slices.Equal(keys, wantKeys) {
		t.Fatalf("keys = %v, want %v", keys, wantKeys)
	}
	want := MinuteBin{T: start, Count: 4, Sum: 6, Min: 0, Max: 3, First: 0, Last: 3}
	if got := folded["cpu"].Bins[0]; got != want {
		t.Fatalf("first CPU bin = %+v, want %+v", got, want)
	}
	if !samples[0].T.Equal(start.Add(45 * time.Second)) {
		t.Fatal("fold reordered the input")
	}

	// Named rows use the first nonempty identity field and drop the list name.
	named := make(Rollup)
	named.walk("group", start, map[string]any{"rows": []any{
		map[string]any{"pool": "P", "instance": "I", "target": "T", "name": "N", "value": float64(1)},
		map[string]any{"pool": "", "instance": "I", "target": "T", "name": "N", "value": float64(2)},
		map[string]any{"target": "T", "name": "N", "value": float64(3)},
		map[string]any{"name": "N", "value": float64(4)},
	}}, false)
	wantKeys = []string{"group.I.value", "group.N.value", "group.P.value", "group.T.value"}
	if keys := slices.Sorted(maps.Keys(named)); !slices.Equal(keys, wantKeys) {
		t.Fatalf("named keys = %v, want %v", keys, wantKeys)
	}
}

func TestBL1009FoldPercentiles(t *testing.T) {
	start, _ := rollupFixture()
	var samples []Sample
	for i, value := range []uint32{9, 4, 6} {
		samples = append(samples, Sample{
			T: start.Add(time.Duration(i) * 15 * time.Second),
			Redis: &RedisGroup{Numbers: map[string]float64{
				"p50": float64(value), "p95": float64(value), "p99": float64(value),
			}},
			IISLog: &IISLogGroup{CoverSec: 15, Sites: []IISLogSite{
				{Name: "W3SVC1", IISLogCounts: &IISLogCounts{Requests: 2, Status2xx: 2},
					IISLogTimes: &IISLogTimes{Timed: 2, P50Ms: value, P95Ms: value, P99Ms: value, MaxMs: 10}},
				{Name: "W3SVC2"},
				{Name: "invalid", IISLogCounts: &IISLogCounts{Requests: 1}},
			}},
		})
	}
	folded := FoldRollup(samples)
	want := MinuteBin{T: start, Count: 3, Min: 4, Max: 9, Last: 6}
	for _, key := range []string{"redis.numbers.p50", "redis.numbers.p95", "redis.numbers.p99", "iisLog.W3SVC1.p95Ms", "iisLog.W3SVC1.p99Ms"} {
		f := folded[key]
		if f == nil || !f.Percentile || len(f.Bins) != 1 || f.Bins[0] != want {
			t.Errorf("%s = %+v, want a percentile with bin %+v", key, f, want)
		}
	}
	wantKeys := []string{
		"iisLog.W3SVC1.behindBytes", "iisLog.W3SVC1.maxMs", "iisLog.W3SVC1.over1s", "iisLog.W3SVC1.over30s",
		"iisLog.W3SVC1.over5s", "iisLog.W3SVC1.p50Ms", "iisLog.W3SVC1.p95Ms", "iisLog.W3SVC1.p99Ms", "iisLog.W3SVC1.requests",
		"iisLog.W3SVC1.skipped", "iisLog.W3SVC1.status2xx", "iisLog.W3SVC1.status3xx", "iisLog.W3SVC1.status4xx",
		"iisLog.W3SVC1.status500", "iisLog.W3SVC1.status502", "iisLog.W3SVC1.status503", "iisLog.W3SVC1.status504",
		"iisLog.W3SVC1.status5xx", "iisLog.W3SVC1.timed", "iisLog.coverSec",
		"redis.numbers.p50", "redis.numbers.p95", "redis.numbers.p99",
	}
	if keys := slices.Sorted(maps.Keys(folded)); !slices.Equal(keys, wantKeys) {
		t.Fatalf("keys = %v, want %v", keys, wantKeys)
	}
	if f := folded["iisLog.W3SVC1.maxMs"]; f.Percentile || f.Bins[0].Sum != 30 {
		t.Fatalf("IIS max duration = %+v, want sum 30", f)
	}
}

func TestBL1009FoldRates(t *testing.T) {
	start, samples := rollupFixture()
	folded := FoldRollup(samples)
	for key, rate := range map[string]float64{"netInBps": 2, "netOutBps": 3} {
		if folded[key] == nil {
			t.Fatalf("missing %s", key)
		}
		bins := folded[key].Bins
		want := MinuteBin{T: start, Count: 3, Sum: 3 * rate, Min: rate, Max: rate, First: rate, Last: rate}
		if bins[0] != want || bins[1].T != start.Add(4*time.Minute) || bins[1].Count != 4 || bins[1].Sum != 4*rate {
			t.Fatalf("%s starts with %+v, want %+v then four rates in minute 4", key, bins[:2], want)
		}
	}
	if folded["netIn"] != nil || folded["netOut"] != nil {
		t.Fatal("cumulative totals became figures")
	}
	samples[1].NetIn = nil
	gapped := FoldRollup(samples[:4])
	if got := gapped["netInBps"].Bins[0]; got.Count != 1 || got.Sum != 2 {
		t.Fatalf("missing counter was bridged: %+v", got)
	}
}

func TestBL1009FoldGaps(t *testing.T) {
	start, samples := rollupFixture()
	folded := FoldRollup(samples)
	cpu := folded["cpu"].Bins
	if len(cpu) != 179 || cpu[1].T != start.Add(time.Minute) || cpu[1].Count != 1 ||
		cpu[2].T != start.Add(3*time.Minute) || cpu[2].Count != 1 {
		t.Fatalf("CPU has %d bins starting with %+v, want minute 2 absent and one reading in minutes 1 and 3", len(cpu), cpu[:3])
	}
	if bins := folded["tcp.states.established"].Bins; len(bins) != 1 || bins[0].T != start || bins[0].Count != 4 {
		t.Fatalf("TCP bins = %+v, want just the first minute", bins)
	}
}

func TestBL1009Merge(t *testing.T) {
	start, samples := rollupFixture()
	folded := FoldRollup(samples)
	merged := MergeRollup(folded, 2)
	want := []MinuteBin{
		{T: start, Count: 5, Sum: 10, Min: 0, Max: 4, First: 0, Last: 4},
		{T: start.Add(2 * time.Minute), Count: 1, Sum: 12, Min: 12, Max: 12, First: 12, Last: 12},
	}
	if bins := merged["cpu"].Bins; !slices.Equal(bins[:2], want) {
		t.Fatalf("first CPU bins = %+v, want %+v", bins[:2], want)
	}
	if got := merged["netInBps"].Bins[1].T; got != start.Add(4*time.Minute) {
		t.Fatalf("empty rate bucket was filled: second bucket starts at %v", got)
	}
	if got := folded["cpu"].Bins[0].Count; got != 4 {
		t.Fatalf("merge modified the source count to %d", got)
	}
	percentiles := Rollup{"figure.p95": {Percentile: true, Bins: []MinuteBin{
		{T: start, Count: 2, Min: 1, Max: 7, Last: 7},
		{T: start.Add(time.Minute), Count: 1, Min: 4, Max: 4, Last: 4},
	}}}
	wantPercentile := MinuteBin{T: start, Count: 3, Min: 1, Max: 7, Last: 4}
	if f := MergeRollup(percentiles, 2)["figure.p95"]; !f.Percentile || len(f.Bins) != 1 || f.Bins[0] != wantPercentile {
		t.Fatalf("merged percentile = %+v, want %+v", f, wantPercentile)
	}
}
