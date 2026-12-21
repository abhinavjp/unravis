package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/bbsaved"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/casestore"
	"api-audit-explorer/internal/casestore/storetest"
	remoteaudit "api-audit-explorer/internal/remote/audit"
	"api-audit-explorer/internal/remote/pull"
	"api-audit-explorer/internal/remote/registry"
	"api-audit-explorer/internal/remote/saltmaster"
	"api-audit-explorer/internal/remote/service"
	"api-audit-explorer/internal/remote/sshdirect"
	"api-audit-explorer/internal/remote/transport"
)

// Tests of the Servers pages over a real sealed list and a scripted service, so no server, key or network is touched.

const srvSecretSentinel = "SENTINEL-server-password-9f3a"

// fakeSrvSvc scripts the service. Each field is the answer of one method; hold blocks a pull until released.
type fakeSrvSvc struct {
	mu          sync.Mutex
	keys        []sshdirect.HostKey
	keysErr     error
	pinErr      error
	testErr     error
	files       []transport.FileInfo
	browseCalls int
	planErr     error
	pullErr     error
	pulled      service.Pulled
	hold        chan struct{}
	started     chan struct{}
	pulls       []string
	pinned      []string
	lastPlan    pull.Request
	lastMachine string
	pullMachine string
	pullFresh   bool
	machines    []service.MachineView
	machinesErr error
	history     blackbox.ConfigHistory
	historyErr  error
	historyID   string
}

func (f *fakeSrvSvc) HostKeys(context.Context, string) ([]sshdirect.HostKey, error) {
	return f.keys, f.keysErr
}

func (f *fakeSrvSvc) Pin(_ context.Context, _ string, fp string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pinned = append(f.pinned, fp)
	return f.pinErr
}

func (f *fakeSrvSvc) ReplaceKey(context.Context, string, string, string) error { return f.pinErr }

func (f *fakeSrvSvc) Test(_ context.Context, _, machine string) (service.TestResult, error) {
	f.mu.Lock()
	f.lastMachine = machine
	f.mu.Unlock()
	return service.TestResult{Folders: []service.FolderCheck{{Kind: "iis", Path: `C:\inetpub\logs`, OK: true, Files: 3}}}, f.testErr
}

func (f *fakeSrvSvc) Discover(_ context.Context, _, machine string) (service.Discovery, error) {
	f.lastMachine = machine
	return service.Discovery{Machine: machine, Found: true}, f.testErr
}

func (f *fakeSrvSvc) ConfigHistory(_ context.Context, id, machine string) (blackbox.ConfigHistory, error) {
	f.historyID, f.lastMachine = id, machine
	return f.history, f.historyErr
}

func (f *fakeSrvSvc) Browse(context.Context, string, string, string) ([]transport.FileInfo, error) {
	f.browseCalls++
	return f.files, nil
}

func (f *fakeSrvSvc) Plan(_ context.Context, _, _ string, req pull.Request) (pull.Plan, error) {
	f.mu.Lock()
	f.lastPlan = req
	f.mu.Unlock()
	if f.planErr != nil {
		return pull.Plan{Kind: req.Kind, Dir: req.Dir}, f.planErr
	}
	return pull.Plan{Kind: req.Kind, Dir: req.Dir, Bytes: 10, Files: []pull.PlanFile{{Name: "a.log", Size: 10}}}, nil
}

func (f *fakeSrvSvc) Pull(ctx context.Context, id, machine string, req pull.Request, jobID string, progress func(pull.Progress), fresh bool) (service.Pulled, error) {
	f.mu.Lock()
	f.pulls = append(f.pulls, jobID)
	f.pullMachine = machine
	f.pullFresh = fresh
	f.mu.Unlock()
	progress(pull.Progress{
		JobID: jobID, File: "a.log", FilesTotal: 2, FilesDone: 1, JobBytes: 5,
		PlanBytes: 20, BytesDone: 15, BytesPerSec: 2.5, LastDataAt: time.Now().Add(-3 * time.Second),
		Active: []pull.ActiveFile{{Name: "a.log", Bytes: 5, Size: 10}},
	})
	if f.started != nil {
		select {
		case f.started <- struct{}{}:
		default:
		}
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
		if !file.Reused {
			progress(pull.Progress{JobID: jobID, CompletedFile: &file})
		}
	}
	return res, f.pullErr
}

type srvEnv struct {
	t         *testing.T
	e         *caseEnv
	reg       *registry.Store
	bbs       *bbsaved.Store
	svc       *fakeSrvSvc
	staging   string
	auditPath string
}

func newSrvEnv(t *testing.T, withBB bool) *srvEnv { return newSrvEnvPrune(t, withBB, false) }

