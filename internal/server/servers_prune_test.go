package server

import (
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsaved"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/remote/pull"
	"api-audit-explorer/internal/remote/service"
)

const (
	prunedJobOld = "job-00000000000000a1"
	prunedJobBB  = "job-00000000000000a2"
	prunedJobRun = "job-00000000000000a3"
)

func (s *srvEnv) handler() *handler { return s.e.h.(*handler) }

// oldJob makes a pulled job folder whose files were last changed 30 days ago.
func (s *srvEnv) oldJob(server, job string) string {
	s.t.Helper()
	dir := filepath.Join(s.staging, server, job)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		s.t.Fatal(err)
	}
	file := filepath.Join(dir, "a.log")
	if err := os.WriteFile(file, []byte("0123456789"), 0o600); err != nil {
		s.t.Fatal(err)
	}
	old := time.Now().Add(-30 * 24 * time.Hour)
	for _, p := range []string{file, dir} {
		if err := os.Chtimes(p, old, old); err != nil {
			s.t.Fatal(err)
		}
	}
	return dir
}

func TestServersPruneKeepsWhatIsInUse(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("blackbox.ParseLocation only accepts Windows folder paths")
	}
	s := newSrvEnvPrune(t, true, true)
	e := s.mustAdd()
	old := s.oldJob(e.ID, prunedJobOld)
	used := s.oldJob(e.ID, prunedJobBB)
	running := s.oldJob(e.ID, prunedJobRun)

	loc, err := blackbox.ParseLocation(used)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.bbs.Add(bbsaved.AddInput{Name: "pulled", Location: loc}); err != nil {
		t.Fatal(err)
	}

	// A dry run lists and deletes nothing.
	rep := s.handler().srvPruneNow(true)
	if n, _, _, _ := rep.Counts(); n != 2 {
		t.Fatalf("dry run would remove %d, want 2: %+v", n, rep.Items)
	}
	for _, p := range []string{old, used, running} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("dry run removed %s", p)
		}
	}

	// A running pull on the server keeps every folder of that server.
	job := &srvJob{id: prunedJobRun, server: e.ID, state: "running"}
	s.handler().servers.jobs.mu.Lock()
	s.handler().servers.jobs.byID[job.id] = job
	s.handler().servers.jobs.mu.Unlock()
	s.handler().srvPruneNow(false)
	if _, err := os.Stat(old); err != nil {
		t.Fatal("a folder on a server with a running pull was removed")
	}

	job.mu.Lock()
	job.state = "done"
	job.mu.Unlock()
	rep = s.handler().srvPruneNow(false)
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("old unused job was not removed: %+v", rep.Items)
	}
	if _, err := os.Stat(used); err != nil {
		t.Fatal("a folder a saved Blackbox reads was removed")
	}
}

