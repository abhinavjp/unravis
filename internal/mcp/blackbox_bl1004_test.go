package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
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

// bl1004Golden is the series answer the server test pins (internal/server/blackbox_bl1004_test.go, TestBL1004GoldenAnswer): the
// same file is read by the server, MCP and CLI tests, so the three doors are compared with one set of numbers (P-02 Eval 6).
func bl1004Golden(t *testing.T) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "server", "testdata", "bl1004-series.golden.json")) // winok: parsed as JSON
	if err != nil {
		t.Fatal(err)
	}
	var g map[string]any
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	return g
}

// bl1004Serve makes the fake series route answer its usual reply with the golden's markers and sql part over it.
func bl1004Serve(f *bbFake, over map[string]any) {
	f.seriesFn = func(map[string]any) map[string]any {
		s := f.series()
		for k, v := range over {
			s[k] = v
		}
		return s
	}
}

func bl1004JSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// BL-1004 REQ-021, REQ-030: blackbox_get_series passes the server's top statements and deadlock numbers through unchanged (no rank,
// sum or plan mark is recomputed), and blackbox_get_events lists the same deadlock markers as the server's answer.
func TestBL1004MCPSeriesKeepsServerNumbers(t *testing.T) {
	g := bl1004Golden(t)
	gsql := g["sql"].(map[string]any)
	f := newBBFake(t)
	bl1004Serve(f, g)
	out := bbCallMap(t, f.bridge(), "blackbox_get_series", bbSeriesArgs(map[string]any{"groups": []string{"sqlDmv.qhash"}}))
	sql, ok := out["sql"].(map[string]any)
	if !ok {
		t.Fatalf("no sql object in the answer: %v", out)
	}
	if got, want := bl1004JSON(t, sql["topStatements"]), bl1004JSON(t, gsql["topStatements"]); got != want {
		t.Errorf("topStatements changed on the way:\n got %s\nwant %s", got, want)
	}
	for _, k := range []string{"topStatementsState", "deadlocksState", "deadlocksCut", "deadlocksTotal"} {
		if sql[k] != gsql[k] {
			t.Errorf("sql.%s = %v, the server said %v", k, sql[k], gsql[k])
		}
	}
	first := sql["topStatements"].([]any)[0].(map[string]any)
	if first["qHash"] != "0x1A2B3C4D5E6F7081" || first["cpuUs"] != float64(2000) || first["planSeen"] != false {
		t.Errorf("rank 1: %v", first)
	}
	// The deadlock markers of the server's answer, counted by kind for the CLI's DEADLOCKS line (2 exact, 1 counted).
	if sql["deadlockMarkers"] != float64(2) || sql["deadlockSeenMarkers"] != float64(1) {
		t.Errorf("marker counts: deadlock %v, deadlock-seen %v", sql["deadlockMarkers"], sql["deadlockSeenMarkers"])
	}
	if _, ok := sql["droppedRows"]; ok {
		t.Errorf("droppedRows is set on a clean answer: %v", sql["droppedRows"])
	}
	// The SQL part is about the SQL groups: a host-only call leaves it out.
	if host := bbCallMap(t, f.bridge(), "blackbox_get_series", bbSeriesArgs(nil)); host["sql"] != nil {
		t.Errorf("a host-only call carries sql: %v", host["sql"])
	}
	ev := bbCallMap(t, f.bridge(), "blackbox_get_events", bbEventsArgs())
	type tk struct{ T, Kind string }
	var got, want []tk
	for _, m := range ev["markers"].([]any) {
		mm := m.(map[string]any)
		got = append(got, tk{mm["t"].(string), mm["kind"].(string)})
	}
	for _, m := range g["markers"].([]any) {
		mm := m.(map[string]any)
		want = append(want, tk{mm["t"].(string), mm["kind"].(string)})
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("events markers %v, the server's %v", got, want)
	}
}