func newSrvEnvPrune(t *testing.T, withBB, prune bool) *srvEnv {
	t.Helper()
	dir := t.TempDir()
	reg, err := registry.New(filepath.Join(dir, "servers.dat"), storetest.RandomProtector())
	if err != nil {
		t.Fatal(err)
	}
	s := &srvEnv{t: t, reg: reg, svc: &fakeSrvSvc{}, staging: filepath.Join(dir, "pulled"),
		auditPath: filepath.Join(dir, "audit", "servers-audit.jsonl")}
	opts := []Option{WithServers(ServersDeps{Reg: reg, Svc: s.svc, StagingRoot: s.staging, AuditPath: s.auditPath, Prune: prune})}
	if withBB {
		bbs, err := bbsaved.New(filepath.Join(dir, "blackboxes.dat"), storetest.RandomProtector())
		if err != nil {
			t.Fatal(err)
		}
		s.bbs = bbs
		opts = append(opts, WithBlackbox(BlackboxDeps{Store: bbs, Open: func(blackbox.Location, string) blackbox.Source { return nil }}))
	}
	s.e = tagEnv(t, casestore.NewMemory(), &fakeRepository{requestPages: []audit.Page{}}, opts...)
	return s
}

func (s *srvEnv) addBody() string {
	return jb(map[string]any{"name": "web-1", "host": "web-1.example.test", "port": 22, "user": "audit", "os": "windows", "auth": "password", "secret": srvSecretSentinel,
		"transports": []string{"ssh", "blackbox-http"}, "folders": map[string][]string{"iis": {`C:\inetpub\logs`}, "blackbox": {`C:\bb`}}})
}

func (s *srvEnv) mustAdd() registry.Entry {
	s.t.Helper()
	res := s.e.json(http.MethodPost, "/api/servers", s.addBody())
	if res.Code != http.StatusCreated {
		s.t.Fatalf("add = %d %s", res.Code, res.Body)
	}
	var e registry.Entry
	decodeBody(s.t, res, &e)
	return e
}

func srvFailed(t *testing.T, res *httptest.ResponseRecorder, code int, reason string) srvFailure {
	t.Helper()
	var f srvFailure
	decodeBody(t, res, &f)
	if res.Code != code || f.Reason != reason {
		t.Fatalf("got %d reason %q (%s), want %d %q", res.Code, f.Reason, res.Body, code, reason)
	}
	return f
}

func TestServersAddListNeverReturnsSecret(t *testing.T) {
	s := newSrvEnv(t, false)
	e := s.mustAdd()
	if !srvIDRe.MatchString(e.ID) || !e.HasSecret {
		t.Fatalf("added = %+v", e)
	}
	for _, res := range []*httptest.ResponseRecorder{s.e.get("/api/servers"), s.e.json(http.MethodPatch, "/api/servers/"+e.ID, `{"name":"web-one"}`)} {
		if res.Code != http.StatusOK || strings.Contains(res.Body.String(), srvSecretSentinel) {
			t.Fatalf("answer %d leaks or fails: %s", res.Code, res.Body)
		}
	}
	var l srvListAnswer
	decodeBody(t, s.e.get("/api/servers"), &l)
	if len(l.Items) != 1 || l.Items[0].Name != "web-one" {
		t.Fatalf("list = %+v", l)
	}
	if res := s.e.json(http.MethodPost, "/api/servers", s.addBody()); res.Code != http.StatusConflict {
		t.Fatalf("duplicate add = %d %s", res.Code, res.Body)
	}
}

func TestServersAddRefusesBadInput(t *testing.T) {
	s := newSrvEnv(t, false)
	srvFailed(t, s.e.json(http.MethodPost, "/api/servers", `{"name":"x","host":"bad host!","user":"u","os":"windows","auth":"password","secret":"s"}`), http.StatusUnprocessableEntity, "invalid")
	if res := s.e.json(http.MethodPost, "/api/servers", `{"name":"x","extra":1}`); res.Code != http.StatusBadRequest {
		t.Fatalf("unknown field = %d %s", res.Code, res.Body)
	}
}

func TestServersHostKeyFlowAndErrors(t *testing.T) {
	s := newSrvEnv(t, false)
	e := s.mustAdd()
	s.svc.keys = []sshdirect.HostKey{{Algorithm: "ssh-ed25519", Fingerprint: "SHA256:abc"}}
	res := s.e.json(http.MethodPost, "/api/servers/"+e.ID+"/host-keys", "{}")
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), "SHA256:abc") {
		t.Fatalf("host-keys = %d %s", res.Code, res.Body)
	}
	if res := s.e.json(http.MethodPost, "/api/servers/"+e.ID+"/pin", `{"fingerprint":"SHA256:abc"}`); res.Code != http.StatusOK || len(s.svc.pinned) != 1 {
		t.Fatalf("pin = %d %s", res.Code, res.Body)
	}
	cases := []struct {
		err    error
		code   int
		reason string
	}{
		{service.ErrNeedHostKey, 409, "need-host-key"},
		{&sshdirect.HostKeyChanged{Pinned: "SHA256:old", Presented: "SHA256:new"}, 409, "host-key-changed"},
		{sshdirect.ErrSignIn, 502, "sign-in"},
		{sshdirect.ErrUnreachable, 502, "unreachable"},
		{context.DeadlineExceeded, 504, "timeout"},
		{errors.New("secret detail " + srvSecretSentinel), 500, "failed"},
	}
	for _, c := range cases {
		s.svc.testErr = c.err
		res := s.e.json(http.MethodPost, "/api/servers/"+e.ID+"/test", "")
		f := srvFailed(t, res, c.code, c.reason)
		if strings.Contains(res.Body.String(), srvSecretSentinel) {
			t.Fatalf("%s leaks an unknown error: %s", c.reason, res.Body)
		}
		if c.reason == "host-key-changed" && (f.Pinned != "SHA256:old" || f.Presented != "SHA256:new") {
			t.Fatalf("changed key = %+v", f)
		}
		if c.reason == "unreachable" && (!strings.Contains(f.Next, "address and port") || !strings.Contains(f.Next, "VPN or office network")) {
			t.Fatalf("unreachable hint = %q", f.Next)
		}
	}
}

