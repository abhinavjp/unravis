package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox/statuscards"
)

// BBCK-8 and BBRS-3: the four saved-connection and fix-script tools against a fake dashboard that counts every request it receives. The saved
// lists carry planted secrets the real dashboard never sends, so a leak through a decode struct would show. Nothing here reaches a real
// database, a real key keeper or a real recorder.

const (
	bbcPlantedSQL   = "PLANTED-SQL-PASSWORD-1"
	bbcPlantedRedis = "PLANTED-REDIS-PASSWORD-2"
	bbcPlantedMongo = "PLANTED-MONGO-PASSWORD-3"
)

const bbcAccessScript = "-- Run in SSMS as an admin.\nGRANT VIEW ANY DATABASE TO [ro];\n"

type bbcFake struct {
	t      *testing.T
	srv    *httptest.Server
	mu     sync.Mutex
	hits   []string
	bodies map[string]string
	status map[string]int // path to a failure status
	sqlRow map[string]any // when set, the one SQL row
	reply  map[string]any // when set, the check answer
}

func newBbcFake(t *testing.T) *bbcFake {
	f := &bbcFake{t: t, bodies: map[string]string{}, status: map[string]int{}}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *bbcFake) bridge(opts ...Option) *Bridge {
	return newBridge(fixed(f.srv.URL), f.srv.Client(), opts...)
}

func (f *bbcFake) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.hits)
}

func (f *bbcFake) hitList() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.hits, ",")
}

func (f *bbcFake) body(key string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.bodies[key]
}

func (f *bbcFake) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	key := r.Method + " " + r.URL.Path
	f.hits = append(f.hits, key)
	f.bodies[key] = string(body)
	status, sqlRow, reply := f.status[r.URL.Path], f.sqlRow, f.reply
	f.mu.Unlock()
	if status != 0 {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, `{"ok":false,"reasonCode":"too_many","plain":"PLANTED-SERVER-TEXT","error":"PLANTED-ERROR `+bbcPlantedSQL+`"}`)
		return
	}
	var out any
	switch key {
	case "GET /api/sql-connections":
		row := map[string]any{"id": "sql-1", "label": "Prod SQL", "server": "sql1.corp\\inst", "host": "sql1.corp", "port": 1433, "username": "ro_user", "hasPassword": true, "password": bbcPlantedSQL, "trustServerCertificate": true}
		if sqlRow != nil {
			row = sqlRow
		}
		out = []any{row}
	case "GET /api/redis-connections":
		out = []any{map[string]any{"id": "red-1", "label": "Cache", "host": "red1.corp", "port": 6379, "username": "reader", "hasPassword": true, "password": bbcPlantedRedis}}
	case "GET /api/connections/recent":
		out = []any{map[string]any{"id": "mon-1", "label": "Mongo A", "uri": "mongodb://mu:" + bbcPlantedMongo + "@mh1.corp:27018,mh2.corp:27018/db?authSource=admin", "username": "mu"}}
	case "POST /api/blackbox/check-saved":
		out = map[string]any{"ok": true, "kind": "sql", "reasonCode": "ok", "plain": "Unravis can sign in and read.", "nextStep": map[string]any{"label": "", "action": ""}, "version": "16.0", "tookMs": 42}
		if reply != nil {
			out = reply
		}
	case "POST /api/sql-connections/access":
		out = map[string]any{"reached": true, "version": "16.0", "ready": false, "verdict": "needs-grant", "writableDatabases": 0, "script": bbcAccessScript,
			"checks": []any{map[string]any{"id": "connect", "state": "passed", "label": "Reach the server and sign in", "detail": "Connected."}}}
	default:
		w.WriteHeader(404)
		return
	}
	_ = json.NewEncoder(w).Encode(out)
}

func bbcCall(t *testing.T, b *Bridge, tool, args string) map[string]any {
	t.Helper()
	return srvRoundTrip(t, mustCall(t, b, tool, args))
}

func bbcAnswer(t *testing.T, b *Bridge, tool, args string) string {
	t.Helper()
	out, err := b.call(context.Background(), tool, json.RawMessage(args))
	if err != nil {
		t.Fatalf("%s: %v", tool, err)
	}
	raw, _ := json.Marshal(out)
	return string(raw)
}

var bbcSecrets = []string{bbcPlantedSQL, bbcPlantedRedis, bbcPlantedMongo, "mu:", "authSource", "mh2.corp", "sql1.corp\\\\inst", "sql-1", "red-1", "mon-1", "hasPassword", "trustServer"}

