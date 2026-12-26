package clioffline

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/clicore"
)

// recordWith writes a real recording of the given samples (20 s apart) with the recorder's own store.
func recordWith(t *testing.T, mk func(i int) blackbox.Sample, n int) string {
	t.Helper()
	dir := t.TempDir()
	now := t0
	s, err := blackbox.OpenStore(dir, blackbox.StoreOptions{Name: "box", Version: "test", Host: "HOST1", IntervalSeconds: 20, RunID: "r1", Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	at := t0.Add(time.Minute)
	for i := 0; i < n; i++ {
		now = at
		sm := mk(i)
		sm.Run, sm.Seq, sm.T = "r1", uint64(i+1), at
		if err := s.Append(sm, ""); err != nil {
			t.Fatal(err)
		}
		at = at.Add(20 * time.Second)
	}
	if err := s.Close("stopped"); err != nil {
		t.Fatal(err)
	}
	return dir
}

func f64(v float64) *float64 { return &v }
func u64(v uint64) *uint64   { return &v }

// groupFixture: cpu 10, 20, 30 on three samples; memAvail 100 and 300 on the first and third only; netIn on the second only.
func groupFixture(t *testing.T) string {
	return recordWith(t, func(i int) blackbox.Sample {
		switch i {
		case 0:
			return blackbox.Sample{CPU: f64(10), MemAvail: u64(100)}
		case 1:
			return blackbox.Sample{CPU: f64(20), NetIn: u64(5)}
		}
		return blackbox.Sample{CPU: f64(30), MemAvail: u64(300)}
	}, 3)
}

func TestInspectGroupKeepsOnlyThatGroup(t *testing.T) {
	dir := groupFixture(t)
	res, e := Inspect(context.Background(), dir, Options{Samples: 3, Group: "memory"})
	if e != nil {
		t.Fatal(e)
	}
	if res.Samples.Group != "memory" || len(res.Samples.First) != 3 {
		t.Fatalf("%+v", res.Samples)
	}
	for i, s := range res.Samples.First {
		if s.CPU != nil || s.NetIn != nil || s.Seq != uint64(i+1) || s.Run != "r1" || s.T.IsZero() {
			t.Errorf("sample %d: %+v", i, s)
		}
	}
	if m := res.Samples.First[0].MemAvail; m == nil || *m != 100 {
		t.Errorf("memory figure lost: %+v", res.Samples.First[0])
	}
	if res.Samples.First[1].MemAvail != nil {
		t.Error("a figure the sample did not have appeared")
	}
	if all, _ := Inspect(context.Background(), dir, Options{Samples: 1}); all.Samples.First[0].CPU == nil {
		t.Error("without --group the sample must be whole")
	}
}

func TestInspectUnknownGroupListsValidNames(t *testing.T) {
	dir := groupFixture(t)
	_, e := Inspect(context.Background(), dir, Options{Group: "nope"})
	if e == nil || e.Code != clicore.CodeInvalidArgument {
		t.Fatalf("%v", e)
	}
	text := e.Message + " " + e.Action
	for _, want := range []string{"nope", "cpu", "memory", "disk", "network", "sqlHost", "tcp"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q missing from %q", want, text)
		}
	}
	if len(GroupNames()) != len(groupCopiers) {
		t.Error("group names")
	}
}

func TestInspectSummaryNumbers(t *testing.T) {
	dir := groupFixture(t)
	res, e := Inspect(context.Background(), dir, Options{Summary: true})
	if e != nil {
		t.Fatal(e)
	}
	if res.Samples.First != nil {
		t.Error("a summary must not carry raw samples")
	}
	got := map[string]Figure{}
	for _, f := range res.Samples.Summary {
		got[f.Name] = f
	}
	want := map[string]Figure{
		"cpu":      {Name: "cpu", Count: 3, Min: 10, Max: 30, Avg: 20},
		"memAvail": {Name: "memAvail", Count: 2, Min: 100, Max: 300, Avg: 200}, // missing on one sample: not counted as 0
	}
	for n, w := range want {
		if got[n] != w {
			t.Errorf("%s: got %+v want %+v", n, got[n], w)
		}
	}
	for _, skipped := range []string{"seq", "v", "run", "t", "netIn", "netInBps"} { // one lone counter gives no rate
		if _, ok := got[skipped]; ok {
			t.Errorf("%s is not a measurement", skipped)
		}
	}
	if !strings.Contains(string(mustJSON(t, res)), `"summary"`) {
		t.Error("summary not in the answer")
	}
	// with a group, only that group's figures are summarised
	res, e = Inspect(context.Background(), dir, Options{Summary: true, Group: "cpu"})
	if e != nil || len(res.Samples.Summary) != 1 || res.Samples.Summary[0].Name != "cpu" {
		t.Fatalf("%v %+v", e, res.Samples.Summary)
	}
	// the window applies: only the first sample is inside
	res, e = Inspect(context.Background(), dir, Options{Summary: true, Group: "cpu", To: t0.Add(time.Minute + 10*time.Second)})
	if e != nil || len(res.Samples.Summary) != 1 || res.Samples.Summary[0].Count != 1 || res.Samples.Summary[0].Max != 10 {
		t.Fatalf("%v %+v", e, res.Samples.Summary)
	}
}

func TestSummarizeSkipsNonNumbers(t *testing.T) {
	figs, capped := summarize([]blackbox.Sample{
		{Missing: []string{"host: slow"}, Procs: []blackbox.ProcRow{{PID: 1, Name: "x"}}, Logs: []blackbox.LogEntry{{Path: "p", Size: 3}}},
		{CPU: f64(4)},
	})
	if capped || len(figs) != 1 || figs[0].Name != "cpu" || figs[0].Count != 1 {
		t.Errorf("%+v", figs)
	}
}

func TestInspectLimitsStillHold(t *testing.T) {
	dir := groupFixture(t)
	for _, opt := range []Options{{Samples: MaxSamples + 1, Group: "cpu"}, {Samples: -1, Group: "cpu"}, {Summary: true, Samples: 1}} {
		if _, e := Inspect(context.Background(), dir, opt); e == nil || e.Code != clicore.CodeInvalidArgument {
			t.Errorf("%+v: %v", opt, e)
		}
	}
	res, e := Inspect(context.Background(), dir, Options{Samples: 2, Group: "cpu"})
	if e != nil || len(res.Samples.First) != 2 {
		t.Errorf("%v %+v", e, res.Samples)
	}
	if _, e := Inspect(context.Background(), dir, Options{Summary: true, MaxBytes: 10}); e == nil || e.Code != clicore.CodeRequestTooLarge {
		t.Errorf("byte cap: %v", e)
	}
}

func TestOnlyGroupKeepsWhatCouldNotBeRead(t *testing.T) {
	in := []blackbox.Sample{{Run: "r1", Seq: 1, CPU: f64(5), MemAvail: u64(9), Missing: []string{"host: slow"}}}
	out := onlyGroup(in, "cpu")
	if len(out) != 1 || out[0].CPU == nil || out[0].MemAvail != nil || len(out[0].Missing) != 1 || out[0].Missing[0] != "host: slow" {
		t.Errorf("%+v", out)
	}
}

func TestSummarizeCapKeepsTheSameFiguresEveryRun(t *testing.T) {
	vals := map[string]float64{}
	for i := 0; i < maxFigures+50; i++ {
		vals["k"+strings.Repeat("x", i%7)+string(rune('a'+i%26))+string(rune('a'+(i/26)%26))+string(rune('a'+(i/676)%26))] = float64(i)
	}
	var first []string
	for run := 0; run < 5; run++ {
		doc := map[string]any{}
		for k, v := range vals {
			doc[k] = v
		}
		var names []string
		count := 0
		walkNumbers("", doc, func(n string, v float64) {
			count++
			if count <= maxFigures {
				names = append(names, n)
			}
		})
		if run == 0 {
			first = names
		} else if strings.Join(first, ",") != strings.Join(names, ",") {
			t.Fatal("the figures visited differ between runs")
		}
	}
}

// The processor speed figure (% Processor Performance) is written by the real store, read back by the offline CLI and kept by the
// diskCpu group filter; a sample from an older recorder has no such figure and stays without it (never 0).
func TestInspectDiskCPUGroupCarriesPerfPct(t *testing.T) {
	dir := recordWith(t, func(i int) blackbox.Sample {
		cpu := &blackbox.CPUSplit{UtilityPct: f64(83)}
		if i > 0 {
			cpu.PerfPct = f64(137.5) // boost: above 100 is real and never capped
		}
		return blackbox.Sample{CPU: f64(10), DiskCPU: &blackbox.DiskCPUGroup{CPU: cpu, Total: &blackbox.DiskTotal{ReadMs: f64(2.5), WriteMs: f64(4)}}}
	}, 2)
	res, e := Inspect(context.Background(), dir, Options{Samples: 2, Group: "diskCpu"})
	if e != nil {
		t.Fatal(e)
	}
	first := res.Samples.First
	if len(first) != 2 || first[0].DiskCPU == nil || first[0].DiskCPU.CPU == nil || first[1].DiskCPU == nil || first[1].DiskCPU.CPU == nil {
		t.Fatalf("diskCpu lost: %+v", first)
	}
	if first[0].DiskCPU.CPU.PerfPct != nil {
		t.Errorf("an older sample got perfPct %v", *first[0].DiskCPU.CPU.PerfPct)
	}
	if p := first[1].DiskCPU.CPU.PerfPct; p == nil || *p != 137.5 {
		t.Errorf("perfPct = %v, want 137.5", p)
	}
	if tt := first[1].DiskCPU.Total; tt == nil || tt.ReadMs == nil || *tt.ReadMs != 2.5 || tt.WriteMs == nil || *tt.WriteMs != 4 {
		t.Errorf("the all-disks-together total did not come back: %+v", tt)
	}
	if first[1].CPU != nil {
		t.Error("the group filter kept the host CPU figure")
	}
}

// BL-1297: the network counters are cumulative, so a summary gives bytes a second within one run and never the raw counter.
func TestSummaryGivesNetworkRatesNotCounters(t *testing.T) {
	at := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	figs, _ := summarize([]blackbox.Sample{
		{Run: "a", T: at, NetIn: u64(1000)},
		{Run: "a", T: at.Add(10 * time.Second), NetIn: u64(2000)},
		{Run: "a", T: at.Add(20 * time.Second), NetIn: u64(50)},    // counter went back
		{Run: "b", T: at.Add(30 * time.Second), NetIn: u64(90000)}, // another run
	})
	got := map[string]Figure{}
	for _, f := range figs {
		got[f.Name] = f
	}
	if f := got["netInBps"]; f.Count != 1 || f.Avg != 100 {
		t.Errorf("netInBps = %+v, want one rate of 100", f)
	}
	if _, ok := got["netIn"]; ok {
		t.Error("the raw counter is still summarised")
	}
}

// A recording can come from another machine or be changed by hand, so no door that repeats raw samples repeats a route as stored.
func TestRawSamplesHoldRecordedRoutesToTheRules(t *testing.T) {
	stored := blackbox.Sample{V: 1, IISLog: &blackbox.IISLogGroup{Sites: []blackbox.IISLogSite{{Name: "W3SVC2",
		IISLogCounts: &blackbox.IISLogCounts{Requests: 1}, Routes: &blackbox.IISLogRoutes{List: []blackbox.IISLogRoute{{Method: "smith", Route: "/api/employees/smith"}}}}}}}
	dir := recordWith(t, func(int) blackbox.Sample { return stored }, 2)
	check := func(door string, v any) {
		t.Helper()
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "smith") || !strings.Contains(string(data), "/api/employees/{id}") {
			t.Errorf("%s: %s", door, data)
		}
	}
	for _, group := range []string{"", "iisLog"} {
		res, e := Inspect(context.Background(), dir, Options{Samples: 2, Group: group})
		if e != nil {
			t.Fatal(e)
		}
		check("inspect "+group, res.Samples.First)
	}
	check("cut groups", CutGroups([]blackbox.Sample{stored}, []string{"iisLog"}))
	check("group values", GroupValues(&stored, "iisLog"))
	if stored.IISLog.Sites[0].Routes.List[0].Route != "/api/employees/smith" {
		t.Error("the sample itself was changed")
	}
}
