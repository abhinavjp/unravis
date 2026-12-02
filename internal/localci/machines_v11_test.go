package localci

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestMachineFilesRoundTrip(t *testing.T) {
	d := t.TempDir()
	if err := RequestPause(d, "a", true, "cli"); err != nil {
		t.Fatal(err)
	}
	p, ok := ReadPause(d, "a")
	if !ok || !p.HoldRunning || p.By != "cli" || p.At.IsZero() {
		t.Fatal(p, ok)
	}
	if err := ClearPause(d, "a"); err != nil {
		t.Fatal(err)
	}
	if _, ok := ReadPause(d, "a"); ok {
		t.Fatal("pause remains")
	}
	if RequestPause(d, "../x", false, "") == nil || ClearPause(d, "../x") == nil {
		t.Fatal("invalid name accepted")
	}
	s := StartInfo{Host: "host", Exe: "exe", Args: []string{"serve"}, Dir: "dir", At: time.Now().UTC()}
	if err := WriteStart(d, "a", s); err != nil {
		t.Fatal(err)
	}
	got, ok := ReadStart(d, "a")
	if !ok || got.Host != s.Host || len(got.Args) != 1 || !got.At.Equal(s.At) {
		t.Fatal(got, ok)
	}
	for _, pair := range []struct{ pause, drain bool }{{false, false}, {true, false}, {false, true}, {true, true}} {
		if pair.pause {
			_ = RequestPause(d, "a", false, "")
		}
		if pair.drain {
			_ = RequestDrain(d, "a")
		}
		cleared, err := ResumeAgent(d, "a")
		if err != nil || cleared != (pair.pause || pair.drain) {
			t.Fatal(pair, cleared, err)
		}
	}
}

