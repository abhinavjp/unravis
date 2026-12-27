package cmdtree

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/clicore"
	"api-audit-explorer/internal/clisrv"
	"api-audit-explorer/internal/mcp"
)

// BL-1009 D-5: more than 8 --source flags print a plan and run nothing, and the plan is the one the MCP tool answers.
func TestBL1009ComparePlanIsTheSameOnEveryDoor(t *testing.T) {
	sources := make([]audit.Source, 10)
	for i := range sources {
		sources[i] = audit.Source{ID: fmt.Sprintf("src-%d", i), Label: fmt.Sprintf("Portal %d", i)}
	}
	dash := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/sources" {
			t.Errorf("a planned call reached %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(sources)
	})
	bridge := mcp.NewLocal(dash, ownerToken, mcp.WithIdentifiers(true))
	o := newOwner(t, clisrv.MCPBackend(bridge))
	names := []string{"src-9", "Portal 8", "src-7", "src-6", "src-5", "src-4", "src-3", "src-2", "src-1", "gone"}
	var flags []string
	for _, n := range names {
		flags = append(flags, "--source", n)
	}
	window := []string{"--start", "2026-12-01T09:00:00Z", "--end", "2026-12-01T10:00:00Z"}
	base := []string{"--baseline-start", "2026-11-30T09:00:00Z", "--baseline-end", "2026-11-30T10:00:00Z"}
	want := &audit.BatchPlan{Batches: [][]string{{"src-9", "src-8", "src-7", "src-6", "src-5", "src-4", "src-3", "src-2"}, {"src-1"}},
		Issues: []audit.BatchIssue{{Position: 9, Name: "gone", Code: audit.BatchUnknownName}}}

	for _, c := range []struct {
		verb []string
		tool string
		more []string
	}{
		{[]string{"audit", "compare"}, "audit_compare", append(append([]string{}, window...), base...)},
		{[]string{"audit", "compare"}, "audit_compare", []string{"--last", "4h"}},
		{[]string{"audit", "activity"}, "audit_get_activity", window},
		{[]string{"audit", "patterns"}, "audit_get_patterns", window},
		{[]string{"audit", "daily"}, "audit_get_daily", window},
		{[]string{"audit", "hourgrid"}, "audit_get_hourgrid", window},
		{[]string{"audit", "endpoint-daily"}, "audit_get_endpoint_daily", append([]string{"--operation", "Payroll.Run"}, window...)},
		{[]string{"audit", "stall-minutes"}, "audit_get_stall_minutes", window},
	} {
		args := append(append(append([]string{}, c.verb...), flags...), c.more...)
		r := o.run(append(args, "-o", "json")...)
		var cli struct {
			Error clicore.Error `json:"error"`
		}
		if json.Unmarshal([]byte(r.err), &cli) != nil || r.code != clicore.ExitUsage || r.out != "" {
			t.Fatalf("%v: exit %d, %s %s", c.verb, r.code, r.out, r.err)
		}
		seen := o.opsSeen()
		sent, _ := json.Marshal(seen[len(seen)-1]["args"])
		body, isErr := bridge.CallEnvelope(t.Context(), c.tool, sent) // the same arguments through the MCP door
		var env struct {
			Error clicore.Error `json:"error"`
		}
		if !isErr || json.Unmarshal(body, &env) != nil {
			t.Fatalf("%s: %s", c.tool, body)
		}
		if !reflect.DeepEqual(cli.Error.Plan, want) || !reflect.DeepEqual(env.Error.Plan, want) || cli.Error.Message != env.Error.Message || cli.Error.Action != env.Error.Action {
			t.Errorf("%v:\ncli %s\nmcp %s", c.verb, r.err, body)
		}
		if cli.Error.Code != clicore.CodeInvalidArgument || cli.Error.Retryable {
			t.Errorf("%v: %+v", c.verb, cli.Error)
		}
	}

	// for a person: the flags of each run, and why a name is in none
	r := o.run(append(append([]string{"audit", "compare"}, flags...), append(window, base...)...)...)
	for _, line := range []string{
		"Group 1: --source src-9 --source src-8 --source src-7 --source src-6 --source src-5 --source src-4 --source src-3 --source src-2\n",
		"Group 2: --source src-1\n", "Not in a group: source 10 \"gone\": no connected source has that id or label\n", "nothing was read"} {
		if !strings.Contains(r.err, line) {
			t.Errorf("missing %q in\n%s", line, r.err)
		}
	}
}
