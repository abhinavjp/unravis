package mcp

import (
	"encoding/json"
	"testing"

	"api-audit-explorer/internal/blackbox/statuscards"
)

// BL-1083: the item the app answers with carries the watched drives, and the status tool's card (also what the command line
// and Code mode read) follows them.
func TestStatusCardFollowsWatchedDrivesBL1083(t *testing.T) {
	raw := json.RawMessage(`{"thisPc":false,"state":{"state":"running"},"facts":{"freePercent":63.5},"disks":{"mode":"all","rows":[
		{"letter":"D","recording":true,"state":"ok","freePercent":63.5},{"letter":"E","state":"ok","freePercent":4}]}}`)
	item, err := bbWithCards(raw, statuscards.ThisPC{})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range item.Cards {
		if c.ID == statuscards.AreaDisk {
			if c.State != "Low on space" || !c.NeedsYou {
				t.Fatalf("disk card %+v", c)
			}
			return
		}
	}
	t.Fatalf("no disk card: %+v", item.Cards)
}
