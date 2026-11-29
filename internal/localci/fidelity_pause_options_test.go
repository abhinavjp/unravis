package localci

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestPauseOptionsDoWhatTheirTextSays(t *testing.T) {
	checkText := func(t *testing.T, sentences ...string) {
		t.Helper()
		_, file, _, ok := runtime.Caller(0)
		if !ok {
			t.Fatal("cannot locate test file")
		}
		matches, err := filepath.Glob(filepath.Join(filepath.Dir(file), "..", "..", "cmd", "*", "ui", "ops.js"))
		if err != nil || len(matches) != 1 {
			t.Fatalf("expected exactly one UI ops.js under cmd/*/ui, got %v (%v)", matches, err)
		}
		path := matches[0]
		b, err := os.ReadFile(path) //nolint:gosec // fixed UI file in this repo
		if err != nil {
			t.Fatalf("read UI wording %s: %v", path, err)
		}
		for _, s := range sentences {
			if !strings.Contains(string(b), s) {
				t.Fatalf("UI sentence missing from %s: %q", path, s)
			}
		}
	}
	enqueue := func(t *testing.T, rig *agentRig, n int) Request {
		t.Helper()
		return mustEnqueue(t, rig.q, prReq(n, fmt.Sprintf("%040d", n)))
	}
	heartbeat := func(rig *agentRig, state, hold string) bool {
		h, _ := ReadAgents(rig.dir)
		return len(h) == 1 && h[0].State == state && h[0].BuildHold == hold
	}
	t.Run("Stop new jobs; running jobs finish", func(t *testing.T) {
		checkText(t, "Stop new jobs; running jobs finish")
		started := make(chan string, 3)
		release := make(chan struct{})
		rig := newAgentRig(t, "a", 2, func(ctx context.Context, r Request) (Outcome, error) {
			started <- r.ID
			select {
			case <-release:
				return Outcome{Conclusion: "success"}, nil
			case <-ctx.Done():
				return Outcome{Conclusion: "cancelled"}, nil
			}
		})
		first, second, third := enqueue(t, rig, 1), enqueue(t, rig, 2), enqueue(t, rig, 3)
		rig.start()
		<-started
		<-started
		if err := RequestPause(rig.dir, "a", false, "cli"); err != nil {
			t.Fatal(err)
		}
		waitFor(t, "paused heartbeat", func() bool { return heartbeat(rig, "paused", "none") })
		close(release)
		waitFor(t, "running jobs finish", func() bool { return rig.get(first.ID).State == StateDone && rig.get(second.ID).State == StateDone })
		for _, id := range []string{first.ID, second.ID} {
			if got := rig.get(id); got.Conclusion != "success" {
				t.Fatalf("job did not finish successfully: %+v", got)
			}
		}
		waitFor(t, "paused heartbeat after completion", func() bool { return heartbeat(rig, "paused", "none") })
		if got := rig.get(third.ID); got.State != StateQueued {
			t.Fatalf("paused agent claimed queued job: %+v", got)
		}
		if err := ClearPause(rig.dir, "a"); err != nil {
			t.Fatal(err)
		}
		waitFor(t, "queued job claimed after resume", func() bool { return rig.get(third.ID).State == StateDone })
		if got := rig.get(third.ID); got.ClaimedBy != "a" || got.Conclusion != "success" {
			t.Fatal(got)
		}
	})
	t.Run("Hold the running jobs after their current step", func(t *testing.T) {
		checkText(t, "Hold the running jobs after their current step")
		started := make(chan struct{})
		finishStep := make(chan struct{})
		secondStep := make(chan struct{})
		var rig *agentRig
		rig = newAgentRig(t, "a", 1, func(ctx context.Context, req Request) (Outcome, error) {
			if req.Number != 1 {
				return Outcome{Conclusion: "success"}, nil
			}
			// Exercise the engine's real between-step hold primitive with fake steps.
			state := &runState{o: RunOptions{HoldFile: AgentPausePath(rig.dir, "a"), HeldMarker: HeldPath(rig.dir, "a", req.ID), HoldPoll: 5 * time.Millisecond}}
			state.changeHold(1, 0)
			defer state.changeHold(-1, 0)
			close(started)
			select {
			case <-finishStep:
			case <-ctx.Done():
				return Outcome{Conclusion: "cancelled"}, nil
			}
			if !(&instance{r: state}).waitWhileHeld(ctx) {
				return Outcome{Conclusion: "cancelled"}, nil
			}
			close(secondStep)
			return Outcome{Conclusion: "success"}, nil
		})
		first, queued := enqueue(t, rig, 1), enqueue(t, rig, 2)
		rig.start()
		<-started
		if err := RequestPause(rig.dir, "a", true, "cli"); err != nil {
			t.Fatal(err)
		}
		waitFor(t, "pausing heartbeat", func() bool { return heartbeat(rig, "paused", "pausing") })
		close(finishStep)
		waitFor(t, "held marker and heartbeat", func() bool {
			_, err := os.Stat(HeldPath(rig.dir, "a", first.ID))
			return err == nil && heartbeat(rig, "paused", "held")
		})
		select {
		case <-secondStep:
			t.Fatal("second step started while held")
		default:
		}
		if got := rig.get(queued.ID); got.State != StateQueued {
			t.Fatalf("held agent claimed queued job: %+v", got)
		}
		if err := ClearPause(rig.dir, "a"); err != nil {
			t.Fatal(err)
		}
		waitFor(t, "held job finishes", func() bool { return rig.get(first.ID).State == StateDone })
		select {
		case <-secondStep:
		default:
			t.Fatal("second step did not run after resume")
		}
		if got := rig.get(first.ID); got.Conclusion != "success" {
			t.Fatal(got)
		}
	})
	t.Run("Take out of service", func(t *testing.T) {
		checkText(t, "Take out of service", "Finishes its running jobs, then stops")
		started := make(chan string, 3)
		releases := make(chan struct{}, 2)
		var cancels atomic.Int32
		rig := newAgentRig(t, "a", 2, func(ctx context.Context, req Request) (Outcome, error) {
			started <- req.ID
			select {
			case <-releases:
				return Outcome{Conclusion: "success"}, nil
			case <-ctx.Done():
				cancels.Add(1)
				return Outcome{Conclusion: "cancelled"}, nil
			}
		})
		first, second, queued := enqueue(t, rig, 1), enqueue(t, rig, 2), enqueue(t, rig, 3)
		rig.start()
		<-started
		<-started
		if err := RequestDrain(rig.dir, "a"); err != nil {
			t.Fatal(err)
		}
		waitFor(t, "draining heartbeat", func() bool { h, _ := ReadAgents(rig.dir); return len(h) == 1 && h[0].State == "draining" })
		releases <- struct{}{}
		waitFor(t, "one job finished", func() bool { return rig.get(first.ID).State == StateDone || rig.get(second.ID).State == StateDone })
		select {
		case err := <-rig.done:
			rig.done <- err
			t.Fatalf("agent exited with a job still running: %v", err)
		default:
		}
		if got := rig.get(queued.ID); got.State != StateQueued {
			t.Fatalf("draining agent claimed queued job: %+v", got)
		}
		releases <- struct{}{}
		if err := rig.wait(); err != nil {
			t.Fatal(err)
		}
		for _, id := range []string{first.ID, second.ID} {
			if got := rig.get(id); got.State != StateDone || got.Conclusion != "success" {
				t.Fatalf("job did not finish successfully: %+v", got)
			}
		}
		if got := rig.get(queued.ID); got.State != StateQueued {
			t.Fatalf("draining agent claimed queued job: %+v", got)
		}
		if n := cancels.Load(); n != 0 {
			t.Fatalf("runner cancelled %d times", n)
		}
	})
}
