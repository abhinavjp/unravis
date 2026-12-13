package clisrv

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/casestore"
	"api-audit-explorer/internal/hosts"
	"api-audit-explorer/internal/mcp"
	dashboard "api-audit-explorer/internal/server"
)

// GAP-24 and GAP-13 (BL-610): the Resource panel door and the host map door over the REAL dashboard handler and a real case store: the tool says what
// the routes the screen reads say, and the command line says what the tool says.

func TestMCPCasesResourceOverTheRealDashboardHandler(t *testing.T) {
	store := casestore.NewMemory()
	ctx := context.Background()
	c, err := store.Create(ctx, "Resource doors")
	if err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 12, 1, 6, 0, 0, 0, time.UTC)
	lanesImport(t, store, c.ID, "iis-w3c", "u_ex261201.log", day, 120, true)
	dash := dashboard.New(audit.NewDemo(time.Now().UTC()), nil, caseToken, false, dashboard.WithCases(store, nil, nil))
	b := mcp.NewLocal(dash, caseToken)
	id := string(c.ID)
	win := `"from":"2026-12-01T06:00:00Z","to":"2026-12-01T07:00:00Z"`

	out, err := mcpCall(t, b, "cases_resource", `{"id":"`+id+`",`+win+`}`)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"hosts", "rules", "markers", "episodes", "gaps"} {
		if _, ok := out[k].([]any); !ok {
			t.Errorf("%s is not a list: %v", k, out[k])
		}
	}
	hostList, _ := out["hosts"].([]any)
	if len(hostList) != 1 || hostList[0].(map[string]any)["host"] != "web-a" {
		t.Errorf("the host of the case: %v", out["hosts"])
	}
	if w, _ := out["window"].(map[string]any); w == nil || w["defaulted"] != false {
		t.Errorf("window: %v", out["window"])
	}
	if strings.Contains(strings.ToLower(toJSON(t, out)), `"sel"`) {
		t.Errorf("a series selector came back: %v", out)
	}
	if _, err := mcpCall(t, b, "cases_resource", `{"id":"`+id+`",`+win+`,"episodes":[{"start":"2026-12-01T06:10:00Z","end":"2026-12-01T06:20:00Z"}]}`); err != nil {
		t.Errorf("with an episode: %v", err)
	}

	h := Handler(Deps{Backend: MCPBackend(b), Internal: NewInternalGET(dash, caseToken), Info: func() Info { return Info{PID: 42, Gen: "133", AppVersion: "1.2.3", Owner: "app"} }, Logf: func(string, ...any) {}})
	if r := op(t, h, "cases.resource", `{"id":"`+id+`",`+win+`}`); !r.OK {
		t.Fatalf("cases.resource: %s", r.Raw)
	}

	for _, args := range []string{`{"id":"` + id + `","from":"2026-12-01T06:00:00Z"}`, `{"id":"` + id + `",` + win + `,"episodes":[{"start":"2026-12-01T07:00:00Z","end":"2026-12-01T06:00:00Z"}]}`} {
		if _, err := mcpCall(t, b, "cases_resource", args); mcp.Code(err) != mcp.CodeInvalidArguments {
			t.Errorf("%s: want invalid arguments, got %v", args, err)
		}
	}
	if _, err := mcpCall(t, b, "cases_resource", `{"id":"aaaaaaaaaaaaaaaaaaaaaaaaaa"}`); mcp.Code(err) != mcp.CodeNotFound {
		t.Errorf("an unknown case: %v", err)
	}
}

func TestMCPHostsListOverTheRealDashboardHandlerNeverShowsAliases(t *testing.T) {
	store := casestore.NewMemory()
	m, err := hosts.Load(strings.NewReader(`{"version":1,"hosts":[{"label":"WEB-01","aliases":["planted-raw-name.example.local","PLANTED-RAW-2"],"role":"iis","tz":"Europe/London","logicalCores":8},{"label":"SQL-01","role":"sql"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	dash := dashboard.New(audit.NewDemo(time.Now().UTC()), nil, caseToken, false, dashboard.WithCases(store, m, nil))
	b := mcp.NewLocal(dash, caseToken)
	out, err := mcpCall(t, b, "hosts_list", `{}`)
	if err != nil {
		t.Fatal(err)
	}
	raw := toJSON(t, out)
	if strings.Contains(strings.ToLower(raw), "planted") {
		t.Fatalf("an alias (a raw host name) came back: %s", raw)
	}
	list, _ := out["hosts"].([]any)
	if len(list) != 2 || out["count"] != float64(2) {
		t.Fatalf("hosts: %v", out)
	}
	first := list[0].(map[string]any)
	if first["label"] != "WEB-01" || first["aliasCount"] != float64(2) || first["timeZone"] != "Europe/London" || first["logicalCores"] != float64(8) || first["role"] != "iis" {
		t.Errorf("first host: %v", first)
	}

	h := Handler(Deps{Backend: MCPBackend(b), Internal: NewInternalGET(dash, caseToken), Info: func() Info { return Info{PID: 42, Gen: "133", AppVersion: "1.2.3", Owner: "app"} }, Logf: func(string, ...any) {}})
	r := op(t, h, "hosts.list", `{}`)
	if !r.OK || strings.Contains(strings.ToLower(string(r.Raw)), "planted") {
		t.Fatalf("hosts.list: %s", r.Raw)
	}

	// a dashboard with no case store has no host map to read
	none := dashboard.New(audit.NewDemo(time.Now().UTC()), nil, caseToken, false)
	if _, err := mcpCall(t, mcp.NewLocal(none, caseToken), "hosts_list", `{}`); mcp.Code(err) != mcp.CodeBackendUnavailable {
		t.Errorf("no case store: %v", err)
	}
}

func toJSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
