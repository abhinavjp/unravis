package mcp

import (
	"encoding/json"
	"testing"
	"time"
)

func TestBL1005CoverageWindowArguments(t *testing.T) {
	if w, err := bbParseCoverageWindow("", "", "", ""); w != nil || err != nil {
		t.Fatalf("no window: %v %v", w, err)
	}
	w, err := bbParseCoverageWindow("2026-12-01T04:00:00+04:00", "2026-12-01T01:00:00Z", "", "")
	if err != nil || !w.From.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)) || w.CompareFrom != nil {
		t.Fatalf("%+v %v", w, err)
	}
	for _, bad := range [][4]string{
		{"2026-12-01T00:00:00Z", "", "", ""},
		{"", "", "2026-12-01T00:00:00Z", "2026-12-01T01:00:00Z"},
		{"2026-12-01T00:00:00Z", "2026-12-01T01:00:00Z", "2026-12-01T00:00:00Z", ""},
		{"2026-12-01T00:00:00", "2026-12-01T01:00:00Z", "", ""},
	} {
		if _, err := bbParseCoverageWindow(bad[0], bad[1], bad[2], bad[3]); err == nil {
			t.Errorf("%v was accepted", bad)
		}
	}
}

// Asked by id, the detail still has the saved entry (name, SQL state, how far back), read once without spending a call of the minute.
func TestBL1005CoverageByIDReadsTheSavedEntry(t *testing.T) {
	f := newBBFake(t)
	f.facts = map[string]any{"firstSample": "2026-11-28T00:00:00Z"}
	b := bbCoverageBridge(f)
	out := bbCallMap(t, b, "blackbox_get_coverage", json.RawMessage(`{"id":"`+bbTestID+`"}`))
	item := out["items"].([]any)[0].(map[string]any)
	if item["name"] != "Recorder A" || item["retention"] == nil || item["retainedFrom"] == nil || item["sql"].(map[string]any)["state"] != "ok" {
		t.Fatalf("%v", item)
	}
	if len(b.bb.calls) != 2 {
		t.Errorf("counted calls %d, want the two recording reads only", len(b.bb.calls))
	}
}

// The screen's own budget carries a person through many window changes; an AI tool keeps six.
func TestBL1005ScreenHasItsOwnBudget(t *testing.T) {
	b := newBBFake(t).bridge()
	b.OwnBlackboxLimit()
	for i := range bbScreenCallsPerMin {
		release, err := b.bbAcquire(true)
		if err != nil {
			t.Fatalf("call %d: %v", i, err)
		}
		release()
	}
	if _, err := b.bbAcquire(true); Code(err) != CodeBusy {
		t.Errorf("call over the budget: %v", err)
	}
}