// BL-1004 REQ-012: blackbox_get_events lists the deadlock and deadlock-seen markers by kind and time, with no detail field, and the
// tool texts name both kinds and what deadlocksCut and deadlocksTotal mean.
func TestBL1004MCPEventsListsDeadlockMarkers(t *testing.T) {
	f := newBBFake(t)
	bl1004Serve(f, map[string]any{"markers": []any{
		map[string]any{"t": "2026-12-01T10:14:03Z", "kind": "deadlock", "detail": "ubk-PLANTEDSECRET"},
		map[string]any{"t": "2026-12-01T10:20:00+01:00", "kind": "deadlock-seen"},
	}})
	out := bbCallMap(t, f.bridge(), "blackbox_get_events", bbEventsArgs())
	ms := out["markers"].([]any)
	if len(ms) != 2 {
		t.Fatalf("markers: %v", ms)
	}
	for i, want := range [][2]string{{"2026-12-01T10:14:03Z", "deadlock"}, {"2026-12-01T09:20:00Z", "deadlock-seen"}} {
		m := ms[i].(map[string]any)
		if m["t"] != want[0] || m["kind"] != want[1] || m["recordId"] == "" {
			t.Errorf("marker %d: %v, want %v", i, m, want)
		}
		if _, ok := m["detail"]; ok {
			t.Errorf("marker %d carries a detail field: %v", i, m)
		}
	}
	if raw := bl1004JSON(t, out); strings.Contains(raw, "PLANTEDSECRET") {
		t.Errorf("the marker detail reached the answer: %s", raw)
	}
	desc := map[string]string{}
	for _, def := range blackboxTools() {
		desc[def["name"].(string)], _ = def["description"].(string)
	}
	events, series := desc["blackbox_get_events"], desc["blackbox_get_series"]
	for _, want := range []string{"deadlock-seen", "kind deadlock"} {
		if !strings.Contains(events, want) {
			t.Errorf("blackbox_get_events description lacks %q", want)
		}
	}
	for _, want := range []string{"topStatements", "topStatementsState", "deadlocksState", "deadlocksCut", "deadlocksTotal", "deadlock-seen", "A new plan was seen", "never the statement text",
		"no deadlock counted in this range; only SQL Server's counter is read on this setting, so exact times are not recorded"} {
		if !strings.Contains(series, want) {
			t.Errorf("blackbox_get_series description lacks %q", want)
		}
	}
	// counter-only is set only when no deadlock was found (internal/server/blackbox_sqldeadlocks.go): no text may read as if one happened.
	if strings.Contains(series, "counter-only (only SQL Server's deadlock counter was read, so the times are those of the readings)") {
		t.Errorf("blackbox_get_series describes counter-only as if deadlocks were counted")
	}
	// Code mode: sql is typed field by field (unravis.d.ts), not an open object.
	for _, tool := range BindingTools() {
		if tool.Name != "blackbox_get_series" {
			continue
		}
		if raw := bl1004JSON(t, tool.Output); !strings.Contains(raw, "topStatementsState") || !strings.Contains(raw, "deadlockSeenMarkers") {
			t.Errorf("the Code mode output schema of blackbox_get_series does not type sql: %.300s", raw)
		}
	}
}

// BL-1004 REQ-002: a bad server never puts free text into the tool answer. A statement or plan hash that is not 0x and 16 hex
// digits drops its row (counted in droppedRows), a state that is not one of the fixed words reads empty, and the caps hold.
func TestBL1004MCPDropsMalformedRows(t *testing.T) {
	row := func(rank int, hash, plan string) map[string]any {
		return map[string]any{"rank": rank, "qHash": hash, "cpuUs": 10, "elapsedUs": 20, "reads": 3, "execs": 1, "planSeen": false,
			"plans": []any{map[string]any{"qPlanHash": plan, "firstSeen": "2026-12-01T10:05:00Z"}}}
	}
	good := "0x00000000DEADBEEF"
	rows := []any{
		row(1, "0x1A2B 3C4D5E6F708", good),           // a hash with a space
		row(2, "SELECT name FROM sys.objects", good), // text where a hash belongs
		row(3, good, "0xAAAA00000000000Z"),           // a bad plan hash
		row(4, good, good),
	}
	for i := 5; i <= 25; i++ {
		rows = append(rows, row(i, good, good))
	}
	rows = append(rows, row(26, good, "")) // an empty plan hash: the server never sends one
	many := make([]any, 0, 11)
	for i := 0; i < 11; i++ {
		many = append(many, map[string]any{"qPlanHash": good, "firstSeen": "2026-12-01T10:05:00Z"})
	}
	rows[3].(map[string]any)["plans"] = many
	rows[3].(map[string]any)["plansMore"] = 2
	f := newBBFake(t)
	bl1004Serve(f, map[string]any{"sql": map[string]any{"topStatements": rows, "topStatementsState": "rows\u202e; DROP", "deadlocksState": "none", "deadlocksCut": 0, "deadlocksTotal": 0}})
	out := bbCallMap(t, f.bridge(), "blackbox_get_series", bbSeriesArgs(map[string]any{"groups": []string{"sqlDmv"}}))
	sql := out["sql"].(map[string]any)
	raw := bl1004JSON(t, sql)
	for _, bad := range []string{"SELECT", "sys.objects", "0x1A2B 3C4D", "00000000000Z", "DROP"} {
		if strings.Contains(raw, bad) {
			t.Errorf("the answer carries %q: %s", bad, raw)
		}
	}
	if sql["droppedRows"] != float64(4) {
		t.Errorf("droppedRows = %v, want 4", sql["droppedRows"])
	}
	ts := sql["topStatements"].([]any)
	if len(ts) != 20 {
		t.Errorf("%d rows, want the cap of 20", len(ts))
	}
	first := ts[0].(map[string]any)
	if first["rank"] != float64(4) || len(first["plans"].([]any)) != 8 || first["plansMore"] != float64(5) {
		t.Errorf("first kept row: rank %v, %d plans, plansMore %v (want 4, 8, 5)", first["rank"], len(first["plans"].([]any)), first["plansMore"])
	}
	if sql["topStatementsState"] != "" || sql["deadlocksState"] != "none" {
		t.Errorf("states: %v, %v", sql["topStatementsState"], sql["deadlocksState"])
	}
}
