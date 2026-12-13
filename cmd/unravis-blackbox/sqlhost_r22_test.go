package main

import (
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

// Review R-22: a saved sql.hostCounters list reads only the names it holds, and the picker shows only the first thirteen, so
// config show names the added counters the list leaves out; with no list nothing extra is shown (all are read).
func TestR22_ConfigShowNamesTheAddedCountersAListLeavesOut(t *testing.T) {
	if got := sqlShowText(blackbox.Default()); strings.Contains(got, "not read") {
		t.Errorf("no list: %q", got)
	}
	cfg := blackbox.Default()
	cfg.SQL = &blackbox.SQLSettings{HostCounters: []string{"batchRequestsPerSec", "lazyWritesPerSec"}}
	got := sqlShowText(cfg)
	if !strings.Contains(got, "sql.hostCounters not read (add a name to the list to read it): ") || !strings.Contains(got, "loginsPerSec") {
		t.Errorf("list: %q", got)
	}
	_, notRead, _ := strings.Cut(got, "not read")
	notRead, _, _ = strings.Cut(notRead, "\n")
	if strings.Contains(notRead, "lazyWritesPerSec") {
		t.Errorf("a named counter is listed as not read: %q", got)
	}
}
