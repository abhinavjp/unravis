package bbsource

import (
	"encoding/json"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/importer"
)

// C25/F5: a Garnet Redis group is read back with a gap that says which figures are missing, and a figure the recorder
// left out gives no event (never a 0).
func TestGarnetRedisGroupIsReadBackWithItsGap(t *testing.T) {
	at := time.Date(2001, 9, 9, 1, 47, 0, 0, time.UTC)
	s := blackbox.Sample{V: blackbox.FormatVersion, Run: "r", Seq: 1, T: at,
		Redis: &blackbox.RedisGroup{State: blackbox.RedisOK, Flavour: "garnet",
			Numbers: map[string]float64{"connected_clients": 7, "uptime_in_seconds": 3600}, Words: map[string]string{"garnet_version": "1.0.84"}}}
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	evs, rep, err := parse(t, string(raw)+"\n", importer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	clients := false
	for _, e := range evs {
		switch e.Attrs["metric"] {
		case "evicted_keys", "latest_fork_usec":
			t.Errorf("an event for a figure Garnet has no data for: %+v", e)
		case "connected_clients":
			clients = true
		}
	}
	if !clients {
		t.Error("connected_clients was not read back")
	}
	if !contains(rep.KnownGaps, GapGarnet) {
		t.Errorf("gaps = %v, want the Garnet gap", rep.KnownGaps)
	}
}
