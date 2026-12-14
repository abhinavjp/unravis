package server

import (
	"strings"
	"testing"
)

// R-19: an APP_POOL_WAS row whose pool name differs from the HTTP.sys queue row only in letter case lands in the same
// http.<pool> lines, under the queue's spelling, and the sample itself is not changed.
func TestR19_PoolRowsMergeAcrossNameCase(t *testing.T) {
	samples := capSamples(t, 2, 3)
	for i := range samples {
		for j := range samples[i].HTTP.Pools {
			samples[i].HTTP.Pools[j].Pool = strings.ToUpper(samples[i].HTTP.Pools[j].Pool) // POOL00 beside queue Pool00
		}
	}
	a := capSeries(samples)
	for _, k := range []string{"http.Pool00.poolRecycles", "http.Pool00.currentQueueSize", "http.Pool01.poolState"} {
		if lineOf(a, k) == nil {
			t.Errorf("no line %s", k)
		}
	}
	for _, k := range lineKeys(a) {
		if strings.HasPrefix(k, "http.POOL") {
			t.Errorf("pool split by name case: %s", k)
		}
	}
	if samples[0].HTTP.Pools[0].Pool != "POOL00" {
		t.Fatal("the series changed the sample")
	}
	// A WAS pool with no queue row keeps its own spelling.
	spell := map[string]string{}
	m := bbFoldHTTPPoolNames(map[string]any{"queues": []any{map[string]any{"pool": "Shop"}},
		"pools": []any{map[string]any{"pool": "SHOP"}, map[string]any{"pool": "Batch"}}}, spell)
	pools := m["pools"].([]any)
	if pools[0].(map[string]any)["pool"] != "Shop" || pools[1].(map[string]any)["pool"] != "Batch" {
		t.Fatalf("pools = %v", pools)
	}
	// A later sample with no queue row, or with rows that differ only in case, keeps the series' first spelling.
	m = bbFoldHTTPPoolNames(map[string]any{"pools": []any{map[string]any{"pool": "shop"}, map[string]any{"pool": "BATCH"}}}, spell)
	pools = m["pools"].([]any)
	if pools[0].(map[string]any)["pool"] != "Shop" || pools[1].(map[string]any)["pool"] != "Batch" {
		t.Fatalf("later sample pools = %v", pools)
	}
	m = bbFoldHTTPPoolNames(map[string]any{"queues": []any{map[string]any{"pool": "SHOP"}}}, spell)
	if q := m["queues"].([]any)[0].(map[string]any)["pool"]; q != "Shop" {
		t.Fatalf("later queue = %v", q)
	}
}