func TestMachinePauseClaimsAndCause(t *testing.T) {
	started := make(chan struct{}, 2)
	release := make(chan struct{})
	var releasePaused atomic.Bool
	rig := newAgentRig(t, "a", 1, func(ctx context.Context, r Request) (Outcome, error) {
		started <- struct{}{}
		select {
		case <-release:
			return Outcome{Conclusion: "success"}, nil
		case <-ctx.Done():
			return Outcome{Conclusion: "cancelled"}, nil
		}
	})
	rig.agent.Paused = releasePaused.Load
	rig.agent.PauseCause = func() string {
		if releasePaused.Load() {
			return "release"
		}
		return ""
	}
	first := mustEnqueue(t, rig.q, prReq(1, strings.Repeat("a", 40)))
	rig.start()
	<-started
	if err := RequestPause(rig.dir, "a", false, "cli"); err != nil {
		t.Fatal(err)
	}
	second := mustEnqueue(t, rig.q, prReq(2, strings.Repeat("b", 40)))
	waitFor(t, "paused", func() bool { return rig.agent.Snapshot().State == "paused" })
	if h := rig.agent.Snapshot(); h.PausedBy != "file" {
		t.Fatal(h)
	}
	close(release)
	waitFor(t, "first finished", func() bool { return rig.get(first.ID).State == StateDone })
	if rig.get(first.ID).Conclusion != "success" {
		t.Fatal(rig.get(first.ID))
	}
	time.Sleep(50 * time.Millisecond)
	if rig.get(second.ID).State != StateQueued {
		t.Fatal(rig.get(second.ID))
	}
	if err := os.WriteFile(AgentPausePath(rig.dir, "a"), []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, ok := ReadPause(rig.dir, "a"); ok {
		t.Fatal("broken JSON accepted")
	}
	time.Sleep(30 * time.Millisecond)
	if rig.get(second.ID).State != StateQueued {
		t.Fatal("broken JSON must still pause claims")
	}
	releasePaused.Store(true)
	if rig.agent.Snapshot().PausedBy != "file" {
		t.Fatal("file must win")
	}
	_ = ClearPause(rig.dir, "a")
	if h := rig.agent.Snapshot(); h.State != "paused" || h.PausedBy != "release" {
		t.Fatal(h)
	}
}

func TestMachineSlotsAndDrain(t *testing.T) {
	started := make(chan string, 4)
	release := make(chan string, 4)
	rig := newAgentRig(t, "a", 1, func(ctx context.Context, r Request) (Outcome, error) {
		started <- r.ID
		select {
		case <-release:
			return Outcome{Conclusion: "success"}, nil
		case <-ctx.Done():
			return Outcome{Conclusion: "cancelled"}, nil
		}
	})
	rig.agent.MinFree = -1
	ids := []string{}
	for i := 1; i <= 3; i++ {
		ids = append(ids, mustEnqueue(t, rig.q, prReq(i, fmt.Sprintf("%040d", i))).ID)
	}
	rig.start()
	<-started
	if err := SetSlots(rig.dir, "a", 2); err != nil {
		t.Fatal(err)
	}
	<-started
	waitFor(t, "slots raised", func() bool { return rig.agent.Snapshot().Slots == 2 })
	_ = SetSlots(rig.dir, "a", 1)
	waitFor(t, "slots lowered", func() bool { return rig.agent.Snapshot().Slots == 1 })
	time.Sleep(30 * time.Millisecond)
	if rig.agent.Running() != 2 {
		t.Fatal("lowering stopped work")
	}
	release <- "one"
	waitFor(t, "one left", func() bool { return rig.agent.Running() == 1 })
	time.Sleep(30 * time.Millisecond)
	if rig.agent.Running() != 1 {
		t.Fatal("claimed at capacity")
	}
	for _, v := range []string{"0", "65", "abc"} {
		if err := os.WriteFile(slotsPath(rig.dir, "a"), []byte(v), 0600); err != nil {
			t.Fatal(err)
		}
		waitFor(t, "invalid slots ignored", func() bool { return rig.agent.Snapshot().Slots == 1 })
	}
	_ = ClearSlots(rig.dir, "a")
	waitFor(t, "default slots", func() bool { return rig.agent.Snapshot().Slots == 1 })
	_ = SetSlots(rig.dir, "a", 2)
	<-started
	if err := RequestDrain(rig.dir, "a"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "draining", func() bool { return rig.agent.Snapshot().State == "draining" })
	release <- "two"
	release <- "three"
	if err := rig.wait(); err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		if r := rig.get(id); r.Conclusion != "success" {
			t.Fatal(r)
		}
	}
}

