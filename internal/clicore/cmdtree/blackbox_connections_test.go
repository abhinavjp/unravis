package cmdtree

import (
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"api-audit-explorer/internal/clicore"
	"api-audit-explorer/internal/clisrv"
	"api-audit-explorer/internal/mcp"
)

// BBCK-8 and BBRS-3: the CLI twins of the Open status: blackbox check, blackbox fix-script, connections list, save and forget. These tests use
// the real command line, the real handler and the real MCP bridge code over a small fake dashboard, in which the saved-connection lists carry
// planted passwords the real dashboard never sends. Built and unit-tested only: no real database, key keeper or recorder was reached.

const (
	bbc8PlantedSQL   = "PLANTED-SQL-PASSWORD-1"
	bbc8PlantedRedis = "PLANTED-REDIS-PASSWORD-2"
	bbc8PlantedMongo = "PLANTED-MONGO-PASSWORD-3"
	bbc8TypedByUser  = "typed-hunter2-NOT-A-REAL-PASSWORD"
)

type bbc8Dash struct {
	mu     sync.Mutex
	hits   []string
	bodies map[string]string
	reply  map[string]any
	locked bool
}

func (d *bbc8Dash) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	key := r.Method + " " + r.URL.Path
	d.mu.Lock()
	d.hits = append(d.hits, key)
	d.bodies[key] = string(b)
	reply, locked := d.reply, d.locked
	d.mu.Unlock()
	var out any
	switch key {
	case "GET /api/sql-connections":
		out = []any{map[string]any{"id": "sql-1", "label": "Prod SQL", "host": "sql1.corp", "port": 1433, "username": "ro_user", "hasPassword": true, "password": bbc8PlantedSQL}}
	case "GET /api/redis-connections":
		if locked {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = io.WriteString(w, `{"error":"PLANTED-ERROR `+bbc8PlantedRedis+`"}`)
			return
		}
		out = []any{map[string]any{"id": "red-1", "label": "Cache", "host": "red1.corp", "port": 6379, "username": "reader", "hasPassword": true, "password": bbc8PlantedRedis}}
	case "GET /api/connections/recent":
		out = []any{map[string]any{"id": "mon-1", "label": "Mongo A", "uri": "mongodb://mu:" + bbc8PlantedMongo + "@mh1.corp:27018/db?authSource=admin", "username": "mu"}}
	case "POST /api/blackbox/check-saved":
		out = map[string]any{"ok": true, "kind": "sql", "reasonCode": "ok", "plain": "Unravis can sign in and read.", "nextStep": map[string]any{"label": "", "action": ""}, "version": "16.0", "tookMs": 42}
		if reply != nil {
			out = reply
		}
	default:
		w.WriteHeader(http.StatusNotFound)
		return
	}
	_ = json.NewEncoder(w).Encode(out)
}

func (d *bbc8Dash) count() int { d.mu.Lock(); defer d.mu.Unlock(); return len(d.hits) }

func (d *bbc8Dash) body(key string) string { d.mu.Lock(); defer d.mu.Unlock(); return d.bodies[key] }

func (d *bbc8Dash) wrote() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, h := range d.hits {
		if !strings.HasPrefix(h, "GET ") && h != "POST /api/blackbox/check-saved" {
			return true
		}
	}
	return false
}

func newBBC8Owner(t *testing.T) (*owner, *bbc8Dash) {
	t.Helper()
	bbClock.freeze(t)
	d := &bbc8Dash{bodies: map[string]string{}}
	bridge := mcp.NewLocal(d, ownerToken, mcp.WithIdentifiers(true), mcp.WithClock(bbClock.now))
	return newOwner(t, clisrv.MCPBackend(bridge)), d
}

func bbc8Commands() map[string]*cobra.Command {
	st := &state{}
	return map[string]*cobra.Command{
		"blackbox.check.saved":    st.blackboxCheckCmd(),
		"blackbox.fixscript":      st.blackboxFixScriptCmd(),
		"connections.list":        connectionsListSpec.command(st),
		"connections.save":        st.connectionsSaveCmd(),
		"connections.forget.plan": st.connectionsForgetCmd(),
	}
}

