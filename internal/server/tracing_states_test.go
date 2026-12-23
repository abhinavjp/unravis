package server

import (
	"testing"
	"time"

	"api-audit-explorer/internal/casestore"
	"api-audit-explorer/internal/evidence"
)

func TestSameFileNameAcceptsBracketAndBareNames(t *testing.T) {
	cases := []struct {
		label, file string
		want        bool
	}{
		{"Redis (server_log.txt)", "server_log.txt", true},
		{"Application", "Application.csv", true},
		{"Application", "System.csv", false},
		{"", "a.log", false},
		{"IIS W3SVC2", "u_ex261125.log", false},
	}
	for _, c := range cases {
		if got := sameFileName(c.label, c.file); got != c.want {
			t.Errorf("sameFileName(%q, %q) = %v, want %v", c.label, c.file, got, c.want)
		}
	}
}

func TestTagKindFitsMatchesTheWebRule(t *testing.T) {
	if !tagKindFits("iis-w3c", "iis-w3c") || tagKindFits("iis-w3c", "iis-httperr") {
		t.Fatal("equal importer names fit, different ones do not")
	}
	if !tagKindFits("app-log", "redis-log") {
		t.Error("an app-log tag must pair with a redis-log import (BL-CF-02)")
	}
	if !tagKindFits("app-log", "serilog-clef") || tagKindFits("app-log", "iis-w3c") {
		t.Fatal("an app-log tag fits any importer that is not a catalog name")
	}
}

func TestFailureForNamesTheFileAndTheReason(t *testing.T) {
	retries := []casestore.RetryItem{{Kind: "import", Label: "Redis (server_log.txt)", Reason: "tz-unlabelled"}, {Kind: "tag", Label: "Other", Reason: "x"}}
	reason, file, ok := failureFor("redis (server_log.txt)", retries, nil)
	if !ok || reason != "tz-unlabelled" || file != "server_log.txt" {
		t.Fatalf("got %q %q %v", reason, file, ok)
	}
	if _, _, ok := failureFor("Other", retries, nil); ok {
		t.Fatal("a tag failure is not an import failure")
	}
	q := []casestore.QuarantineRecord{{FileName: "a.log", Reason: "bad-time", At: time.Unix(1, 0)}}
	reason, file, ok = failureFor("a.log", nil, q)
	if !ok || reason != "bad-time" || file != "a.log" {
		t.Fatalf("quarantine: got %q %q %v", reason, file, ok)
	}
}

func TestDescribeImportsWindowStates(t *testing.T) {
	d := func(h int) *time.Time { v := time.Date(2026, 11, 25, h, 0, 0, 0, time.UTC); return &v }
	axis := newTracingAxis(time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC), time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC))
	rec := func(a, b *time.Time) casestore.ImportRecord {
		return casestore.ImportRecord{Importer: "iis-w3c", Rows: 2, Quality: evidence.SourceQuality{CoverageFirst: a, CoverageLast: b}}
	}
	if got := describeImports(tracingSourceState{}, []casestore.ImportRecord{rec(d(9), d(11))}, axis); got.State != tracingStateInWindow {
		t.Fatalf("overlap = %s", got.State)
	}
	if got := describeImports(tracingSourceState{}, []casestore.ImportRecord{rec(d(1), d(3))}, axis); got.State != tracingStateOutside || got.From == nil {
		t.Fatalf("outside = %+v", got)
	}
	if got := describeImports(tracingSourceState{}, []casestore.ImportRecord{rec(nil, nil)}, axis); got.State != tracingStateImported {
		t.Fatalf("no range = %s", got.State)
	}
}