func TestMachineHeartbeatHoldAndSpecs(t *testing.T) {
	d := t.TempDir()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	calls := 0
	a := &Agent{Dir: d, Name: "a", Now: func() time.Time { return now }, FreeBytes: func(string) (int64, error) { calls++; return int64(calls) << 30, nil }, jobs: map[string]*agentJob{"item": {}}}
	if err := RequestPause(d, "a", true, "cli"); err != nil {
		t.Fatal(err)
	}
	h := a.Snapshot()
	if h.BuildHold != "pausing" || h.Specs.LogicalCores < 1 || h.Specs.FreeDiskGb != 1 {
		t.Fatal(h)
	}
	if err := os.WriteFile(HeldPath(d, "a", "item"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	h = a.Snapshot()
	if h.BuildHold != "held" || len(h.HeldJobs) != 1 || h.HeldJobs[0] != "item" || calls != 1 {
		t.Fatal(h, calls)
	}
	b, _ := json.Marshal(h)
	var raw map[string]json.RawMessage
	_ = json.Unmarshal(b, &raw)
	var specs map[string]any
	_ = json.Unmarshal(raw["specs"], &specs)
	if specs["logicalCores"] == nil || (specs["ramGb"] == nil) != (h.Specs.RamGb == 0) || specs["freeDiskGb"] == nil || specs["minFreeGb"] != float64(10) {
		t.Fatal(string(b))
	}
	now = now.Add(time.Minute)
	if a.Snapshot().Specs.FreeDiskGb != 2 || calls != 2 {
		t.Fatal(calls)
	}
	_ = ClearPause(d, "a")
	if a.Snapshot().BuildHold != "none" {
		t.Fatal("still held")
	}
}

func TestHoldCounterAndCancellation(t *testing.T) {
	d := t.TempDir()
	marker := filepath.Join(d, "held")
	pause := filepath.Join(d, "pause")
	if err := os.WriteFile(pause, []byte(`{"holdRunning":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	r := &runState{o: RunOptions{HoldFile: pause, HeldMarker: marker, HoldPoll: 5 * time.Millisecond}}
	r.changeHold(2, 0)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan bool, 2)
	var entered atomic.Int32
	go func() { entered.Add(1); done <- (&instance{r: r}).waitWhileHeld(ctx) }()
	waitFor(t, "one held", func() bool { r.holdMu.Lock(); defer r.holdMu.Unlock(); return r.held == 1 })
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("marker before all held")
	}
	go func() { entered.Add(1); done <- (&instance{r: r}).waitWhileHeld(ctx) }()
	waitFor(t, "both held", func() bool { _, err := os.Stat(marker); return err == nil })
	cancel()
	<-done
	<-done
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("marker after cancel")
	}
	r.changeHold(-2, 0)
}

func TestWorkflowHoldBetweenStepsAndFirstStep(t *testing.T) {
	needBash(t)
	h := newHarness(t, `
name: hold
on: push
jobs:
  build:
    runs-on: ubuntu-24.04
    steps:
      - run: echo started > started; until (( SECONDS >= 2 )); do :; done
      - run: echo second-step-ran
`)
	d := t.TempDir()
	h.opts.HoldFile = filepath.Join(d, "pause")
	h.opts.HeldMarker = filepath.Join(d, "held")
	h.opts.HoldPoll = 5 * time.Millisecond
	done := make(chan *RunResult, 1)
	go func() { r, _ := Run(context.Background(), h.opts); done <- r }()
	waitFor(t, "first step", func() bool { _, err := os.Stat(filepath.Join(h.work, "started")); return err == nil })
	if err := os.WriteFile(h.opts.HoldFile, []byte(`{"holdRunning":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "held marker", func() bool { _, err := os.Stat(h.opts.HeldMarker); return err == nil })
	if strings.Contains(h.logText(), "second-step-ran") {
		t.Fatal("second step started while held")
	}
	if err := retryFS(func() error { return os.Remove(h.opts.HoldFile) }); err != nil {
		t.Fatal(err)
	}
	result := <-done
	if result == nil || result.Conclusion != "success" || !strings.Contains(h.logText(), "second-step-ran") {
		t.Fatal(result, h.logText())
	}
	if _, err := os.Stat(h.opts.HeldMarker); !os.IsNotExist(err) {
		t.Fatal("marker remains")
	}
	// A job starting under a hold must wait before its first step and cancel cleanly.
	if err := os.WriteFile(h.opts.HoldFile, []byte(`{"holdRunning":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done = make(chan *RunResult, 1)
	go func() { r, _ := Run(ctx, h.opts); done <- r }()
	waitFor(t, "held before first step", func() bool { _, err := os.Stat(h.opts.HeldMarker); return err == nil })
	cancel()
	result = <-done
	if result == nil || result.Conclusion != "cancelled" {
		t.Fatal(result)
	}
	if _, err := os.Stat(h.opts.HeldMarker); !os.IsNotExist(err) {
		t.Fatal("marker remains after cancellation")
	}
	if err := os.WriteFile(h.opts.HoldFile, []byte(`{"holdRunning":false}`), 0600); err != nil {
		t.Fatal(err)
	}
	result, err := Run(context.Background(), h.opts)
	if err != nil || result.Conclusion != "success" {
		t.Fatal(result, err)
	}
}

func TestParallelHoldMarkerTracksEveryActiveInstance(t *testing.T) {
	d := t.TempDir()
	pause := filepath.Join(d, "pause")
	marker := filepath.Join(d, "held")
	_ = os.WriteFile(pause, []byte(`{"holdRunning":true}`), 0600)
	r := &runState{o: RunOptions{HoldFile: pause, HeldMarker: marker, HoldPoll: 5 * time.Millisecond}}
	r.changeHold(2, 0)
	one, cancelOne := context.WithCancel(context.Background())
	defer cancelOne()
	two, cancelTwo := context.WithCancel(context.Background())
	defer cancelTwo()
	done := make(chan bool, 2)
	go func() { done <- (&instance{r: r}).waitWhileHeld(one) }()
	waitFor(t, "first waits", func() bool { r.holdMu.Lock(); defer r.holdMu.Unlock(); return r.held == 1 })
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("one of two is held")
	}
	go func() { done <- (&instance{r: r}).waitWhileHeld(two) }()
	waitFor(t, "both wait", func() bool { _, err := os.Stat(marker); return err == nil })
	cancelOne()
	<-done
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("marker must disappear when one leaves")
	}
	r.changeHold(-1, 0)
	if _, err := os.Stat(marker); err != nil {
		t.Fatal("remaining active job is held", err)
	}
	cancelTwo()
	<-done
	r.changeHold(-1, 0)
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("marker remains")
	}
}

func TestAgentRemovesStaleHeldMarkers(t *testing.T) {
	rig := newAgentRig(t, "a", 1, func(context.Context, Request) (Outcome, error) { return Outcome{Conclusion: "success"}, nil })
	if err := os.MkdirAll(AgentsDir(rig.dir), 0750); err != nil {
		t.Fatal(err)
	}
	stale := HeldPath(rig.dir, "a", "old")
	other := HeldPath(rig.dir, "another", "old")
	_ = os.WriteFile(stale, nil, 0600)
	_ = os.WriteFile(other, nil, 0600)
	rig.start()
	waitFor(t, "stale marker removed", func() bool { _, err := os.Stat(stale); return os.IsNotExist(err) })
	if _, err := os.Stat(other); err != nil {
		t.Fatal(err)
	}
}

func TestParallelWorkflowHold(t *testing.T) {
	needBash(t)
	h := newHarness(t, `
name: parallel
on: push
jobs:
  fast:
    runs-on: ubuntu-24.04
    steps:
      - run: echo started > fast-started; until (( SECONDS >= 2 )); do :; done
      - run: echo fast-done
  slow:
    runs-on: ubuntu-24.04
    steps:
      - run: echo started > slow-started; until (( SECONDS >= 5 )); do :; done
      - run: echo slow-done
`)
	d := t.TempDir()
	h.opts.HoldFile = filepath.Join(d, "pause")
	h.opts.HeldMarker = filepath.Join(d, "held")
	h.opts.HoldPoll = 5 * time.Millisecond
	h.opts.Slots = 2
	done := make(chan *RunResult, 1)
	go func() { r, _ := Run(context.Background(), h.opts); done <- r }()
	waitFor(t, "both steps started", func() bool {
		_, e1 := os.Stat(filepath.Join(h.work, "fast-started"))
		_, e2 := os.Stat(filepath.Join(h.work, "slow-started"))
		return e1 == nil && e2 == nil
	})
	_ = os.WriteFile(h.opts.HoldFile, []byte(`{"holdRunning":true}`), 0600)
	waitFor(t, "fast step finished", func() bool { return strings.Contains(h.logText(), "[fast] step 1/2") })
	if _, err := os.Stat(h.opts.HeldMarker); !os.IsNotExist(err) {
		t.Fatal("marker before slow job waits")
	}
	waitFor(t, "both jobs held", func() bool { _, err := os.Stat(h.opts.HeldMarker); return err == nil })
	if err := retryFS(func() error { return os.Remove(h.opts.HoldFile) }); err != nil {
		t.Fatal(err)
	}
	result := <-done
	if result == nil || result.Conclusion != "success" {
		t.Fatal(result, h.logText())
	}
	if _, err := os.Stat(h.opts.HeldMarker); !os.IsNotExist(err) {
		t.Fatal("marker remains")
	}
}
