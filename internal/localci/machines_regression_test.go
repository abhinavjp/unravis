package localci

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRegressionHeldCleanupDottedName(t *testing.T) {
	rig := newAgentRig(t, "build", 1, func(context.Context, Request) (Outcome, error) { return Outcome{}, nil })
	if err := os.MkdirAll(AgentsDir(rig.dir), 0750); err != nil {
		t.Fatal(err)
	}
	own := HeldPath(rig.dir, "build", "abc-123")
	files := []string{own, filepath.Join(AgentsDir(rig.dir), "build.held.backup.json"), filepath.Join(AgentsDir(rig.dir), "build.held.backup.pause"), filepath.Join(AgentsDir(rig.dir), "build.held.backup.slots"), filepath.Join(AgentsDir(rig.dir), "build.held.backup.start")}
	for _, p := range files {
		if err := os.WriteFile(p, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	rig.start()
	waitFor(t, "cleanup", func() bool { _, err := os.Stat(own); return os.IsNotExist(err) })
	for _, p := range files[1:] {
		if _, err := os.Stat(p); err != nil {
			t.Fatal(p, err)
		}
	}
}
func TestRegressionAfterName(t *testing.T) {
	rig := newAgentRig(t, "hook", 1, func(context.Context, Request) (Outcome, error) { return Outcome{}, nil })
	if err := os.MkdirAll(AgentsDir(rig.dir), 0750); err != nil {
		t.Fatal(err)
	}
	if err := writeAtomic(heartbeatPath(rig.dir, "hook"), Heartbeat{Name: "hook", PID: os.Getpid() + 1, LastSeen: time.Now()}); err != nil {
		t.Fatal(err)
	}
	rig.agent.BeatEvery = time.Hour // the other agent's heartbeat stays fresh however slow the machine is; stale, it would let the first Run go on for ever (BL-1653)
	calls := 0
	rig.agent.AfterName = func() { calls++ }
	rig.agent.PIDAlive = func(int) bool { return true }
	if err := rig.agent.Run(context.Background()); err == nil || calls != 0 {
		t.Fatalf("rejected: %v calls %d", err, calls)
	}
	rig.agent.PIDAlive = func(int) bool { return false }
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := rig.agent.Run(ctx); err != nil || calls != 1 {
		t.Fatalf("accepted: %v calls %d", err, calls)
	}
}
func TestRegressionDrainReleasesHeldJob(t *testing.T) {
	started := make(chan struct{})
	finish := make(chan struct{})
	var rig *agentRig
	rig = newAgentRig(t, "drain-held", 1, func(ctx context.Context, r Request) (Outcome, error) {
		state := &runState{o: RunOptions{HoldFile: AgentPausePath(rig.dir, rig.agent.Name), HeldMarker: HeldPath(rig.dir, rig.agent.Name, r.ID), HoldPoll: 5 * time.Millisecond}}
		state.changeHold(1, 0)
		defer state.changeHold(-1, 0)
		close(started)
		<-finish
		if !(&instance{r: state}).waitWhileHeld(ctx) {
			return Outcome{Conclusion: "cancelled"}, nil
		}
		return Outcome{Conclusion: "success"}, nil
	})
	req := mustEnqueue(t, rig.q, prReq(1, strings.Repeat("a", 40)))
	rig.start()
	<-started
	if err := RequestPause(rig.dir, rig.agent.Name, true, "test"); err != nil {
		t.Fatal(err)
	}
	close(finish)
	waitFor(t, "held", func() bool { _, err := os.Stat(HeldPath(rig.dir, rig.agent.Name, req.ID)); return err == nil })
	if err := RequestDrain(rig.dir, rig.agent.Name); err != nil {
		t.Fatal(err)
	}
	if err := rig.wait(); err != nil {
		t.Fatal(err)
	}
	if r := rig.get(req.ID); r.Conclusion != "success" {
		t.Fatal(r)
	}
}
func TestRegressionFinishedJobRemovesHeldMarker(t *testing.T) {
	var rig *agentRig
	rig = newAgentRig(t, "finish-held", 1, func(ctx context.Context, r Request) (Outcome, error) {
		if err := os.WriteFile(HeldPath(rig.dir, rig.agent.Name, r.ID), nil, 0600); err != nil {
			return Outcome{}, err
		}
		return Outcome{Conclusion: "success"}, nil
	})
	req := mustEnqueue(t, rig.q, prReq(1, strings.Repeat("b", 40)))
	rig.start()
	waitFor(t, "finished", func() bool { return rig.get(req.ID).State == StateDone })
	if _, err := os.Stat(HeldPath(rig.dir, rig.agent.Name, req.ID)); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
func TestRegressionSpecsOmitUnknown(t *testing.T) {
	b, err := json.Marshal(Specs{LogicalCores: 2})
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"ramGb", "freeDiskGb", "minFreeGb"} {
		if strings.Contains(string(b), k) {
			t.Fatal(string(b))
		}
	}
}
func TestRegressionCancelledStepRunsAlways(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ran := false
	oldCancel, oldCleanup := shims["actions/checkout"], shims["actions/setup-go"]
	shims["actions/checkout"] = func(context.Context, *shimEnv) (map[string]string, error) { cancel(); return nil, context.Canceled }
	shims["actions/setup-go"] = func(ctx context.Context, _ *shimEnv) (map[string]string, error) { ran = true; return nil, ctx.Err() }
	defer func() { shims["actions/checkout"], shims["actions/setup-go"] = oldCancel, oldCleanup }()
	h := newHarness(t, `name: cancel
on: push
jobs:
  build:
    runs-on: ubuntu-24.04
    steps:
      - uses: actions/checkout@v1
      - if: always()
        uses: actions/setup-go@v1
`)
	result, err := Run(ctx, h.opts)
	if err != nil || !ran {
		t.Fatalf("cleanup ran %v result %+v error %v", ran, result, err)
	}
}
