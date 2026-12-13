package cmdtree

import (
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/clisrv"
	"api-audit-explorer/internal/mcp"
	dashboard "api-audit-explorer/internal/server"
)

// GAP-08 (BL-610): `unravis call trace` through the owner's handler and the real dashboard route POST /api/call-trace, on a demo call.

func callTraceOwner(t *testing.T) *owner {
	t.Helper()
	now := time.Date(2026, 10, 13, 12, 0, 0, 0, time.UTC)
	dash := dashboard.New(audit.NewDemo(now), nil, ownerToken, false)
	return newOwner(t, clisrv.MCPBackend(mcp.NewLocal(dash, ownerToken, mcp.WithIdentifiers(true))))
}

const callTraceID = "demo-west-Payroll-current-05"

func TestCallTraceCommandSendsTheFlagsAndPrintsTheTrace(t *testing.T) {
	o := callTraceOwner(t)
	d := data(t, o.run("call", "trace", "--source", "demo-west", "--record", callTraceID, "--window", "4", "-o", "json"))
	if a := lastArgs(o); a["sourceId"] != "demo-west" || a["id"] != callTraceID || a["windowMinutes"] != float64(4) || len(a) != 3 {
		t.Errorf("args sent: %v", a)
	}
	if c := d["call"].(map[string]any); c["id"] != callTraceID || c["controller"] != "Payroll" || len(d["lanes"].([]any)) < 4 {
		t.Errorf("answer: %v", d)
	}
	r := o.run("call", "trace", "--source", "demo-west", "--record", callTraceID)
	if r.code != 0 || r.err != "" {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{"Payroll.", callTraceID, "LANE", "STATE", "no-case", "SQL Server"} {
		if !strings.Contains(r.out, want) {
			t.Errorf("the table lacks %q:\n%s", want, r.out)
		}
	}
}

func TestCallTraceCommandUsageErrorsAndUnknownCall(t *testing.T) {
	o := callTraceOwner(t)
	for name, args := range map[string][]string{
		"no source": {"--record", callTraceID}, "no record": {"--source", "demo-west"},
		"window too large": {"--source", "demo-west", "--record", callTraceID, "--window", "31"},
		"bad case":         {"--source", "demo-west", "--record", callTraceID, "--case", "nope"},
	} {
		if r := o.run(append([]string{"call", "trace", "-o", "json"}, args...)...); r.code == 0 {
			t.Errorf("%s: exit 0: %s", name, r.out)
		}
	}
	if r := o.run("call", "trace", "--source", "demo-west", "--record", "no-such-call", "-o", "json"); r.code == 0 || strings.Contains(r.out+r.err, "request was not found") {
		t.Errorf("unknown call: %+v", r)
	}
}

func TestCallTraceHelpHasAWorkedExample(t *testing.T) {
	r := run(t, nil, "call", "trace", "--help")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{"Example:", "unravis call trace --source", "--record", "--case", "--window", "untrusted", "audit_get_call_trace", "Exit codes"} {
		if !strings.Contains(r.out, want) {
			t.Errorf("help lacks %q", want)
		}
	}
}