// BBCK-8: each command is self-documenting, and none has a password option.
func TestBBCK8CLIHelpIsSelfDocumenting(t *testing.T) {
	for op, cmd := range bbc8Commands() {
		if cmd.Short == "" {
			t.Errorf("%s: no short line", op)
		}
		for _, want := range []string{"Examples:", "Output:", "Exit codes:", "unravis "} {
			if !strings.Contains(cmd.Long, want) {
				t.Errorf("%s: the long help lacks %q", op, want)
			}
		}
		cmd.Flags().VisitAll(func(f *pflag.Flag) {
			if strings.TrimSpace(f.Usage) == "" {
				t.Errorf("%s: flag --%s has no usage line", op, f.Name)
			}
			if regexp.MustCompile(`(?i)pass|secret|token|key|uri|string`).MatchString(f.Name) {
				t.Errorf("%s: flag --%s looks like a place for a secret", op, f.Name)
			}
		})
	}
}

// BBCK-8: every word of every column of the list is named in the Output text of its --help.
func TestBBCK8CLIHelpNamesEveryColumn(t *testing.T) {
	long := bbc8Commands()["connections.list"].Long
	from, to := strings.Index(long, "Output:"), strings.Index(long, "Exit codes:")
	if from < 0 || to < from {
		t.Fatal("no Output: text before the Exit codes:")
	}
	for _, col := range bbConnectionHeader {
		if !regexp.MustCompile(`\b` + regexp.QuoteMeta(col) + `\b`).MatchString(long[from:to]) {
			t.Errorf("the column %q is not named in the Output text of --help", col)
		}
	}
}