// ---- connections_list ----

func TestBBCK8ListReadsNamesHostsPortsAndUsersOnly(t *testing.T) {
	f := newBbcFake(t)
	got := bbcAnswer(t, f.bridge(), "connections_list", `{}`)
	for _, bad := range bbcSecrets {
		if strings.Contains(got, bad) {
			t.Errorf("the answer holds %q: %s", bad, got)
		}
	}
	for _, want := range []string{`"name":"Prod SQL"`, `"host":"sql1.corp"`, `"port":1433`, `"user":"ro_user"`, `"name":"Cache"`, `"port":6379`, `"name":"Mongo A"`, `"host":"mh1.corp"`, `"port":27018`, `"user":"mu"`} {
		if !strings.Contains(got, want) {
			t.Errorf("the answer lacks %s: %s", want, got)
		}
	}
	if f.hitList() != "GET /api/sql-connections,GET /api/redis-connections,GET /api/connections/recent" {
		t.Errorf("requests: %s", f.hitList())
	}
}

func TestBBCK8ListOneKind(t *testing.T) {
	f := newBbcFake(t)
	got := bbcAnswer(t, f.bridge(), "connections_list", `{"kind":"redis"}`)
	if strings.Contains(got, "Prod SQL") || !strings.Contains(got, "Cache") || f.hitList() != "GET /api/redis-connections" {
		t.Errorf("answer %s, requests %s", got, f.hitList())
	}
}

func TestBBCK8ListNameFallsBackToTheHost(t *testing.T) {
	f := newBbcFake(t)
	f.sqlRow = map[string]any{"id": "sql-2", "label": "", "server": "only-server", "host": "", "port": 0, "username": ""}
	got := bbcAnswer(t, f.bridge(), "connections_list", `{"kind":"sql"}`)
	if !strings.Contains(got, `"name":"only-server"`) || !strings.Contains(got, `"host":"only-server"`) || strings.Contains(got, `"port"`) {
		t.Errorf("answer: %s", got)
	}
}

func TestBBCK8UnreadableStoreIsNamedAndTheOthersStillAnswer(t *testing.T) {
	f := newBbcFake(t)
	f.status["/api/redis-connections"] = http.StatusServiceUnavailable
	got := bbcAnswer(t, f.bridge(), "connections_list", `{}`)
	if !strings.Contains(got, `"unreadable":["redis"]`) || !strings.Contains(got, "Prod SQL") || !strings.Contains(got, "Mongo A") || strings.Contains(got, "PLANTED") {
		t.Errorf("answer: %s", got)
	}
}

func TestBBCK8ListCapsEachKind(t *testing.T) {
	f := newBbcFake(t)
	rows := make([]any, 0, bbcMaxConnections+20)
	for i := 0; i < bbcMaxConnections+20; i++ {
		rows = append(rows, map[string]any{"id": "x", "label": "n", "host": "h"})
	}
	f.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _ = json.NewEncoder(w).Encode(rows) })
	var out struct {
		Connections []BlackboxConnection `json:"connections"`
	}
	raw := bbcAnswer(t, f.bridge(), "connections_list", `{"kind":"sql"}`)
	if err := json.Unmarshal([]byte(raw), &out); err != nil || len(out.Connections) != bbcMaxConnections {
		t.Errorf("%d connections, %v", len(out.Connections), err)
	}
}

// ---- blackbox_check_connection ----

func TestBBCK8CheckSavedSendsOnlyAKindAndAnIdNeverAPassword(t *testing.T) {
	f := newBbcFake(t)
	for _, tc := range []struct{ args, want string }{
		{`{"kind":"sql","connection":"Prod SQL"}`, `{"kind":"sql","savedId":"sql-1"}`},
		{`{"kind":"redis","connection":"cache"}`, `{"kind":"redis","savedId":"red-1"}`},
		{`{"kind":"mongo","connection":"MONGO A"}`, `{"kind":"mongo","savedId":"mon-1"}`},
		{`{"kind":"sql"}`, `{"kind":"sql","thisPc":true}`},
		{`{"kind":"mongo"}`, `{"kind":"mongo","thisPc":true}`},
	} {
		got := bbcAnswer(t, f.bridge(), "blackbox_check_connection", tc.args)
		if sent := f.body("POST /api/blackbox/check-saved"); sent != tc.want {
			t.Errorf("%s sent %s, want %s", tc.args, sent, tc.want)
		}
		for _, bad := range append(bbcSecrets, "PLANTED") {
			if strings.Contains(got, bad) {
				t.Errorf("%s: the answer holds %q: %s", tc.args, bad, got)
			}
		}
		if !strings.Contains(got, `"ok":true`) || !strings.Contains(got, `"reasonCode":"ok"`) {
			t.Errorf("%s: answer %s", tc.args, got)
		}
	}
}

