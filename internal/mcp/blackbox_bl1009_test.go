package mcp

import (
	"api-audit-explorer/internal/blackbox"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// bl1009Golden is the minute-resolution series answer the server test pins (internal/server/blackbox_series_minute_test.go,
// TestBL1009GoldenAnswer): the server, MCP and CLI tests read the same file.
func bl1009Golden(t *testing.T) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "server", "testdata", "bl1009-series-minute.golden.json")) // winok: parsed as JSON
	if err != nil {
		t.Fatal(err)
	}
	var g map[string]any
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	return g
}

// TestBL1009SeriesResolution: blackbox_get_series takes an optional resolution. Without it (or with raw) the request and the
// answer are what they always were; with minute the app is asked for the per-minute summary and the answer says what it rests
// on; what a minute answer cannot hold is refused, and an app that does not know the argument is never passed off as one.
func TestBL1009SeriesResolution(t *testing.T) {
	f := newBBFake(t)
	var bodies []map[string]any
	golden := bl1009Golden(t)
	f.seriesFn = func(req map[string]any) map[string]any {
		bodies = append(bodies, req)
		if req["resolution"] == "minute" {
			return bl1009Golden(t)
		}
		return f.series()
	}
	b := f.bridge()

	plain := bbCallMap(t, b, "blackbox_get_series", bbSeriesArgs(nil))
	raw := bbCallMap(t, f.bridge(), "blackbox_get_series", bbSeriesArgs(map[string]any{"resolution": "raw"}))
	if !reflect.DeepEqual(plain, raw) {
		t.Fatal("resolution raw does not answer what no resolution answers")
	}
	for _, k := range []string{"resolution", "summary"} {
		if _, has := plain[k]; has {
			t.Fatalf("the default answer carries %q", k)
		}
	}
	for _, body := range bodies {
		if _, has := body["resolution"]; has {
			t.Fatalf("the default request sends resolution: %v", body)
		}
	}

	bodies = nil
	out := bbCallMap(t, f.bridge(), "blackbox_get_series", bbSeriesArgs(map[string]any{"resolution": "minute", "points": 30}))
	if len(bodies) != 1 || bodies[0]["resolution"] != "minute" || bodies[0]["points"] != float64(30) {
		t.Fatalf("request = %v", bodies)
	}
	if _, has := bodies[0]["sqlGroups"]; has {
		t.Fatalf("a minute request sends sqlGroups: %v", bodies[0])
	}
	sum, _ := out["summary"].(map[string]any)
	if out["resolution"] != "minute" || sum == nil || sum["source"] != "mixed" || sum["summaryHours"] != float64(1) || out["bucketSeconds"] != float64(60) {
		t.Fatalf("answer: resolution %v, summary %v", out["resolution"], sum)
	}
	hours := sum["rawHours"].([]any)
	if len(hours) != 1 || hours[0].(map[string]any)["reason"] != "not-finished" || hours[0].(map[string]any)["hour"] != "2026-10-20T11:00:00Z" {
		t.Fatalf("rawHours = %v", hours)
	}
	if note, _ := out["note"].(string); !strings.HasPrefix(note, "Per-minute summary.") || !strings.Contains(note, "rawHours") || !strings.Contains(note, "notIncluded") {
		t.Fatalf("note = %q", note)
	}
	// The numbers are the server's: every host line of the golden, point for point.
	want := map[string]any{}
	for _, l := range golden["lines"].([]any) {
		want[l.(map[string]any)["key"].(string)] = l.(map[string]any)["points"]
	}
	lines := out["lines"].([]any)
	if len(lines) != len(want) {
		t.Fatalf("%d lines, the golden has %d", len(lines), len(want))
	}
	for _, l := range lines {
		m := l.(map[string]any)
		if !reflect.DeepEqual(m["points"], want[m["key"].(string)]) {
			t.Fatalf("line %v differs from the server's numbers", m["key"])
		}
	}

	// Refused, never silently left out or silently raw.
	for _, tc := range []struct {
		args map[string]any
		say  string
	}{
		{map[string]any{"resolution": "minute", "groups": []string{"sqlDmv.health"}}, "sqlDmv.health"},
		{map[string]any{"resolution": "15", "groups": []string{"sqlDmv"}}, "sqlDmv"},
		{map[string]any{"resolution": "hour"}, blackbox.ResolutionRefusal},
		{map[string]any{"resolution": "0"}, blackbox.ResolutionRefusal},
		{map[string]any{"resolution": "61"}, blackbox.ResolutionRefusal},
		{map[string]any{"resolution": "5m"}, blackbox.ResolutionRefusal},
		{map[string]any{"resolution": "1.5"}, blackbox.ResolutionRefusal},
	} {
		_, err := f.bridge().call(context.Background(), "blackbox_get_series", bbSeriesArgs(tc.args))
		if err == nil || !strings.Contains(err.Error(), tc.say) {
			t.Fatalf("%v: %v", tc.args, err)
		}
	}
	f.seriesFn = func(map[string]any) map[string]any { return f.series() } // an older app: it ignores the argument
	if _, err := f.bridge().call(context.Background(), "blackbox_get_series", bbSeriesArgs(map[string]any{"resolution": "minute"})); err == nil || !strings.Contains(err.Error(), "does not answer from the per-minute summaries") {
		t.Fatalf("an app that ignores resolution: %v", err)
	}
}

