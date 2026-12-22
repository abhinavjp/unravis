package clisrv

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/casestore/sqlite"
	"api-audit-explorer/internal/casestore/storetest"
	"api-audit-explorer/internal/hosts"
	"api-audit-explorer/internal/importer/all"
	remoteaudit "api-audit-explorer/internal/remote/audit"
	dashboard "api-audit-explorer/internal/server"
)

type memAudit struct {
	lines []remoteaudit.Record
	fail  bool
}

func (m *memAudit) Append(r remoteaudit.Record) error {
	if m.fail {
		return errors.New("disk full")
	}
	m.lines = append(m.lines, r)
	return nil
}

func caseWriteHandler(t *testing.T, log CaseAudit) http.Handler {
	t.Helper()
	store, err := sqlite.New(sqlite.Options{Root: t.TempDir(), Protector: storetest.RandomProtector(), MinFreeBytes: -1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	hm, err := hosts.Load(strings.NewReader(`{"version":1,"hosts":[{"label":"web-a","aliases":["web-a.example.test"],"role":"iis","tz":"UTC"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	dash := dashboard.New(audit.NewDemo(time.Now().UTC()), nil, caseToken, false, dashboard.WithCases(store, hm, all.Registry()), dashboard.WithHostsSaver(func(*hosts.Map) error { return nil }))
	return Handler(Deps{Backend: echo(), Internal: NewInternalGET(dash, caseToken), InternalCase: NewInternalCase(dash, caseToken), CaseAudit: log,
		Info: func() Info { return Info{PID: 42, Gen: "133", AppVersion: "1.2.3", Owner: "app"} }, Logf: func(string, ...any) {}})
}

func caseCount(t *testing.T, h http.Handler) int {
	t.Helper()
	l := op(t, h, "cases.list", "")
	if !l.OK {
		t.Fatalf("list: %s", l.Raw)
	}
	return len(l.Data["cases"].([]any))
}

// Create, close and reopen on the real dashboard handler and store: nothing changes without apply, and every change has two audit lines.
func TestCaseWritesOverTheRealDashboardHandler(t *testing.T) {
	log := &memAudit{}
	h := caseWriteHandler(t, log)

	dry := op(t, h, "cases.create", `{"title":"Slow payroll"}`)
	if !dry.OK || dry.Data["applied"] != false || caseCount(t, h) != 0 || len(log.lines) != 0 {
		t.Fatalf("dry create: %s, %d lines", dry.Raw, len(log.lines))
	}
	made := op(t, h, "cases.create", `{"title":"Slow payroll","apply":true}`)
	id, _ := made.Data["id"].(string)
	if !made.OK || made.Data["applied"] != true || id == "" || caseCount(t, h) != 1 {
		t.Fatalf("create: %s", made.Raw)
	}
	arg := `{"id":"` + id + `"`
	if r := op(t, h, "cases.reopen", arg+`,"apply":true}`); r.OK {
		t.Fatalf("reopen of an open case: %s", r.Raw)
	}
	if r := op(t, h, "cases.close", arg+`}`); !r.OK || r.Data["applied"] != false || r.Data["state"] != "open" {
		t.Fatalf("dry close: %s", r.Raw)
	}
	if r := op(t, h, "cases.close", arg+`,"apply":true}`); !r.OK || r.Data["state"] != "closed" {
		t.Fatalf("close: %s", r.Raw)
	}
	if r := op(t, h, "cases.close", arg+`,"apply":true}`); r.OK {
		t.Fatalf("second close: %s", r.Raw)
	}
	if r := op(t, h, "cases.reopen", arg+`,"apply":true}`); !r.OK || r.Data["state"] != "open" {
		t.Fatalf("reopen: %s", r.Raw)
	}
	verbs := []string{}
	for _, l := range log.lines {
		if l.Actor != "cli" || l.Outcome != remoteaudit.OK || strings.Contains(l.Path+l.Reason, "payroll") {
			t.Errorf("audit line: %+v", l)
		}
		verbs = append(verbs, l.Verb)
	}
	want := "case-create-start,case-create-finish,case-close-start,case-close-finish,case-reopen-start,case-reopen-finish"
	if got := strings.Join(verbs, ","); got != want {
		t.Errorf("verbs %s", got)
	}

	log.fail = true
	if r := op(t, h, "cases.create", `{"title":"No log","apply":true}`); r.OK || caseCount(t, h) != 1 {
		t.Errorf("a create without an audit line: %s", r.Raw)
	}
	if r := op(t, h, "cases.close", arg+`,"apply":true}`); r.OK {
		t.Errorf("a close without an audit line: %s", r.Raw)
	}
	if r := op(t, h, "cases.show", arg+`}`); r.Data["closed"] != nil {
		t.Errorf("state after refused writes: %s", r.Raw)
	}
}

func TestImportOverTheRealDashboardHandler(t *testing.T) {
	log := &memAudit{}
	h := caseWriteHandler(t, log)
	id := op(t, h, "cases.create", `{"title":"Import me","apply":true}`).Data["id"].(string)
	log.lines = nil

	dir := t.TempDir()
	body := "#Software: Microsoft Internet Information Services 10.0\n#Version: 1.0\n#Date: 2001-02-03 04:05:00\n" +
		"#Fields: date time s-sitename s-computername s-ip cs-method cs-uri-stem sc-status time-taken\n" +
		"2001-02-03 04:05:01 W3SVC1 web-a.example.test 192.0.2.10 GET /api/v1/orders/1 200 12\n"
	if err := os.WriteFile(filepath.Join(dir, "u_ex010203.log"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.bin"), []byte{0, 1, 2, 3}, 0o600); err != nil {
		t.Fatal(err)
	}
	args := `{"case":"` + id + `","path":` + jsonString(dir)

	check := op(t, h, "import.check", args+`}`)
	if !check.OK || check.Data["applied"] != false || len(log.lines) != 0 {
		t.Fatalf("check: %s", check.Raw)
	}
	results := func(r reply) string {
		out := []string{}
		for _, f := range r.Data["files"].([]any) {
			m := f.(map[string]any)
			out = append(out, m["name"].(string)+"="+m["result"].(string))
		}
		return strings.Join(out, " ")
	}
	if got := results(check); got != "notes.bin=skipped u_ex010203.log=ready" {
		t.Fatalf("check results %s: %s", got, check.Raw)
	}
	if r := op(t, h, "import.check", args+`,"apply":true}`); r.OK {
		t.Fatalf("check with apply: %s", r.Raw)
	}
	run := op(t, h, "import.run", args+`,"apply":true}`)
	if !run.OK || results(run) != "notes.bin=skipped u_ex010203.log=imported" {
		t.Fatalf("run: %s", run.Raw)
	}
	if len(log.lines) != 2 || log.lines[1].Verb != "case-import-finish" || !strings.Contains(log.lines[1].Reason, "imported=1") ||
		log.lines[1].Actor != "cli" || strings.Contains(log.lines[1].Reason+log.lines[1].Path, "u_ex") {
		t.Errorf("audit: %+v", log.lines)
	}
	again := op(t, h, "import.run", args+`,"apply":true}`)
	if !again.OK || results(again) != "notes.bin=skipped u_ex010203.log=duplicate" {
		t.Errorf("again: %s", again.Raw)
	}
	if r := op(t, h, "cases.close", `{"id":"`+id+`","apply":true}`); !r.OK {
		t.Fatalf("close: %s", r.Raw)
	}
	if r := op(t, h, "import.run", args+`,"apply":true}`); r.OK {
		t.Errorf("import into a closed case: %s", r.Raw)
	}
}

// A file that names no computer is filed under --computer; one the list does not hold is added first, as the popup's "add a computer" does.
func TestImportAddsTheNamedComputer(t *testing.T) {
	log := &memAudit{}
	h := caseWriteHandler(t, log)
	id := op(t, h, "cases.create", `{"title":"Errors","apply":true}`).Data["id"].(string)
	log.lines = nil
	file := filepath.Join(t.TempDir(), "httperr1.log")
	body := "#Software: Microsoft HTTP API 2.0\n#Version: 1.0\n#Date: 2001-02-03 04:05:00\n" +
		"#Fields: date time c-ip c-port s-ip s-port cs-version cs-method cs-uri sc-status s-siteid s-reason s-queuename\n" +
		"2001-02-03 04:05:01 192.0.2.1 5000 192.0.2.2 80 HTTP/1.1 GET /api/v1/orders/1 503 1 Timer_ConnectionIdle Pool\n"
	if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	args := `{"case":"` + id + `","path":` + jsonString(file) + `,"computer":"web-new"`
	for _, dry := range []string{"import.check", "import.run"} {
		r := op(t, h, dry, args+`}`)
		if !r.OK || !strings.Contains(string(r.Raw), "computer list") || len(log.lines) != 0 {
			t.Fatalf("%s: %s", dry, r.Raw)
		}
	}
	r := op(t, h, "import.run", args+`,"apply":true}`)
	if !r.OK || !strings.Contains(string(r.Raw), `"result":"imported"`) {
		t.Fatalf("run: %s", r.Raw)
	}
	if len(log.lines) != 2 || !strings.Contains(log.lines[1].Reason, "computer-added=1") || strings.Contains(log.lines[1].Reason, "web-new") {
		t.Errorf("audit: %+v", log.lines)
	}
}

func TestInternalCaseAllowList(t *testing.T) {
	ran := 0
	call := NewInternalCase(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { ran++ }), "t")
	id := strings.Repeat("a", 26)
	for _, c := range [][2]string{
		{"DELETE", "/api/cases/" + id},
		{"POST", "/api/cases/" + id + "/archive"},
		{"POST", "/api/cases/" + id + "/key/unlock"},
		{"GET", "/api/cases/" + id + "/key"},
		{"POST", "/api/cases/" + id + "/imports"},
		{"POST", "/api/cases/" + id + "/imports?async=1&force=1"},
		{"POST", "/api/cases/" + id + "/close?x=1"},
		{"DELETE", "/api/cases/" + id + "/imports/jobs/" + strings.Repeat("0", 32)},
		{"POST", "/api/cases/%2e%2e/close"},
	} {
		if _, _, err := call(context.Background(), c[0], c[1], "", "", nil); err == nil {
			t.Errorf("%s %s was allowed", c[0], c[1])
		}
	}
	if ran != 0 {
		t.Errorf("the handler ran %d times", ran)
	}
}

func jsonString(s string) string { b, _ := json.Marshal(s); return string(b) }

// A case with its own key is refused before any write or log line: the command line never takes a key.
func TestCaseWritesRefuseAKeyedCase(t *testing.T) {
	log := &memAudit{}
	writes := 0
	h := Handler(Deps{CaseAudit: log, Logf: func(string, ...any) {},
		Info: func() Info { return Info{PID: 42, Gen: "133", AppVersion: "1.2.3", Owner: "app"} },
		InternalCase: func(context.Context, string, string, string, string, io.Reader) (int, []byte, error) {
			writes++
			return http.StatusOK, nil, nil
		},
		Internal: func(context.Context, string) (int, []byte, error) {
			return http.StatusOK, []byte(`{"state":"open","title":"Secret","keyLocked":true}`), nil
		},
		Backend: echo()})
	id := strings.Repeat("a", 26)
	for name, args := range map[string]string{"cases.close": `{"id":"` + id + `","apply":true}`, "import.run": `{"case":"` + id + `","path":"x","apply":true}`} {
		if r := op(t, h, name, args); r.OK || r.Error.Code != "CASE_LOCKED" {
			t.Errorf("%s: %s", name, r.Raw)
		}
	}
	if writes != 0 || len(log.lines) != 0 {
		t.Errorf("writes=%d lines=%+v", writes, log.lines)
	}
}

// sentAudit hands every line to the test, so that it can wait for a write that outlives its command.
type sentAudit chan remoteaudit.Record

func (a sentAudit) Append(r remoteaudit.Record) error { a <- r; return nil }

func (a sentAudit) next(t *testing.T) remoteaudit.Record {
	t.Helper()
	select {
	case r := <-a:
		return r
	case <-time.After(30 * time.Second):
		t.Fatal("no audit line")
		return remoteaudit.Record{}
	}
}

func writeServer(t *testing.T) (*server, sentAudit, InternalCase) {
	t.Helper()
	store, err := sqlite.New(sqlite.Options{Root: t.TempDir(), Protector: storetest.RandomProtector(), MinFreeBytes: -1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	hm, err := hosts.Load(strings.NewReader(`{"version":1,"hosts":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	dash := dashboard.New(audit.NewDemo(time.Now().UTC()), nil, caseToken, false, dashboard.WithCases(store, hm, all.Registry()))
	log := make(sentAudit, 16)
	real := NewInternalCase(dash, caseToken)
	return &server{d: Deps{Internal: NewInternalGET(dash, caseToken), InternalCase: real, CaseAudit: log, Now: time.Now}}, log, real
}

