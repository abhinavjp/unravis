package clisrv

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/clicore"
	"api-audit-explorer/internal/mcp"
	dashboard "api-audit-explorer/internal/server"
)

// GAP-12 (BL-951): sources.show and sources.coverage run the MCP tool audit_get_source_coverage, with the arguments as given.
func TestSourceDetailOpsRunTheMCPTool(t *testing.T) {
	var tools, seen []string
	h := newHandler(fakeBackend{func(_ context.Context, tool string, args json.RawMessage) (any, *clicore.Error) {
		tools, seen = append(tools, tool), append(seen, string(args))
		return map[string]any{"sourceId": "payroll-prod"}, nil
	}})
	show := `{"source":"payroll-prod","sections":["stats","fields","schema"]}`
	cov := `{"source":"payroll-prod","start":"2026-12-01T00:00:00Z","end":"2026-12-08T00:00:00Z","sections":["stats","coverage"]}`
	if r := op(t, h, "sources.show", show); !r.OK {
		t.Fatalf("show: %+v", r)
	}
	if r := op(t, h, "sources.coverage", cov); !r.OK {
		t.Fatalf("coverage: %+v", r)
	}
	if strings.Join(tools, ",") != "audit_get_source_coverage,audit_get_source_coverage" || seen[0] != show || seen[1] != cov {
		t.Errorf("tools %v args %v", tools, seen)
	}
	// the name of the operation promises what it reads: coverage needs a window, show reads none
	for name, tc := range map[string]struct{ op, args string }{
		"coverage without a window": {"sources.coverage", `{"source":"payroll-prod"}`},
		"coverage with only start":  {"sources.coverage", `{"source":"payroll-prod","start":"2026-12-01T00:00:00Z"}`},
		"show with a window":        {"sources.show", `{"source":"payroll-prod","start":"2026-12-01T00:00:00Z","end":"2026-12-02T00:00:00Z"}`},
		"show with coverage":        {"sources.show", `{"source":"payroll-prod","sections":["coverage"]}`},
	} {
		before := len(tools)
		if r := op(t, h, tc.op, tc.args); r.OK || r.Error.Code != "INVALID_ARGUMENT" || len(tools) != before {
			t.Errorf("%s: %+v (tool calls %d to %d)", name, r, before, len(tools))
		}
	}
}

// The same two operations over the REAL dashboard handler and the demo repository: stats and coverage answer from the repository, and the
// repository that cannot sample fields or schema answers a section error, not a failed call. A route the tool does not follow fails here.
func TestSourceCoverageToolOverTheRealDashboardHandler(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Hour)
	dash := dashboard.New(audit.NewDemo(now), nil, caseToken, false)
	b := mcp.NewLocal(dash, caseToken)

	win := `"start":"` + now.Add(-48*time.Hour).Format(time.RFC3339) + `","end":"` + now.Format(time.RFC3339) + `"`
	out, err := mcpCall(t, b, "audit_get_source_coverage", `{"source":"demo-west",`+win+`}`)
	if err != nil {
		t.Fatal(err)
	}
	stats, _ := out["stats"].(map[string]any)
	if stats == nil || stats["docs"] == nil {
		t.Fatalf("stats: %v", out)
	}
	cov, _ := out["coverage"].(map[string]any)
	rows, _ := out["coverageRows"].([]any)
	if cov == nil || len(rows) == 0 || cov["total"] == nil || cov["tenantAttribution"] == "" {
		t.Fatalf("coverage: %v", out)
	}
	row := rows[0].(map[string]any)
	for _, k := range []string{"kind", "day", "docs", "requestInitiatedAt", "createdOn", "apiTime", "accountId"} {
		if _, has := row[k]; !has {
			t.Errorf("a coverage row has no %s: %v", k, row)
		}
	}
	// the demo repository has no field or schema sampler: those two sections are reported, the first two still hold
	errs, _ := out["sectionErrors"].([]any)
	if len(errs) != 2 {
		t.Errorf("section errors: %v", errs)
	}
	if secs, _ := out["sections"].([]any); len(secs) != 2 {
		t.Errorf("sections: %v", secs)
	}

	// the command line operation gives the same answer as the tool
	owner := Handler(Deps{Backend: MCPBackend(mcp.NewLocal(dash, caseToken)), Info: func() Info { return Info{PID: 42, Gen: "133", AppVersion: "1.2.3", Owner: "app"} }, Logf: func(string, ...any) {}})
	cli := op(t, owner, "sources.coverage", `{"source":"demo-west",`+win+`,"sections":["stats","coverage"]}`)
	if !cli.OK || cli.Data["coverage"] == nil || cli.Data["stats"] == nil || len(cli.Data["sectionErrors"].([]any)) != 0 {
		t.Errorf("the command line operation: %s", cli.Raw)
	}
	if r := op(t, owner, "sources.show", `{"source":"no-such-source"}`); r.OK || r.Error.Code != "NOT_FOUND" {
		t.Errorf("unknown source on the command line: %+v", r)
	}

	// a source that is not connected is not found, and the answer repeats nothing the dashboard wrote
	if _, err := mcpCall(t, b, "audit_get_source_coverage", `{"source":"no-such-source","sections":["stats"]}`); mcp.Code(err) != mcp.CodeNotFound {
		t.Errorf("unknown source: %v", err)
	}
}
