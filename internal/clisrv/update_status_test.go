package clisrv

import (
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/mcp"
	dashboard "api-audit-explorer/internal/server"
)

// GAP-56 (BL-610 OPS-04): update_status over the REAL dashboard handler and a real Updater (a development build, so there is no feed to ask).
func TestMCPUpdateStatusOverTheRealDashboardHandler(t *testing.T) {
	dash := dashboard.New(audit.NewDemo(time.Now().UTC()), nil, caseToken, false, dashboard.WithUpdater(dashboard.NewUpdater(t.TempDir(), nil)))
	b := mcp.NewLocal(dash, caseToken)
	out, err := mcpCall(t, b, "update_status", `{}`)
	if err != nil {
		t.Fatal(err)
	}
	if out["checked"] != false || out["behind"] != false || out["status"] == "" || out["current"] == "" {
		t.Errorf("last known answer: %v", out)
	}
	out, err = mcpCall(t, b, "update_status", `{"check":true}`)
	if err != nil {
		t.Fatal(err)
	}
	if out["checked"] != true || out["behind"] != false {
		t.Errorf("a check of a build with no feed: %v", out)
	}
	if st, _ := out["status"].(string); st == "available" {
		t.Errorf("a development build cannot be behind: %v", out)
	}
}