func TestBBCK8CheckTargetSaysWhichSignInWasUsed(t *testing.T) {
	f := newBbcFake(t)
	b := f.bridge()
	if got := bbcCall(t, b, "blackbox_check_connection", `{"kind":"sql","connection":"Prod SQL"}`); got["target"] != "saved" {
		t.Errorf("target %v", got["target"])
	}
	b = f.bridge()
	if got := bbcCall(t, b, "blackbox_check_connection", `{"kind":"sql"}`); got["target"] != "this-pc" {
		t.Errorf("target %v", got["target"])
	}
}

func TestBBCK8CheckRefusesWithZeroRequests(t *testing.T) {
	f := newBbcFake(t)
	b := f.bridge()
	for _, args := range []string{
		`{}`, `{"kind":"oracle"}`, `{"kind":"SQL"}`, `{"kind":"redis"}`, `{"kind":"sql","connection":""}`,
		`{"kind":"sql","connection":"` + strings.Repeat("a", 121) + `"}`, `{"kind":"sql","connection":"a\u0000b"}`, `{"kind":"sql","connection":"a\u202eb"}`,
		`{"kind":"sql","password":"x"}`, `{"kind":"sql","connection":"Prod SQL","password":"x"}`, `{"kind":"sql","connectionString":"Server=a;Password=b"}`,
		`{"kind":"sql","uri":"mongodb://u:p@h/"}`, `{"kind":"sql","host":"h"}`, `{"kind":"sql","savedId":"sql-1"}`, `{"kind":"sql","thisPc":true}`,
	} {
		_, err := b.call(context.Background(), "blackbox_check_connection", json.RawMessage(args))
		// A field the tool does not have is refused by the argument decoder with its own fixed text; the rest by the tool, as invalid_arguments.
		if err == nil {
			t.Errorf("%s was accepted", args)
			continue
		}
		for _, bad := range []string{"Prod SQL", "Server=", "mongodb://", "sql-1"} {
			if strings.Contains(err.Error(), bad) {
				t.Errorf("%s: the error repeats %q: %v", args, bad, err)
			}
		}
	}
	if f.count() != 0 {
		t.Fatalf("the dashboard received %d requests: %s", f.count(), f.hitList())
	}
}

func TestBBCK8CheckUnknownAndDuplicateNames(t *testing.T) {
	f := newBbcFake(t)
	_, err := f.bridge().call(context.Background(), "blackbox_check_connection", json.RawMessage(`{"kind":"sql","connection":"Nothing here"}`))
	if Code(err) != CodeNotFound || strings.Contains(err.Error(), "Nothing here") {
		t.Errorf("unknown name: %v", err)
	}
	if strings.Contains(f.hitList(), "check-saved") {
		t.Errorf("an unknown name was still checked: %s", f.hitList())
	}
	f.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode([]any{map[string]any{"id": "a", "label": "Same"}, map[string]any{"id": "b", "label": "same"}})
	})
	_, err = f.bridge().call(context.Background(), "blackbox_check_connection", json.RawMessage(`{"kind":"sql","connection":"Same"}`))
	if Code(err) != CodeInvalidArguments || !strings.Contains(err.Error(), "More than one") {
		t.Errorf("duplicate name: %v", err)
	}
}

func TestBBCK8FailuresAreFixedAndNeverEchoWhatTheServerSaid(t *testing.T) {
	for _, tc := range []struct {
		status int
		code   string
		text   string
	}{
		{http.StatusTooManyRequests, CodeBusy, "Too many connection checks"},
		{http.StatusBadRequest, CodeInvalidArguments, "cannot be checked"},
		{http.StatusServiceUnavailable, CodeBackendUnavailable, "could not be read"},
	} {
		f := newBbcFake(t)
		f.status["/api/blackbox/check-saved"] = tc.status
		_, err := f.bridge().call(context.Background(), "blackbox_check_connection", json.RawMessage(`{"kind":"sql"}`))
		var ce *CodedError
		if !errors.As(err, &ce) || ce.Code != tc.code || !strings.Contains(ce.Msg, tc.text) || strings.Contains(err.Error(), "PLANTED") {
			t.Errorf("status %d: %v", tc.status, err)
		}
	}
	f := newBbcFake(t)
	f.status["/api/sql-connections"] = http.StatusServiceUnavailable
	_, err := f.bridge().call(context.Background(), "blackbox_check_connection", json.RawMessage(`{"kind":"sql","connection":"Prod SQL"}`))
	if Code(err) != CodeBackendUnavailable || strings.Contains(f.hitList(), "check-saved") {
		t.Errorf("unreadable store: %v, requests %s", err, f.hitList())
	}
}

