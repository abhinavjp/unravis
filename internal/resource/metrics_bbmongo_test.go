package resource_test

import (
	"testing"

	"api-audit-explorer/internal/resource"
)

// A Blackbox recording names the Mongo figures "mongo.<field>" (internal/importer/bbsource/mongo.go); the rules give each the
// same metric as the exporter's name for the same figure.
func TestLookupReadsTheBlackboxMongoFigureNames(t *testing.T) {
	cases := []struct {
		name, exporter, bbName, unit string
	}{
		{"connections", "connections.current", "mongo.connCurrent", "count"},
		{"queue readers", "globalLock.currentQueue.total", "mongo.queueReaders", "count"},
		{"queue writers", "globalLock.currentQueue.total", "mongo.queueWriters", "count"},
		{"dirty cache bytes", "wiredTiger.cache.tracked dirty bytes in the cache", "mongo.cacheDirtyBytes", "bytes"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			want, ok := resource.Lookup(metric("mongo-serverstatus", "mongo-a", t0, 3, tc.unit, "metric", tc.exporter))
			if !ok {
				t.Fatalf("the exporter name %q is not mapped", tc.exporter)
			}
			got, ok := resource.Lookup(bb(metric("redis-info", "mongo-a", t0, 3, tc.unit, "metric", tc.bbName)))
			if !ok || got != want {
				t.Fatalf("Lookup(%s) = %+v, %v; want %+v", tc.bbName, got, ok, want)
			}
		})
	}
}

func TestLookupLeavesTheOtherBlackboxMongoFiguresUnmapped(t *testing.T) {
	for _, name := range []string{"mongo.connAvailable", "mongo.cacheDirtyPct", "mongo.queryPerSec", "mongo.activeReaders"} {
		if got, ok := resource.Lookup(bb(metric("redis-info", "mongo-a", t0, 3, "count", "metric", name))); ok {
			t.Errorf("%s mapped to %+v", name, got)
		}
	}
}
