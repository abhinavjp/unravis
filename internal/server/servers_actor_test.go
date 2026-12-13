package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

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

// A pull started from the window names "ui" on every line it writes.
func TestServersActorUIPullStartWritesUI(t *testing.T) {
	s := newSrvEnv(t, false)
	e := s.mustAdd()
	s.svc.pulled = service.Pulled{Result: pull.Result{Bytes: 4, Files: []pull.FileResult{{Name: "a.log", RawBytes: 4, Status: "done"}}}}
	res := s.e.json(http.MethodPost, "/api/servers/"+e.ID+"/pulls", `{"kind":"iis","dir":"C:\\inetpub\\logs"}`)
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
	res := s.e.json(http.MethodPost, "/api/servers/"+e.ID+"/pulls", `{"kind":"iis","dir":"C:\\inetpub\\logs"}`) // started in the window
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
	if got := s.auditRecords()[0]; got.Verb != "pull-start" || got.Actor != remoteaudit.ActorUI {
		t.Fatalf("start line = %+v, want actor ui whatever the client sent", got)
	}
}

// If the audit line cannot be written the pull does not start (the existing rule, kept with an actor on the line).
func TestServersActorFailedAuditStopsPull(t *testing.T) {
	s := newSrvEnv(t, false)
	e := s.mustAdd()
	dir := filepath.Dir(s.auditPath)
	if err := os.Chmod(dir, 0o500); err != nil { //nolint:gosec // test makes a folder read-only
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(dir, 0o700); err != nil { //nolint:gosec // test restores the folder
			t.Error(err)
		}
	})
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