func TestServersBrowseAndPlan(t *testing.T) {
	s := newSrvEnv(t, false)
	e := s.mustAdd()
	s.svc.files = []transport.FileInfo{{Name: "a.log", Size: 4}}
	if res := s.e.json(http.MethodPost, "/api/servers/"+e.ID+"/browse", `{"dir":"C:\\inetpub\\logs"}`); res.Code != http.StatusOK || !strings.Contains(res.Body.String(), "a.log") {
		t.Fatalf("browse = %d %s", res.Code, res.Body)
	}
	res := s.e.json(http.MethodPost, "/api/servers/"+e.ID+"/plan", `{"kind":"iis","dir":"C:\\inetpub\\logs","sinceHours":24}`)
	if res.Code != http.StatusOK || s.svc.lastPlan.Since.IsZero() || s.svc.lastPlan.Kind != "iis" {
		t.Fatalf("plan = %d %s req=%+v", res.Code, res.Body, s.svc.lastPlan)
	}
	records := s.auditRecords()
	if len(records) != 2 {
		t.Fatalf("got %d audit records, want 2", len(records))
	}
	for i, verb := range []string{"browse", "plan"} {
		r := records[i]
		if r.Verb != verb || r.Server != e.ID || r.Path != `C:\inetpub\logs` || r.Transport != "ssh" || r.Outcome != remoteaudit.OK {
			t.Fatalf("unexpected %s audit record: %+v", verb, r)
		}
	}
	s.svc.planErr = pull.ErrPlanTooLarge{Problem: "That is 9 GB. Narrow it."}
	res = s.e.json(http.MethodPost, "/api/servers/"+e.ID+"/plan", `{"kind":"iis","dir":"C:\\inetpub\\logs"}`)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), "Narrow it") {
		t.Fatalf("too large plan = %d %s", res.Code, res.Body)
	}
	srvFailed(t, s.e.json(http.MethodPost, "/api/servers/"+e.ID+"/plan", `{"kind":"iis","dir":"x","sinceHours":-1}`), http.StatusUnprocessableEntity, "invalid")
	s.svc.planErr = transport.ErrNotAllowed
	srvFailed(t, s.e.json(http.MethodPost, "/api/servers/"+e.ID+"/plan", `{"kind":"iis","dir":"C:\\Windows"}`), http.StatusUnprocessableEntity, "not-allowed")
	records = s.auditRecords()
	if r := records[len(records)-1]; r.Outcome != remoteaudit.Refused || r.Reason != transport.ErrNotAllowed.Error() {
		t.Fatalf("unexpected refusal record: %+v", r)
	}
}

func (s *srvEnv) auditRecords() []remoteaudit.Record {
	s.t.Helper()
	body, err := os.ReadFile(s.auditPath)
	if err != nil {
		s.t.Fatal(err)
	}
	if strings.Contains(string(body), srvSecretSentinel) {
		s.t.Fatal("audit file contains the password")
	}
	var records []remoteaudit.Record
	for _, line := range strings.Split(strings.TrimSuffix(string(body), "\n"), "\n") {
		var r remoteaudit.Record
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			s.t.Fatal(err)
		}
		records = append(records, r)
	}
	return records
}

func TestServersAuditReadOnlyDirectoryBlocksBrowse(t *testing.T) {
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
	res := s.e.json(http.MethodPost, "/api/servers/"+e.ID+"/browse", `{"dir":"C:\\inetpub\\logs"}`)
	f := srvFailed(t, res, http.StatusInternalServerError, "failed")
	if f.Error != "Unravis could not write its audit record, so nothing was done." || s.svc.browseCalls != 0 {
		t.Fatalf("error = %q, browse calls = %d", f.Error, s.svc.browseCalls)
	}
}

