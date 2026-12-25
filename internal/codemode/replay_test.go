package codemode

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/casestore"
)

func (e *env) replay(runID string) (ReplayResult, error) {
	return e.b.Replay(context.Background(), ReplayRequest{RunID: runID, Surface: "cli"})
}

func wantRefusal(t *testing.T, err error, code string) {
	t.Helper()
	var ref *Refusal
	if !errors.As(err, &ref) || ref.Code != code {
		t.Fatalf("got %v, want %s", err, code)
	}
}

// noHosts fails the test when a tool is called.
func noHosts(t *testing.T) HostFactory {
	return func(HostScope) Host {
		t.Error("a replay made a tool host")
		return nil
	}
}

// twoCalls makes two calls at once, waits for both and returns the answers in the order in which they came.
func twoCalls(first, second string) fakeScript {
	return func(w *fakeWorker) {
		a, _ := w.CallAsync(first, map[string]any{"b": 1, "a": 2})
		b, _ := w.CallAsync(second, map[string]any{})
		ra, ok := <-a
		rb, ok2 := <-b
		if !ok || !ok2 {
			return
		}
		w.mu.Lock()
		order := slices.Clone(w.answered)
		w.mu.Unlock()
		w.done([]any{order, string(ra.Result), string(rb.Result)})
	}
}

// secondAnswered waits until the worker has an answer. In a run of twoCalls whose first call waits here that is the answer to the second
// call, so the first one is recorded as the last to finish: the finish number is given before the answer is sent.
func (e *env) secondAnswered() {
	w := e.sp.worker(0)
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		w.mu.Lock()
		n := len(w.answered)
		w.mu.Unlock()
		if n > 0 {
			return
		}
	}
	e.t.Error("the second call was not answered")
}

