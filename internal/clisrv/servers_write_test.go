package clisrv

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/casestore/storetest"
	"api-audit-explorer/internal/clicore"
	remoteaudit "api-audit-explorer/internal/remote/audit"
	"api-audit-explorer/internal/remote/pull"
	"api-audit-explorer/internal/remote/registry"
	"api-audit-explorer/internal/remote/service"
	dashboard "api-audit-explorer/internal/server"
)

// winok: temp folders and in-memory handlers only. Nothing here reaches a real server: the service is a fake.

const (
	srvA   = "srv-0123456789abcdef01234567"
	jobA   = "job-0123456789abcdef"
	secret = "S3NTINEL-server-value"
)

func TestInternalCallAllowlist(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	var actors []string
	dash := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		seen = append(seen, r.Method+" "+r.URL.RequestURI()+" "+string(b))
		actors = append(actors, remoteaudit.ActorFrom(r.Context()))
		mu.Unlock()
		_, _ = io.WriteString(w, `{}`)
	})
	call := NewInternalCall(dash, caseToken)
	allowed := []struct{ method, path string }{
		{"POST", "/api/servers/" + srvA + "/pulls"},
		{"GET", "/api/servers/" + srvA + "/pulls"},
		{"GET", "/api/servers/" + srvA + "/pulls/" + jobA},
		{"DELETE", "/api/servers/" + srvA + "/pulls/" + jobA},
	}
	for _, a := range allowed {
		if st, _, err := call(context.Background(), a.method, a.path, nil); err != nil || st != 200 {
			t.Errorf("%s %s: %d %v", a.method, a.path, st, err)
		}
	}
	refused := []struct{ method, path string }{
		{"PUT", "/api/servers/" + srvA + "/pulls"},                          // wrong method
		{"PATCH", "/api/servers/" + srvA + "/pulls/" + jobA},                // wrong method
		{"POST", "/api/servers/" + srvA + "/pulls/" + jobA},                 // a job is read or stopped, not posted to
		{"DELETE", "/api/servers/" + srvA + "/pulls"},                       // the whole list is not deleted
		{"GET", "/api/servers/" + srvA + "/pulls/" + jobA + "/files/a.log"}, // a file download is not in the door
		{"GET", "/api/servers/" + srvA + "/pulls?x=1"},                      // a query
		{"GET", "/api/servers/" + srvA + "/pulls/../secret"},                // ..
		{"GET", "/api/servers/" + srvA + "/pulls/%2e%2e/secret"},            // encoded
		{"GET", "/api/servers/" + srvA + "%2fpulls"},                        // encoded slash
		{"GET", "/api/servers/SRV-0123456789ABCDEF01234567/pulls"},          // upper case id
		{"GET", "/api/servers/srv-0123456789abcdef012345678/pulls"},         // 25 characters
		{"GET", "/api/servers/" + srvA + "/pulls/job-x"},                    // short job id
		{"GET", "/api/servers/" + srvA + "/pulls/" + jobA + "/"},            // trailing slash
		{"GET", "/api/servers"},                                             // the list of servers
		{"DELETE", "/api/servers/" + srvA},                                  // removing a server
		{"PUT", "/api/servers/" + srvA + "/secret"},                         // the sign-in secret
		{"POST", "/api/servers/" + srvA + "/pin"},                           // the host key
		{"POST", "/api/servers/" + srvA + "/browse"},                        // not this door
		{"POST", "/api/servers/" + srvA + "/plan"},                          // the plan has its own read operation
		{"GET", "/api/blackbox"},
		{"GET", "//api/servers/" + srvA + "/pulls"},
		{"GET", "http://x/api/servers/" + srvA + "/pulls"},
		{"GET", ""},
	}
	for _, r := range refused {
		if _, _, err := call(context.Background(), r.method, r.path, nil); err == nil {
			t.Errorf("%s %q was allowed", r.method, r.path)
		}
	}
	if len(seen) != 4 {
		t.Errorf("the handler saw %d requests, want 4: %v", len(seen), seen)
	}
	for _, a := range actors {
		if a != remoteaudit.ActorCLI {
			t.Errorf("a request carried the actor %q, want cli", a)
		}
	}
	boom := NewInternalCall(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("x") }), caseToken)
	if _, _, err := boom(context.Background(), "GET", "/api/servers/"+srvA+"/pulls", nil); err == nil {
		t.Error("a panic was not turned into an error")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := call(ctx, "GET", "/api/servers/"+srvA+"/pulls", nil); err == nil {
		t.Error("a cancelled call ran")
	}
}

