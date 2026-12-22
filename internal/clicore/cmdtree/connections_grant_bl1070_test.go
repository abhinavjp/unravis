package cmdtree

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/spf13/pflag"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/clisrv"
	"api-audit-explorer/internal/mcp"
	dashboard "api-audit-explorer/internal/server"
)

// BL-1070 (GAP-53): `unravis connections grant-script KIND` and `unravis connections access-check NAME`, the MCP tools connections_grant_script and
// connections_check_access, and their Code Mode functions. Every test here runs the REAL dashboard handler (the demo one, whose saved SQL Server
// connection "Demo SQL Server" and canned access answer never reach a server), the real MCP bridge code and the real command line, so the doors
// can only say what GET /api/grant-scripts and POST /api/sql-connections/access say. Nothing here reaches a real database or key keeper.

// bl1070Secretish is a flag or a schema property that could hold a password.
var bl1070Secretish = regexp.MustCompile(`(?i)pass|pwd|secret|token|key|cred|uri|string`)

func bl1070Owner(t *testing.T) (*owner, http.Handler, *mcp.Bridge) {
	t.Helper()
	dash := dashboard.New(audit.NewDemo(time.Now().UTC()), nil, ownerToken, true)
	b := mcp.NewLocal(dash, ownerToken, mcp.WithClock(bbClock.now)) // the clock moves 2 minutes a read: the Blackbox limit of 6 a minute is not under test
	return newOwner(t, clisrv.MCPBackend(b)), dash, b
}

