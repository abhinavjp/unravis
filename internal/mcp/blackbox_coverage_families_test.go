package mcp

import (
	"strings"
	"testing"
	"time"
)

// GAP-30 (BL-1061): Redis, MongoDB and the IIS request log are their own coverage data types. A family with points is recorded; a family with
// none is listed with a reason, in fixed words, and the host data is not mistaken for them.

func TestBBCoverageDetailListsRedisMongoAndIISLogWithAReasonWhenOff(t *testing.T) {
	f := newBBFake(t)
	age := func(d time.Duration) float64 { return bbMs(bbClock.Add(-d)) }
	base := bbSeriesAt(f, []time.Duration{time.Hour, time.Minute}, []time.Duration{30 * time.Second})
	f.seriesFn = func(req map[string]any) map[string]any {
		s := base(req)
		lines := s["lines"].([]any)
		// Redis has a record in the long read only; MongoDB and the IIS log have none.
		if t0, _ := time.Parse(time.RFC3339, req["start"].(string)); bbClock.Sub(t0) > time.Hour {
			lines = append(lines, map[string]any{"key": "redis.ops", "group": "redis", "label": "Ops", "unit": "n", "points": [][]float64{{age(2 * time.Hour), 1, 0, 2}}})
		}
		s["lines"] = lines
		return s
	}
	out := bbCallMap(t, bbCoverageBridge(f), "blackbox_get_coverage", bbArgsOf(map[string]any{"id": bbTestID}))
	byType := map[string]map[string]any{}
	for _, d := range out["items"].([]any)[0].(map[string]any)["dataTypes"].([]any) {
		m := d.(map[string]any)
		byType[m["type"].(string)] = m
	}
	for _, k := range []string{"redis", "mongo", "iis_log"} {
		if byType[k] == nil {
			t.Fatalf("%s is not listed: %v", k, byType)
		}
	}
	if r := byType["redis"]; r["recorded"] != true || r["reason"] != nil || r["first"] == nil {
		t.Errorf("redis has points, so it is recorded with no reason: %v", r)
	}
	for _, k := range []string{"mongo", "iis_log"} {
		m := byType[k]
		if m["recorded"] != false || m["last"] != nil || m["stale"] != false { // sparse types are stale only when the host heartbeat is
			t.Errorf("%s: %v", k, m)
		}
		if r, _ := m["reason"].(string); r == "" || strings.Contains(r, "\n") {
			t.Errorf("%s has no reason: %v", k, m)
		}
	}
	if h := byType["host_metrics"]; h["reason"] != nil {
		t.Errorf("host_metrics needs no reason: %v", h)
	}
	// The families no longer count as host_metrics: a series group of redis, mongo, mongoOps, iisLog, facts, paths or extraCounters belongs to its own type.
	for g, want := range map[string]string{
		"redis": "redis", "mongo": "mongo", "mongoOps": "mongo", "iisLog": "iis_log",
		"facts": "host_config", "paths": "paths", "extraCounters": "extra_counters",
		"iis": "host_metrics", "http": "queue", "services": "services",
	} {
		if got := bbTypeOfGroup(g); got != want {
			t.Errorf("group %s is %s, want %s", g, got, want)
		}
	}
}

func TestBlackboxTypeReasonSaysACutReadMayHideARecord(t *testing.T) {
	if r := BlackboxTypeReason("redis", nil, true); !strings.Contains(r, "cut short") {
		t.Errorf("reason: %q", r)
	}
	if r := BlackboxTypeReason("sql", nil, true); r != "" {
		t.Errorf("sql has its own verdict: %q", r)
	}
}
