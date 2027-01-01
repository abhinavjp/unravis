package mcp

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestAddLocalTimesKeepsUTCAndSplitsTheRepeatedHour(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Fatal(err)
	}
	// 2026-10-25: 02:30 happens twice in Paris.
	row := map[string]any{"startedAt": "2026-10-25T00:30:00Z", "completedAt": "2026-10-25T01:30:00.5Z", "note": "2026-10-25", "key": "x", "apiTimeMs": 3}
	addLocalTimes(map[string]any{"rows": []any{row}}, loc)
	want := map[string]any{"startedAt": "2026-10-25T00:30:00Z", "startedAtLocal": "2026-10-25T02:30:00+02:00",
		"completedAt": "2026-10-25T01:30:00.5Z", "completedAtLocal": "2026-10-25T02:30:00.5+01:00", "note": "2026-10-25", "key": "x", "apiTimeMs": 3}
	if len(row) != len(want) {
		t.Fatalf("row = %v", row)
	}
	for k, v := range want {
		if row[k] != v {
			t.Errorf("%s = %v, want %v", k, row[k], v)
		}
	}
}

// Over the real dashboard routes: with a zone the answer is the same answer plus local fields; a bad zone reads nothing.
func TestZoneOnDrillDowns(t *testing.T) {
	b := bridgeFor(t, demoDashboard(t))
	call := func(name string, args map[string]any) (map[string]any, error) {
		raw, _ := json.Marshal(args)
		res, err := b.Call(context.Background(), name, raw)
		if err != nil {
			return nil, err
		}
		data, _ := json.Marshal(res)
		var m map[string]any
		return m, json.Unmarshal(data, &m)
	}
	var strip func(v any) any
	strip = func(v any) any {
		switch t := v.(type) {
		case []any:
			for i := range t {
				t[i] = strip(t[i])
			}
		case map[string]any:
			delete(t, "zone")
			delete(t, "nextCursor") // carries a per-read fingerprint
			for k, e := range t {
				if strings.HasSuffix(k, "Local") {
					delete(t, k)
				} else {
					t[k] = strip(e)
				}
			}
		}
		return v
	}
	args := map[string]any{"sourceIds": []string{"demo-east"}, "start": demoNow.Add(-15 * time.Minute), "end": demoNow, "limit": 5}
	plain, err := call("audit_get_activity", args)
	if err != nil {
		t.Fatal(err)
	}
	args["zone"] = "Europe/Paris"
	zoned, err := call("audit_get_activity", args)
	if err != nil {
		t.Fatal(err)
	}
	if zoned["zone"] != "Europe/Paris" || zoned["startLocal"] == nil {
		t.Fatalf("no local times: %v", zoned)
	}
	if !reflect.DeepEqual(strip(plain), strip(zoned)) {
		t.Errorf("the zone changed more than the local fields:\n%v\n%v", plain, zoned)
	}
	for _, bad := range []any{"Mars/Base", "", "Local", 3} {
		args["zone"] = bad
		if _, err := call("audit_get_activity", args); err == nil || !strings.Contains(err.Error(), "zone must be") {
			t.Errorf("zone %v: %v", bad, err)
		}
	}
}

