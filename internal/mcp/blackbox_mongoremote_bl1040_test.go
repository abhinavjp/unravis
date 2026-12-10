package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// BL-1040: blackbox_get_status (so the CLI and Code Mode too) carries mongoAcceptedRemote {address, tlsMode, acceptedAt} from the this-PC
// block unchanged, and leaves it out when the app did not send it.

func TestBL1040StatusToolCarriesMongoAcceptedRemote(t *testing.T) {
	f := newBBFake(t)
	f.mongoRemote = map[string]any{"address": "db.example.test:27017", "tlsMode": "system", "acceptedAt": "2026-12-10T09:00:00Z"}
	body, isErr := f.bridge().CallEnvelope(context.Background(), "blackbox_get_status", json.RawMessage(`{}`))
	if isErr {
		t.Fatalf("%s", body)
	}
	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatal(err)
	}
	m, _ := out["mongoAcceptedRemote"].(map[string]any)
	if m["address"] != "db.example.test:27017" || m["tlsMode"] != "system" || m["acceptedAt"] != "2026-12-10T09:00:00Z" || len(m) != 3 {
		t.Fatalf("mongoAcceptedRemote = %v", out["mongoAcceptedRemote"])
	}
}

func TestBL1040StatusToolLeavesMongoAcceptedRemoteOut(t *testing.T) {
	body, isErr := newBBFake(t).bridge().CallEnvelope(context.Background(), "blackbox_get_status", json.RawMessage(`{}`))
	if isErr || strings.Contains(string(body), "mongoAcceptedRemote") {
		t.Fatalf("a local Mongo has the field: %s", body)
	}
}
