package localci

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestJudgeStorage(t *testing.T) {
	now := time.Date(2026, 12, 25, 15, 0, 0, 0, time.UTC)
	fresh := `"schema":1,"ts":"2026-12-25T14:55:00Z"`
	for _, c := range []struct {
		name, body string
		hold       bool
		note       string
	}{
		{"healthy", `{` + fresh + `,"admitHeavy":true,"cleanup":{"ok":true}}`, false, ""},
		{"pressure", `{` + fresh + `,"admitHeavy":false,"drives":{"D":{"level":"critical","hoursToFloor":null}}}`, true, "under pressure"},
		{"failed cleanup", `{` + fresh + `,"admitHeavy":true,"cleanup":{"ok":false,"error":"access\ndenied"}}`, false, "failed: access denied"},
		{"ineffective", `{` + fresh + `,"admitHeavy":true,"cleanup":{"ok":true,"ineffectiveRuns":3}}`, false, "too little 3 times"},
		{"old, even when it said no", `{"schema":1,"ts":"2026-12-25T14:39:00Z","admitHeavy":false}`, false, "stale"},
		{"from the future", `{"schema":1,"ts":"2026-12-25T16:00:00Z","admitHeavy":false}`, false, "stale"},
		{"other schema", `{"schema":2,"ts":"2026-12-25T14:55:00Z","admitHeavy":false}`, false, "schema 2"},
		{"no admitHeavy", `{` + fresh + `}`, false, "no admitHeavy"},
		{"half written", `{"schema":1,`, false, "unreadable"},
		{"missing", "", false, "no file"},
	} {
		path := filepath.Join(t.TempDir(), "s.json")
		if c.body != "" {
			if err := os.WriteFile(path, []byte(c.body), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		hold, note := judgeStorage(path, now)
		if hold != c.hold || (c.note == "") != (note == "") || !strings.Contains(note, c.note) {
			t.Errorf("%s: hold=%v note=%q, want hold=%v note with %q", c.name, hold, note, c.hold, c.note)
		}
	}
}

func TestAgentHoldsRunsUnderStoragePressureAndResumes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.json")
	write := func(admit string) {
		body := `{"schema":1,"ts":"` + time.Now().UTC().Format(time.RFC3339) + `","admitHeavy":` + admit + `}`
		if err := os.WriteFile(path+".new", []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(path+".new", path); err != nil {
			t.Log(err) // Windows refuses while the agent reads; the next write gets through
		}
	}
	write("false")
	rig := newAgentRig(t, "a1", 2, func(context.Context, Request) (Outcome, error) { return Outcome{Conclusion: "success"}, nil })
	rig.agent.StorageState = path
	req := mustEnqueue(t, rig.q, prReq(1, strings.Repeat("a", 40)))
	rig.start()
	waitFor(t, "held heartbeat", func() bool {
		hb, _ := ReadAgents(rig.dir)
		return len(hb) == 1 && hb[0].State == "low-disk"
	})
	time.Sleep(60 * time.Millisecond)
	if g := rig.get(req.ID); g.State != StateQueued {
		t.Fatalf("claimed under storage pressure: %+v", g)
	}
	waitFor(t, "done once admitted", func() bool {
		write("true")
		return rig.get(req.ID).State == StateDone
	})
}

func TestAgentHoldsRunsWhileMemoryIsShortAndResumes(t *testing.T) {
	var free atomic.Uint64
	free.Store(1 << 30)
	rig := newAgentRig(t, "a1", 2, func(context.Context, Request) (Outcome, error) { return Outcome{Conclusion: "success"}, nil })
	rig.agent.Memory = func() (uint64, uint64, int, bool) { return free.Load(), 64 << 30, 50, true }
	req := mustEnqueue(t, rig.q, prReq(1, strings.Repeat("a", 40)))
	rig.start()
	waitFor(t, "held heartbeat", func() bool {
		hb, _ := ReadAgents(rig.dir)
		return len(hb) == 1 && hb[0].State == "low-memory"
	})
	time.Sleep(60 * time.Millisecond)
	if g := rig.get(req.ID); g.State != StateQueued {
		t.Fatalf("claimed while memory was short: %+v", g)
	}
	free.Store(32 << 30)
	waitFor(t, "done once there is memory", func() bool { return rig.get(req.ID).State == StateDone })
}