// All five tools, as a client gets them: the zoned answer fits the advertised output schema, its rows carry local times, the echoed
// query does not, and a cursor works with and without the zone.
func TestZoneEnvelopeOnAllFive(t *testing.T) {
	b := bridgeFor(t, demoDashboard(t))
	w := dial(t, sdkImpl, b)
	w.handshake()
	schemas := map[string]any{}
	for _, tl := range resultOf(t, w.request("tools/list", ""))["tools"].([]any) {
		tool := tl.(map[string]any)
		schemas[tool["name"].(string)] = tool["outputSchema"]
	}
	call := func(name string, args map[string]any, zone string) map[string]any {
		in := map[string]any{}
		for k, v := range args {
			in[k] = v
		}
		if zone != "" {
			in["zone"] = zone
		}
		raw, _ := json.Marshal(in)
		body, isError := b.CallEnvelope(context.Background(), name, raw)
		if isError {
			t.Fatalf("%s: %s", name, body)
		}
		if err := validate(t, compileSchema(t, schemas[name]), body); err != nil {
			t.Errorf("%s: %v\n%.600s", name, err, body)
		}
		var m map[string]any
		if err := json.Unmarshal(body, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	ts := func(d time.Duration) string { return demoNow.Add(d).Format(time.RFC3339) }
	compared := call("audit_compare", map[string]any{"query": map[string]any{"sourceIds": []string{"demo-east"}, "start": ts(-15 * time.Minute), "end": ts(0),
		"baselineStart": ts(-30 * time.Minute), "baselineEnd": ts(-15 * time.Minute), "kind": "all", "outcome": "all", "metric": "total", "bucketSeconds": 60}}, "")
	id := compared["resultId"].(string)
	key := compared["groups"].([]any)[0].(map[string]any)["key"].(string)
	for name, tc := range map[string]struct {
		args map[string]any
		rows string
	}{
		"audit_get_timeline":      {map[string]any{"resultId": id, "apiKey": key}, "points"},
		"audit_compare_timelines": {map[string]any{"resultId": id, "apiKeys": []string{key}}, "slots"},
		"audit_get_requests":      {map[string]any{"resultId": id, "apiKey": key, "limit": 3}, "rows"},
		"audit_get_slowest":       {map[string]any{"resultId": id, "limit": 3}, "rows"},
		"audit_get_activity":      {map[string]any{"sourceIds": []string{"demo-east"}, "start": ts(-15 * time.Minute), "end": ts(0), "limit": 3}, "rows"},
	} {
		got := call(name, tc.args, "Europe/Paris")
		if rows, _ := json.Marshal(got[tc.rows]); !strings.Contains(string(rows), `Local":"`) {
			t.Errorf("%s: no local time in %s: %.300s", name, tc.rows, rows)
		}
		if q, _ := json.Marshal(got["query"]); strings.Contains(string(q), "Local") {
			t.Errorf("%s: the echoed query changed: %s", name, q)
		}
		if name == "audit_get_requests" || name == "audit_get_activity" || name == "audit_get_slowest" {
			for _, pair := range [][2]string{{"Europe/Paris", ""}, {"", "Europe/Paris"}} {
				first := call(name, tc.args, pair[0])
				next := map[string]any{"cursor": first["nextCursor"]}
				for k, v := range tc.args {
					next[k] = v
				}
				call(name, next, pair[1])
			}
		}
	}
}

// BL-1065: patterns, stall minutes and call trace take the zone too; the answer fits the advertised schema and only gains local times.
func TestBL1065ZoneOnPatternsStallMinutesAndCallTrace(t *testing.T) {
	b := bridgeFor(t, demoDashboard(t), WithIdentifiers(true))
	ts := func(d time.Duration) string { return demoNow.Add(d).Format(time.RFC3339) }
	call := func(name string, args map[string]any) map[string]any {
		t.Helper()
		raw, _ := json.Marshal(args)
		body, isError := b.CallEnvelope(context.Background(), name, raw)
		if isError {
			t.Fatalf("%s: %s", name, body)
		}
		var m map[string]any
		if err := json.Unmarshal(body, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	compared := call("audit_compare", map[string]any{"query": map[string]any{"sourceIds": []string{"demo-east"}, "start": ts(-15 * time.Minute), "end": ts(0),
		"baselineStart": ts(-30 * time.Minute), "baselineEnd": ts(-15 * time.Minute), "kind": "all", "outcome": "all", "metric": "total", "bucketSeconds": 60}})
	rows := call("audit_get_slowest", map[string]any{"resultId": compared["resultId"], "limit": 1})["rows"].([]any)
	record, _ := rows[0].(map[string]any)["id"].(string)
	window := map[string]any{"sourceIds": []string{"demo-east"}, "start": ts(-15 * time.Minute), "end": ts(0)}
	for name, args := range map[string]map[string]any{
		"audit_get_patterns":      window,
		"audit_get_stall_minutes": window,
		"audit_get_call_trace":    {"sourceId": "demo-east", "id": record},
	} {
		args["zone"] = "Europe/Paris"
		got := call(name, args)
		text, _ := json.Marshal(got)
		if got["zone"] != "Europe/Paris" || !strings.Contains(string(text), `Local":"`) {
			t.Errorf("%s: no local times: %.400s", name, text)
		}
		args["zone"] = "Mars/Base"
		raw, _ := json.Marshal(args)
		if _, err := b.Call(context.Background(), name, raw); err == nil || !strings.Contains(err.Error(), "zone must be") {
			t.Errorf("%s: bad zone: %v", name, err)
		}
	}
}
