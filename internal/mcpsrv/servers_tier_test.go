package mcpsrv

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"api-audit-explorer/internal/mcp"
)

var serversTools = []string{"servers_list", "servers_browse", "servers_plan", "servers_check"}

// BL-952: the servers tools are for the unscoped bridge only. No tier lists them, so no grant can name them; the dispatcher gives them
// no class and refuses them as unknown; and the bridge a host gets (BridgeOptions) refuses them itself and sends nothing.
func TestNoTierListsTheServersToolsBL952(t *testing.T) {
	for _, tier := range []string{TierAggregate, TierEvidence, "", "servers", "unknown"} {
		list := ToolsForTier(tier)
		for _, tool := range serversTools {
			for _, listed := range list {
				if listed == tool {
					t.Errorf("tier %q lists %s", tier, tool)
				}
			}
			// Even a stored profile that names the tool cannot call it.
			if ToolAllowed(tier, []string{tool}, tool) {
				t.Errorf("tier %q allows %s", tier, tool)
			}
			if got := GrantTools(tier, []string{tool}); len(got) != 0 {
				t.Errorf("tier %q grants %v", tier, got)
			}
			if toolClass[tool] != "" {
				t.Errorf("%s has the class %q, so the dispatcher would not refuse it as unknown", tool, toolClass[tool])
			}
		}
	}
	for _, tool := range serversTools {
		if !mcp.KnownTool(tool) {
			t.Errorf("%s is not a known tool of the bridge", tool)
		}
	}
}

func TestAHostBridgeRefusesTheServersToolsAndSendsNothingBL952(t *testing.T) {
	var hits atomic.Int32
	dash := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(404)
	}))
	defer dash.Close()
	id := "srv-0123456789abcdef01234567"
	args := json.RawMessage(`{"id":"` + id + `","kind":"iis","dir":"/var/log/x","machine":"m1"}`) // winok: opaque text for a bridge that must refuse before sending
	for _, tier := range []string{TierAggregate, TierEvidence} {
		for _, identifiers := range []bool{false, true} {
			b := mcp.NewLocal(dash.Config.Handler, "token", BridgeOptions(identifiers, []string{"s1"}, tier)...)
			for _, tool := range serversTools {
				body, isErr := b.CallEnvelope(context.Background(), tool, args)
				if !isErr || !strings.Contains(string(body), mcp.WirePermissionRequired) || strings.Contains(string(body), id) {
					t.Errorf("%s %s: %s", tier, tool, body)
				}
			}
		}
	}
	if hits.Load() != 0 {
		t.Fatalf("the dashboard received %d requests", hits.Load())
	}
}