func TestServersAuditVerify(t *testing.T) {
	s := newSrvEnv(t, false)
	e := s.mustAdd()
	if res := s.e.json(http.MethodPost, "/api/servers/"+e.ID+"/browse", `{"dir":"C:\\inetpub\\logs"}`); res.Code != http.StatusOK {
		t.Fatalf("browse = %d %s", res.Code, res.Body)
	}
	const url = "/api/servers/audit/verify"
	req := httptest.NewRequest(http.MethodGet, url, nil)
	if res := s.e.serve(req); res.Code != http.StatusUnauthorized {
		t.Fatalf("verify without token = %d", res.Code)
	}
	req.Header.Set("X-Audit-Token", testToken)
	req.Header.Set("Origin", "https://example.invalid")
	if res := s.e.serve(req); res.Code != http.StatusForbidden {
		t.Fatalf("verify from another origin = %d", res.Code)
	}
	check := func(wantOK bool, wantRecords, wantBad int) {
		t.Helper()
		res := s.e.get(url)
		var got struct {
			OK                    bool
			Records, FirstBadLine int
		}
		decodeBody(t, res, &got)
		if res.Code != http.StatusOK || got.OK != wantOK || got.Records != wantRecords || got.FirstBadLine != wantBad {
			t.Fatalf("verify = %d %s", res.Code, res.Body)
		}
	}
	check(true, 1, 0)
	body, err := os.ReadFile(s.auditPath)
	if err != nil {
		t.Fatal(err)
	}
	tampered := strings.Replace(string(body), "browse", "browze", 1)
	if err := os.WriteFile(s.auditPath, []byte(tampered), 0o600); err != nil { //nolint:gosec // test file in a temp folder
		t.Fatal(err)
	}
	check(false, 0, 1)
}

func TestServersPullAuditsFileBytesAndHash(t *testing.T) {
	s := newSrvEnv(t, false)
	e := s.mustAdd()
	checksum := strings.Repeat("a", 64)
	s.svc.pulled = service.Pulled{Result: pull.Result{Bytes: 4, ReusedFiles: 1, ReusedBytes: 8, Files: []pull.FileResult{
		{Name: "a.log", RawBytes: 4, SHA256: checksum, Status: "done", Note: srvSecretSentinel},
		{Name: "b.log", OutBytes: 8, Status: "done", Reused: true, ReusedFrom: "old-job"},
	}}}
	res := s.e.json(http.MethodPost, "/api/servers/"+e.ID+"/pulls", `{"kind":"iis","dir":"C:\\inetpub\\logs"}`)
	if res.Code != http.StatusAccepted {
		t.Fatalf("start = %d %s", res.Code, res.Body)
	}
	var v srvJobView
	decodeBody(t, res, &v)
	s.waitJob(e.ID, v.ID, "done")
	records := s.auditRecords()
	if len(records) != 3 || records[0].Verb != "pull-start" || records[2].Verb != "pull-finish" {
		t.Fatalf("unexpected audit records: %+v", records)
	}
	if rec := records[1]; rec.Verb != "read" || rec.Path != `C:\inetpub\logs\a.log` || rec.Bytes != 4 || rec.SHA256 != checksum || rec.Outcome != remoteaudit.OK {
		t.Fatalf("unexpected read record: %+v", rec)
	}
	if rec := records[2]; rec.Bytes != 4 || rec.Reason != "Pull completed. Reused 1 files (8 bytes)." {
		t.Fatalf("unexpected finish record: %+v", rec)
	}
}

func TestServersPullPassesFresh(t *testing.T) {
	s := newSrvEnv(t, false)
	e := s.mustAdd()
	res := s.e.json(http.MethodPost, "/api/servers/"+e.ID+"/pulls", `{"kind":"iis","dir":"C:\\inetpub\\logs","fresh":true}`) // winok: remote Windows path sent as data
	if res.Code != http.StatusAccepted {
		t.Fatalf("start = %d %s", res.Code, res.Body)
	}
	var v srvJobView
	decodeBody(t, res, &v)
	s.waitJob(e.ID, v.ID, "done")
	s.svc.mu.Lock()
	defer s.svc.mu.Unlock()
	if !s.svc.pullFresh {
		t.Fatal("pull service did not receive fresh")
	}
}

