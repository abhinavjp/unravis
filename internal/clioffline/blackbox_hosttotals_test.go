package clioffline

import (
	"context"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

// BL-1151: `unravis blackbox inspect --offline --summary` shows the commit limit, the machine totals and the page file peak
// of a recording.
func TestBL1151_InspectSummaryShowsHostTotals(t *testing.T) {
	dir := recordWith(t, func(int) blackbox.Sample {
		return blackbox.Sample{MemCommitLimit: u64(1000), MemCommitPct: f64(75), SysHandles: u64(51000), SysProcesses: u64(140),
			SysThreads: u64(2100), MemPressure: &blackbox.MemPressureGroup{PageFileUsagePeakPct: f64(33)}}
	}, 2)
	res, e := Inspect(context.Background(), dir, Options{Summary: true})
	if e != nil {
		t.Fatal(e)
	}
	got := map[string]float64{}
	for _, f := range res.Samples.Summary {
		got[f.Name] = f.Max
	}
	for name, want := range map[string]float64{"memCommitLimit": 1000, "memCommitPct": 75, "sysHandles": 51000,
		"sysProcesses": 140, "sysThreads": 2100, "memPressure.pageFileUsagePeakPct": 33} {
		if got[name] != want {
			t.Errorf("%s = %v, want %v (got %v)", name, got[name], want, got)
		}
	}
}
