package bbsource

import (
	"testing"

	"api-audit-explorer/internal/importer"
)

// A running total keeps its raw series and gets a rate per second beside it, made the way the CPU rate is.
func TestRedisRunningTotalsGetARatePerSecond(t *testing.T) {
	g := func(up, evicted int) string {
		return `{"state":"ok","numbers":{"uptime_in_seconds":` + itoa(int64(up)) + `,"evicted_keys":` + itoa(int64(evicted)) + `}}`
	}
	// 15 s apart: first reading, steady (+150 = 10/s), a total that went down with no restart, a rise again, then a restart.
	data := redisSample(1, "2001-09-09T01:47:00Z", g(100, 1000)) +
		redisSample(2, "2001-09-09T01:47:15Z", g(115, 1150)) +
		redisSample(3, "2001-09-09T01:47:30Z", g(130, 40)) +
		redisSample(4, "2001-09-09T01:47:45Z", g(145, 100)) +
		redisSample(5, "2001-09-09T01:48:00Z", g(3, 5000))
	evs, _, err := parse(t, data, importer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if m := metric(evs, "evicted_keys"); len(m) != 5 || m[0].Unit != "count" || *m[1].Value != 1150 {
		t.Errorf("the raw total was changed: %+v", m)
	}
	r := metric(evs, "evicted_keys_per_sec")
	if len(r) != 2 {
		t.Fatalf("%d rates, want 2 (none for the first reading, the reset or the restart): %+v", len(r), r)
	}
	if *r[0].Value != 10 || r[0].Unit != "per-sec" {
		t.Errorf("steady rate %v %s, want 10 per-sec", *r[0].Value, r[0].Unit)
	}
	if *r[1].Value != 4 { // 100-40 over 15 s, after the counter started again
		t.Errorf("rate after a reset %v, want 4", *r[1].Value)
	}
	ids := map[string]bool{}
	for _, e := range evs {
		if ids[e.EvidenceID] {
			t.Fatalf("two events share id %s", e.EvidenceID)
		}
		ids[e.EvidenceID] = true
	}
}

// The assert total keeps its raw figure and gets a rate per second; a restart or a total that went down gives none.
func TestMongoAssertsGetARatePerSecond(t *testing.T) {
	g := func(up, asserts int) string {
		return `"mongo":{"state":"ok","status":{"uptimeSec":` + itoa(int64(up)) + `,"asserts":` + itoa(int64(asserts)) + `}}`
	}
	data := mongoSample(1, "2001-09-09T01:47:00Z", g(100, 30)) +
		mongoSample(2, "2001-09-09T01:47:15Z", g(115, 180)) +
		mongoSample(3, "2001-09-09T01:47:30Z", g(130, 20)) +
		mongoSample(4, "2001-09-09T01:47:45Z", g(5, 900))
	evs, _, err := parse(t, data, importer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if m := mongoMetric(evs, "asserts"); len(m) != 4 || m[0].Unit != "count" {
		t.Errorf("the raw total was changed: %+v", m)
	}
	r := mongoMetric(evs, "asserts_per_sec")
	if len(r) != 1 || *r[0].Value != 10 || r[0].Unit != "per-sec" {
		t.Errorf("rates %+v, want one of 10 per-sec (none for the first reading, the reset or the restart)", r)
	}
}

// A rate over a long gap (the group was unreadable) is left out; it would draw one smoothed point where the lane has a gap.
func TestCounterRateSkipsALongGap(t *testing.T) {
	prev := map[string]float64{"k": 100}
	if r, ok := counterRate(prev, "k", 700, 15, false); !ok || r != 40 {
		t.Fatalf("a normal span gave %v %v, want 40 true", r, ok)
	}
	if _, ok := counterRate(prev, "k", 700, 1800, false); ok {
		t.Fatal("a 30 minute span gave a rate")
	}
}