func (s *srvEnv) waitJob(id, job, want string) srvJobView {
	s.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		res := s.e.get("/api/servers/" + id + "/pulls/" + job)
		var v srvJobView
		decodeBody(s.t, res, &v)
		if v.State == want {
			return v
		}
		if time.Now().After(deadline) {
			s.t.Fatalf("job stayed %q, want %q (%s)", v.State, want, res.Body)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestSrvJobsRefusesJobIDCollisions(t *testing.T) {
	for _, tc := range []struct {
		name, ownerState, nextServer string
		wantAdd                      bool
	}{
		{"different server, running", "running", "server-b", false},
		{"different server, finished", "done", "server-b", false},
		{"same server, running", "running", "server-a", false},
		{"same server, finished", "done", "server-a", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			jobs := srvJobs{byID: make(map[string]*srvJob)}
			owner := &srvJob{id: "shared", server: "server-a", state: tc.ownerState}
			before := func() error { return nil }
			if added, err := jobs.add(owner, before); err != nil || !added {
				t.Fatal("could not add the original job")
			}
			next := &srvJob{id: owner.id, server: tc.nextServer, state: "running"}
			if got, err := jobs.add(next, before); err != nil || got != tc.wantAdd {
				t.Errorf("add = %t, want %t", got, tc.wantAdd)
			}
			want := owner
			if tc.wantAdd {
				want = next
			}
			if jobs.get(want.server, want.id) != want {
				t.Error("job ID points to the wrong job")
			}
		})
	}
}

func TestServersPullProgressBusyAndCancel(t *testing.T) {
	s := newSrvEnv(t, false)
	e := s.mustAdd()
	s.svc.hold = make(chan struct{})
	s.svc.started = make(chan struct{}, 1)
	res := s.e.json(http.MethodPost, "/api/servers/"+e.ID+"/pulls", `{"kind":"iis","dir":"C:\\inetpub\\logs"}`)
	if res.Code != http.StatusAccepted {
		t.Fatalf("start = %d %s", res.Code, res.Body)
	}
	var v srvJobView
	decodeBody(t, res, &v)
	<-s.svc.started
	if !srvJobRe.MatchString(v.ID) {
		t.Fatalf("job id = %q", v.ID)
	}
	got := s.e.get("/api/servers/" + e.ID + "/pulls/" + v.ID)
	for _, field := range []string{`"filesTotal":2`, `"filesDone":1`, `"filesFailed":0`, `"planBytes":20`, `"bytesDone":15`, `"bytesPerSec":2.5`, `"lastDataAt":`, `"active":[{"name":"a.log","bytes":5,"size":10}]`} {
		if !strings.Contains(got.Body.String(), field) {
			t.Errorf("missing %s in %s", field, got.Body)
		}
	}
	var running srvJobView
	decodeBody(t, got, &running)
	if running.Progress == nil || running.Progress.QuietSeconds < 3 {
		t.Fatalf("running progress: %+v", running.Progress)
	}
	srvFailed(t, s.e.json(http.MethodPost, "/api/servers/"+e.ID+"/pulls", `{"kind":"iis","dir":"x"}`), http.StatusConflict, "busy")
	srvFailed(t, s.e.json(http.MethodDelete, "/api/servers/"+e.ID, ""), http.StatusConflict, "busy")
	if res := s.e.json(http.MethodDelete, "/api/servers/"+e.ID+"/pulls/"+v.ID, ""); res.Code != http.StatusNoContent {
		t.Fatalf("cancel = %d %s", res.Code, res.Body)
	}
	if done := s.waitJob(e.ID, v.ID, "stopped"); done.Failure != nil {
		t.Fatalf("a stop is not a failure: %+v", done.Failure)
	} else if done.StopReason != "user" || done.Progress == nil || done.Progress.QuietSeconds != 0 {
		t.Fatalf("stopped job: %+v, progress: %+v", done, done.Progress)
	}
	if res := s.e.json(http.MethodPost, "/api/servers/"+e.ID+"/pulls", `{"kind":"iis","dir":"x","resume":"../etc"}`); res.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad resume id = %d %s", res.Code, res.Body)
	}
	// Resume carries on under the same id.
	s.svc.hold = nil
	s.svc.pulled = service.Pulled{Result: pull.Result{Files: []pull.FileResult{{Name: "a.log", Status: "done"}}}}
	res = s.e.json(http.MethodPost, "/api/servers/"+e.ID+"/pulls", `{"kind":"iis","dir":"x","resume":"`+v.ID+`"}`)
	if res.Code != http.StatusAccepted {
		t.Fatalf("resume = %d %s", res.Code, res.Body)
	}
	if d := s.waitJob(e.ID, v.ID, "done"); d.Result == nil {
		t.Fatalf("resumed job = %+v", d)
	}
}

func TestServersPullStopAndFileFailureReasons(t *testing.T) {
	s := newSrvEnv(t, false)
	e := s.mustAdd()
	url := "/api/servers/" + e.ID + "/pulls"
	s.svc.pulled = service.Pulled{Result: pull.Result{Interrupted: true, StopReason: "time-limit"}}
	var v srvJobView
	decodeBody(t, s.e.json(http.MethodPost, url, `{"kind":"iis","dir":"x"}`), &v)
	if stopped := s.waitJob(e.ID, v.ID, "stopped"); stopped.StopReason != "time-limit" {
		t.Fatalf("stopped: %+v", stopped)
	}
	s.svc.pulled = service.Pulled{Result: pull.Result{Files: []pull.FileResult{
		{Name: "a.log", Status: "done"}, {Name: "b.log", Status: "failed", Reason: "not-plain-text"},
	}}}
	decodeBody(t, s.e.json(http.MethodPost, url, `{"kind":"iis","dir":"x"}`), &v)
	failed := s.waitJob(e.ID, v.ID, "failed")
	if failed.StopReason != "" || failed.Result == nil || len(failed.Result.Files) != 2 || failed.Result.Files[1].Reason != "not-plain-text" {
		t.Fatalf("failed: %+v, result: %+v", failed, failed.Result)
	}
}