// A saved Blackbox that reaches the folder through a share (\\localhost\c$) is a path too, and the share spelling shares no text with
// the folder, so only file identity sees it.
func TestServersPruneKeepsFolderNamedThroughAShare(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("blackbox.ParseLocation only accepts Windows folder paths")
	}
	s := newSrvEnvPrune(t, true, true)
	e := s.mustAdd()
	old := s.oldJob(e.ID, prunedJobOld)
	used := s.oldJob(e.ID, prunedJobBB)
	vol := filepath.VolumeName(used)
	if len(vol) != 2 || vol[1] != ':' {
		t.Skip("the staging folder is not on a drive letter")
	}
	share := `\\localhost\` + vol[:1] + `$` + used[2:]
	if _, err := os.Stat(share); err != nil {
		t.Skipf("the admin share is not reachable here: %v", err)
	}
	loc, err := blackbox.ParseLocation(share)
	if err != nil || loc.Kind != blackbox.LocShare {
		t.Fatalf("parse %q: %+v %v", share, loc, err)
	}
	if _, err := s.bbs.Add(bbsaved.AddInput{Name: "through a share", Location: loc}); err != nil {
		t.Fatal(err)
	}
	s.handler().srvPruneNow(false)
	if _, err := os.Stat(used); err != nil {
		t.Fatal("a folder a saved Blackbox reads through a share was removed")
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("the unused old job was not removed")
	}
}

func TestServersPruneWithoutBlackboxListRemovesNothing(t *testing.T) {
	s := newSrvEnvPrune(t, false, true)
	e := s.mustAdd()
	old := s.oldJob(e.ID, prunedJobOld)
	rep := s.handler().srvPruneNow(false)
	if _, err := os.Stat(old); err != nil || len(rep.Items) != 1 || rep.Items[0].Remove {
		t.Fatalf("removed without the list of folders in use: %+v", rep.Items)
	}
}

func TestServersPruneOffByDefault(t *testing.T) {
	s := newSrvEnv(t, false)
	e := s.mustAdd()
	old := s.oldJob(e.ID, prunedJobOld)
	s.handler().srvPruneKick()
	time.Sleep(50 * time.Millisecond)
	if _, err := os.Stat(old); err != nil {
		t.Fatal("cleanup ran although it was not turned on")
	}
}

func TestServersPruneRunsAfterPullAndForgetsRemovedJob(t *testing.T) {
	s := newSrvEnvPrune(t, true, true)
	e := s.mustAdd()
	old := s.oldJob(e.ID, prunedJobOld)
	h := s.handler()
	// A finished job of this server still in the table, whose folder is old.
	h.servers.jobs.mu.Lock()
	h.servers.jobs.byID[prunedJobOld] = &srvJob{id: prunedJobOld, server: e.ID, state: "done"}
	h.servers.jobs.mu.Unlock()

	s.svc.pulled = service.Pulled{Result: pull.Result{}}
	res := s.e.json(http.MethodPost, "/api/servers/"+e.ID+"/pulls", jb(map[string]any{"kind": "iis", "dir": filepath.Join(t.TempDir(), "logs")}))
	if res.Code != http.StatusAccepted {
		t.Fatalf("pull = %d %s", res.Code, res.Body)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(old); os.IsNotExist(err) && h.servers.jobs.get(e.ID, prunedJobOld) == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the cleanup did not run after the pull, or the job was still listed")
}

func TestSrvJobsClaim(t *testing.T) {
	jobs := srvJobs{byID: map[string]*srvJob{}}
	before := func() error { return nil }
	running := &srvJob{id: "job-1", server: "srv-a", state: "running"}
	if ok, _ := jobs.add(running, before); !ok {
		t.Fatal("add")
	}
	if _, ok := jobs.claim("srv-a", "job-0"); ok {
		t.Error("claimed a folder on a server with a running pull")
	}
	release, ok := jobs.claim("srv-b", "job-9")
	if !ok {
		t.Fatal("claim on an idle server refused")
	}
	if _, again := jobs.claim("srv-c", "job-8"); again {
		t.Error("two claims at once")
	}
	if ok, _ := jobs.add(&srvJob{id: "job-9", server: "srv-b", state: "running"}, before); ok {
		t.Error("a pull started for the folder being removed")
	}
	if ok, _ := jobs.add(&srvJob{id: "job-7", server: "srv-b", state: "done"}, before); !ok {
		t.Error("a pull for another job of that server was refused")
	}
	release()
	if ok, _ := jobs.add(&srvJob{id: "job-9", server: "srv-b", state: "done"}, before); !ok {
		t.Error("claim was not released")
	}
	// A server-wide claim (empty job) blocks any pull of that server.
	release, ok = jobs.claim("srv-d", "")
	if !ok {
		t.Fatal("server claim refused")
	}
	if ok, _ := jobs.add(&srvJob{id: "job-5", server: "srv-d", state: "running"}, before); ok {
		t.Error("a pull started on a server whose folder is being removed")
	}
	release()
}
