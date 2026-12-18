package cmdtree

import (
	"strings"
	"testing"
)

// BL-1211 H8 fixtures: the ops reader answers history.v1 for the one local recording, inside the ops boundaries (24 hour window, caps, no path).

func TestOpsHistorySaysPartialAndWhy(t *testing.T) {
	fx := opsRecord3h(t)
	e := newOpsEnv(t)
	e.useRecording(fx.dir)

	// The recorder began at 10:00: the hour before it is never_recorded, not healthy and not zero.
	r := e.bbRun("history", "2026-12-01T09:00:00Z", "2026-12-01T13:00:00Z", "--collector", "cpu", "--limit", "5")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	d := bbData(t, r)
	if d["complete"] != false || d["host"] != "HOST1" {
		t.Fatalf("a window with an hour before the recording must say complete false: %v", d)
	}
	h := d["history"].(map[string]any)
	if h["contract"] != "history.v1" {
		t.Errorf("contract %v", h["contract"])
	}
	srv := h["servers"].([]any)[0].(map[string]any)
	if srv["id"] != nil && srv["id"] != "" {
		t.Errorf("the server id must stay hidden: %v", srv["id"])
	}
	var seen []string
	for _, c := range srv["coverage"].([]any) {
		for _, sp := range c.(map[string]any)["spans"].([]any) {
			seen = append(seen, sp.(map[string]any)["status"].(string))
		}
	}
	if len(seen) < 2 || seen[0] != "never_recorded" || seen[1] != "data" {
		t.Errorf("spans %v", seen)
	}
	rows := h["timeline"].([]any)
	if len(rows) != 5 {
		t.Fatalf("%d rows, want the 5 asked for", len(rows))
	}
	next := h["page"].(map[string]any)["nextCursor"].(string)
	if next == "" {
		t.Fatal("a page that stopped at the limit must give the next cursor")
	}
	// The next page: timeline rows only, after the last row of the first page.
	r2 := e.bbRun("history", "2026-12-01T09:00:00Z", "2026-12-01T13:00:00Z", "--collector", "cpu", "--limit", "5", "--cursor", next)
	if r2.code != 0 {
		t.Fatalf("%+v", r2)
	}
	h2 := bbData(t, r2)["history"].(map[string]any)
	rows2 := h2["timeline"].([]any)
	if len(rows2) == 0 || rows2[0].(map[string]any)["t"] == rows[len(rows)-1].(map[string]any)["t"] {
		t.Errorf("the second page must continue after the first: %v", rows2)
	}
}

func TestOpsHistoryWholeWindowIsComplete(t *testing.T) {
	fx := opsRecord3h(t)
	e := newOpsEnv(t)
	e.useRecording(fx.dir)
	d := bbData(t, e.bbRun("history", "2026-12-01T10:00:00Z", "2026-12-01T13:00:00Z", "--collector", "cpu", "--limit", "3"))
	if d["complete"] != true {
		t.Errorf("a window the recording covers is complete: %v", d["complete"])
	}
}

func TestOpsHistoryStaysInsideTheReaderBoundaries(t *testing.T) {
	fx := opsRecord3h(t)
	e := newOpsEnv(t)
	e.useRecording(fx.dir)
	for name, args := range map[string][]string{
		"more than 24 hours": {"history", "--from", "2026-11-30T09:00:00Z", "--to", "2026-12-01T13:00:00Z"},
		"future end":         {"history", "--from", "2026-12-01T10:00:00Z", "--to", "2026-12-01T20:00:00Z"},
		"bad collector":      {"history", "--from", "2026-12-01T10:00:00Z", "--to", "2026-12-01T11:00:00Z", "--collector", "nope"},
		"limit too big":      {"history", "--from", "2026-12-01T10:00:00Z", "--to", "2026-12-01T11:00:00Z", "--limit", "5001"},
		"oversize cursor":    {"history", "--from", "2026-12-01T10:00:00Z", "--to", "2026-12-01T11:00:00Z", "--cursor", strings.Repeat("a", 5000)},
	} {
		r := run(t, nil, append(args, "--json")...)
		if r.code == 0 {
			t.Errorf("%s: accepted: %s", name, r.out)
		}
	}
}
