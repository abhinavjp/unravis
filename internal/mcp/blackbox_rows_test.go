package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// GAP-06: blackbox_get_events asks the dashboard for the row lists and serves them through the allow-list: words and numbers only, cleaned,
// capped, each with a recordId; a planted namespace, argument or address in the dashboard answer never gets through.
func TestBlackboxEventsServesRowsThroughTheAllowList(t *testing.T) {
	f := newBBFake(t)
	var many []any
	for i := 0; i < bbMaxRows+9; i++ {
		many = append(many, map[string]any{"t": "2026-12-01T10:05:00Z", "command": "get", "durationMs": float64(100 + i), "arg": "PLANTED-ARG", "ns": "PLANTED-NS"})
	}
	f.seriesFn = func(req map[string]any) map[string]any {
		out := f.series()
		if req["rows"] != true {
			t.Errorf("events did not ask for rows: %v", req)
		}
		out["rows"] = map[string]any{
			"slowCommands":  many,
			"latencySpikes": []any{map[string]any{"event": "command\x1b[31m", "t": "2026-12-01T10:06:00Z", "lastMs": 5, "maxMs": 9, "client": "PLANTED-ADDR"}},
			"mongoOperations": []any{map[string]any{"op": "query", "plan": "COLLSCAN", "secs": 12, "waiting": true, "yields": 3, "firstSeen": "2026-12-01T10:01:00Z",
				"lastSeen": "2026-12-01T10:02:00Z", "samples": 2, "ns": "PLANTED-NS", "opid": 77}},
			"counts":    map[string]any{"slowCommands": 59, "latencySpikes": 1, "mongoOperations": 1},
			"truncated": true,
		}
		return out
	}
	got, err := f.bridge().call(context.Background(), "blackbox_get_events", bbEventsArgs())
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(got)
	for _, bad := range []string{"PLANTED-ARG", "PLANTED-NS", "PLANTED-ADDR", "\x1b", `"opid"`} {
		if strings.Contains(string(raw), bad) {
			t.Errorf("answer holds %q: %s", bad, raw)
		}
	}
	var out struct {
		Slow   []BlackboxSlowCommand    `json:"slowCommands"`
		Lat    []BlackboxLatencySpike   `json:"latencySpikes"`
		Mongo  []BlackboxMongoOperation `json:"mongoOperations"`
		Counts BlackboxRowCounts        `json:"rowCounts"`
		Cut    bool                     `json:"rowsTruncated"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Slow) != bbMaxRows || !out.Cut || out.Counts.SlowCommands != 59 {
		t.Errorf("cap: %d rows, counts %+v, cut %v", len(out.Slow), out.Counts, out.Cut)
	}
	if len(out.Lat) != 1 || !strings.HasPrefix(out.Lat[0].Event, "command") || out.Lat[0].MaxMs != 9 || !strings.Contains(out.Lat[0].RecordID, ":latency:") {
		t.Errorf("latency: %+v", out.Lat)
	}
	if len(out.Mongo) != 1 || out.Mongo[0].Secs != 12 || !out.Mongo[0].Waiting || out.Mongo[0].Plan != "COLLSCAN" || out.Mongo[0].RecordID == "" {
		t.Errorf("mongo: %+v", out.Mongo)
	}
}

// A dashboard that sends no rows block (an older app) gives empty lists, never null.
func TestBlackboxEventsWithoutRowsGivesEmptyLists(t *testing.T) {
	f := newBBFake(t)
	got, err := f.bridge().call(context.Background(), "blackbox_get_events", bbEventsArgs())
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(got)
	for _, want := range []string{`"slowCommands":[]`, `"latencySpikes":[]`, `"mongoOperations":[]`, `"errorLog":[]`, `"rowsTruncated":false`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("missing %s in %s", want, raw)
		}
	}
}

// BL-1059: the ERRORLOG rows pass through the allow-list: fixed kind words, numbers, cleaned instance, a recordId, capped; planted text is dropped.
func TestBlackboxEventsServesErrorLogRows(t *testing.T) {
	f := newBBFake(t)
	f.seriesFn = func(req map[string]any) map[string]any {
		out := f.series()
		out["rows"] = map[string]any{
			"errorLog": []any{
				map[string]any{"t": "2026-12-01T10:05:00Z", "instance": "MSSQLSERVER\x1b[31m", "kind": "error", "number": 823, "severity": 24, "state": 2, "count": 2, "message": "PLANTED-TEXT login 'sa'"},
				map[string]any{"t": "2026-12-01T10:06:00Z", "instance": "MSSQLSERVER", "kind": "PLANTED-KIND", "count": 1, "repeatedHour": true},
			},
			"counts": map[string]any{"errorLog": 2},
		}
		return out
	}
	got, err := f.bridge().call(context.Background(), "blackbox_get_events", bbEventsArgs())
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(got)
	for _, bad := range []string{"PLANTED", "\x1b", "login"} {
		if strings.Contains(string(raw), bad) {
			t.Errorf("answer holds %q: %s", bad, raw)
		}
	}
	var out struct {
		Log    []BlackboxErrorLogRow `json:"errorLog"`
		Counts BlackboxRowCounts     `json:"rowCounts"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Log) != 2 || out.Counts.ErrorLog != 2 {
		t.Fatalf("rows: %+v counts %+v", out.Log, out.Counts)
	}
	a, b := out.Log[0], out.Log[1]
	if a.Kind != "error" || a.Number != 823 || a.Severity != 24 || a.State != 2 || a.Count != 2 || a.Instance == "" || !strings.Contains(a.RecordID, ":errorlog:") {
		t.Errorf("first row: %+v", a)
	}
	if b.Kind != "other" || !b.RepeatedHour {
		t.Errorf("second row: %+v", b)
	}
}
