package clisrv

import (
	"context"
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/casestore"
	"api-audit-explorer/internal/mcp"
	dashboard "api-audit-explorer/internal/server"
)

// GAP-11 (BL-953): the timeline door over the REAL dashboard handler and a real case store: the bars, the suspect verdicts (the Go rules) and the
// timeline answer come from the same routes the screen reads, and the command line says what the tool says.

func TestMCPCasesTimelineOverTheRealDashboardHandler(t *testing.T) {
	store := casestore.NewMemory()
	ctx := context.Background()
	c, err := store.Create(ctx, "Timeline doors")
	if err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 12, 1, 6, 0, 0, 0, time.UTC)
	lanesImport(t, store, c.ID, "iis-w3c", "u_ex261201.log", day, 120, true)
	dash := dashboard.New(audit.NewDemo(time.Now().UTC()), nil, caseToken, false, dashboard.WithCases(store, nil, nil))
	b := mcp.NewLocal(dash, caseToken)
	id := string(c.ID)
	win := `"from":"2026-12-01T06:00:00Z","to":"2026-12-01T07:00:00Z"`

	// tracing: the lane has events, the bars carry them, zoom keeps a range
	out, err := mcpCall(t, b, "cases_timeline", `{"id":"`+id+`",`+win+`}`)
	if err != nil {
		t.Fatal(err)
	}
	iis := laneOf(t, out, "iis")
	if iis["state"] != "events" || iis["total"] != float64(120) {
		t.Errorf("iis lane: %v", iis)
	}
	bars, _ := out["bars"].([]any)
	if len(bars) == 0 || out["view"] != "tracing" {
		t.Fatalf("no bars: %v", out)
	}
	var total float64
	for _, x := range bars {
		total += x.(map[string]any)["count"].(float64)
	}
	if total != 120 {
		t.Errorf("the bars add up to %v, the lane counted 120", total)
	}
	zoomed, err := mcpCall(t, b, "cases_timeline", `{"id":"`+id+`",`+win+`,"zoom":{"from":0,"to":1}}`)
	if err != nil {
		t.Fatal(err)
	}
	zb, _ := zoomed["bars"].([]any)
	if len(zb) != 1 || zb[0].(map[string]any)["index"] != float64(0) || zoomed["zoom"] == nil {
		t.Errorf("zoomed bars: %v", zoomed["bars"])
	}

	// suspects: the Go rules ran on the same answer
	sus, err := mcpCall(t, b, "cases_timeline", `{"id":"`+id+`","view":"suspects",`+win+`}`)
	if err != nil {
		t.Fatal(err)
	}
	list, _ := sus["suspects"].([]any)
	counts, _ := sus["counts"].(map[string]any)
	if len(list) == 0 || counts == nil || counts["red"] != float64(0) {
		t.Errorf("suspects: %v", sus)
	}
	if laneOf(t, sus, "iis")["state"] != "events" {
		t.Errorf("the lanes the verdicts stand on: %v", sus["lanes"])
	}

	// timeline: one imported lane and no second clock, so the timeline says why it is off
	src := mcpCallSources(t, b)
	tl, err := mcpCall(t, b, "cases_timeline", `{"id":"`+id+`","view":"timeline","sources":["`+src+`"],`+win+`}`)
	if err != nil {
		t.Fatal(err)
	}
	info, _ := tl["timeline"].(map[string]any)
	if info == nil || info["enabled"] != false || info["reason"] == "" {
		t.Errorf("a timeline that is off must say why: %v", tl)
	}

	// the command line says what the tool says
	h := Handler(Deps{Backend: MCPBackend(b), Internal: NewInternalGET(dash, caseToken), Info: func() Info { return Info{PID: 42, Gen: "133", AppVersion: "1.2.3", Owner: "app"} }, Logf: func(string, ...any) {}})
	for _, o := range []string{"cases.tracing", "cases.suspects"} {
		r := op(t, h, o, `{"id":"`+id+`","view":"`+map[string]string{"cases.tracing": "tracing", "cases.suspects": "suspects"}[o]+`",`+win+`}`)
		if !r.OK {
			t.Fatalf("%s: %s", o, r.Raw)
		}
	}

	// refusals
	for _, args := range []string{`{"id":"` + id + `","view":"timeline"}`, `{"id":"` + id + `","zoom":{"from":5,"to":5}}`, `{"id":"` + id + `","view":"suspects","zoom":{"from":0,"to":2}}`,
		`{"id":"` + id + `",` + win + `,"zoom":{"from":0,"to":9999}}`} {
		if _, err := mcpCall(t, b, "cases_timeline", args); mcp.Code(err) != mcp.CodeInvalidArguments {
			t.Errorf("%s: want invalid arguments, got %v", args, err)
		}
	}
	if _, err := mcpCall(t, b, "cases_timeline", `{"id":"aaaaaaaaaaaaaaaaaaaaaaaaaa"}`); mcp.Code(err) != mcp.CodeNotFound {
		t.Errorf("an unknown case: %v", err)
	}
}

// mcpCallSources returns the id of one audit source of the demo repository.
func mcpCallSources(t *testing.T, b *mcp.Bridge) string {
	t.Helper()
	out, err := mcpCall(t, b, "audit_list_sources", `{}`)
	if err != nil {
		t.Fatal(err)
	}
	list, _ := out["sources"].([]any)
	if len(list) == 0 {
		t.Fatalf("no audit source: %v", out)
	}
	return list[0].(map[string]any)["id"].(string)
}
