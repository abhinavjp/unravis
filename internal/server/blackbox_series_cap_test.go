package server

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/figures"
)

// capSamples is the PK-COUNTERS sample line (every group the recorder writes, one disk, one SQL instance) with its http group
// replaced by pools app pools (4 HTTP.sys queue lines and 6 APP_POOL_WAS lines each), repeated over n readings 15 s apart.
// The diskCpu busiest-core maxima stand for a 64-core host: a processor count never adds lines.
func capSamples(t testing.TB, pools, n int) []blackbox.Sample {
	t.Helper()
	raw, err := os.ReadFile("../blackbox/testdata/pk_counters_sample.ndjson")
	if err != nil {
		t.Fatal(err)
	}
	f := func(v float64) *float64 { return &v }
	var out []blackbox.Sample
	for i := 0; i < n; i++ {
		var s blackbox.Sample
		if err := json.Unmarshal(raw, &s); err != nil {
			t.Fatal(err)
		}
		s.T = s.T.Add(time.Duration(i) * 15 * time.Second)
		s.Seq = uint64(i + 1)
		h := &blackbox.HTTPGroup{ApplicationQueueRequests: f(0), BlockedAsyncIORequests: f(0), BlockedAsyncIORequestsPerSec: f(0)}
		for p := 0; p < pools; p++ {
			name := fmt.Sprintf("Pool%02d", p)
			state := 3.0
			if p == pools-1 {
				state = 5 // the last pool by name is stopped (rapid-fail protection)
			}
			h.Queues = append(h.Queues, blackbox.HTTPQueue{Pool: name, CurrentQueueSize: f(1), MaxQueueItemAge: f(2), RejectedRequests: f(0), ArrivalRate: f(4)})
			h.Pools = append(h.Pools, blackbox.AppPoolWAS{Pool: name, State: f(state), WorkerProcesses: f(1), WorkerFailures: f(0), WorkerStartupFailures: f(0), Recycles: f(2), WorkerPingFailures: f(0)})
		}
		s.HTTP = h
		cpu, disk := 40.0, 3.0
		s.CPU, s.DiskMs = &cpu, &disk
		if s.DiskCPU != nil && s.DiskCPU.CPU != nil {
			s.DiskCPU.CPU.MaxCorePct, s.DiskCPU.CPU.MaxCoreDPCPct, s.DiskCPU.CPU.MaxCoreInterruptPct = f(99), f(30), f(10)
		}
		out = append(out, s)
	}
	return out
}

func capSeries(samples []blackbox.Sample) bbSeriesAnswer {
	win := bbWindow{Start: samples[0].T.Add(-time.Minute), End: samples[len(samples)-1].T.Add(time.Minute)}
	return buildBBSeries(blackbox.Manifest{IntervalSeconds: 15}, samples, blackbox.ReadReport{}, blackbox.StateInfo{}, win, 20)
}

func lineKeys(a bbSeriesAnswer) []string {
	keys := make([]string, 0, len(a.Lines))
	for _, l := range a.Lines {
		keys = append(keys, l.Key)
	}
	return keys
}