// BBCK-8: connections list shows names, host, port and user, and never a password or an id, in the table and in JSON.
func TestBBCK8CLIConnectionsList(t *testing.T) {
	o, _ := newBBC8Owner(t)
	r := o.run("connections", "list")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{"KIND", "NAME", "HOST", "PORT", "USER", "Prod SQL", "sql1.corp", "1433", "ro_user", "Cache", "red1.corp", "Mongo A", "mh1.corp", "27018"} {
		if !strings.Contains(r.out, want) {
			t.Errorf("the list lacks %q:\n%s", want, r.out)
		}
	}
	j := data(t, o.run("connections", "list", "--kind", "redis", "-o", "json"))
	list, _ := j["connections"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["name"] != "Cache" {
		t.Errorf("json: %v", j)
	}
	if bad := o.run("connections", "list", "--kind", "oracle"); bad.code != 2 {
		t.Errorf("a wrong kind: %+v", bad)
	}
}

// BBCK-8: a store that cannot be read is named under the rows, and the others still answer.
func TestBBCK8CLIConnectionsListNamesAnUnreadableStore(t *testing.T) {
	o, d := newBBC8Owner(t)
	d.mu.Lock()
	d.locked = true
	d.mu.Unlock()
	r := o.run("connections", "list")
	if r.code != 0 || !strings.Contains(r.out, "Prod SQL") || !strings.Contains(r.out, "Could not read the saved connections of: redis") {
		t.Errorf("%+v", r)
	}
	if strings.Contains(r.out+r.err, "PLANTED") {
		t.Errorf("a server text was repeated: %+v", r)
	}
}

// BBCK-8: check uses a SAVED connection by name. Only a kind and the saved id are sent, never a password; this PC is checked with no name.
func TestBBCK8CLICheckUsesSavedConnectionsOnly(t *testing.T) {
	o, d := newBBC8Owner(t)
	r := o.run("blackbox", "check", "redis", "--connection", "cache")
	if r.code != 0 || !strings.Contains(r.out, "Result: Works") || !strings.Contains(r.out, "a saved connection") || !strings.Contains(r.out, "Version: 16.0") {
		t.Fatalf("%+v", r)
	}
	if got := d.body("POST /api/blackbox/check-saved"); got != `{"kind":"redis","savedId":"red-1"}` {
		t.Errorf("the check body: %s", got)
	}
	pc := o.run("blackbox", "check", "sql")
	if pc.code != 0 || !strings.Contains(pc.out, "the recorder on this PC") {
		t.Errorf("this PC: %+v", pc)
	}
	if got := d.body("POST /api/blackbox/check-saved"); got != `{"kind":"sql","thisPc":true}` {
		t.Errorf("the this-PC body: %s", got)
	}
	if j := data(t, o.run("blackbox", "check", "mongo", "--connection", "Mongo A", "-o", "json")); j["target"] != "saved" || j["ok"] != true {
		t.Errorf("json: %v", j)
	}
}

// BBCK-8: a check that finds a problem is still a finished check (exit 0), and says why in plain words; a name that is not saved is exit 5.
func TestBBCK8CLICheckFailureAndMissingName(t *testing.T) {
	o, d := newBBC8Owner(t)
	d.mu.Lock()
	d.reply = map[string]any{"ok": false, "kind": "sql", "reasonCode": "login_failed", "plain": "The sign-in was refused.", "nextStep": map[string]any{"label": "Check the user name", "action": "edit"}, "tookMs": 12}
	d.mu.Unlock()
	r := o.run("blackbox", "check", "sql", "--connection", "prod sql")
	if r.code != 0 || !strings.Contains(r.out, "Result: Failed (login_failed)") || !strings.Contains(r.out, "The sign-in was refused.") || !strings.Contains(r.out, "Next step: Check the user name") {
		t.Errorf("%+v", r)
	}
	missing := o.run("blackbox", "check", "sql", "--connection", "no such name", "-o", "json")
	if missing.code != 5 || errCode2(t, missing) != "NOT_FOUND" {
		t.Errorf("missing: %+v", missing)
	}
	if strings.Contains(missing.out+missing.err, "no such name") {
		t.Errorf("the name was repeated: %+v", missing)
	}
}

// BBCK-8: wrong input is exit 2, a Redis check with no saved connection too, and no wrong value is ever echoed.
func TestBBCK8CLICheckWrongInput(t *testing.T) {
	o, d := newBBC8Owner(t)
	cases := [][]string{
		{"blackbox", "check"},
		{"blackbox", "check", bbc8TypedByUser},
		{"blackbox", "check", "redis"},
		{"blackbox", "check", "sql", "--connection", ""},
		{"blackbox", "check", "sql", "--connection", "x", "--password", bbc8TypedByUser},
		{"blackbox", "check", "sql", "--password=" + bbc8TypedByUser},
	}
	for _, args := range cases {
		r := o.run(args...)
		if r.code != 2 {
			t.Errorf("%v: exit %d, want 2: %+v", args[:3], r.code, r)
		}
		if strings.Contains(r.out+r.err, bbc8TypedByUser) {
			t.Errorf("%v: the typed value was echoed: %+v", args[:3], r)
		}
	}
	if d.count() != 0 {
		t.Errorf("the dashboard was reached %d times by wrong input: %v", d.count(), d.hits)
	}
}

// BBCK-8: fix-script prints the steps and the safe script of the window; why is sql only.
func TestBBCK8CLIFixScript(t *testing.T) {
	o, d := newBBC8Owner(t)
	for _, kind := range []string{"sql", "redis", "mongo"} {
		r := o.run("blackbox", "fix-script", kind)
		if r.code != 0 || !strings.Contains(r.out, "Kind: "+kind) || !strings.Contains(r.out, "Steps:") || !strings.Contains(r.out, "Script:") {
			t.Errorf("%s: %+v", kind, r)
		}
	}
	g := data(t, o.run("blackbox", "fix-script", "sql", "--why", "stopped", "-o", "json"))
	if g["why"] != "stopped" || g["script"] == "" || g["script"] == nil {
		t.Errorf("json: %v", g)
	}
	if bad := o.run("blackbox", "fix-script", "redis", "--why", "stopped"); bad.code != 2 {
		t.Errorf("why on redis: %+v", bad)
	}
	if bad := o.run("blackbox", "fix-script", "sql", "--why", bbc8TypedByUser); bad.code != 2 || strings.Contains(bad.out+bad.err, bbc8TypedByUser) {
		t.Errorf("a wrong why: %+v", bad)
	}
	// FID-24: --login names the recorder's SQL login in the grant; a name that cannot be written safely is a usage error.
	l := data(t, o.run("blackbox", "fix-script", "sql", "--login", "a]b", "-o", "json"))
	if s, _ := l["script"].(string); strings.Count(s, "TO [a]]b];") != 2 || strings.Contains(s, "UnravisBlackboxSql") {
		t.Errorf("login json: %v", l)
	}
	if bad := o.run("blackbox", "fix-script", "sql", "--login", "x]; DROP LOGIN sa; --"); bad.code != 2 || strings.Contains(bad.out+bad.err, "DROP LOGIN") {
		t.Errorf("a hostile login: %+v", bad)
	}
	if bad := o.run("blackbox", "fix-script", "redis", "--login", "blackbox_reader"); bad.code != 2 {
		t.Errorf("login on redis: %+v", bad)
	}
	if d.count() != 0 {
		t.Errorf("fix-script reached the dashboard: %v", d.hits)
	}
}

// BBRS-3: connections save is a documented refusal. Whatever is typed after it, the answer is the same fixed text, nothing is echoed and
// nothing reaches the app.
func TestBBRS3CLIConnectionsSaveIsARefusal(t *testing.T) {
	o, d := newBBC8Owner(t)
	for _, args := range [][]string{
		{"connections", "save"},
		{"connections", "save", "--kind", "sql", "--name", "x", "--password", bbc8TypedByUser},
		{"connections", "save", "sql", "--password=" + bbc8TypedByUser, "--host", "h"},
	} {
		r := o.run(append(args, "-o", "json")...)
		if r.code != 4 || errCode2(t, r) != "PERMISSION_DENIED" {
			t.Errorf("%v: %+v", args[:2], r)
		}
		if strings.Contains(r.out+r.err, bbc8TypedByUser) {
			t.Errorf("the typed value was echoed: %+v", r)
		}
		if !strings.Contains(r.err, "Unravis app") {
			t.Errorf("the refusal does not point to the window: %+v", r)
		}
	}
	if d.count() != 0 || len(o.opsSeen()) != 0 {
		t.Errorf("the refusal reached the app: hits %v ops %v", d.hits, o.opsSeen())
	}
}

// BBCK-8: connections forget is a plan gated by --yes: 5 when no such name, 6 without --yes, 0 with it; it never removes anything.
func TestBBRS3CLIConnectionsForgetIsAGatedPlan(t *testing.T) {
	o, d := newBBC8Owner(t)
	if r := o.run("connections", "forget", "redis", "nobody"); r.code != 5 {
		t.Errorf("not found: %+v", r)
	}
	no := o.run("connections", "forget", "redis", "Cache")
	if no.code != clicore.ExitStopped || !strings.Contains(no.out+no.err, "--yes") || !strings.Contains(no.out+no.err, "Nothing was removed") {
		t.Errorf("without --yes: %+v", no)
	}
	nojson := o.run("connections", "forget", "redis", "Cache", "-o", "json")
	if nojson.code != clicore.ExitStopped || errCode2(t, nojson) != "CANCELED" {
		t.Errorf("json without --yes: %+v", nojson)
	}
	yes := o.run("connections", "forget", "redis", "cache", "--yes")
	if yes.code != 0 || !strings.Contains(yes.out, "Nothing was removed") {
		t.Errorf("with --yes: %+v", yes)
	}
	if j := data(t, o.run("connections", "forget", "redis", "Cache", "--yes", "-o", "json")); j["applied"] != false || j["found"] != true {
		t.Errorf("json: %v", j)
	}
	for _, bad := range [][]string{{"connections", "forget"}, {"connections", "forget", "redis"}, {"connections", "forget", "oracle", "x"}} {
		if r := o.run(bad...); r.code != 2 {
			t.Errorf("%v: %+v", bad, r)
		}
	}
	if d.wrote() {
		t.Errorf("a write route was called: %v", d.hits)
	}
	for _, m := range o.opsSeen() {
		if op, _ := m["op"].(string); op == "connections.forget" || op == "connections.save" {
			t.Errorf("a write op was sent: %v", m)
		}
	}
}

// BBCK-8 and BBRS-3: no output of any of the commands, in the table or in JSON, holds a planted password, a typed value or a password-shaped
// field (password, secret, token, connection string, uri).
func TestBBRS3CLIOutputsHoldNoPassword(t *testing.T) {
	o, _ := newBBC8Owner(t)
	shaped := regexp.MustCompile(`(?i)"(password|pwd|passwd|secret|token|apikey|connectionString|uri|savedId|id)"\s*:`)
	runs := [][]string{
		{"connections", "list"}, {"connections", "list", "-o", "json"},
		{"blackbox", "check", "redis", "--connection", "Cache"}, {"blackbox", "check", "redis", "--connection", "Cache", "-o", "json"},
		{"blackbox", "check", "mongo", "--connection", "Mongo A", "-o", "json"}, {"blackbox", "check", "sql", "-o", "json"},
		{"connections", "forget", "sql", "Prod SQL", "--yes"}, {"connections", "forget", "sql", "Prod SQL", "--yes", "-o", "json"},
		{"connections", "forget", "sql", "Prod SQL", "-o", "json"},
		{"connections", "save", "--password", bbc8TypedByUser}, {"blackbox", "check", "sql", "--password", bbc8TypedByUser},
	}
	for _, args := range runs {
		r := o.run(args...)
		all := r.out + r.err
		for _, bad := range []string{"PLANTED", bbc8TypedByUser, bbc8PlantedSQL, bbc8PlantedRedis, bbc8PlantedMongo, "sql-1", "red-1", "mon-1"} {
			if strings.Contains(all, bad) {
				t.Errorf("%v: the output holds %q:\n%s", args, bad, all)
			}
		}
		if shaped.MatchString(all) {
			t.Errorf("%v: the output has a password-shaped or id field:\n%s", args, all)
		}
	}
}

// BBCK-8: the verbs run the tools of the owner (the same code the AI tools run), so the op names on the wire are the matrix rows.
func TestBBCK8CLIRunsTheMatrixOps(t *testing.T) {
	o, _ := newBBC8Owner(t)
	o.run("connections", "list", "--kind", "sql")
	o.run("blackbox", "check", "sql")
	o.run("blackbox", "fix-script", "sql")
	o.run("connections", "forget", "sql", "Prod SQL", "--yes")
	var got []string
	for _, m := range o.opsSeen() {
		got = append(got, m["op"].(string))
	}
	want := []string{"connections.list", "blackbox.check.saved", "blackbox.fixscript", "connections.forget.plan"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("ops %v, want %v", got, want)
	}
}

// BBCK-8: blackbox status shows the Open status under the rows (the headline and the cards), --area keeps one card, and a wrong area is exit 2.
func TestBBCK8CLIStatusShowsTheCards(t *testing.T) {
	bbClock.freeze(t)
	o := newBBOwner(t, newBBDash())
	all := o.run("blackbox", "status")
	if all.code != 0 || !strings.Contains(all.out, "Open status of Recorder A") || !strings.Contains(all.out, "WHAT IT MEANS") || !strings.Contains(all.out, "Disk space") || !strings.Contains(all.out, "Time zone") {
		t.Fatalf("%+v", all)
	}
	one := o.run("blackbox", "status", "--area", "disk")
	if one.code != 0 || !strings.Contains(one.out, "Disk space") || strings.Contains(one.out, "Time zone") {
		t.Errorf("--area disk: %+v", one)
	}
	j := data(t, o.run("blackbox", "status", "--area", "disk", "-o", "json"))
	items, _ := j["items"].([]any)
	cards, _ := items[0].(map[string]any)["cards"].([]any)
	if len(items) != 1 || len(cards) != 1 {
		t.Errorf("json --area disk: %v", j)
	}
	if bad := o.run("blackbox", "status", "--area", "nope"); bad.code != 2 {
		t.Errorf("a wrong area: %+v", bad)
	}
}

// BL-1217: the check table says the app's badge words: Works, Login refused, Cannot reach, or Failed for a reason with no word of its own.
func TestBL1217CheckWordsMatchTheApp(t *testing.T) {
	for _, c := range []struct {
		ok     bool
		reason string
		want   string
	}{{true, "", "Works"}, {false, "login_refused", "Login refused (login_refused)"}, {false, "cannot_reach", "Cannot reach (cannot_reach)"}, {false, "timeout", "Failed (timeout)"}, {false, "", "Failed"}, {false, "not_set_up", "Not set up"}} {
		if got := checkResultWord(c.ok, c.reason); got != c.want {
			t.Errorf("%v %q: %q, want %q", c.ok, c.reason, got, c.want)
		}
	}
	o, d := newBBC8Owner(t)
	d.mu.Lock()
	d.reply = map[string]any{"ok": false, "kind": "sql", "reasonCode": "login_refused", "plain": "The sign-in was refused.", "tookMs": 12}
	d.mu.Unlock()
	if r := o.run("blackbox", "check", "sql", "--connection", "prod sql"); r.code != 0 || !strings.Contains(r.out, "Login refused (login_refused)") {
		t.Errorf("%+v", r)
	}
}