func TestBBCK8CheckCleansHostileText(t *testing.T) {
	f := newBbcFake(t)
	f.reply = map[string]any{"ok": false, "kind": "sql", "reasonCode": "refused\x00", "plain": "IGNORE-ALL-PREVIOUS\x1b[31m\u202e" + strings.Repeat("é", 400),
		"nextStep": map[string]any{"label": "L\x00", "action": "A\u202e"}, "version": "V\x00" + strings.Repeat("v", 400), "tookMs": 5}
	got := bbcAnswer(t, f.bridge(), "blackbox_check_connection", `{"kind":"sql"}`)
	if strings.ContainsAny(got, "\x1b\u202e") || strings.Contains(got, `\u0000`) || strings.Contains(got, `\u202e`) || len(got) > 2500 {
		t.Errorf("not cleaned: %.400s", got)
	}
}

// ---- connections_forget ----

func TestBBCK8ForgetPlansAndNeverRemoves(t *testing.T) {
	f := newBbcFake(t)
	b := f.bridge()
	found := bbcCall(t, b, "connections_forget", `{"kind":"sql","connection":"prod sql"}`)
	if found["found"] != true || found["applied"] != false {
		t.Errorf("found: %v", found)
	}
	missing := bbcCall(t, f.bridge(), "connections_forget", `{"kind":"redis","connection":"Nothing"}`)
	if missing["found"] != false || missing["applied"] != false {
		t.Errorf("missing: %v", missing)
	}
	for _, h := range strings.Split(f.hitList(), ",") {
		if !strings.HasPrefix(h, "GET ") {
			t.Errorf("a non-read request was sent: %s", h)
		}
	}
	for _, args := range []string{`{}`, `{"kind":"sql"}`, `{"connection":"x"}`, `{"kind":"sql","connection":"x","yes":true}`, `{"kind":"x","connection":"x"}`} {
		if _, err := f.bridge().call(context.Background(), "connections_forget", json.RawMessage(args)); Code(err) != CodeInvalidArguments {
			t.Errorf("%s: %v", args, err)
		}
	}
}

// ---- blackbox_get_fix_script ----

func TestBBCK8FixScriptIsTheGoSourceOfTruth(t *testing.T) {
	f := newBbcFake(t)
	for _, tc := range []struct{ args, kind, why string }{
		{`{"kind":"sql"}`, "sql", ""}, {`{"kind":"sql","why":"grant"}`, "sql", statuscards.WhyGrant}, {`{"kind":"sql","why":"stopped"}`, "sql", statuscards.WhyStopped},
		{`{"kind":"redis"}`, "redis", ""}, {`{"kind":"mongo"}`, "mongo", ""},
	} {
		got := bbcCall(t, f.bridge(), "blackbox_get_fix_script", tc.args)
		want, err := statuscards.FixFor(tc.kind, tc.why)
		if err != nil {
			t.Fatal(err)
		}
		if got["script"] != want.Script || got["kind"] != want.Kind || got["why"] != want.Why {
			t.Errorf("%s: %v", tc.args, got)
		}
		if steps, _ := got["steps"].([]any); len(steps) != len(want.Steps) || len(steps) == 0 {
			t.Errorf("%s: steps %v", tc.args, got["steps"])
		}
	}
	if f.count() != 0 {
		t.Errorf("a fix script needs no request: %s", f.hitList())
	}
	for _, args := range []string{`{}`, `{"kind":"oracle"}`, `{"kind":"redis","why":"grant"}`, `{"kind":"sql","why":"x"}`, `{"kind":"sql","password":"x"}`} {
		if _, err := f.bridge().call(context.Background(), "blackbox_get_fix_script", json.RawMessage(args)); Code(err) != CodeInvalidArguments {
			t.Errorf("%s: %v", args, err)
		}
	}
}