// bl1070Route asks the dashboard route itself, the way the window does.
func bl1070Route(t *testing.T, dash http.Handler, method, path, body string) map[string]any {
	t.Helper()
	r := httptest.NewRequest(method, "http://127.0.0.1"+path, strings.NewReader(body))
	r.Header.Set("X-Audit-Token", ownerToken)
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	r.RemoteAddr = "127.0.0.1:0"
	w := httptest.NewRecorder()
	dash.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func bl1070MCP(t *testing.T, b *mcp.Bridge, tool, args string) (map[string]any, error) {
	t.Helper()
	got, err := b.Call(t.Context(), tool, json.RawMessage(args))
	if err != nil {
		return nil, err
	}
	raw, merr := json.Marshal(got)
	if merr != nil {
		t.Fatal(merr)
	}
	var out map[string]any
	if uerr := json.Unmarshal(raw, &out); uerr != nil {
		t.Fatal(uerr)
	}
	return out, nil
}

// The script the command line prints is the route's script for the same input, for every kind the route serves, in the table and in JSON, and
// the MCP tool answers the same data as the command line.
func TestBL1070GrantScriptCLIEqualsTheRouteAndTheMCPTool(t *testing.T) {
	o, dash, b := bl1070Owner(t)
	cases := []struct {
		args  []string
		query url.Values
		tool  string
	}{
		{[]string{"sql"}, url.Values{"kind": {"sql"}, "version": {"2022"}}, `{"kind":"sql"}`},
		{[]string{"sql", "--sql-version", "2019", "--login", "bb_reader", "--database", "AuditDb"}, url.Values{"kind": {"sql"}, "version": {"2019"}, "login": {"bb_reader"}, "database": {"AuditDb"}},
			`{"kind":"sql","version":"2019","login":"bb_reader","database":"AuditDb"}`},
		{[]string{"sql", "--sql-version", "2022", "--login", "odd]name"}, url.Values{"kind": {"sql"}, "version": {"2022"}, "login": {"odd]name"}}, `{"kind":"sql","version":"2022","login":"odd]name"}`},
		{[]string{"mongo", "--login", "reader", "--database", "audit"}, url.Values{"kind": {"mongo"}, "login": {"reader"}, "database": {"audit"}}, `{"kind":"mongo","login":"reader","database":"audit"}`},
		{[]string{"mongo-profiler", "--database", "audit"}, url.Values{"kind": {"mongo-profiler"}, "database": {"audit"}}, `{"kind":"mongo-profiler","database":"audit"}`},
	}
	for _, c := range cases {
		route := bl1070Route(t, dash, http.MethodGet, "/api/grant-scripts?"+c.query.Encode(), "")
		cli := data(t, o.run(append(append([]string{"connections", "grant-script"}, c.args...), "-o", "json")...))
		for _, k := range []string{"kind", "version", "script", "checks", "guide"} {
			want, inRoute := route[k]
			if !inRoute {
				continue
			}
			if !reflect.DeepEqual(cli[k], want) {
				t.Errorf("%v: %s is %v, the route says %v", c.args, k, cli[k], want)
			}
		}
		tool, err := bl1070MCP(t, b, "connections_grant_script", c.tool)
		if err != nil {
			t.Fatalf("%v: MCP: %v", c.args, err)
		}
		for k, v := range tool {
			if !reflect.DeepEqual(cli[k], v) {
				t.Errorf("%v: the MCP tool says %s=%v, the command line %v", c.args, k, v, cli[k])
			}
		}
		table := o.run(append([]string{"connections", "grant-script"}, c.args...)...)
		if table.code != 0 {
			t.Fatalf("%v: %+v", c.args, table)
		}
		if script, _ := route["script"].(string); script != "" && !strings.Contains(strings.ReplaceAll(table.out, "\r\n", "\n"), strings.ReplaceAll(script, "\r\n", "\n")) {
			t.Errorf("%v: the table does not carry the route's script:\n%s", c.args, table.out)
		}
		if guide, _ := route["guide"].(map[string]any); guide != nil && !strings.Contains(table.out, guide["switchOn"].(string)) {
			t.Errorf("%v: the table does not carry the guide:\n%s", c.args, table.out)
		}
	}
}

// A kind the route does not serve is refused with the list of the kinds it does serve, by the command line (exit 2) and the MCP tool alike.
func TestBL1070GrantScriptUnknownKindIsRefusedWithTheList(t *testing.T) {
	o, _, b := bl1070Owner(t)
	for _, kind := range []string{"oracle", "redis", "SQL", ""} {
		r := o.run("connections", "grant-script", kind, "-o", "json")
		if r.code != 2 || errCode2(t, r) != "INVALID_ARGUMENT" || !strings.Contains(r.err, "sql, mongo, mongo-profiler") {
			t.Errorf("kind %q: %+v", kind, r)
		}
		_, err := bl1070MCP(t, b, "connections_grant_script", `{"kind":"`+kind+`"}`)
		if err == nil || !strings.Contains(err.Error(), "sql, mongo, mongo-profiler") {
			t.Errorf("MCP kind %q: %v", kind, err)
		}
	}
	if r := o.run("connections", "grant-script", "sql", "--sql-version", "2017"); r.code != 2 {
		t.Errorf("a wrong version: %+v", r)
	}
	if r := o.run("connections", "grant-script", "mongo", "--sql-version", "2022"); r.code != 2 {
		t.Errorf("a version for mongo: %+v", r)
	}
}

// The access check names a SAVED connection only, reuses the login the app saved for it, and says the same thing on every door as the route the
// window calls with that saved connection's id.
func TestBL1070AccessCheckReusesTheSavedLoginOnEveryDoor(t *testing.T) {
	o, dash, b := bl1070Owner(t)
	route := bl1070Route(t, dash, http.MethodPost, "/api/sql-connections/access", `{"savedId":"demo-sql-1"}`)
	cli := data(t, o.run("connections", "access-check", "Demo SQL Server", "-o", "json"))
	for _, k := range []string{"reached", "ready", "verdict", "version", "script", "writableDatabases"} {
		if !reflect.DeepEqual(cli[k], route[k]) {
			t.Errorf("%s is %v, the route says %v", k, cli[k], route[k])
		}
	}
	if !reflect.DeepEqual(cli["checks"], route["checks"]) {
		t.Errorf("checks %v, the route says %v", cli["checks"], route["checks"])
	}
	if cli["verdict"] != "needs-grant" || cli["script"] == "" {
		t.Errorf("the demo answer: %v", cli)
	}
	tool, err := bl1070MCP(t, b, "connections_check_access", `{"connection":"demo sql server"}`)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range tool {
		if !reflect.DeepEqual(cli[k], v) {
			t.Errorf("the MCP tool says %s=%v, the command line %v", k, v, cli[k])
		}
	}
	table := o.run("connections", "access-check", "Demo SQL Server")
	for _, want := range []string{"Verdict: needs-grant", "CHECK", "STATE", "Can read the activity views", "failed", "Script:", "GRANT VIEW SERVER PERFORMANCE STATE"} {
		if !strings.Contains(table.out, want) {
			t.Errorf("the table lacks %q:\n%s", want, table.out)
		}
	}
	missing := o.run("connections", "access-check", "no such name", "-o", "json")
	if missing.code != 5 || errCode2(t, missing) != "NOT_FOUND" || strings.Contains(missing.out+missing.err, "no such name") {
		t.Errorf("a name that is not saved: %+v", missing)
	}
	if _, err := bl1070MCP(t, b, "connections_check_access", `{"connection":"no such name"}`); err == nil || strings.Contains(err.Error(), "no such name") {
		t.Errorf("MCP, a name that is not saved: %v", err)
	}
}

// No door takes a password: the commands have no such flag, the MCP input schemas have no such property and refuse any field they do not name,
// and a password given anyway is refused and never repeated.
func TestBL1070NoPasswordInputOnAnyDoor(t *testing.T) {
	st := &state{}
	for _, cmd := range []*pflag.FlagSet{st.connectionsGrantScriptCmd().Flags(), st.connectionsAccessCheckCmd().Flags()} {
		cmd.VisitAll(func(f *pflag.Flag) {
			if bl1070Secretish.MatchString(f.Name) {
				t.Errorf("flag --%s looks like a place for a password", f.Name)
			}
			if strings.TrimSpace(f.Usage) == "" {
				t.Errorf("flag --%s has no usage line", f.Name)
			}
		})
	}
	found := 0
	for _, tool := range mcp.BindingTools() {
		if tool.Name != "connections_grant_script" && tool.Name != "connections_check_access" {
			continue
		}
		found++
		if tool.Input["additionalProperties"] != false {
			t.Errorf("%s: the input takes fields it does not name", tool.Name)
		}
		props, _ := tool.Input["properties"].(map[string]any)
		for name, p := range props {
			if bl1070Secretish.MatchString(name) {
				t.Errorf("%s: property %q looks like a place for a password", tool.Name, name)
			}
			if d, _ := p.(map[string]any)["description"].(string); strings.TrimSpace(d) == "" {
				t.Errorf("%s: property %q has no description", tool.Name, name)
			}
		}
	}
	if found != 2 {
		t.Fatalf("found %d of the two tools in the catalog", found)
	}
	o, _, b := bl1070Owner(t)
	const typed = "typed-hunter2-NOT-A-REAL-PASSWORD"
	for _, args := range [][]string{{"connections", "access-check", "Demo SQL Server", "--password", typed}, {"connections", "grant-script", "sql", "--password", typed}} {
		r := o.run(args...)
		if r.code != 2 || strings.Contains(r.out+r.err, typed) {
			t.Errorf("%v: %+v", args, r)
		}
	}
	for tool, args := range map[string]string{"connections_check_access": `{"connection":"Demo SQL Server","password":"` + typed + `"}`, "connections_grant_script": `{"kind":"sql","password":"` + typed + `"}`} {
		if _, err := bl1070MCP(t, b, tool, args); err == nil || strings.Contains(err.Error(), typed) {
			t.Errorf("%s with a password: %v", tool, err)
		}
	}
}
