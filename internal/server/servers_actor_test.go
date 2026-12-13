package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
	remoteaudit "api-audit-explorer/internal/remote/audit"
	"api-audit-explorer/internal/remote/pull"
	"api-audit-explorer/internal/remote/service"
)

// serveAs sends a request the way the command line's in-process door does: the actor rides in the Go context.
func (s *srvEnv) serveAs(actor, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(remoteaudit.WithActor(context.Background(), actor))
	req.Header.Set("X-Audit-Token", testToken)
	req.Header.Set("Content-Type", "application/json")
	return s.e.serve(req)
}

func actorsOf(recs []remoteaudit.Record) []string {
	out := make([]string, len(recs))
	for i, r := range recs {
		out[i] = r.Verb + ":" + r.Actor
	}
	return out
}

// A pull started from the window (a browser marks its own page requests Sec-Fetch-Site: same-origin) names "ui" on every line it writes.
func TestServersActorUIPullStartWritesUI(t *testing.T) {
	s := newSrvEnv(t, false)
	e := s.mustAdd()
	s.svc.pulled = service.Pulled{Result: pull.Result{Bytes: 4, Files: []pull.FileResult{{Name: "a.log", RawBytes: 4, Status: "done"}}}}
	req := httptest.NewRequest(http.MethodPost, "/api/servers/"+e.ID+"/pulls", strings.NewReader(`{"kind":"iis","dir":"C:\\inetpub\\logs"}`))
	req.Header.Set("X-Audit-Token", testToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	res := s.e.serve(req)
	var v srvJobView
	decodeBody(t, res, &v)
	s.waitJob(e.ID, v.ID, "done")
	for _, r := range s.auditRecords() {
		if r.Actor != remoteaudit.ActorUI {
			t.Fatalf("a window pull wrote %+v, want actor ui on every line: %v", r, actorsOf(s.auditRecords()))
		}
	}
}

// A pull the command line's door starts names "cli" on the start line, the file-read line and the finish line, and a stop from the same
// door names "cli" on the cancel line. The plan line it asks for before leaves the actor empty: the dashboard cannot tell who asked.
func TestServersActorCLIPullWritesCLI(t *testing.T) {
	s := newSrvEnv(t, false)
	e := s.mustAdd()
	s.svc.pulled = service.Pulled{Result: pull.Result{Bytes: 4, Files: []pull.FileResult{{Name: "a.log", RawBytes: 4, Status: "done"}}}}
	res := s.serveAs(remoteaudit.ActorCLI, http.MethodPost, "/api/servers/"+e.ID+"/pulls", `{"kind":"iis","dir":"C:\\inetpub\\logs"}`)
	if res.Code != http.StatusAccepted {
		t.Fatalf("start = %d %s", res.Code, res.Body)
	}
	var v srvJobView
	decodeBody(t, res, &v)
	s.waitJob(e.ID, v.ID, "done")
	want := []string{"pull-start:cli", "read:cli", "pull-finish:cli"}
	if got := actorsOf(s.auditRecords()); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("audit lines = %v, want %v", got, want)
	}
}