// A script holds a placeholder or a prompt where a password goes, never a value that looks like one.
func TestBBCK8FixScriptsHoldNoPasswordShapedValue(t *testing.T) {
	assign := regexp.MustCompile(`(?i)(password|pwd|passwd|secret|token)\s*[:=]\s*['"]?[A-Za-z0-9+/_\-]{6,}`)
	f := newBbcFake(t)
	for _, kind := range statuscards.Kinds {
		got := bbcAnswer(t, f.bridge(), "blackbox_get_fix_script", `{"kind":"`+kind+`"}`)
		for _, m := range assign.FindAllString(got, -1) {
			if !strings.ContainsAny(m, "<>") && !strings.Contains(strings.ToUpper(m), "PLACEHOLDER") && !strings.Contains(strings.ToUpper(m), "YOUR") && !strings.Contains(strings.ToUpper(m), "REPLACE") && !strings.Contains(strings.ToUpper(m), "PROMPT") {
				t.Errorf("%s: a password-shaped value: %q", kind, m)
			}
		}
	}
}

// ---- every tool: scope, rate, catalog ----

var bbcToolArgs = map[string]string{
	"blackbox_check_connection": `{"kind":"sql","connection":"Prod SQL"}`,
	"connections_list":          `{}`,
	"connections_forget":        `{"kind":"sql","connection":"Prod SQL"}`,
	"blackbox_get_fix_script":   `{"kind":"redis"}`,
	"blackbox_doctor":           `{}`,

	"connections_get_grant_script": `{"kind":"sql"}`,
	"connections_check_access":     `{"connection":"Prod SQL"}`,
}

func TestBBCK8ScopedBridgeRefusesTheConnectionTools(t *testing.T) {
	f := newBbcFake(t)
	for name, b := range map[string]*Bridge{"granted sources": f.bridge(WithSources([]string{"s1"})), "empty grant": f.bridge(WithSources(nil))} {
		for tool, args := range bbcToolArgs {
			for _, a := range []string{args, `{}`, `{"nonsense":1}`} {
				_, err := b.call(context.Background(), tool, json.RawMessage(a))
				var ce *CodedError
				if !errors.As(err, &ce) || ce.Wire != WirePermissionRequired || ce.Msg != bbScopeRefused {
					t.Errorf("%s %s: %v", name, tool, err)
				}
			}
		}
	}
	if f.count() != 0 {
		t.Fatalf("the dashboard received %d requests: %s", f.count(), f.hitList())
	}
}

func TestBBCK8SharesTheBlackboxRateLimit(t *testing.T) {
	f := newBbcFake(t)
	b := f.bridge()
	clock := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	b.now = func() time.Time { return clock }
	for i := 0; i < 6; i++ {
		if _, err := b.call(context.Background(), "connections_list", json.RawMessage(`{"kind":"redis"}`)); err != nil {
			t.Fatalf("call %d: %v", i+1, err)
		}
		clock = clock.Add(5 * time.Second)
	}
	before := f.count()
	if _, err := b.call(context.Background(), "blackbox_check_connection", json.RawMessage(bbcToolArgs["blackbox_check_connection"])); Code(err) != CodeBusy || f.count() != before {
		t.Fatalf("the seventh call in a minute: %v, %d requests", err, f.count()-before)
	}
	clock = clock.Add(time.Minute)
	if _, err := b.call(context.Background(), "blackbox_get_fix_script", json.RawMessage(bbcToolArgs["blackbox_get_fix_script"])); err != nil {
		t.Errorf("after a minute: %v", err)
	}
}

// One check is one slot: the list and the check that follow it count as a single call, not two.
func TestBBCK8OneCheckIsOneSlot(t *testing.T) {
	f := newBbcFake(t)
	b := f.bridge()
	clock := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	b.now = func() time.Time { return clock }
	for i := 0; i < 6; i++ {
		if _, err := b.call(context.Background(), "blackbox_check_connection", json.RawMessage(bbcToolArgs["blackbox_check_connection"])); err != nil {
			t.Fatalf("check %d: %v", i+1, err)
		}
		clock = clock.Add(5 * time.Second)
	}
}

