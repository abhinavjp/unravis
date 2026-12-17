package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// GAP-18 (BL-1056): the group volumes is a group of blackbox_get_series, so the free space of each drive reads like any other group.
func TestBlackboxSeriesAcceptsTheVolumesGroup(t *testing.T) {
	f := newBBFake(t)
	f.lineGroup, f.nLines = "volumes", 2
	b := f.bridge()
	got, err := b.call(context.Background(), "blackbox_get_series", bbSeriesArgs(map[string]any{"groups": []string{"volumes"}}))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(got)
	var out struct {
		Lines []struct{ Key, Group string } `json:"lines"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Lines) != 2 || out.Lines[0].Group != "volumes" || !strings.HasPrefix(out.Lines[0].Key, "volumes.") {
		t.Errorf("lines = %s", raw)
	}
	other, err := b.call(context.Background(), "blackbox_get_series", bbSeriesArgs(map[string]any{"groups": []string{"host"}}))
	if err != nil {
		t.Fatal(err)
	}
	if raw, _ := json.Marshal(other); strings.Contains(string(raw), `"volumes."`) {
		t.Errorf("a host read returned volumes lines: %s", raw)
	}
	found := false
	for _, g := range bbSeriesSelectors {
		found = found || g == "volumes"
	}
	if !found {
		t.Error("volumes is not a selector")
	}
}