func TestServersPullQuietTimeBeforeFirstData(t *testing.T) {
	j := &srvJob{state: "running", started: time.Now().Add(-4 * time.Second)}
	v := j.view()
	if v.Progress == nil || v.Progress.QuietSeconds < 4 {
		t.Fatalf("progress: %+v", v.Progress)
	}
	raw, err := json.Marshal(v)
	if err != nil || strings.Contains(string(raw), `"lastDataAt"`) || !strings.Contains(string(raw), `"active":[]`) {
		t.Fatalf("view JSON: %s, %v", raw, err)
	}
}

func TestServersPullFailureAndDone(t *testing.T) {
	s := newSrvEnv(t, false)
	e := s.mustAdd()
	s.svc.pullErr = sshdirect.ErrSignIn
	var v srvJobView
	decodeBody(t, s.e.json(http.MethodPost, "/api/servers/"+e.ID+"/pulls", `{"kind":"iis","dir":"x"}`), &v)
	if f := s.waitJob(e.ID, v.ID, "failed"); f.Failure == nil || f.Failure.Reason != "sign-in" {
		t.Fatalf("failed = %+v", f)
	}
	s.svc.pullErr = nil
	s.svc.pulled = service.Pulled{Result: pull.Result{Files: []pull.FileResult{{Name: "a.log", Status: "done"}}}}
	decodeBody(t, s.e.json(http.MethodPost, "/api/servers/"+e.ID+"/pulls", `{"kind":"iis","dir":"x"}`), &v)
	if d := s.waitJob(e.ID, v.ID, "done"); d.Result == nil || len(d.Result.Files) != 1 {
		t.Fatalf("done = %+v", d)
	}
	var l struct {
		Items []srvJobView `json:"items"`
	}
	decodeBody(t, s.e.get("/api/servers/"+e.ID+"/pulls"), &l)
	if len(l.Items) != 2 {
		t.Fatalf("jobs = %d", len(l.Items))
	}
}

func TestServersBlackboxPullIsListed(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("blackbox.ParseLocation only accepts Windows folder paths")
	}
	s := newSrvEnv(t, true)
	e := s.mustAdd()
	folder, err := blackbox.ParseLocation(filepath.Join(t.TempDir(), "bb"))
	if err != nil {
		t.Fatal(err)
	}
	s.svc.pulled = service.Pulled{Result: pull.Result{Files: []pull.FileResult{{Name: "manifest.json", Status: "done"}}}, BlackboxFolder: &folder}
	var v srvJobView
	decodeBody(t, s.e.json(http.MethodPost, "/api/servers/"+e.ID+"/pulls", `{"kind":"blackbox","dir":"C:\\bb"}`), &v)
	deadline := time.Now().Add(5 * time.Second)
	for v.BlackboxID == "" && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
		decodeBody(t, s.e.get("/api/servers/"+e.ID+"/pulls/"+v.ID), &v)
	}
	if !strings.HasPrefix(v.BlackboxID, "bb-") || !strings.Contains(v.BlackboxName, "web-1") {
		t.Fatalf("not listed: %+v", v)
	}
	if list, _ := s.bbs.List(); len(list) != 1 {
		t.Fatalf("blackbox list = %d", len(list))
	}
}

func TestServersJobFileContainment(t *testing.T) {
	s := newSrvEnv(t, false)
	e := s.mustAdd()
	job := "job-0123456789abcdef"
	dir := filepath.Join(s.staging, e.ID, job)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("a.log", "hello")
	write("b.log.part", "half")
	write("b.log.state", "{}")
	write("pull-record.json", "{}")
	outside := filepath.Join(s.staging, "secret.txt")
	if err := os.WriteFile(outside, []byte("outside"), 0o600); err != nil {
		t.Fatal(err)
	}
	base := "/api/servers/" + e.ID + "/pulls/" + job + "/files/"
	if res := s.e.get(base + "a.log"); res.Code != http.StatusOK || res.Body.String() != "hello" ||
		!strings.Contains(res.Header().Get("Content-Disposition"), "attachment") || res.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("file = %d %q %v", res.Code, res.Body, res.Header())
	}
	for _, name := range []string{"b.log.part", "b.log.state", "missing.log", "..%2Fsecret.txt", "..", ".hidden"} {
		if res := s.e.get(base + name); res.Code != http.StatusNotFound {
			t.Fatalf("%s = %d %s", name, res.Code, res.Body)
		}
	}
	if err := os.Symlink(outside, filepath.Join(dir, "link.log")); err == nil {
		if res := s.e.get(base + "link.log"); res.Code != http.StatusNotFound {
			t.Fatalf("symlink served = %d %s", res.Code, res.Body)
		}
	}
	if res := s.e.get("/api/servers/" + e.ID + "/pulls/job-zz/files/a.log"); res.Code != http.StatusNotFound {
		t.Fatalf("bad job id = %d", res.Code)
	}
}