// The recorded answers come back in the order in which the calls finished, not in the order in which they were made, and no tool runs.
func TestReplayGivesTheRecordedAnswersInTheRecordedOrder(t *testing.T) {
	e := newEnv(t, twoCalls("audit_get_guide", "audit_list_sources"), func(e *env) {
		e.hosts = func(HostScope) Host {
			return hostFunc(func(_ context.Context, tool string, _ json.RawMessage) ([]byte, bool) {
				if tool == "audit_get_guide" {
					e.secondAnswered() // the first call ends last
				}
				return []byte(`{"tool":"` + tool + `"}`), false
			})
		}
	})
	res := e.run("return 1")
	if res.Status != casestore.RunOK {
		t.Fatalf("%+v", res)
	}
	before := e.verify()
	e.hosts = noHosts(t)
	got, err := e.replay(res.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Same || got.Calls != 2 || !got.SameWorker || got.ResultHash == "" || got.ResultHash != got.RecordedHash {
		t.Errorf("%+v", got)
	}
	if w := e.sp.worker(1); !slices.Equal(w.answered, []int64{2, 1}) {
		t.Errorf("answers in the order %v, recorded 2, 1", w.answered)
	}
	run := e.sp.worker(1).runMsg
	if run.Clock.Mode != "frozen" || run.Clock.BaseMs != e.getRun(res.RunID).ClockMS || run.Seed != e.getRun(res.RunID).Seed {
		t.Errorf("clock %+v seed %q", run.Clock, run.Seed)
	}
	if after := e.verify(); after.Head != before.Head || len(e.runs()) != 1 {
		t.Error("a replay wrote to the record")
	}
	if !e.sp.worker(1).isKilled() {
		t.Error("the worker of the replay is still there")
	}
}

func TestReplayChangedCallOrder(t *testing.T) {
	e := newEnv(t, twoCalls("audit_get_guide", "audit_list_sources"))
	id := e.run("return 1").RunID
	for name, script := range map[string]fakeScript{
		"order":     twoCalls("audit_list_sources", "audit_get_guide"),
		"arguments": func(w *fakeWorker) { _, _ = w.Call("audit_get_guide", map[string]any{"a": 3, "b": 1}) },
		"fewer":     func(w *fakeWorker) { w.done(1) },
		"more": func(w *fakeWorker) {
			_, _ = w.CallAsync("audit_get_guide", map[string]any{"b": 1, "a": 2})
			_, _ = w.CallAsync("audit_list_sources", map[string]any{})
			_, _ = w.Call("audit_list_sources", map[string]any{})
		},
	} {
		t.Run(name, func(t *testing.T) {
			e.sp.script = script
			_, err := e.replay(id)
			wantRefusal(t, err, CodeReplayDivergence)
		})
	}
}

// The script made the same calls and ended otherwise: an answer that says so, not an error.
func TestReplayWithAnotherEnding(t *testing.T) {
	e := newEnv(t, func(w *fakeWorker) { w.done("one") })
	id := e.run("return 1").RunID
	e.sp.script = func(w *fakeWorker) { w.done("two") }
	got, err := e.replay(id)
	if err != nil || got.Same || got.Status != casestore.RunOK || got.ResultHash == got.RecordedHash {
		t.Errorf("another result: %+v %v", got, err)
	}
	e.sp.script = func(w *fakeWorker) { w.doneErr(CodeScriptError, "boom") }
	got, err = e.replay(id)
	if err != nil || got.Same || got.Status != casestore.RunError || got.ErrorCode != CodeScriptError {
		t.Errorf("an error: %+v %v", got, err)
	}
	failed := e.run("return 1").RunID
	if got, err = e.replay(failed); err != nil || !got.Same || got.RecordedError != CodeScriptError || !got.SameTools {
		t.Errorf("a recorded script error: %+v %v", got, err)
	}
	e.sp.script = func(w *fakeWorker) { w.doneErr(CodeScriptError, "another boom") }
	if got, err = e.replay(failed); err != nil || got.Same || !got.OtherErrorText {
		t.Errorf("another script error: %+v %v", got, err)
	}
}

func TestReplayHashOnlyNotReplayable(t *testing.T) {
	e := newEnv(t, func(w *fakeWorker) { r, _ := w.Call("audit_get_guide", map[string]any{}); w.done(len(r)) },
		func(e *env) { e.set.KeepResults = false })
	id := e.run("return 1").RunID
	_, err := e.replay(id)
	wantRefusal(t, err, CodeReplayNotPossible)
	if v, err := e.b.Verify(context.Background(), ""); err != nil || !v.OK || v.Runs != 1 || len(v.Head) != 64 {
		t.Errorf("it can still be verified: %+v %v", v, err)
	}
}

// changedStore is a case whose rows were changed behind the store's back.
type changedStore struct {
	casestore.CodeRunStore
	run    func(*casestore.CodeRun)   // changes what GetRun answers
	calls  func([]casestore.CodeCall) // changes what RunCalls answers
	walk   func()                     // called while the chain is checked
	bad    bool
	result error
}

func (s *changedStore) VerifyCodeChain(ctx context.Context, a *casestore.ChainAnchor) (casestore.ChainReport, error) {
	if s.walk != nil {
		s.walk()
	}
	rep, err := s.CodeRunStore.VerifyCodeChain(ctx, a)
	if s.bad {
		rep.OK = false
		rep.Problems = append(rep.Problems, casestore.ChainProblem{N: 2, Check: casestore.CheckBeginMismatch})
	}
	return rep, err
}

func (s *changedStore) GetRun(ctx context.Context, id string) (casestore.CodeRun, error) {
	r, err := s.CodeRunStore.GetRun(ctx, id)
	if s.run != nil {
		s.run(&r)
	}
	return r, err
}

func (s *changedStore) RunCalls(ctx context.Context, id string) ([]casestore.CodeCall, error) {
	c, err := s.CodeRunStore.RunCalls(ctx, id)
	if s.calls != nil {
		s.calls(c)
	}
	return c, err
}

func (s *changedStore) CallResult(ctx context.Context, runID string, seq int) ([]byte, error) {
	if s.result != nil {
		return nil, s.result
	}
	return s.CodeRunStore.CallResult(ctx, runID, seq)
}

// The store finds a changed source or call row in the chain (its own tests change real rows); a replay of such a case starts nothing.
func TestReplayTamperedRecord(t *testing.T) {
	e := newEnv(t, func(w *fakeWorker) { r, _ := w.Call("audit_get_guide", map[string]any{}); w.done(len(r)) })
	id := e.run("return 1").RunID
	for name, s := range map[string]*changedStore{"source": {bad: true}, "blob": {result: casestore.ErrCodeTampered}} {
		s.CodeRunStore = e.cas
		e.inner = s
		_, err := e.replay(id)
		wantRefusal(t, err, CodeVerifyFailed)
		if n := e.sp.started(); n != 1 {
			t.Errorf("%s: a worker was started for a changed record", name)
		}
	}
	e.inner = &changedStore{CodeRunStore: e.cas, bad: true}
	if v, err := e.b.Verify(context.Background(), ""); err != nil || v.OK || len(v.Problems) != 1 || v.Problems[0].N != 2 {
		t.Errorf("%+v %v", v, err)
	}
}

func TestReplayRefusals(t *testing.T) {
	e := newEnv(t, func(w *fakeWorker) { w.done(1) }, func(e *env) { e.operator = true })
	id := e.run("return 1").RunID
	shown, err := e.runReq(RunRequest{Code: "return 1", AllowIdentifiers: true})
	if err != nil {
		t.Fatal(err)
	}
	_, err = e.replay(shown.RunID)
	wantRefusal(t, err, CodeDenied)
	if got, err := e.b.Replay(context.Background(), ReplayRequest{RunID: shown.RunID, Surface: "cli", AllowIdentifiers: true}); err != nil || !got.Same {
		t.Errorf("with the permission: %+v %v", got, err)
	}
	syntax := e.run("return (").RunID
	_, err = e.replay(syntax)
	wantRefusal(t, err, CodeReplayNotPossible)
	_, err = e.replay("00000000-0000-7000-8000-000000000000")
	wantRefusal(t, err, CodeNoRun)
	_, err = e.replay("x")
	wantRefusal(t, err, CodeBadRequest)
	_, err = e.b.Replay(context.Background(), ReplayRequest{RunID: id, Surface: "mcp"})
	wantRefusal(t, err, CodeBadRequest)

	e.b.cfg.Authorize = NewCLIGate(nil).Authorize
	_, err = e.replay(id)
	wantRefusal(t, err, CodeCLIClosed)
	e.b.cfg.Authorize = nil
	e.set.Enabled = false
	_, err = e.replay(id)
	wantRefusal(t, err, CodeModeOff)
	if v, err := e.b.Verify(context.Background(), ""); err != nil || !v.OK {
		t.Errorf("checking the record needs no switch: %+v %v", v, err)
	}
}

// A run ended from outside is not repeated, and closing the case ends a replay that is going.
func TestReplayAndCancel(t *testing.T) {
	started := make(chan struct{}, 2)
	hang := func(w *fakeWorker) { started <- struct{}{}; <-w.killed }
	e := newEnv(t, func(w *fakeWorker) { w.done(1) })
	id := e.run("return 1").RunID
	e.sp.script = hang
	go func() { <-started; e.b.CancelCase(e.caseID) }()
	_, err := e.replay(id)
	wantRefusal(t, err, CodeCancelled)
	go func() { <-started; e.b.CancelCase(e.caseID) }()
	res := e.run("return 1")
	if res.Status != casestore.RunCancelled {
		t.Fatalf("%+v", res)
	}
	_, err = e.replay(res.RunID)
	wantRefusal(t, err, CodeReplayNotPossible)
}

// The case can be closed while the record is still being read: nothing starts after that.
func TestReplayAndVerifyAreCancelledWhileReading(t *testing.T) {
	e := newEnv(t, func(w *fakeWorker) { w.done(1) })
	id := e.run("return 1").RunID
	told := 0
	e.inner = &changedStore{CodeRunStore: e.cas, walk: func() { told = e.b.CancelCase(e.caseID) }}
	_, err := e.replay(id)
	wantRefusal(t, err, CodeCancelled)
	if told != 1 || e.sp.started() != 1 {
		t.Errorf("replay: told %d, workers %d", told, e.sp.started())
	}
	told = 0
	_, err = e.b.Verify(context.Background(), "")
	wantRefusal(t, err, CodeCancelled)
	if told != 1 {
		t.Errorf("verify: told %d", told)
	}
	if n := e.b.CancelCase(""); n != 0 {
		t.Errorf("%d still among the live runs", n)
	}
}

// What the replay compares besides the result, and what it cannot repeat.
func TestReplayOfAnotherWorkerToolsAndRecord(t *testing.T) {
	e := newEnv(t, twoCalls("audit_get_guide", "audit_list_sources"))
	id := e.run("return 1").RunID
	replay := func(s *changedStore) (ReplayResult, error) {
		s.CodeRunStore = e.cas
		e.inner = s
		return e.replay(id)
	}
	other := strings.Repeat("0", 64)
	if got, err := replay(&changedStore{run: func(r *casestore.CodeRun) { r.WorkerSHA256 = other }}); err != nil || got.SameWorker || !got.SameTools {
		t.Errorf("another worker: %+v %v", got, err)
	}
	tools := func(r *casestore.CodeRun) { r.ToolSchemaHash = other }
	grant := func(r *casestore.CodeRun) { r.Surface = "mcp" }
	for name, change := range map[string]func(*casestore.CodeRun){"tools": tools, "grant": grant} {
		if got, err := replay(&changedStore{run: change}); err != nil || got.SameTools {
			t.Errorf("other %s: %+v %v", name, got, err)
		}
	}
	_, err := replay(&changedStore{run: func(r *casestore.CodeRun) { r.StrippedJSHash = other }})
	wantRefusal(t, err, CodeReplayNotPossible)
	_, err = replay(&changedStore{calls: func(c []casestore.CodeCall) { c[0].DoneSeq = c[1].DoneSeq }})
	wantRefusal(t, err, CodeVerifyFailed)
	_, err = replay(&changedStore{calls: func(c []casestore.CodeCall) { c[1].Seq = 3 }})
	wantRefusal(t, err, CodeVerifyFailed)

	// Another call is no sign of a changed record when the tools were others.
	e.sp.script = func(w *fakeWorker) { _, _ = w.Call("audit_list_sources", map[string]any{}) }
	_, err = replay(&changedStore{run: grant})
	wantRefusal(t, err, CodeReplayNotPossible)
	_, err = replay(&changedStore{})
	wantRefusal(t, err, CodeReplayDivergence)
}

// A script that waits for an answer the record gives only after a call it does not make must not hold a slot for two minutes.
func TestReplayThatWaitsForEverEndsSoon(t *testing.T) {
	e := newEnv(t, twoCalls("audit_get_guide", "audit_list_sources"), func(e *env) {
		e.hosts = func(HostScope) Host {
			return hostFunc(func(_ context.Context, tool string, _ json.RawMessage) ([]byte, bool) {
				if tool == "audit_get_guide" {
					e.secondAnswered() // the first call ends last
				}
				return []byte(`{}`), false
			})
		}
	})
	id := e.run("return 1").RunID
	e.b.replayIdle = 50 * time.Millisecond
	e.sp.script = func(w *fakeWorker) { _, _ = w.Call("audit_get_guide", map[string]any{"b": 1, "a": 2}) }
	begin := time.Now()
	_, err := e.replay(id)
	wantRefusal(t, err, CodeReplayDivergence)
	if took := time.Since(begin); took > 20*time.Second {
		t.Errorf("it took %s", took)
	}
}

// procSpawner starts the real worker as a plain process: a test of the script engine, not of the sandbox.
type procSpawner struct{ exe string }

func (procSpawner) Available() error { return nil }

func (s procSpawner) Start(context.Context, SpawnOptions) (Worker, error) {
	cmd := exec.Command(s.exe) //nolint:gosec // G204: the worker this test built
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	return &procWorker{cmd: cmd, in: in, out: out}, cmd.Start()
}

type procWorker struct {
	cmd *exec.Cmd
	in  io.WriteCloser
	out io.ReadCloser
}

func (w *procWorker) Stdin() io.WriteCloser { return w.in }
func (w *procWorker) Stdout() io.ReadCloser { return w.out }
func (w *procWorker) Kill()                 { _ = w.cmd.Process.Kill() }
func (w *procWorker) Wait() error           { return w.cmd.Wait() }
func (w *procWorker) Mode() string          { return ModeLPAC }
func (w *procWorker) SHA256() string        { return strings.Repeat("ab", 32) }

// realWorker makes the broker of the test run scripts in the real worker, built here.
func (e *env) realWorker(t *testing.T) {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "worker")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	build := exec.Command("go", "build", "-o", exe, "../../cmd/unravis-sandbox") //nolint:gosec // G204: go build into the test's own folder
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	e.b.cfg.Spawner, e.b.cfg.RequiredMitigations, e.b.helloWait = procSpawner{exe}, nil, HelloTimeout
}

