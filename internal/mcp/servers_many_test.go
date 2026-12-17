package mcp

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// The longest ids of several large servers still fit one answer, and the total is said.
func TestServersListWithThousandsOfMachinesFitsAFrame(t *testing.T) {
	ids := make([]string, 2000)
	for i := range ids {
		ids[i] = fmt.Sprintf("m%04d%s", i, strings.Repeat("x", 123))
	}
	var items []map[string]any
	for i := range 3 {
		items = append(items, map[string]any{"id": fmt.Sprintf("srv-%d", i), "name": "s", "transports": []string{"salt"}, "minionIds": ids})
	}
	raw, err := json.Marshal(map[string]any{"items": items})
	if err != nil {
		t.Fatal(err)
	}
	var in srvListIn
	if err := json.Unmarshal(raw, &in); err != nil {
		t.Fatal(err)
	}
	got := srvItems(&in)
	for _, it := range got {
		if it.MinionTotal != len(ids) || len(it.MinionIDs) == 0 {
			t.Fatalf("%s: %d of %d", it.ID, len(it.MinionIDs), it.MinionTotal)
		}
	}
	out, err := encodeResult("servers_list", map[string]any{"items": got, "note": "n"})
	if err != nil || costOf(out) > FrameBudget {
		t.Fatalf("does not fit: %d bytes, %v", len(out), err)
	}
	// No server's row was dropped to make it fit, and each still says its total.
	if n := strings.Count(string(out), `"minionTotal":2000`); n != 3 || strings.Contains(string(out), "frame_budget") {
		t.Fatalf("%d of 3 servers in the answer", n)
	}
}