// R-02 and R-14: with 45 and with 60 app pools on a 64-core host, 20 builds of the same recording give the same lines, every
// host and machine-total line is there, the pools cut are the ones whose names sort last, and the answer says how many
// lines of which group were cut.
func TestBBSeriesCapKeepsHostLinesAndIsTheSameEveryTime(t *testing.T) {
	must := []string{"cpu", "memAvail", "memCommit", "memCommitLimit", "memCommitPct", "sysHandles", "sysThreads",
		"diskCpu.cpu.maxCorePct", "diskCpu.cpu.maxCoreDpcPct", "diskCpu.cpu.maxCoreInterruptPct", "diskCpu.cpu.dpcPct",
		"memPressure.timeSync.offsetUs", "http.applicationQueueRequests"}
	for _, pools := range []int{45, 60} {
		t.Run(fmt.Sprint(pools, " pools"), func(t *testing.T) {
			samples := capSamples(t, pools, 3)
			var first []string
			for run := 0; run < 20; run++ {
				a := capSeries(samples)
				keys := lineKeys(a)
				if run == 0 {
					first = keys
					var poolsKept int
					for _, k := range keys {
						if strings.HasSuffix(k, ".poolState") {
							poolsKept++
						}
					}
					t.Logf("%d pools: %d lines, %d pools with all lines, dropped %+v", pools, len(keys), poolsKept, a.Dropped)
				} else if !slices.Equal(keys, first) {
					t.Fatalf("run %d gave a different line set (%d lines, first run %d)", run, len(keys), len(first))
				}
				for _, k := range must {
					if lineOf(a, k) == nil {
						t.Fatalf("run %d: host or machine-total line %s is missing", run, k)
					}
				}
				if !a.Truncated || len(a.Dropped) != 1 || a.Dropped[0].Group != "http" || a.Dropped[0].Lines == 0 {
					t.Fatalf("run %d: truncated %v dropped %+v, want only http lines dropped and said", run, a.Truncated, a.Dropped)
				}
				if len(keys) != bbSeriesMaxKeys {
					t.Fatalf("run %d: %d lines, want the budget filled to %d", run, len(keys), bbSeriesMaxKeys)
				}
				if lineOf(a, "http.Pool00.poolState") == nil || lineOf(a, fmt.Sprintf("http.Pool%02d.poolState", pools-1)) != nil {
					t.Fatalf("run %d: the pools kept are not the first by name", run)
				}
				if lineOf(a, "sqlHost.PAYROLL.tempdbFreeBytes") == nil {
					t.Fatalf("run %d: a SQL instance line was pushed out by pool lines", run)
				}
				for _, k := range keys {
					if strings.Contains(k, "Processor(") {
						t.Fatalf("a per-core line %s", k)
					}
				}
			}
		})
	}
}

// Under the budget nothing changes: no dropped list, not truncated.
func TestBBSeriesCapUnderTheBudgetDropsNothing(t *testing.T) {
	a := capSeries(capSamples(t, 10, 2))
	if a.Truncated || a.Dropped != nil {
		t.Fatalf("10 pools: truncated %v dropped %+v", a.Truncated, a.Dropped)
	}
	raw, _ := json.Marshal(a)
	if strings.Contains(string(raw), `"droppedLines"`) {
		t.Fatal("an answer with nothing dropped carries a droppedLines field")
	}
}

// R-06: the APP_POOL_WAS and SQL lines carry plain labels that name the pool or instance; the totals say they count since the
// pool manager started and the state says it is a code.
func TestBBSeriesPoolAndInstanceLabels(t *testing.T) {
	a := capSeries(capSamples(t, 2, 1))
	for key, want := range map[string]string{
		"http.Pool00.poolState":             "App pool state code (pool Pool00): a code, not a count",
		"http.Pool00.workerFailures":        "Worker process failures (pool Pool00): total since the pool manager started",
		"http.Pool00.workerStartupFailures": "total since the pool manager started",
		"http.Pool00.poolRecycles":          "Pool recycles (pool Pool00): total since the pool manager started",
		"http.Pool00.workerPingFailures":    "total since the pool manager started",
		"http.Pool00.workerProcesses":       "Worker processes running (pool Pool00)",
		"sqlHost.PAYROLL.tempdbFreeBytes":   "Free space in tempdb (instance PAYROLL)",
		"sqlHost.PAYROLL.attentionsPerSec":  "SQL attentions per second (instance PAYROLL)",
	} {
		l := lineOf(a, key)
		if l == nil {
			t.Errorf("no line %s", key)
			continue
		}
		if !strings.Contains(l.Label, want) {
			t.Errorf("%s label %q, want it to contain %q", key, l.Label, want)
		}
	}
	if l := lineOf(a, "http.Pool00.poolState"); l != nil && !strings.Contains(l.Label, "unverified") {
		t.Errorf("the state code table must be marked unverified: %q", l.Label)
	}
	// Every field of the two tables has a label (a new WAS or SQL field must be named here too).
	for g, tbl := range figures.FieldLabels {
		for f, l := range tbl.Fields {
			if l[0] == "" || l[1] == "" {
				t.Errorf("%s.%s has an empty label part", g, f)
			}
		}
	}
}

func BenchmarkBBSeries60Pools64Cores(b *testing.B) {
	samples := capSamples(b, 60, 240) // one hour at 15 s
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = capSeries(samples)
	}
}
