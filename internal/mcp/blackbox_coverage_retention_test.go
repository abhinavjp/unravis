package mcp

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// The retention object of a coverage item: the keep window, what the recorder holds, and why the history is not longer. bbClock is
// 2026-12-01T12:00:00Z, so with 7 keep days targetFrom is 2026-11-24T12:00:00Z.

func bbRetTime(s string) *time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return &t
}

func TestBBCovRetentionLimitedBy(t *testing.T) {
	const gb = 1e9
	for _, tc := range []struct {
		name  string
		facts BlackboxFacts
		want  string
	}{
		{"age: the oldest record is at the target", BlackboxFacts{KeepDays: 7, MaxGB: 5, Bytes: 1 * gb, FirstSample: bbRetTime("2026-11-24T12:00:00Z")}, "age"},
		{"age: within a day after the target", BlackboxFacts{KeepDays: 7, MaxGB: 5, Bytes: 1 * gb, FirstSample: bbRetTime("2026-11-25T12:00:00Z")}, "age"},
		{"age: older than the target", BlackboxFacts{KeepDays: 7, MaxGB: 5, Bytes: 1 * gb, FirstSample: bbRetTime("2026-11-20T00:00:00Z")}, "age"},
		{"size: 95 percent of the cap, history cut short", BlackboxFacts{KeepDays: 7, MaxGB: 5, Bytes: int64(0.95 * 5 * gb), FirstSample: bbRetTime("2026-11-28T00:00:00Z")}, "size"},
		{"size: 91 percent", BlackboxFacts{KeepDays: 7, MaxGB: 5, Bytes: int64(0.91 * 5 * gb), FirstSample: bbRetTime("2026-11-28T00:00:00Z")}, "size"},
		{"recording-started: far from the cap", BlackboxFacts{KeepDays: 7, MaxGB: 5, Bytes: int64(0.1 * 5 * gb), FirstSample: bbRetTime("2026-11-30T00:00:00Z")}, "recording-started"},
		{"recording-started: no cap reported", BlackboxFacts{KeepDays: 7, FirstSample: bbRetTime("2026-11-30T00:00:00Z")}, "recording-started"},
		{"unknown: older recorder without keepDays", BlackboxFacts{FirstSample: bbRetTime("2026-11-30T00:00:00Z")}, "unknown"},
		{"unknown: no first sample", BlackboxFacts{KeepDays: 7, MaxGB: 5, Bytes: 1 * gb}, "unknown"},
		{"unknown: a first sample in the future", BlackboxFacts{KeepDays: 7, FirstSample: bbRetTime("2026-12-02T00:00:00Z")}, "unknown"},
	} {
		f := tc.facts
		got := bbCoverageRetention(bbClock, &f)
		if got == nil || got.LimitedBy != tc.want {
			t.Errorf("%s: %+v", tc.name, got)
		}
	}
	if bbCoverageRetention(bbClock, nil) != nil {
		t.Error("no facts must give no retention object")
	}
}

func TestBBCovRetentionFieldsAndUTC(t *testing.T) {
	local := time.FixedZone("x", -5*3600)
	first := time.Date(2026, 11, 20, 0, 0, 0, 0, local)
	got := bbCoverageRetention(bbClock.In(local), &BlackboxFacts{KeepDays: 7, MaxGB: 2.5, Bytes: 4096, FirstSample: &first})
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"keepDays":7,"maxGB":2.5,"bytes":4096,"earliest":"2026-11-20T05:00:00Z","targetFrom":"2026-11-24T12:00:00Z","limitedBy":"age"}`
	if string(raw) != want {
		t.Errorf("got  %s\nwant %s", raw, want)
	}
}

func TestBBCovRetentionOlderRecorderPrintsNoZeros(t *testing.T) {
	raw, err := json.Marshal(bbCoverageRetention(bbClock, &BlackboxFacts{Name: "old", IntervalSeconds: 10}))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `{"limitedBy":"unknown"}` {
		t.Errorf("an older recorder: %s", raw)
	}
	raw, _ = json.Marshal(bbCoverageRetention(bbClock, &BlackboxFacts{FirstSample: bbRetTime("2026-11-30T00:00:00Z")}))
	for _, bad := range []string{"keepDays", "maxGB", "bytes", "targetFrom"} {
		if strings.Contains(string(raw), bad) {
			t.Errorf("a field the recorder did not report is printed (%s): %s", bad, raw)
		}
	}
}

func TestBBCovRetentionThroughTheBridge(t *testing.T) {
	f := newBBFake(t)
	f.facts = map[string]any{"firstSample": "2026-11-27T00:00:00Z", "lastSample": "2026-12-01T11:58:00Z", "keepDays": 7, "maxGB": 5.0, "bytes": 4750000000}
	old := bbOther("OLD")
	old["id"] = "bb-bbbbbbbbbbbbbbbbbbbbbbbb"
	old["facts"] = map[string]any{"name": "old", "intervalSeconds": 10, "state": "running", "files": 1, "samples": 1, "gaps": 0, "firstSample": "2026-11-30T00:00:00Z", "lastSample": "2026-12-01T11:00:00Z"}
	f.extra = []map[string]any{old}
	out := bbCallMap(t, bbCoverageBridge(f), "blackbox_get_coverage", json.RawMessage(`{}`))
	items := out["items"].([]any)
	a := items[0].(map[string]any)["retention"].(map[string]any)
	if a["keepDays"].(float64) != 7 || a["maxGB"].(float64) != 5 || a["bytes"].(float64) != 4750000000 || a["earliest"] != "2026-11-27T00:00:00Z" || a["targetFrom"] != "2026-11-24T12:00:00Z" || a["limitedBy"] != "size" {
		t.Errorf("size limited: %v", a)
	}
	if items[0].(map[string]any)["retainedFrom"] != a["earliest"] {
		t.Errorf("earliest is not retainedFrom: %v", items[0])
	}
	o := items[1].(map[string]any)["retention"].(map[string]any)
	if o["limitedBy"] != "unknown" || len(o) != 2 || o["earliest"] != "2026-11-30T00:00:00Z" {
		t.Errorf("older recorder: %v", o)
	}
	if note := out["note"].(string); !strings.Contains(note, "limitedBy") || !strings.Contains(note, "retention") {
		t.Errorf("the note does not explain retention: %q", note)
	}
	raw, _ := json.Marshal(out)
	bbCovNoLeak(t, "retention", string(raw))
}
