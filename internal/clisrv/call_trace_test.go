package clisrv

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/casestore"
	"api-audit-explorer/internal/clicore"
	"api-audit-explorer/internal/mcp"
	dashboard "api-audit-explorer/internal/server"
)

// GAP-08 (BL-610): call.trace runs the MCP tool audit_get_call_trace, with the arguments as given.
func TestCallTraceOpRunsTheMCPTool(t *testing.T) {
	var tool, seen string
	h := newHandler(fakeBackend{func(_ context.Context, name string, args json.RawMessage) (any, *clicore.Error) {
		tool, seen = name, string(args)
		return map[string]any{"call": map[string]any{"sourceId": "payroll-prod"}}, nil
	}})
	args := `{"sourceId":"payroll-prod","id":"abc","caseId":"ge3dgmrtgq4tkmzrha2tomjxgi","windowMinutes":5}`
	if r := op(t, h, "call.trace", args); !r.OK {
		t.Fatalf("call.trace: %+v", r)
	}
	if tool != "audit_get_call_trace" || seen != args {
		t.Errorf("tool %q args %q", tool, seen)
	}
}

// The tool over the REAL dashboard handler, the demo repository and a real (empty) case: one demo call is placed on the clock, the lanes of
// the case say there is no file, and nothing the route does not promise comes back. A route the tool does not follow fails here.
func TestCallTraceToolOverTheRealDashboardHandler(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Hour)
	store := casestore.NewMemory()
	c, err := store.Create(context.Background(), "Payroll slowdown")
	if err != nil {
		t.Fatal(err)
	}
	dash := dashboard.New(audit.NewDemo(now), nil, caseToken, false, dashboard.WithCases(store, nil, nil))
	b := mcp.NewLocal(dash, caseToken, mcp.WithIdentifiers(true))

	// a real call of the demo repository (its ids are source, controller, period and sample)
	source, id := "demo-west", "demo-west-Payroll-current-05"
	args := `{"sourceId":"` + source + `","id":"` + id + `","windowMinutes":3}`

	out, err := mcpCall(t, b, "audit_get_call_trace", args)
	if err != nil {
		t.Fatal(err)
	}
	call := out["call"].(map[string]any)
	if call["id"] != id || call["sourceId"] != source || call["controller"] == "" || call["start"] == nil || out["windowMinutes"] != float64(3) {
		t.Errorf("call: %v", call)
	}
	lanes := out["lanes"].([]any)
	if len(lanes) < 4 {
		t.Fatalf("lanes: %v", lanes)
	}
	for _, l := range lanes {
		if st := l.(map[string]any)["state"]; st != "no-case" {
			t.Errorf("with no case every lane says no-case, got %v", st)
		}
	}
	if raw, _ := json.Marshal(out); strings.Contains(string(raw), "203.0.113.") || strings.Contains(string(raw), "Illustrative demo request") || strings.Contains(string(raw), "/payroll/") {
		t.Errorf("a field the route does not promise reached the answer: %s", raw)
	}

	// with a case the same call is read through the case route: no file, so each lane says so
	withCase, err := mcpCall(t, b, "audit_get_call_trace", `{"sourceId":"`+source+`","id":"`+id+`","caseId":"`+string(c.ID)+`"}`)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range withCase["lanes"].([]any) {
		if st := l.(map[string]any)["state"]; st != "no-data" {
			t.Errorf("a case with no file says no-data, got %v", st)
		}
	}

	// the command line operation gives the same answer as the tool
	owner := Handler(Deps{Backend: MCPBackend(mcp.NewLocal(dash, caseToken, mcp.WithIdentifiers(true))), Info: func() Info { return Info{PID: 42, Gen: "133", AppVersion: "1.2.3", Owner: "app"} }, Logf: func(string, ...any) {}})
	if r := op(t, owner, "call.trace", args); !r.OK || r.Data["call"] == nil || r.Data["lanes"] == nil {
		t.Errorf("the command line operation: %s", r.Raw)
	}

	// an unknown call and an unknown case are not found, and the answer repeats nothing the dashboard wrote
	if _, err := mcpCall(t, b, "audit_get_call_trace", `{"sourceId":"`+source+`","id":"no-such-call"}`); mcp.Code(err) != mcp.CodeNotFound {
		t.Errorf("unknown call: %v", err)
	}
	if _, err := mcpCall(t, b, "audit_get_call_trace", `{"sourceId":"`+source+`","id":"`+id+`","caseId":"aaaaaaaaaaaaaaaaaaaaaaaaaa"}`); mcp.Code(err) != mcp.CodeNotFound {
		t.Errorf("unknown case: %v", err)
	}
}
