package server

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// BL-AUD-075: the series build leaves Procs, Logs, ProcStartNames and Missing out
// of its JSON round trip. That is only safe while the walk skips their keys and
// the build reads them from the typed sample instead; this test holds both.
func TestBBSeriesLeanRoundTripKeepsEveryReading(t *testing.T) {
	typ := reflect.TypeOf(blackbox.Sample{})
	for _, field := range []string{"Procs", "Logs", "ProcStartNames", "Missing", "TargetStates"} {
		f, ok := typ.FieldByName(field)
		if !ok {
			t.Fatalf("Sample has no field %s", field)
		}
		key, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if !bbSeriesSkip[key] {
			t.Errorf("%s (json %q) is left out of the round trip but the walk does not skip it", field, key)
		}
	}

	start := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	win := bbWindow{Start: start, End: start.Add(time.Minute)}
	ws, priv := uint64(64<<20), uint64(80<<20)
	samples := []blackbox.Sample{
		{
			T: start, Run: "r", CPU: f64(12),
			Procs:          []blackbox.ProcRow{{PID: 7, Name: "w3wp.exe", CPUPct: f64(40), WS: &ws, Private: &priv}},
			Logs:           []blackbox.LogEntry{{Path: `C:\inetpub\logs\u_ex.log`, Size: 10, MTime: start}}, // winok: a recorded name only, never opened
			ProcStartNames: []string{"sqlservr.exe"},
			Missing:        []string{"tcp: slow"},
		},
		{T: start.Add(30 * time.Second), Run: "r", CPU: f64(14), Missing: []string{"tcp: busy"}},
	}
	a := buildBBSeries(blackbox.Manifest{IntervalSeconds: 30}, samples, blackbox.ReadReport{}, blackbox.StateInfo{}, win, 2)
	if l := lineOf(a, "cpu"); l == nil || len(l.Points) == 0 {
		t.Fatalf("host CPU line missing: %+v", l)
	}
	for _, l := range a.Lines {
		if strings.HasPrefix(l.Key, "procs") || strings.HasPrefix(l.Key, "logs") || strings.HasPrefix(l.Key, "missing") {
			t.Errorf("a skipped field became a line: %s", l.Key)
		}
	}
	if len(a.Processes) != 1 || a.Processes[0].Name != "w3wp.exe" || a.Processes[0].PeakCP != 40 || len(a.Processes[0].Priv) == 0 {
		t.Errorf("process rows not drawn from the sample: %+v", a.Processes)
	}
	if len(a.ProcessStarts) != 1 || a.ProcessStarts[0].Name != "sqlservr.exe" {
		t.Errorf("started processes lost: %+v", a.ProcessStarts)
	}
	var tcp *bbSeriesGroupCover
	for i := range a.Groups {
		if a.Groups[i].Group == "tcp" {
			tcp = &a.Groups[i]
		}
	}
	if tcp == nil || tcp.Slow != 1 || tcp.Busy != 1 {
		t.Errorf("slow and busy coverage lost: %+v", tcp)
	}
}