// Real JavaScript in the real worker, over the real tools on the demo data and a real sealed case: random numbers, the clock and two calls
// at once come back the same; a script that measures time does not, and the answer says so.
func TestReplayRealScripts(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the worker")
	}
	e := newEnv(t, nil)
	e.realWorker(t)
	for _, c := range []struct {
		name, code string
		same       bool
	}{
		{"random and tools", `const [a, b] = await Promise.all([unravis.audit_get_guide({}), unravis.audit_list_sources({})]);
			return {r: [Math.random(), Math.random()], a, n: JSON.stringify(b).length}`, true},
		{"thrown error", `throw new Error("no " + Math.random())`, true},
		{"measured time", `const t = Date.now(); for (let i = 0; i < 3e5; i++) {} return performance.now() + Date.now() - t`, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			res := e.run(c.code)
			if c.name != "thrown error" && res.Status != casestore.RunOK {
				t.Fatalf("%+v", res.Error)
			}
			got, err := e.replay(res.RunID)
			t.Logf("%+v %v", got, err)
			if c.same && (err != nil || !got.Same) {
				t.Error("the replay is not the same")
			}
			if !c.same && err == nil && got.Same {
				t.Error("a script that waits for time to go by cannot end the same on a clock that stands still")
			}
		})
	}
	e.verify()
}