func TestServersActorCancelNamesWhoStopped(t *testing.T) {
	s := newSrvEnv(t, false)
	e := s.mustAdd()
	s.svc.hold = make(chan struct{})
	s.svc.started = make(chan struct{}, 1)
	req := httptest.NewRequest(http.MethodPost, "/api/servers/"+e.ID+"/pulls", strings.NewReader(`{"kind":"iis","dir":"C:\\inetpub\\logs"}`)) // started in the window
	req.Header.Set("X-Audit-Token", testToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	res := s.e.serve(req)
	var v srvJobView
	decodeBody(t, res, &v)
	<-s.svc.started
	if res := s.serveAs(remoteaudit.ActorCLI, http.MethodDelete, "/api/servers/"+e.ID+"/pulls/"+v.ID, ""); res.Code != http.StatusNoContent {
		t.Fatalf("cancel = %d %s", res.Code, res.Body)
	}
	s.waitJob(e.ID, v.ID, "stopped")
	got := actorsOf(s.auditRecords())
	if got[0] != "pull-start:ui" || got[1] != "pull-cancel:cli" || got[len(got)-1] != "pull-finish:ui" {
		t.Fatalf("audit lines = %v: the stop names who stopped, the start and the finish name who started", got)
	}
}

// A client cannot choose its own label: no header, query or body field reaches the actor.
func TestServersActorNoHeaderHonoured(t *testing.T) {
	s := newSrvEnv(t, false)
	e := s.mustAdd()
	s.svc.pulled = service.Pulled{Result: pull.Result{Files: []pull.FileResult{{Name: "a.log", Status: "done"}}}}
	// A body field is not an actor either: the route does not know the field and refuses the request.
	if res := s.e.json(http.MethodPost, "/api/servers/"+e.ID+"/pulls", `{"kind":"iis","dir":"C:\\inetpub\\logs","actor":"cli"}`); res.Code != http.StatusBadRequest {
		t.Fatalf("a body with an actor field = %d %s", res.Code, res.Body)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/servers/"+e.ID+"/pulls?actor=cli", strings.NewReader(`{"kind":"iis","dir":"C:\\inetpub\\logs"}`))
	req.Header.Set("X-Audit-Token", testToken)
	req.Header.Set("Content-Type", "application/json")
	for _, h := range []string{"X-Unravis-Actor", "X-Actor", "Actor", "User-Agent"} {
		req.Header.Set(h, "cli")
	}
	res := s.e.serve(req)
	if res.Code != http.StatusAccepted {
		t.Fatalf("start = %d %s", res.Code, res.Body)
	}
	var v srvJobView
	decodeBody(t, res, &v)
	s.waitJob(e.ID, v.ID, "done")
	if got := s.auditRecords()[0]; got.Verb != "pull-start" || got.Actor != remoteaudit.ActorHTTP {
		t.Fatalf("start line = %+v, want actor http whatever the client sent", got)
	}
}

// If the audit line cannot be written the pull does not start (the existing rule, kept with an actor on the line).
func TestServersActorFailedAuditStopsPull(t *testing.T) {
	s := newSrvEnv(t, false)
	e := s.mustAdd()
	// A folder where the log file should be: the audit line cannot be written on any system.
	if err := os.RemoveAll(s.auditPath); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(s.auditPath, 0o700); err != nil {
		t.Fatal(err)
	}
	res := s.serveAs(remoteaudit.ActorCLI, http.MethodPost, "/api/servers/"+e.ID+"/pulls", `{"kind":"iis","dir":"C:\\inetpub\\logs"}`)
	if res.Code == http.StatusAccepted {
		t.Fatalf("a pull started with no audit line: %s", res.Body)
	}
	s.svc.mu.Lock()
	defer s.svc.mu.Unlock()
	if len(s.svc.pulls) != 0 {
		t.Fatalf("the service was asked to pull: %v", s.svc.pulls)
	}
}

// A request with no in-process actor is named "ui" only when the browser's own same-origin marker is on it; without the marker it is
// "http", which does not claim to be the window. Neither a header nor a query chooses the label.
func TestServersActorWithoutMarkerIsHTTP(t *testing.T) {
	s := newSrvEnv(t, false)
	e := s.mustAdd()
	s.svc.pulled = service.Pulled{Result: pull.Result{Files: []pull.FileResult{{Name: "a.log", Status: "done"}}}}
	start := func(site string) srvJobView {
		req := httptest.NewRequest(http.MethodPost, "/api/servers/"+e.ID+"/pulls", strings.NewReader(`{"kind":"iis","dir":"C:\\inetpub\\logs"}`))
		req.Header.Set("X-Audit-Token", testToken)
		req.Header.Set("Content-Type", "application/json")
		if site != "" {
			req.Header.Set("Sec-Fetch-Site", site)
		}
		res := s.e.serve(req)
		if res.Code != http.StatusAccepted {
			t.Fatalf("start = %d %s", res.Code, res.Body)
		}
		var v srvJobView
		decodeBody(t, res, &v)
		s.waitJob(e.ID, v.ID, "done")
		return v
	}
	for _, c := range []struct{ site, want string }{{"", remoteaudit.ActorHTTP}, {"none", remoteaudit.ActorHTTP}, {"cross-site", remoteaudit.ActorHTTP}, {"same-origin", remoteaudit.ActorUI}} {
		start(c.site)
		recs := s.auditRecords()
		first := recs[len(recs)-3] // pull-start, read, pull-finish
		if first.Verb != "pull-start" || first.Actor != c.want {
			t.Fatalf("Sec-Fetch-Site %q: start line = %+v, want actor %s", c.site, first, c.want)
		}
	}
}

// Stopping a pull that is not running is a 409 "not-running" and writes no audit line.
func TestServersCancelNotRunningWritesNoAudit(t *testing.T) {
	s := newSrvEnv(t, false)
	e := s.mustAdd()
	s.svc.pulled = service.Pulled{Result: pull.Result{Files: []pull.FileResult{{Name: "a.log", Status: "done"}}}}
	var v srvJobView
	decodeBody(t, s.e.json(http.MethodPost, "/api/servers/"+e.ID+"/pulls", `{"kind":"iis","dir":"C:\\inetpub\\logs"}`), &v)
	s.waitJob(e.ID, v.ID, "done")
	before := len(s.auditRecords())
	srvFailed(t, s.serveAs(remoteaudit.ActorCLI, http.MethodDelete, "/api/servers/"+e.ID+"/pulls/"+v.ID, ""), http.StatusConflict, "not-running")
	srvFailed(t, s.e.json(http.MethodDelete, "/api/servers/"+e.ID+"/pulls/"+v.ID, ""), http.StatusConflict, "not-running")
	if after := len(s.auditRecords()); after != before {
		t.Fatalf("a stop of a finished pull wrote %d audit lines", after-before)
	}
	if got := s.e.get("/api/servers/" + e.ID + "/pulls/" + v.ID); !strings.Contains(got.Body.String(), `"state":"done"`) || strings.Contains(got.Body.String(), `"stopReason":"user"`) {
		t.Fatalf("a refused stop changed the job: %s", got.Body)
	}
}

// The note of a pull whose recording could not be added to the Blackbox list is fixed text: the error names a path on this PC.
func TestServersBlackboxNoteHasNoErrorText(t *testing.T) {
	s := newSrvEnv(t, true)
	e := s.mustAdd()
	secretPath := `C:\Users\someone\AppData\pulled\job-secret`
	s.svc.pulled = service.Pulled{Result: pull.Result{Files: []pull.FileResult{{Name: "a.log", Status: "done"}}}, BlackboxFolder: &blackbox.Location{}}
	var v srvJobView
	decodeBody(t, s.e.json(http.MethodPost, "/api/servers/"+e.ID+"/pulls", `{"kind":"blackbox","dir":"C:\\bb"}`), &v)
	done := s.waitJob(e.ID, v.ID, "done")
	deadline := time.Now().Add(3 * time.Second)
	for done.BlackboxNote == "" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
		done = s.waitJob(e.ID, v.ID, "done")
	}
	if !strings.Contains(done.BlackboxNote, "could not be added to the Blackbox list") || strings.Contains(done.BlackboxNote, ":") || strings.Contains(done.BlackboxNote, secretPath) || strings.Contains(done.BlackboxNote, "invalid") {
		t.Fatalf("blackbox note = %q", done.BlackboxNote)
	}
}
