package main

import (
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

func TestBL697ConfigSetAutoSnapshot(t *testing.T) {
	for _, c := range []struct {
		words string
		want  string // the audit text; "" is a refusal
	}{
		{"autoSnapshot.crashDump on", "autoSnapshot crash-dump on"},
		{"autoSnapshot.serviceRestart off", "autoSnapshot service-restart off"},
		{"autoSnapshot.lowDisk on", "autoSnapshot low-disk on"},
		{"autoSnapshot.sqlBlocking 15", "autoSnapshot sql-blocking on after 15 minutes"},
		{"autoSnapshot.sqlBlocking on", "autoSnapshot sql-blocking on"},
		{"autoSnapshot.sqlBlocking 0", ""}, {"autoSnapshot.sqlBlocking 121", ""}, {"autoSnapshot.sqlBlocking -5", ""},
		{"autoSnapshot.crashDump 5", ""}, {"autoSnapshot.crashDump", ""}, {"autoSnapshot.other on", ""}, {"autoSnapshot.lowDisk on now", ""},
	} {
		op, err := parseSetArgs(strings.Fields(c.words), "")
		if (err != nil) != (c.want == "") || (err == nil && op.Describe() != c.want) {
			t.Errorf("%s: %q, %v", c.words, op.Describe(), err)
		}
	}
	cfg := blackbox.Default()
	if got := autoSnapshotShowText(cfg); got != "  autoSnapshot off\n" {
		t.Errorf("%q", got)
	}
	cfg.AutoSnapshot = &blackbox.AutoSnapshotSettings{LowDisk: true, SQLBlocking: true}
	if got := autoSnapshotShowText(cfg); got != "  autoSnapshot on for low-disk, sql-blocking (blocked for 5 minutes)\n" {
		t.Errorf("%q", got)
	}
}