// TestBL1009SeriesMCPResolution (owner decision D-2 C): raw stays the default; auto reads the per-minute summaries on a
// window over 2 hours and every reading on a shorter one or when a group asked for is not in the summaries, and says which;
// a whole number of minutes is passed on as asked; the processes group is answered by summary.busiestProcesses (D-6).
func TestBL1009SeriesMCPResolution(t *testing.T) {
	f := newBBFake(t)
	var bodies []map[string]any
	f.seriesFn = func(req map[string]any) map[string]any {
		bodies = append(bodies, req)
		if r, _ := req["resolution"].(string); r != "" && r != "raw" {
			g := bl1009Golden(t)
			sum := g["summary"].(map[string]any)
			sum["busiestProcesses"] = []any{
				map[string]any{"name": "w3wp.exe", "peakCpuPct": 90.5, "peakWorkingSet": 5 << 30, "readings": 480, "peakCpuHour": "2026-12-01T10:00:00Z"},
				map[string]any{"name": "evil\u0007name.exe", "peakCpuPct": 1.5, "readings": 2},
			}
			if r == "5" {
				g["bucketSeconds"], g["resolutionMinutes"] = 300, 5
			}
			return g
		}
		return f.series()
	}
	call := func(extra map[string]any) (map[string]any, map[string]any) {
		t.Helper()
		bodies = nil
		out := bbCallMap(t, f.bridge(), "blackbox_get_series", bbSeriesArgs(extra))
		if len(bodies) == 0 {
			t.Fatalf("%v: the app was not asked", extra)
		}
		return out, bodies[0]
	}
	long := map[string]any{"start": "2026-12-01T00:00:00Z", "end": "2026-12-03T00:00:00Z"}
	with := func(base map[string]any, k string, v any) map[string]any {
		m := map[string]any{k: v}
		for bk, bv := range base {
			m[bk] = bv
		}
		return m
	}
	// No resolution on a long window: still every reading, the request carries no resolution.
	if out, body := call(long); body["resolution"] != nil || out["resolution"] != nil {
		t.Fatalf("the default on a long window is not raw: request %v, answer resolution %v", body["resolution"], out["resolution"])
	}
	// auto on a long window: the summaries.
	out, body := call(with(long, "resolution", "auto"))
	if body["resolution"] != "minute" || out["resolution"] != "minute" || out["resolutionMinutes"] != float64(1) {
		t.Fatalf("auto on 2 days: request %v, answer %v / %v", body["resolution"], out["resolution"], out["resolutionMinutes"])
	}
	// auto on a short window: every reading, and the answer says so.
	out, body = call(map[string]any{"resolution": "auto"})
	if body["resolution"] != nil || out["resolution"] != "raw" || !strings.Contains(out["note"].(string), "resolution auto read every reading") {
		t.Fatalf("auto on 1 hour: request %v, answer %v, note %v", body["resolution"], out["resolution"], out["note"])
	}
	// auto with a group the summaries do not hold: every reading, said, never refused.
	out, body = call(with(with(long, "resolution", "auto"), "groups", []string{"sqlDmv.health"}))
	if body["resolution"] != nil || out["resolution"] != "raw" || !strings.Contains(out["note"].(string), "do not hold the group sqlDmv.health") {
		t.Fatalf("auto with sqlDmv.health: request %v, answer %v", body["resolution"], out["resolution"])
	}
	// A number of minutes goes on as asked and the answer names the step used.
	out, body = call(map[string]any{"resolution": "5"})
	if body["resolution"] != "5" || out["resolution"] != "minute" || out["resolutionMinutes"] != float64(5) {
		t.Fatalf("5 minutes: request %v, answer %v / %v", body["resolution"], out["resolution"], out["resolutionMinutes"])
	}
	if _, body = call(map[string]any{"resolution": "1"}); body["resolution"] != "minute" {
		t.Fatalf("1 is not minute: %v", body["resolution"])
	}
	// The processes group at minute resolution: the busiest list, names cleaned, numbers as sent.
	out, _ = call(map[string]any{"resolution": "minute", "groups": []string{"host", "processes"}})
	busy, _ := out["summary"].(map[string]any)["busiestProcesses"].([]any)
	if len(busy) != 2 {
		t.Fatalf("busiestProcesses = %v", out["summary"])
	}
	first, second := busy[0].(map[string]any), busy[1].(map[string]any)
	if first["name"] != "w3wp.exe" || first["peakCpuPct"] != 90.5 || first["peakWorkingSet"] != float64(5<<30) || first["peakCpuHour"] != "2026-12-01T10:00:00Z" {
		t.Fatalf("first = %v", first)
	}
	if strings.ContainsRune(second["name"].(string), 7) {
		t.Fatalf("a control character of a process name reached the answer: %q", second["name"])
	}
	// The tool text says what is accepted, advises auto on long windows and says there is no still-running answer.
	for _, tool := range blackboxTools() {
		if tool["name"] != "blackbox_get_series" {
			continue
		}
		enc, _ := json.Marshal(tool)
		text := string(enc)
		for _, want := range []string{"raw, auto", "1 to 60", "longer than 2 hours", "use auto on long windows", "widened to whole minutes", "busiestProcesses", "no still-running answer", blackbox.ResolutionRefusal} {
			if !strings.Contains(text, want) {
				t.Errorf("the tool text of blackbox_get_series does not say %q", want)
			}
		}
	}
}

// These tests belong to backlog item BL-1009 (per-minute summaries); docs/BACKLOG.md names this file under it.