func TestServersRemoveAndSecret(t *testing.T) {
	s := newSrvEnv(t, false)
	e := s.mustAdd()
	if res := s.e.json(http.MethodPut, "/api/servers/"+e.ID+"/secret", jb(map[string]string{"auth": "password", "secret": "new-" + srvSecretSentinel})); res.Code != http.StatusNoContent {
		t.Fatalf("secret = %d %s", res.Code, res.Body)
	}
	if res := s.e.json(http.MethodDelete, "/api/servers/"+e.ID, ""); res.Code != http.StatusNoContent {
		t.Fatalf("remove = %d %s", res.Code, res.Body)
	}
	srvFailed(t, s.e.json(http.MethodDelete, "/api/servers/"+e.ID, ""), http.StatusNotFound, "not-listed")
	if res := s.e.get("/api/servers/not-an-id/pulls"); res.Code != http.StatusNotFound {
		t.Fatalf("bad id = %d", res.Code)
	}
}

func TestServersOffWithoutWiring(t *testing.T) {
	e := tagEnv(t, casestore.NewMemory(), &fakeRepository{})
	if res := e.get("/api/servers"); res.Code == http.StatusOK {
		t.Fatalf("unwired list answered %d", res.Code)
	}
}

func (f *fakeSrvSvc) Machines(context.Context, string) ([]service.MachineView, error) {
	return f.machines, f.machinesErr
}

