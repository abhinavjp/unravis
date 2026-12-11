package mcp

import (
	"testing"
	"time"
)

// BL-1076: sparse coverage types (events, sql) follow the host heartbeat instead of their own last timestamp.
func TestBL1076EventsStaleFollowsHostHeartbeat(t *testing.T) {
	now := bbClock
	ptr := func(age time.Duration) *time.Time {
		v := now.Add(-age)
		return &v
	}
	for _, tc := range []struct {
		name     string
		kind     string
		last     *time.Time
		hostLast *time.Time
		want     bool
	}{
		{"host fresh", BlackboxTypeHost, ptr(30 * time.Second), ptr(30 * time.Second), false},
		{"host 6m old", BlackboxTypeHost, ptr(6 * time.Minute), ptr(6 * time.Minute), true},
		{"host none", BlackboxTypeHost, nil, nil, true},
		{"processes fresh", BlackboxTypeProcesses, ptr(2 * time.Minute), ptr(6 * time.Minute), false},
		{"processes 6m old", BlackboxTypeProcesses, ptr(6 * time.Minute), ptr(30 * time.Second), true},
		{"processes none", BlackboxTypeProcesses, nil, ptr(30 * time.Second), true},
		{"events 10m old host fresh", BlackboxTypeEvents, ptr(10 * time.Minute), ptr(30 * time.Second), false},
		{"sql 10m old host fresh", BlackboxTypeSQL, ptr(10 * time.Minute), ptr(30 * time.Second), false},
		{"events none host fresh", BlackboxTypeEvents, nil, ptr(30 * time.Second), false},
		{"events fresh host stale", BlackboxTypeEvents, ptr(30 * time.Second), ptr(6 * time.Minute), true},
		{"events fresh host nil", BlackboxTypeEvents, ptr(30 * time.Second), nil, true},
		{"sql fresh host nil", BlackboxTypeSQL, ptr(30 * time.Second), nil, true},
	} {
		if got := BlackboxTypeStale(tc.kind, tc.last, tc.hostLast, now); got != tc.want {
			t.Errorf("%s: BlackboxTypeStale(%q) = %v, want %v", tc.name, tc.kind, got, tc.want)
		}
	}
}

func bbCoverageTypeByName(t *testing.T, out map[string]any, kind string) map[string]any {
	t.Helper()
	for _, d := range out["items"].([]any)[0].(map[string]any)["dataTypes"].([]any) {
		m := d.(map[string]any)
		if m["type"] == kind {
			return m
		}
	}
	t.Fatalf("no %s type: %v", kind, out)
	return nil
}

func TestBL1076CoverageDetailEventsStale(t *testing.T) {
	for _, tc := range []struct {
		name      string
		hostAge   time.Duration
		wantStale bool
	}{
		{"host fresh events 10m old", 30 * time.Second, false},
		{"host stale events 10m old", 6 * time.Minute, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newBBFake(t)
			f.seriesFn = func(req map[string]any) map[string]any {
				s := bbEmptied(f.series())
				start, _ := time.Parse(time.RFC3339, req["start"].(string))
				end, _ := time.Parse(time.RFC3339, req["end"].(string))
				if end.Sub(start) <= time.Hour {
					s["bucketSeconds"] = 5
					s["lines"] = []any{
						map[string]any{"key": "cpu", "group": "host", "label": "CPU", "unit": "pct", "points": [][]float64{{bbMs(bbClock.Add(-tc.hostAge)), 1, 0, 2}}},
					}
					s["first"] = bbClock.Add(-2 * time.Hour).Format(time.RFC3339Nano)
					s["last"] = bbClock.Add(-tc.hostAge).Format(time.RFC3339Nano)
					return s
				}
				s["bucketSeconds"] = 600
				s["lines"] = []any{
					map[string]any{"key": "cpu", "group": "host", "label": "CPU", "unit": "pct", "points": [][]float64{{bbMs(bbClock.Add(-2 * time.Hour)), 1, 0, 2}}},
					map[string]any{"key": "ev.n", "group": "events", "label": "Events", "unit": "n", "points": [][]float64{{bbMs(bbClock.Add(-20 * time.Minute)), 1, 0, 1}}},
				}
				s["first"] = bbClock.Add(-2 * time.Hour).Format(time.RFC3339Nano)
				s["last"] = bbClock.Add(-tc.hostAge).Format(time.RFC3339Nano)
				return s
			}
			out := bbCallMap(t, bbCoverageBridge(f), "blackbox_get_coverage", bbArgsOf(map[string]any{"id": bbTestID}))
			ev := bbCoverageTypeByName(t, out, BlackboxTypeEvents)
			if ev["stale"] != tc.wantStale {
				t.Errorf("events stale = %v, want %v (%v)", ev["stale"], tc.wantStale, ev)
			}
			if lag := int(ev["lagSeconds"].(float64)); lag != 600 {
				t.Errorf("events lagSeconds = %d, want 600", lag)
			}
		})
	}
}
