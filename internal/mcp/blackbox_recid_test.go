package mcp

import (
	"testing"
	"time"
)

// The ops reader cites records with the same ids as the MCP tools (RC wish list: one citable id per record).
func TestBlackboxRecordIDIsTheSameAsBbRecID(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 30, 15, 0, time.FixedZone("x", 3600)) // an offset: the id is in UTC
	for _, c := range []struct {
		id, kind string
		t        time.Time
		disc     string
	}{
		{"HOST1", "gap", at, ""},
		{"HOST1", "sample", at, "r1/7"},
		{"srv-b", "event", time.Time{}, "1/7/2"},
		{"", "coverage", at, ""},
		{"HOST1", "dump", at, "crash.dmp"},
	} {
		if got, want := BlackboxRecordID(c.id, c.kind, c.t, c.disc), bbRecID(c.id, c.kind, c.t, c.disc); got != want {
			t.Errorf("BlackboxRecordID(%q,%q,%v,%q) = %q, want %q", c.id, c.kind, c.t, c.disc, got, want)
		}
	}
	if got := BlackboxRecordID("HOST1", "gap", at, ""); got != "HOST1:gap:2026-12-01T09:30:15Z" {
		t.Errorf("format changed: %q", got)
	}
}

func TestBlackboxTypeAndStaleRulesAreTheMCPOnes(t *testing.T) {
	for _, g := range []string{"cpu", "memory", "proc10", "procIO", "events", "dumps", "sqlHost", "sqlDmv", "http", ""} {
		if BlackboxTypeOfGroup(g) != bbTypeOfGroup(g) {
			t.Errorf("group %q", g)
		}
	}
	if BlackboxStaleAfter != 5*time.Minute || BlackboxTypeHost != "host_metrics" || BlackboxTypeProcesses != "processes" || BlackboxTypeEvents != "events" || BlackboxTypeSQL != "sql" {
		t.Error("a coverage word or the stale limit changed")
	}
}
