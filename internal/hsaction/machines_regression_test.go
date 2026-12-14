package hsaction

import (
	"api-audit-explorer/internal/localci"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// forgetStarts clears the start debounce, which is kept for the whole process, so a test that starts a machine does not
// depend on another test (or an earlier -count run) having started one of the same name within 20 seconds.
func forgetStarts(t *testing.T) {
	t.Helper()
	clearStarts := func() {
		startMu.Lock()
		clear(lastStart)
		startMu.Unlock()
	}
	clearStarts()
	t.Cleanup(clearStarts)
}

func TestRegressionStartWithoutHeartbeatAndDebounce(t *testing.T) {
	forgetStarts(t)
	dir, _ := store(t, "old")
	calls := 0
	env := Env{Dir: dir, Actor: "cli", Host: func() (string, error) { return "here", nil }, Spawn: func(string, []string, string) error { calls++; return nil }}
	exe := goodStartExe(t)
	for _, tc := range []struct{ name, host, want string }{{"drained-local", "here", "started"}, {"drained-remote", "elsewhere", "other-pc"}} {
		if err := localci.WriteStart(dir, tc.name, localci.StartInfo{Host: tc.host, Exe: exe}); err != nil {
			t.Fatal(err)
		}
		r := Run(env, "machines.start", MachineArgs{Name: tc.name})
		if r.Data.(Started).Outcome != tc.want {
			t.Fatal(r)
		}
	}
	r := Run(env, "machines.start", MachineArgs{Name: "drained-local"})
	if r.Data.(Started).Outcome != "already-running" || r.Message != "drained-local: already starting" || calls != 1 {
		t.Fatal(r, calls)
	}
}
func TestRegressionResumeQueuePaused(t *testing.T) {
	dir, _ := store(t, "qp")
	b, _ := json.Marshal(localci.Heartbeat{Name: "qp", State: "paused", LastSeen: time.Now()})
	if err := os.WriteFile(filepath.Join(localci.AgentsDir(dir), "qp.json"), b, 0600); err != nil {
		t.Fatal(err)
	}
	r := Run(Env{Dir: dir, Actor: "cli"}, "machines.resume", MachineArgs{Name: "qp"})
	if r.Status != Refused || r.Data.(Resumed).Outcome != "queue-paused" || r.Message != "qp: the whole queue is paused, not just this machine; use Resume queue" {
		t.Fatal(r)
	}
}
