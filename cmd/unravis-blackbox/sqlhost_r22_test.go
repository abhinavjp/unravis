package main

import (
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

// R-22: config show tells an owner with a saved counter list that the added counters are read too, and how to leave one out.
func TestR22_ConfigShowNamesTheAddedCounters(t *testing.T) {
	cfg := blackbox.Default()
	cfg.SQL = &blackbox.SQLSettings{HostCounters: []string{"userConnections"}}
	got := sqlShowText(cfg)
	if !strings.Contains(got, "sql.hostCounters userConnections") || !strings.Contains(got, "11 added counters are read too") || !strings.Contains(got, "noLazyWritesPerSec") {
		t.Fatalf("config show:\n%s", got)
	}
}
