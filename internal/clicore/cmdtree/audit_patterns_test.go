package cmdtree

import (
	"context"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/clisrv"
	"api-audit-explorer/internal/mcp"
	dashboard "api-audit-explorer/internal/server"
)

// GAP-03 (BL-1075): `unravis audit patterns` on the demo scenario with stalls (the one the Patterns panel tests use), through the owner's
// handler and the real dashboard route POST /api/patterns.

func patternsOwner(t *testing.T) (*owner, time.Time) {
	t.Helper()
	now := time.Date(2026, 10, 13, 12, 0, 0, 0, time.UTC)
	dash := dashboard.New(audit.NewDemoWithPatterns(now), nil, ownerToken, false)
	return newOwner(t, clisrv.MCPBackend(mcp.NewLocal(dash, ownerToken))), now
}

func patternsWindow(now time.Time) []string {
	return []string{"--source", "demo-west", "--source", "demo-east", "--start", now.Add(-4 * time.Hour).Format(time.RFC3339), "--end", now.Format(time.RFC3339)}
}

func TestAuditPatternsEqualsTheScreenRules(t *testing.T) {
	o, now := patternsOwner(t)
	d := data(t, o.run(append([]string{"audit", "patterns", "-o", "json", "--stall-ms", "45000"}, patternsWindow(now)...)...))
	want, err := audit.RunPatterns(context.Background(), audit.NewDemoWithPatterns(now), audit.PatternInput{SourceIDs: []string{"demo-west", "demo-east"}, Start: now.Add(-4 * time.Hour), End: now})
	if err != nil {
		t.Fatal(err)
	}
	counts := d["answerCounts"].(map[string]any)
	if int(counts["stalls"].(float64)) != len(want.Stalls) || int(counts["episodes"].(float64)) != len(want.Episodes) || len(want.Episodes) != 3 {
		t.Errorf("answerCounts %v, the screen's rules found %d stalls and %d episodes", counts, len(want.Stalls), len(want.Episodes))
	}
	if d["recurrence"] != "recurring" || len(d["findings"].([]any)) != len(want.Findings) {
		t.Errorf("recurrence %v, %d findings (want %d)", d["recurrence"], len(d["findings"].([]any)), len(want.Findings))
	}
	if a := lastArgs(o); a["stallMs"] != float64(45000) || len(a["sourceIds"].([]any)) != 2 || a["start"] == nil || a["end"] == nil || len(a) != 4 {
		t.Errorf("args sent: %v", a)
	}
	// This owner does not allow identifiers: no user id in the answer.
	if strings.Contains(o.run(append([]string{"audit", "patterns", "-o", "json"}, patternsWindow(now)...)...).out, "1003") {
		t.Error("a user id is in the answer")
	}
}

func TestAuditPatternsTable(t *testing.T) {
	o, now := patternsOwner(t)
	r := o.run(append([]string{"audit", "patterns"}, patternsWindow(now)...)...)
	if r.code != 0 || r.err != "" {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{"[B1]", "[B2]", "EPISODE", "OPERATIONS"} {
		if !strings.Contains(r.out, want) {
			t.Errorf("the table lacks %q:\n%s", want, r.out)
		}
	}
}

func TestAuditPatternsUsageErrors(t *testing.T) {
	o, now := patternsOwner(t)
	w := patternsWindow(now)
	for name, args := range map[string][]string{
		"no source":        {"--start", w[2+2], "--end", w[len(w)-1]},
		"no window":        {"--source", "demo-west"},
		"step start alone": append(append([]string{}, w...), "--step-start", "2026-08-01T00:00:00Z"),
		"bad stall":        append(append([]string{}, w...), "--stall-ms", "x"),
		"window too long":  {"--source", "demo-west", "--start", "2026-10-01T00:00:00Z", "--end", "2026-10-13T00:00:00Z"},
	} {
		if r := o.run(append([]string{"audit", "patterns", "-o", "json"}, args...)...); r.code == 0 {
			t.Errorf("%s: exit 0: %s", name, r.out)
		}
	}
}

func TestAuditPatternsHelpHasAWorkedExampleAndTheReferenceWindowRule(t *testing.T) {
	r := run(t, nil, "audit", "patterns", "--help")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{"Example:", "unravis audit patterns --source", "--stall-ms", "--step-start", "--step-end", "No reference window is needed",
		"at most 120 days", "untrusted", "audit_get_patterns"} {
		if !strings.Contains(r.out, want) {
			t.Errorf("help lacks %q", want)
		}
	}
}
