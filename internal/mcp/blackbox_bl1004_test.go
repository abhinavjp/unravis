package mcp

import (
	"testing"
	"time"
)

// BL-1004 REQ-010: the server keeps at most 50 deadlock markers so the recorder's own notes have room under this tool's cap of 100.
// The tool keeps the deadlock kinds first, so 120 recorder notes cannot push out the one deadlock the CLI and the web show, and it
// says that it cut the list.
func TestBL1004EventsKeepDeadlockMarkersUnderTheCap(t *testing.T) {
	f := newBBFake(t)
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	dl := t0.Add(59 * time.Minute).Format(time.RFC3339)
	seen := t0.Add(58 * time.Minute).Format(time.RFC3339)
	f.seriesFn = func(map[string]any) map[string]any {
		s := f.series()
		markers := make([]any, 0, 122)
		for i := 0; i < 120; i++ {
			markers = append(markers, map[string]any{"t": t0.Add(time.Duration(i) * 25 * time.Second).Format(time.RFC3339), "kind": "throttled", "detail": "own-cpu:clr"})
		}
		markers = append(markers, map[string]any{"t": seen, "kind": "deadlock-seen"}, map[string]any{"t": dl, "kind": "deadlock"})
		s["markers"] = markers
		return s
	}
	out := bbCallMap(t, f.bridge(), "blackbox_get_events", bbEventsArgs())
	got := out["markers"].([]any)
	if len(got) != bbMaxMarkers {
		t.Fatalf("%d markers, want the cap %d", len(got), bbMaxMarkers)
	}
	kinds := map[string]int{}
	var last string
	for _, raw := range got {
		m := raw.(map[string]any)
		kinds[m["kind"].(string)]++
		if ts := m["t"].(string); ts < last {
			t.Fatalf("markers out of time order: %s after %s", ts, last)
		} else {
			last = ts
		}
	}
	if kinds["deadlock"] != 1 || kinds["deadlock-seen"] != 1 || kinds["throttled"] != bbMaxMarkers-2 {
		t.Fatalf("kinds kept = %v, want the deadlock and the deadlock-seen marker kept and the recorder notes cut", kinds)
	}
	if out["markersTruncated"] != true {
		t.Fatalf("markersTruncated = %v, want true when markers were left out", out["markersTruncated"])
	}

	// Under the cap nothing is cut and the answer says so.
	f.seriesFn = func(map[string]any) map[string]any {
		s := f.series()
		s["markers"] = []any{map[string]any{"t": dl, "kind": "deadlock"}}
		return s
	}
	if out := bbCallMap(t, f.bridge(), "blackbox_get_events", bbEventsArgs()); out["markersTruncated"] != false || len(out["markers"].([]any)) != 1 {
		t.Fatalf("under the cap: markersTruncated %v, %d markers", out["markersTruncated"], len(out["markers"].([]any)))
	}
}
