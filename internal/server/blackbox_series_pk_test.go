package server

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// PK-COUNTERS read-back: the NDJSON line the blackbox writer produced from fake PDH values
// (internal/blackbox/counters_pk_test.go TestPKReadBackWriterToFileLine pins it to this file) reaches the series answer that
// the charts, the MCP tools and the CLI read, with the right group and unit and a plain label where the key is fixed.
func TestPKCountersReachTheSeries(t *testing.T) {
	raw, err := os.ReadFile("../blackbox/testdata/pk_counters_sample.ndjson")
	if err != nil {
		t.Fatal(err)
	}
	var s blackbox.Sample
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	win := bbWindow{Start: s.T.Add(-time.Minute), End: s.T.Add(time.Minute)}
	ans := buildBBSeries(blackbox.Manifest{IntervalSeconds: 15}, []blackbox.Sample{s}, blackbox.ReadReport{}, blackbox.StateInfo{}, win, 2)
	for _, tc := range []struct{ key, group, unit string }{
		{"memCommitLimit", "host", "bytes"},
		{"memCommitPct", "host", "pct"},
		{"sysHandles", "host", "count"},
		{"sysProcesses", "host", "count"},
		{"sysThreads", "host", "count"},
		{"diskCpu.cpu.maxCorePct", "diskCpu", "pct"},
		{"diskCpu.cpu.maxCoreDpcPct", "diskCpu", "pct"},
		{"diskCpu.cpu.maxCoreInterruptPct", "diskCpu", "pct"},
		{"memPressure.pageFileUsagePeakPct", "memPressure", "pct"},
		{"memPressure.timeSync.offsetUs", "memPressure", "us"},
		{"memPressure.timeSync.freqAdjustPpb", "memPressure", "count"},
		{"memPressure.timeSync.roundtripUs", "memPressure", "us"},
		{"http.Pool 0 (Live).poolState", "http", "count"},
		{"http.Pool 0 (Live).workerProcesses", "http", "count"},
		{"http.Pool 0 (Live).workerFailures", "http", "count"},
		{"http.Pool 0 (Live).workerStartupFailures", "http", "count"},
		{"http.Pool 0 (Live).poolRecycles", "http", "count"},
		{"http.Pool 0 (Live).workerPingFailures", "http", "count"},
		{"sqlHost.PAYROLL.attentionsPerSec", "sqlHost", "perSec"},
		{"sqlHost.PAYROLL.loginsPerSec", "sqlHost", "perSec"},
		{"sqlHost.PAYROLL.logoutsPerSec", "sqlHost", "perSec"},
		{"sqlHost.PAYROLL.planCachePages", "sqlHost", "count"},
		{"sqlHost.PAYROLL.logUsedBytes", "sqlHost", "bytes"},
		{"sqlHost.PAYROLL.logSizeBytes", "sqlHost", "bytes"},
		{"sqlHost.PAYROLL.versionStoreBytes", "sqlHost", "bytes"},
		{"sqlHost.PAYROLL.tempdbFreeBytes", "sqlHost", "bytes"},
		{"sqlHost.PAYROLL.targetServerMemoryBytes", "sqlHost", "bytes"},
		{"sqlHost.PAYROLL.totalServerMemoryBytes", "sqlHost", "bytes"},
		{"sqlHost.PAYROLL.lazyWritesPerSec", "sqlHost", "perSec"},
	} {
		l := lineOf(ans, tc.key)
		if l == nil {
			t.Errorf("no series line %s", tc.key)
			continue
		}
		if l.Group != tc.group || l.Unit != tc.unit || len(l.Points) == 0 {
			t.Errorf("%s: group %q unit %q points %d, want %q %q", tc.key, l.Group, l.Unit, len(l.Points), tc.group, tc.unit)
		}
		// Every PK-COUNTERS line has a plain label (the web charts' own key-table names for them wait, BL-1150 later:).
		if l.Label == tc.key || l.Label == "" {
			t.Errorf("%s has no plain label: %q", tc.key, l.Label)
		}
	}
	// The pool rows are keyed by the pool's name: the APP_POOL_WAS _Total instance is never a line.
	for _, l := range ans.Lines {
		if l.Group == "http" && (strings.Contains(l.Key, "_Total") || strings.Contains(l.Key, "pools")) {
			t.Errorf("unexpected http line %s", l.Key)
		}
	}
}

func TestSeriesUnitOfACounterInMegabytesIsNotBytes(t *testing.T) {
	for key, want := range map[string]string{
		`extraCounters.values.\Memory\Available MBytes`: "count",
		`extraCounters.values.\Memory\Available KBytes`: "count",
		`extraCounters.values.\Memory\Available Bytes`:  "bytes",
		"sqlHost.PAYROLL.logUsedBytes":                  "bytes",
	} {
		if got := bbSeriesUnit(key); got != want {
			t.Errorf("unit of %s = %q, want %q", key, got, want)
		}
	}
}