func TestServersSaltMachinesAndErrors(t *testing.T) {
	s := newSrvEnv(t, false)
	res := s.e.json(http.MethodPost, "/api/servers", jb(map[string]any{"name": "jump-1", "host": "jump.example.test", "port": 22, "user": "audit", "os": "linux", "auth": "password", "secret": srvSecretSentinel,
		"transports": []string{"salt"}, "minionIds": []string{"web-01"}, "saltSudo": true, "folders": map[string][]string{"blackbox": {"/var/log/blackbox"}}}))
	if res.Code != http.StatusCreated {
		t.Fatalf("add salt server = %d %s", res.Code, res.Body)
	}
	var e registry.Entry
	decodeBody(t, res, &e)
	if !e.SaltSudo || len(e.MinionIDs) != 1 {
		t.Fatalf("salt fields lost: %+v", e)
	}
	s.svc.machines = []service.MachineView{{Chosen: true}}
	res = s.e.json(http.MethodPost, "/api/servers/"+e.ID+"/machines", "")
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"machines"`) {
		t.Fatalf("machines = %d %s", res.Code, res.Body)
	}
	s.e.json(http.MethodPost, "/api/servers/"+e.ID+"/test", `{"machine":"web-01"}`)
	if s.svc.lastMachine != "web-01" {
		t.Fatalf("machine not passed to test: %q", s.svc.lastMachine)
	}
	cases := []struct {
		err    error
		code   int
		reason string
	}{
		{service.ErrNeedMachine, 422, "need-machine"},
		{service.ErrMachineNotListed, 422, "machine-not-listed"},
		{service.ErrNoSalt, 422, "no-salt"},
		{saltmaster.ErrOffline, 502, "machine-offline"},
		{saltmaster.ErrMasterCmd, 502, "salt-master"},
	}
	for _, c := range cases {
		s.svc.machinesErr = c.err
		srvFailed(t, s.e.json(http.MethodPost, "/api/servers/"+e.ID+"/machines", ""), c.code, c.reason)
	}
}

func TestServerSourcesRoute(t *testing.T) {
	s := newSrvEnv(t, false)
	path := "/api/servers/srv-0123456789abcdef01234567/sources"
	for _, suffix := range []string{"test", "sources"} {
		p := "/api/servers/srv-0123456789abcdef01234567/" + suffix
		if res := request(s.e.h, http.MethodPost, p, "", false); res.Code != http.StatusUnauthorized {
			t.Errorf("%s unauthenticated = %d", suffix, res.Code)
		}
		if res := s.e.json(http.MethodGet, p, ""); res.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s GET = %d", suffix, res.Code)
		}
	}
	res := s.e.json(http.MethodPost, path, `{"machine":"web-01"}`)
	if res.Code != http.StatusOK || s.svc.lastMachine != "web-01" || !strings.Contains(res.Body.String(), `"found":true`) {
		t.Fatalf("sources = %d %s", res.Code, res.Body)
	}
}

func TestServerConfigHistoryRoute(t *testing.T) {
	s := newSrvEnv(t, false)
	e := s.mustAdd()
	path := "/api/servers/" + e.ID + "/blackbox/config-history?machine=web-01"
	s.svc.history = blackbox.ConfigHistory{Pending: true, Problem: "line 2 was changed", Lines: []blackbox.AuditLine{{Seq: 1}}}
	if res := request(s.e.h, http.MethodGet, path, "", false); res.Code != http.StatusUnauthorized || s.svc.historyID != "" {
		t.Fatalf("unauthenticated GET = %d, service called for %q", res.Code, s.svc.historyID)
	}
	if res := s.e.json(http.MethodPost, path, ""); res.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST = %d", res.Code)
	}
	res := s.e.get(path)
	if res.Code != http.StatusOK || !strings.HasPrefix(res.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("GET = %d %s", res.Code, res.Body)
	}
	want, err := json.Marshal(s.svc.history)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(res.Body.String()) != string(want) || s.svc.historyID != e.ID || s.svc.lastMachine != "web-01" {
		t.Fatalf("GET = %s, server = %q, machine = %q", res.Body, s.svc.historyID, s.svc.lastMachine)
	}
	s.svc.historyErr = service.ErrConfigHistoryFolder
	res = s.e.get(path)
	srvFailed(t, res, http.StatusUnprocessableEntity, "folder-not-allowed")
	if !strings.Contains(res.Body.String(), service.ErrConfigHistoryFolder.Error()) {
		t.Fatalf("missing folder guidance = %s", res.Body)
	}
}

// A save that was made is never answered with 413, however many machines it holds (owner decision D4).
func TestServersWithThousandsOfMachinesSaveAndList(t *testing.T) {
	s := newSrvEnv(t, false)
	ids := make([]string, 2000)
	for i := range ids {
		ids[i] = fmt.Sprintf("minion-%04d%s", i, strings.Repeat("x", 100))
	}
	body := jb(map[string]any{"name": "master", "host": "master.example.test", "port": 22, "user": "audit", "os": "linux", "auth": "password",
		"secret": srvSecretSentinel, "transports": []string{"salt"}, "minionIds": ids[:1000]})
	res := s.e.json(http.MethodPost, "/api/servers", body)
	if res.Code != http.StatusCreated {
		t.Fatalf("add = %d %s", res.Code, res.Body)
	}
	var e registry.Entry
	decodeBody(t, res, &e)
	if res := s.e.json(http.MethodPatch, "/api/servers/"+e.ID, jb(map[string]any{"minionIds": ids})); res.Code != http.StatusOK {
		t.Fatalf("patch = %d", res.Code)
	}
	var l srvListAnswer
	decodeBody(t, s.e.get("/api/servers"), &l)
	if len(l.Items) != 1 || len(l.Items[0].MinionIDs) != len(ids) {
		t.Fatal("not all machines listed")
	}
}

func TestServersPlanAbsoluteWindow(t *testing.T) {
	s := newSrvEnv(t, false)
	e := s.mustAdd()
	url := "/api/servers/" + e.ID + "/plan"
	now := time.Now().UTC().Truncate(time.Second)
	f, to := now.Add(-3*time.Hour), now.Add(-time.Hour)
	body := func(from, to, extra string) string {
		return `{"kind":"iis","dir":"C:\\inetpub\\logs","from":"` + from + `","to":"` + to + `"` + extra + `}`
	}
	// A zone other than UTC is accepted and read as the same instant.
	zone := time.FixedZone("x", 4*3600)
	res := s.e.json(http.MethodPost, url, body(f.In(zone).Format(time.RFC3339), to.In(zone).Format(time.RFC3339), ""))
	if res.Code != http.StatusOK || !s.svc.lastPlan.Since.Equal(f) || !s.svc.lastPlan.Until.Equal(to) {
		t.Fatalf("window = %d %s req=%+v", res.Code, res.Body, s.svc.lastPlan)
	}
	for name, b := range map[string]string{
		"no zone":        body(f.Format("2006-01-02T15:04:05"), to.Format(time.RFC3339), ""),
		"date only":      body(f.Format("2006-01-02"), to.Format(time.RFC3339), ""),
		"to before from": body(to.Format(time.RFC3339), f.Format(time.RFC3339), ""),
		"equal bounds":   body(f.Format(time.RFC3339), f.Format(time.RFC3339), ""),
		"future end":     body(f.Format(time.RFC3339), now.Add(2*time.Hour).Format(time.RFC3339), ""),
		"too long":       body(now.Add(-400*24*time.Hour).Format(time.RFC3339), f.Format(time.RFC3339), ""),
		"only from":      `{"kind":"iis","dir":"x","from":"` + f.Format(time.RFC3339) + `"}`,
		"with hours":     body(f.Format(time.RFC3339), to.Format(time.RFC3339), `,"sinceHours":5`),
	} {
		s.svc.lastPlan = pull.Request{}
		srvFailed(t, s.e.json(http.MethodPost, url, b), http.StatusUnprocessableEntity, "invalid")
		if !s.svc.lastPlan.Since.IsZero() {
			t.Errorf("%s: a plan was asked for anyway", name)
		}
	}
}
