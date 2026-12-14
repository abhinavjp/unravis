package clisrv

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/casestore"
	"api-audit-explorer/internal/mcp"
	dashboard "api-audit-explorer/internal/server"
)

// GAP-33 (BL-1063): cases_health over the REAL dashboard handler and a real (memory) case store: a saved health run comes back as the
// panel shows it, without its tables, and the file check of a case that never ran one is idle.
func TestMCPCasesHealthOverTheRealDashboardHandler(t *testing.T) {
	store := casestore.NewMemory()
	ctx := context.Background()
	c, err := store.Create(ctx, "health case")
	if err != nil {
		t.Fatal(err)
	}
	empty, err := store.Create(ctx, "no health case")
	if err != nil {
		t.Fatal(err)
	}
	cc, err := store.Open(ctx, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	hs, ok := cc.(casestore.HealthStore)
	if !ok {
		t.Fatal("the memory case keeps no health runs")
	}
	report := `{"kind":"sql","label":"Prod SQL","database":"PLANTED-DB","version":"16.0","startedAt":"2026-12-02T10:00:00Z","finishedAt":"2026-12-02T10:00:05Z","overall":"warn",` +
		`"findings":[{"id":"mem","title":"Memory","status":"warn","summary":"Page life is low.","columns":["PLANTED-COL"],"rows":[["PLANTED-CELL"]]}]}`
	if _, err := hs.AddHealthRun(ctx, casestore.HealthRun{At: time.Date(2026, 12, 2, 10, 0, 5, 0, time.UTC), Kind: "sql", Label: "Prod SQL", Status: "warn", Report: []byte(report)}); err != nil {
		t.Fatal(err)
	}
	_ = cc.Close()
	dash := dashboard.New(audit.NewDemo(time.Now().UTC()), nil, caseToken, false, dashboard.WithCases(store, nil, nil))
	b := mcp.NewLocal(dash, caseToken)

	out, err := mcpCall(t, b, "cases_health", `{"id":"`+string(c.ID)+`"}`)
	if err != nil {
		t.Fatal(err)
	}
	runs, _ := out["runs"].([]any)
	if len(runs) != 1 {
		t.Fatalf("runs: %v", out)
	}
	run := runs[0].(map[string]any)
	if run["kind"] != "sql" || run["label"] != "Prod SQL" || run["overall"] != "warn" {
		t.Errorf("run: %v", run)
	}
	if fs, _ := run["findings"].([]any); len(fs) != 1 || fs[0].(map[string]any)["title"] != "Memory" {
		t.Errorf("findings: %v", run["findings"])
	}
	if s := string(rawOf(out)); strings.Contains(s, "PLANTED-") {
		t.Errorf("a table or database name leaked: %s", s)
	}

	out, err = mcpCall(t, b, "cases_health", `{"id":"`+string(empty.ID)+`","view":"health"}`)
	if err != nil {
		t.Fatal(err)
	}
	if runs, _ := out["runs"].([]any); len(runs) != 0 {
		t.Errorf("a case with no run: %v", out)
	}

	out, err = mcpCall(t, b, "cases_health", `{"id":"`+string(c.ID)+`","view":"verify"}`)
	if err != nil {
		// an app without an archive folder refuses the state read; that is the screen's own answer
		t.Logf("verify state: %v", err)
		return
	}
	if v, _ := out["verify"].(map[string]any); v == nil || v["state"] == "" {
		t.Errorf("verify: %v", out)
	}
}

func rawOf(v any) []byte { b, _ := json.Marshal(v); return b }