// ---- the real dashboard handler over a real sealed list and a fake service ----

type fakeService struct {
	dashboard.ServersService // every method that is not overridden panics: a pull must not reach anything else
	mu                       sync.Mutex
	pulled                   service.Pulled
	hold                     chan struct{}
	started                  chan struct{}
	requests                 []pull.Request
	resumes                  []string
}

func (f *fakeService) Plan(_ context.Context, _, _ string, req pull.Request) (pull.Plan, error) {
	return pull.Plan{Kind: req.Kind, Dir: req.Dir, Bytes: 10, Files: []pull.PlanFile{{Name: "a.log", Size: 10}}}, nil
}

func (f *fakeService) Pull(ctx context.Context, id, _ string, req pull.Request, jobID string, progress func(pull.Progress), _ bool) (service.Pulled, error) {
	f.mu.Lock()
	f.requests = append(f.requests, req)
	f.resumes = append(f.resumes, jobID)
	f.mu.Unlock()
	progress(pull.Progress{JobID: jobID, File: "a.log", FilesTotal: 1, PlanBytes: 10, BytesDone: 4})
	if f.started != nil {
		f.started <- struct{}{}
	}
	if f.hold != nil {
		select {
		case <-f.hold:
		case <-ctx.Done():
			return service.Pulled{Result: pull.Result{JobID: jobID, Server: id, Interrupted: true}}, ctx.Err()
		}
	}
	res := f.pulled
	res.JobID, res.Server, res.Kind = jobID, id, req.Kind
	for _, file := range res.Files {
		progress(pull.Progress{JobID: jobID, CompletedFile: &file})
	}
	return res, nil
}

type realEnv struct {
	t         *testing.T
	dash      http.Handler
	call      InternalCall
	svc       *fakeService
	auditPath string
	id        string
}

func newRealEnv(t *testing.T) *realEnv {
	t.Helper()
	dir := t.TempDir()
	reg, err := registry.New(filepath.Join(dir, "servers.dat"), storetest.RandomProtector())
	if err != nil {
		t.Fatal(err)
	}
	e, err := reg.Add(registry.AddInput{Name: "web-1", Host: "web-1.example.test", Port: 22, User: "audit", OS: "windows", Auth: "password", Secret: secret,
		Transports: []string{"ssh"}, Folders: map[string][]string{"iis": {`C:\inetpub\logs`}}})
	if err != nil {
		t.Fatal(err)
	}
	svc := &fakeService{}
	env := &realEnv{t: t, svc: svc, id: e.ID, auditPath: filepath.Join(dir, "audit", "servers-audit.jsonl")}
	env.dash = dashboard.New(audit.NewDemo(time.Now().UTC()), nil, caseToken, false,
		dashboard.WithServers(dashboard.ServersDeps{Reg: reg, Svc: svc, StagingRoot: filepath.Join(dir, "pulled"), AuditPath: env.auditPath}))
	env.call = NewInternalCall(env.dash, caseToken)
	return env
}

func (e *realEnv) run(opName string, args map[string]any) (any, *clicore.Error) {
	e.t.Helper()
	raw, err := json.Marshal(args)
	if err != nil {
		e.t.Fatal(err)
	}
	return RunServersWrite(context.Background(), e.call, opName, raw)
}

