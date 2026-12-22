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