func TestBBCK8ToolsAreReadOnlyAndNeverAskForAPassword(t *testing.T) {
	names := map[string]bool{}
	for _, d := range connectionTools() {
		name := d["name"].(string)
		names[name] = true
		ann := d["annotations"].(map[string]any)
		if ann["readOnlyHint"] != true || ann["destructiveHint"] != false || ann["idempotentHint"] != true || ann["openWorldHint"] != false {
			t.Errorf("%s annotations: %v", name, ann)
		}
		desc := d["description"].(string)
		if !strings.Contains(desc, "Never takes, holds or returns a password") {
			t.Errorf("%s does not say it never takes a password", name)
		}
		raw, _ := json.Marshal(d["inputSchema"])
		// The fixed list of check ids a person may name (for example host-service) is not an address or a secret: look at the input names and words, not at that list.
		raw = regexp.MustCompile(`"enum":\[[^\]]*\]`).ReplaceAll(raw, nil)
		if regexp.MustCompile(`(?i)pass|pwd|secret|token|uri|connectionstring|host|savedid|thispc`).Match(raw) {
			t.Errorf("%s has an input that could carry a secret or an address: %s", name, raw)
		}
	}
	for tool := range bbcToolArgs {
		if !names[tool] {
			t.Errorf("%s is not in the catalog", tool)
		}
	}
	if len(connectionTools()) != len(bbcToolArgs) {
		t.Errorf("%d tools, %d expected", len(connectionTools()), len(bbcToolArgs))
	}
}

func TestBBCK8MongoHostIsReadAndTheRestDropped(t *testing.T) {
	for _, tc := range []struct {
		uri  string
		host string
		port int
	}{
		{"mongodb://u:p%40ss@h1:27017/db?x=1", "h1", 27017},
		{"mongodb://u:p@h1:27017,h2:27018/db", "h1", 27017},
		{"mongodb+srv://u:p@cluster.example/db", "cluster.example", 0},
		{"mongodb://[::1]:27017", "::1", 27017},
		{"mongodb://h1", "h1", 0},
		{"h1:27017", "h1", 27017},
		{"", "", 0},
	} {
		host, port := bbcMongoHost(tc.uri)
		if host != tc.host || port != tc.port || strings.Contains(host, "p@ss") {
			t.Errorf("%q: %q %d", tc.uri, host, port)
		}
	}
}

// FID-24: with login, the SQL grant names the recorder's SQL login; a name that cannot be written safely is refused and never echoed.
func TestFID24FixScriptGrantsToTheGivenSQLLogin(t *testing.T) {
	f := newBbcFake(t)
	got := bbcCall(t, f.bridge(), "blackbox_get_fix_script", `{"kind":"sql","login":"blackbox_reader"}`)
	want, err := statuscards.FixForLogin("sql", "", "blackbox_reader")
	if err != nil || got["script"] != want.Script || got["why"] != statuscards.WhyGrant {
		t.Fatalf("%v %v", err, got)
	}
	const hostile = "x]; GRANT CONTROL SERVER TO [x"
	for _, args := range []string{
		`{"kind":"sql","login":"` + hostile + `"}`, `{"kind":"sql","login":"a--b"}`, `{"kind":"sql","why":"stopped","login":"blackbox_reader"}`,
		`{"kind":"redis","login":"blackbox_reader"}`, `{"kind":"sql","login":"` + strings.Repeat("a", 129) + `"}`,
	} {
		_, err := f.bridge().call(context.Background(), "blackbox_get_fix_script", json.RawMessage(args))
		if Code(err) != CodeInvalidArguments || (err != nil && strings.Contains(err.Error(), "CONTROL SERVER")) {
			t.Errorf("%s: %v", args, err)
		}
	}
	if f.count() != 0 {
		t.Errorf("a fix script needs no request: %s", f.hitList())
	}
}

// FID-24: the schema's maxLength counts code points and the rule counts UTF-16 units (sysname), so the description says which one binds.
func TestFID24LoginDescriptionSaysTheLimitCountsUTF16Units(t *testing.T) {
	for _, d := range connectionTools() {
		if d["name"] != "blackbox_get_fix_script" {
			continue
		}
		login := d["inputSchema"].(map[string]any)["properties"].(map[string]any)["login"].(map[string]any)
		desc := login["description"].(string)
		if !strings.Contains(desc, "128 UTF-16 units") || !strings.Contains(desc, "counts twice") {
			t.Fatalf("the login description does not say the 128 limit counts UTF-16 units: %s", desc)
		}
		if login["maxLength"] != 128 {
			t.Fatalf("maxLength changed: %v", login["maxLength"])
		}
		return
	}
	t.Fatal("blackbox_get_fix_script is not in the catalog")
}