func (e *realEnv) wait(job, want string) PullJob {
	e.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		got, err := e.run("servers.pull.status", map[string]any{"id": e.id, "job": job})
		if err != nil {
			e.t.Fatalf("status: %v", err.Message)
		}
		if j := got.(PullJob); j.State == want {
			return j
		}
		if time.Now().After(deadline) {
			e.t.Fatalf("job stayed %q, want %q", got.(PullJob).State, want)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (e *realEnv) records() []remoteaudit.Record {
	e.t.Helper()
	body, err := os.ReadFile(e.auditPath)
	if err != nil {
		e.t.Fatal(err)
	}
	if strings.Contains(string(body), secret) {
		e.t.Fatal("the audit file holds the sign-in secret")
	}
	var out []remoteaudit.Record
	for _, line := range strings.Split(strings.TrimSuffix(string(body), "\n"), "\n") {
		var r remoteaudit.Record
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

// TestPullApplyWritesAuditActorCLI is the real path of the door: the real dashboard route, a real sealed list and a real audit file; only the
// copy itself is a fake. Every line the pull writes names "cli", and the chain still verifies.
func TestPullApplyWritesAuditActorCLI(t *testing.T) {
	e := newRealEnv(t)
	sum := strings.Repeat("a", 64)
	e.svc.pulled = service.Pulled{Result: pull.Result{Bytes: 4, Files: []pull.FileResult{{Name: "a.log", RawBytes: 4, OutBytes: 4, SHA256: sum, Verified: true, Status: "done"}}}}
	got, err := e.run("servers.pull", map[string]any{"id": e.id, "kind": "iis", "dir": `C:\inetpub\logs`, "sinceHours": 24})
	if err != nil {
		t.Fatalf("pull: %s", err.Message)
	}
	started := got.(PullJob)
	if !srvJobRE.MatchString(started.ID) || started.State != "running" && started.State != "done" {
		t.Fatalf("started = %+v", started)
	}
	done := e.wait(started.ID, "done")
	if done.Result == nil || len(done.Result.Files) != 1 || done.Result.Files[0].SHA256 != sum || !done.Result.Files[0].Verified {
		t.Fatalf("done = %+v", done.Result)
	}
	var verbs []string
	for _, r := range e.records() {
		verbs = append(verbs, r.Verb+":"+r.Actor)
	}
	if strings.Join(verbs, ",") != "pull-start:cli,read:cli,pull-finish:cli" {
		t.Fatalf("audit lines = %v", verbs)
	}
	if n, verr := remoteaudit.Verify(e.auditPath); n != 3 || verr != nil {
		t.Fatalf("verify = %d %v", n, verr)
	}
	// The same job listed.
	list, lerr := e.run("servers.pulls", map[string]any{"id": e.id})
	if lerr != nil {
		t.Fatal(lerr.Message)
	}
	if b, _ := json.Marshal(list); !strings.Contains(string(b), started.ID) || strings.Contains(string(b), `"files"`) {
		t.Fatalf("the list is a summary: %s", b)
	}
}

func TestPullResumeAndStop(t *testing.T) {
	e := newRealEnv(t)
	e.svc.hold = make(chan struct{})
	e.svc.started = make(chan struct{}, 1)
	got, err := e.run("servers.pull", map[string]any{"id": e.id, "kind": "iis", "dir": `C:\inetpub\logs`})
	if err != nil {
		t.Fatal(err.Message)
	}
	job := got.(PullJob).ID
	<-e.svc.started
	if _, busy := e.run("servers.pull", map[string]any{"id": e.id, "kind": "iis", "dir": `C:\inetpub\logs`}); busy == nil || busy.Code != clicore.CodeOwnerBusy {
		t.Fatalf("a second pull on the same server = %+v, want OWNER_BUSY", busy)
	}
	if _, derr := e.run("servers.pull.discard", map[string]any{"id": e.id, "job": job}); derr != nil {
		t.Fatal(derr.Message)
	}
	stopped := e.wait(job, "stopped")
	if stopped.StopReason != "user" {
		t.Fatalf("stopped = %+v", stopped)
	}
	// Resume carries on under the same id.
	e.svc.hold, e.svc.started = nil, nil
	e.svc.pulled = service.Pulled{Result: pull.Result{Files: []pull.FileResult{{Name: "a.log", Status: "done"}}}}
	if _, rerr := e.run("servers.pull", map[string]any{"id": e.id, "kind": "iis", "dir": `C:\inetpub\logs`, "resume": job}); rerr != nil {
		t.Fatal(rerr.Message)
	}
	e.wait(job, "done")
	var verbs []string
	for _, r := range e.records() {
		if r.Verb != "read" {
			verbs = append(verbs, r.Verb+":"+r.Actor)
		}
	}
	if got := strings.Join(verbs, ","); got != "pull-start:cli,pull-cancel:cli,pull-finish:cli,pull-start:cli,pull-finish:cli" {
		t.Fatalf("audit lines = %s", got)
	}
}

// ---- the answers, with a scripted dashboard ----

func scripted(status int, body string, seen *[]string) InternalCall {
	return func(_ context.Context, method, path string, b []byte) (int, []byte, error) {
		*seen = append(*seen, method+" "+path+" "+string(b))
		return status, []byte(body), nil
	}
}

func TestPullDryRunCallsNothingAndBadArgsNeverReachTheRoute(t *testing.T) {
	var seen []string
	call := scripted(200, `{}`, &seen)
	bad := []struct{ op, args string }{
		{"servers.pull", `{"id":"srv-x","kind":"iis","dir":"C:\\a"}`},
		{"servers.pull", `{"id":"` + srvA + `","kind":"nope","dir":"C:\\a"}`},
		{"servers.pull", `{"id":"` + srvA + `","kind":"iis","dir":""}`},
		{"servers.pull", `{"id":"` + srvA + `","kind":"iis","dir":"C:\\a\nb"}`},
		{"servers.pull", `{"id":"` + srvA + `","kind":"iis","dir":"C:\\a","sinceHours":9000}`},
		{"servers.pull", `{"id":"` + srvA + `","kind":"iis","dir":"C:\\a","resume":"../etc"}`},
		{"servers.pull", `{"id":"` + srvA + `","kind":"iis","dir":"C:\\a","machine":"a b"}`},
		{"servers.pull", `{"id":"` + srvA + `","kind":"iis","dir":"C:\\a","actor":"cli"}`},
		{"servers.pull", `{"id":"` + srvA + `","kind":"iis","dir":"C:\\a","password":"x"}`},
		{"servers.pull.status", `{"id":"` + srvA + `","job":"job-x"}`},
		{"servers.pull.discard", `{"id":"` + srvA + `","job":"../../x"}`},
		{"servers.pulls", `{"id":"` + srvA + `","extra":1}`},
		{"servers.nothing", `{}`},
	}
	for _, b := range bad {
		if _, err := RunServersWrite(context.Background(), call, b.op, json.RawMessage(b.args)); err == nil {
			t.Errorf("%s %s was accepted", b.op, b.args)
		}
	}
	if len(seen) != 0 {
		t.Fatalf("a bad request reached the route: %v", seen)
	}
	if _, err := RunServersWrite(context.Background(), nil, "servers.pulls", json.RawMessage(`{"id":"`+srvA+`"}`)); err == nil || err.Code != clicore.CodeEndpointUnavailable {
		t.Fatalf("no door = %+v", err)
	}
}

func TestPullFixedErrorsNeverEchoTheAnswer(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
		code   clicore.Code
	}{
		{409, `{"error":"` + secret + `","reason":"busy"}`, clicore.CodeOwnerBusy},
		{404, `{"error":"` + secret + `","reason":"not-listed"}`, clicore.CodeNotFound},
		{409, `{"error":"` + secret + `","reason":"host-key-changed","pinned":"SHA256:aaa","presented":"SHA256:bbb"}`, clicore.CodeUpstreamUnavailable},
		{422, `{"error":"` + secret + `","reason":"invalid"}`, clicore.CodeInvalidArgument},
		{500, `{"error":"` + secret + `","reason":"something-new"}`, clicore.CodeInternal},
		{429, `not json ` + secret, clicore.CodeOwnerBusy},
	} {
		var seen []string
		_, err := RunServersWrite(context.Background(), scripted(tc.status, tc.body, &seen), "servers.pull", json.RawMessage(`{"id":"`+srvA+`","kind":"iis","dir":"C:\\a"}`))
		if err == nil || err.Code != tc.code {
			t.Errorf("status %d: %+v, want %s", tc.status, err, tc.code)
			continue
		}
		if b, _ := json.Marshal(err); strings.Contains(string(b), secret) || strings.Contains(string(b), "SHA256") {
			t.Errorf("the answer was copied into the error: %s", b)
		}
	}
}

// TestPullStatusFieldAllowList: a field the dashboard adds later, a path on this PC and control text in a file name never reach the output.
func TestPullStatusFieldAllowList(t *testing.T) {
	var files []string
	for i := 0; i < 250; i++ {
		files = append(files, `{"name":"f`+itoa(i)+`.log","status":"done","rawBytes":1,"outBytes":1,"verified":true,"serverDigest":"`+secret+`","outName":"C:\\Users\\me\\x"}`)
	}
	body := `{"id":"` + jobA + `","server":"` + srvA + `","kind":"iis","dir":"C:\\inetpub\\logs","state":"done","started":"2026-12-13T10:00:00Z","blackboxId":"bb-1",` +
		`"progress":{"file":"a.log\u001b[31m","filesTotal":250,"filesDone":250,"planBytes":250,"bytesDone":250,"active":[]},` +
		`"result":{"jobId":"` + jobA + `","stagedAt":"C:\\Users\\me\\AppData\\Local\\Unravis\\pulled","bytesCopied":250,"files":[` + strings.Join(files, ",") + `,` +
		`{"name":"evil\u001b]0;pwn\u0007name.log\n","status":"failed","reason":"x"}],"skipped":[{"name":"s.log","reason":"too big"}]}}`
	var seen []string
	got, err := RunServersWrite(context.Background(), scripted(200, body, &seen), "servers.pull.status", json.RawMessage(`{"id":"`+srvA+`","job":"`+jobA+`"}`))
	if err != nil {
		t.Fatal(err.Message)
	}
	b, _ := json.Marshal(got)
	out := string(b)
	for _, bad := range []string{secret, "stagedAt", "Users", "outName", "serverDigest", "blackboxId", "\\u001b", "\\u0007", "\\n"} {
		if strings.Contains(out, bad) {
			t.Errorf("the output holds %q: %s", bad, out)
		}
	}
	j := got.(PullJob)
	if j.Result == nil || j.Result.FileCount != 251 || len(j.Result.Files) != 200 || !j.Result.Truncated || j.Result.SkippedCount != 1 {
		t.Fatalf("result = %+v", j.Result)
	}
	if len(seen) != 1 || seen[0] != "GET /api/servers/"+srvA+"/pulls/"+jobA+" " {
		t.Fatalf("calls = %v", seen)
	}
}

// The pull operations never use the MCP backend, and the gate denies every other surface.
func TestPullOpsNeverUseTheBackend(t *testing.T) {
	var mu sync.Mutex
	var called []string
	backend := fakeBackend{func(_ context.Context, tool string, _ json.RawMessage) (any, *clicore.Error) {
		mu.Lock()
		called = append(called, tool)
		mu.Unlock()
		return map[string]any{}, nil
	}}
	var seen []string
	h := Handler(Deps{Backend: backend, InternalCall: scripted(202, `{"id":"`+jobA+`","server":"`+srvA+`","kind":"iis","dir":"C:\\a","state":"running"}`, &seen),
		Info: func() Info { return Info{PID: 42, Gen: "133", AppVersion: "1.2.3", Owner: "app"} }, Logf: func(string, ...any) {}})
	r := op(t, h, "servers.pull", `{"id":"`+srvA+`","kind":"iis","dir":"C:\\a"}`)
	if !r.OK || r.Data["id"] != jobA {
		t.Fatalf("pull through the handler: %s", r.Raw)
	}
	if len(called) != 0 {
		t.Fatalf("the MCP backend was called: %v", called)
	}
	if len(seen) != 1 || !strings.HasPrefix(seen[0], "POST /api/servers/"+srvA+"/pulls ") {
		t.Fatalf("calls = %v", seen)
	}
}

// A stop that races the end of the pull gets the app's 409 "not-running": the command line says so in its own words.
func TestPullFailureNotRunning(t *testing.T) {
	e := pullFailure(http.StatusConflict, []byte(`{"error":"C:\\secret\\path","reason":"not-running"}`))
	if e.Code != clicore.CodeInvalidArgument || !strings.Contains(e.Message, "not running any more") || strings.Contains(e.Message, "secret") {
		t.Fatalf("error = %+v", e)
	}
}