// The command gives up (Ctrl+C, deadline) just as the change is saved: the log must still say it was made.
func TestCaseWriteIsLoggedWhenTheCommandStopsAfterTheSave(t *testing.T) {
	s, log, real := writeServer(t)
	var stop context.CancelFunc
	s.d.InternalCase = func(ctx context.Context, method, path, expect, contentType string, body io.Reader) (int, []byte, error) {
		status, resp, err := real(ctx, method, path, expect, contentType, body)
		stop()
		if ctx.Err() != nil {
			return 0, nil, ctx.Err()
		}
		return status, resp, err
	}
	finished := func(verb string) string {
		t.Helper()
		if r := log.next(t); r.Verb != verb+"-start" {
			t.Fatalf("first line: %+v", r)
		}
		r := log.next(t)
		if r.Verb != verb+"-finish" || r.Outcome != remoteaudit.OK {
			t.Fatalf("closing line: %+v", r)
		}
		return r.Path
	}
	// command is the context of one command line call; stop is that call giving up.
	command := func() context.Context {
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		stop = cancel
		return ctx
	}
	_, _ = s.casesCreate(command(), json.RawMessage(`{"title":"Slow payroll","apply":true}`))
	id := finished("case-create")
	for _, move := range []string{"close", "reopen"} {
		_, _ = s.casesMove(command(), move, json.RawMessage(`{"id":"`+id+`","apply":true}`))
		finished("case-" + move)
	}
}

// A reopen that was saved while the case could not be loaded afterwards is logged as made.
func TestReopenedNotOpenedIsLoggedAsApplied(t *testing.T) {
	s, log, real := writeServer(t)
	ctx := context.Background()
	made, e := s.casesCreate(ctx, json.RawMessage(`{"title":"Slow payroll","apply":true}`))
	if e != nil {
		t.Fatal(e.Message)
	}
	arg := json.RawMessage(`{"id":"` + made.(CaseChange).ID + `","apply":true}`)
	if _, e := s.casesMove(ctx, "close", arg); e != nil {
		t.Fatal(e.Message)
	}
	for len(log) > 0 {
		<-log
	}
	s.d.InternalCase = func(c context.Context, method, path, expect, contentType string, body io.Reader) (int, []byte, error) {
		if _, _, err := real(c, method, path, expect, contentType, body); err != nil {
			return 0, nil, err
		}
		return http.StatusInternalServerError, []byte(`{"reason":"reopened-not-opened"}`), nil
	}
	if _, e := s.casesMove(ctx, "reopen", arg); e == nil {
		t.Fatal("the person is told the case could not be opened")
	}
	log.next(t)
	if r := log.next(t); r.Verb != "case-reopen-finish" || r.Outcome != remoteaudit.OK || r.Reason != "reopened-not-opened" {
		t.Fatalf("closing line: %+v", r)
	}
}
