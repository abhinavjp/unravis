package capture

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Nothing of the caller's environment may reach the elevated PowerShell: the list is whole and fixed.
func TestRecorderEnvIsMinimal(t *testing.T) {
	t.Setenv("PATH", "/planted")
	t.Setenv("PSModulePath", "/planted")
	t.Setenv("COR_PROFILER", "planted")
	env := recorderEnv(systemFolders{System: `C:\Windows\System32`, Windows: `C:\Windows`, ProgramData: `C:\ProgramData`, ProgramFiles: `C:\Program Files`}, `C:\p\run-1`, 30)
	got := map[string]string{}
	for _, e := range env {
		k, v, _ := strings.Cut(e, "=")
		got[k] = v
	}
	for k, want := range map[string]string{
		"PATH": `C:\Windows\System32;C:\Windows`, "PSModulePath": `C:\Windows\System32\WindowsPowerShell\v1.0\Modules`,
		"SystemRoot": `C:\Windows`, "SystemDrive": "C:", "TEMP": `C:\p\run-1`, "TMP": `C:\p\run-1`, "UNRAVIS_CAPTURE_SECONDS": "30",
	} {
		if got[k] != want {
			t.Errorf("%s = %q, want %q", k, got[k], want)
		}
	}
	if len(env) != 13 || strings.Contains(strings.Join(env, "\n"), "planted") {
		t.Errorf("the environment is not the fixed one: %v", env)
	}
}

func TestWatchdogActs(t *testing.T) {
	other := errors.New("no folder")
	for _, c := range []struct {
		name       string
		parentGone bool
		lockErr    error
		holder     uint32
		want       bool
	}{
		{"the capture was killed", true, nil, 0, true},
		{"the capture ended and a new one runs", true, ErrBusy, 99, false},
		{"a new process has the old id", true, ErrBusy, 7, false},
		{"the capture hangs with the lock", false, ErrBusy, 7, true},
		{"the process lives on but another one captures", false, ErrBusy, 99, false},
		{"the lock cannot be tried", true, other, 0, false},
	} {
		if got := watchdogActs(c.parentGone, c.lockErr, c.holder, 7); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

func TestSettleStop(t *testing.T) {
	bad := errors.New("refused")
	good := func() (SessionStats, error) { return SessionStats{LostEvents: 2}, nil }
	fails := func() (SessionStats, error) { return SessionStats{}, bad }
	never := func() (bool, SessionStats, error) { t.Error("stopped twice"); return false, SessionStats{}, nil }
	if st, err := settleStop(good, never); err != nil || st.LostEvents != 2 {
		t.Errorf("good: %+v %v", st, err)
	}
	if st, err := settleStop(fails, func() (bool, SessionStats, error) { return true, SessionStats{LostEvents: 5}, nil }); err != nil || st.LostEvents != 5 {
		t.Errorf("by name: %+v %v", st, err)
	}
	st, err := settleStop(fails, func() (bool, SessionStats, error) { return false, SessionStats{}, nil })
	if err != nil || len(st.Why) != 1 || st.Why[0] != WhyLossUnknown {
		t.Errorf("gone: %+v %v", st, err)
	}
	_, err = settleStop(fails, func() (bool, SessionStats, error) { return false, SessionStats{}, bad })
	var r *ReasonError
	if !errors.As(err, &r) || !r.MayRemain || r.Word != "stop-session" {
		t.Errorf("both failed: %v", err)
	}
}

// A stop that failed or a reader that was cut off is never "no lost events", and what may still run is never denied.
func TestRunNetworkSaysWhatIsNotKnown(t *testing.T) {
	bg := context.Background()
	r := RunNetwork(bg, fakeSession{stats: SessionStats{Why: []string{WhyLossUnknown}, Recorded: 4900 * time.Millisecond}}, &fakeIdentity{}, 5, time.Now, nil)
	if r.State != StateIncomplete || r.Network.LostEvents != nil || r.MeasuredMs != 4900 || !strings.Contains(FormatText(r), "Lost events: unknown") {
		t.Errorf("loss unknown: %+v\n%s", r, FormatText(r))
	}
	r = RunNetwork(bg, fakeSession{stats: SessionStats{Why: []string{WhyReaderCut}}}, &fakeIdentity{}, 5, time.Now, nil)
	if r.State != StateIncomplete || r.Network.LostEvents == nil || r.Incomplete[0] != WhyReaderCut {
		t.Errorf("reader cut: %+v", r)
	}
	started := 0
	r = RunNetwork(bg, fakeSession{err: &ReasonError{Word: "stop-session", Err: io.EOF, MayRemain: true}}, &fakeIdentity{}, 5, time.Now, func() { started++ })
	if r.State != StateFailed || strings.Contains(r.Say, "Nothing was left") || !strings.Contains(r.Say, "capture cleanup") || started != 0 {
		t.Errorf("may remain: %s", r.Say)
	}
	// Setup and drain are not recording time: without a measured time there is none, whatever the clock says.
	clock := &fakeClock{t: time.Unix(1_800_000_000, 0)}
	r = RunNetwork(bg, fakeSession{}, &fakeIdentity{}, 5, func() time.Time { clock.t = clock.t.Add(time.Minute); return clock.t }, func() { started++ })
	if r.MeasuredMs != 0 || started != 1 {
		t.Errorf("measured %d, started %d", r.MeasuredMs, started)
	}
}

func TestStartOutsideJobFallsBack(t *testing.T) {
	var tried []bool
	err := StartOutsideJob(func(b bool) error {
		tried = append(tried, b)
		if b {
			return errors.New("access denied")
		}
		return nil
	})
	if err != nil || fmt.Sprint(tried) != "[true false]" {
		t.Errorf("%v %v", tried, err)
	}
	tried = nil
	if err := StartOutsideJob(func(b bool) error { tried = append(tried, b); return nil }); err != nil || len(tried) != 1 {
		t.Errorf("started twice: %v %v", tried, err)
	}
}

func TestCancelMeaning(t *testing.T) {
	if cancelMeaning(true, 0) != leftCancelled || cancelMeaning(true, recorderNothing) != leftNothing || cancelMeaning(true, 5) != leftUnknown || cancelMeaning(false, 0) != leftUnknown {
		t.Error("an exit code is read wrong")
	}
}

// defenderRig is a Defender capture on a temporary folder.
type defenderRig struct {
	base     string
	calls    []string
	left     leftover
	steps    defenderSteps
	answer   string
	err      error
	hang     bool
	onScript func(dir string)
}

func newDefenderRig(t *testing.T) *defenderRig {
	r := &defenderRig{base: t.TempDir(), left: leftNothing, answer: recordingMark + "\n" + `{"stage":"done","scans":0}` + "\n"}
	log := func(s string) { r.calls = append(r.calls, s) }
	r.steps = defenderSteps{
		lock:     func() (string, func(), error) { log("lock"); return r.base, func() { log("unlock") }, nil },
		present:  func() bool { return true },
		watchdog: func(int) error { log("watchdog"); return nil },
		script: func(ctx context.Context, dir string, _ int, out io.Writer) error {
			log("script")
			if err := os.WriteFile(filepath.Join(dir, "defender.etl"), []byte("paths"), 0o600); err != nil {
				t.Error(err)
			}
			_, _ = io.WriteString(out, r.answer)
			if r.onScript != nil {
				r.onScript(dir)
			}
			if r.hang {
				<-ctx.Done()
				return ctx.Err()
			}
			return r.err
		},
		cancel: func(string) leftover { log("cancel"); return r.left },
	}
	return r
}

func (r *defenderRig) runs(t *testing.T) []string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(r.base, runPrefix+"*"))
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestDefenderRecordNormal(t *testing.T) {
	r := newDefenderRig(t)
	started := 0
	raw, err := r.steps.record(context.Background(), 5, func() { started++ })
	if err != nil || !strings.Contains(string(raw), "done") || started != 1 {
		t.Fatalf("%q %v started %d", raw, err, started)
	}
	if got := strings.Join(r.calls, " "); got != "lock watchdog script unlock" {
		t.Errorf("a normal end cancels nothing: %s", got)
	}
	if left := r.runs(t); len(left) != 0 {
		t.Errorf("the recording was left behind: %v", left)
	}
}

// Whatever cuts the script off, our recording is cancelled and deleted and the sentence is true. Before our recording began nothing is
// cancelled: what runs then is another person's.
func TestDefenderRecordAbnormalEnds(t *testing.T) {
	const cancelled, untouched = "lock watchdog script cancel unlock", "lock watchdog script unlock"
	for name, c := range map[string]struct {
		prep      func(*defenderRig, context.CancelFunc)
		word      string
		mayRemain bool
		calls     string
	}{
		"stopped by the person": {func(r *defenderRig, stop context.CancelFunc) {
			r.answer, r.hang, r.left = recordingMark+"\n", true, leftCancelled
			r.onScript = func(string) { stop() }
		}, "stopped-early", false, cancelled},
		"stopped before the recording began": {func(r *defenderRig, stop context.CancelFunc) {
			r.answer, r.hang = "", true
			r.onScript = func(string) { stop() }
		}, "stopped-early", false, untouched},
		"PowerShell was killed": {func(r *defenderRig, _ context.CancelFunc) {
			r.answer, r.err, r.left = recordingMark+"\n", errors.New("exit 1"), leftCancelled
		}, "no-answer", false, cancelled},
		"PowerShell did not start": {func(r *defenderRig, _ context.CancelFunc) { r.answer, r.err = "", errors.New("no such file") }, "powershell", false, untouched},
		"the cancel failed too": {func(r *defenderRig, _ context.CancelFunc) {
			r.answer, r.err, r.left = recordingMark+"\n", errors.New("exit 1"), leftUnknown
		}, "no-answer", true, cancelled},
		"an answer that is cut short": {func(r *defenderRig, _ context.CancelFunc) { r.answer = recordingMark + "\n" + `{"stage":"do` }, "no-answer", false, cancelled},
	} {
		r := newDefenderRig(t)
		ctx, stop := context.WithCancel(context.Background())
		c.prep(r, stop)
		_, err := r.steps.record(ctx, 5, func() {})
		stop()
		var re *ReasonError
		if !errors.As(err, &re) || re.Word != c.word || re.MayRemain != c.mayRemain {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if got := strings.Join(r.calls, " "); got != c.calls {
			t.Errorf("%s: %s", name, got)
		}
		say := refused(SavedCapture{}, err).Say
		if strings.Contains(say, "Nothing was left running") == c.mayRemain || strings.Contains(say, "capture cleanup") != c.mayRemain {
			t.Errorf("%s: %s", name, say)
		}
		// Only a marked folder may stay, and only when the recorder may still run: the next capture then cancels again.
		left := r.runs(t)
		if (len(left) == 1) != c.mayRemain {
			t.Errorf("%s: left %v", name, left)
		}
		for _, d := range left {
			if files, _ := os.ReadDir(d); len(files) != 1 || files[0].Name() != recordingFile {
				t.Errorf("%s: %s holds %v, want only the mark", name, d, files)
			}
		}
	}
}

func TestDefenderRecordRefusals(t *testing.T) {
	started := func() { t.Error("said to have started before a refusal") }
	busy := newDefenderRig(t)
	busy.steps.lock = func() (string, func(), error) { return "", nil, ErrBusy }
	if _, err := busy.steps.record(context.Background(), 5, started); !errors.Is(err, ErrBusy) || len(busy.calls) != 0 {
		t.Errorf("busy: %v %v", err, busy.calls)
	}
	none := newDefenderRig(t)
	none.steps.present = func() bool { return false }
	_, err := none.steps.record(context.Background(), 5, started)
	if say := refused(SavedCapture{}, err); say.Reason != "recorder-missing" || !strings.Contains(say.Say, "wpr.exe") || strings.Contains(say.Say, "version of Microsoft Defender") {
		t.Errorf("no recorder: %+v", say)
	}
	dog := newDefenderRig(t)
	dog.steps.watchdog = func(int) error { return errors.New("no process") }
	if _, err := dog.steps.record(context.Background(), 5, started); err == nil || len(dog.runs(t)) != 0 || strings.Contains(strings.Join(dog.calls, " "), "script") {
		t.Errorf("no watchdog: %v %v", err, dog.calls)
	}
}

// The recorder is cancelled for a leftover only when a marked run folder shows it was ours.
func TestClearRuns(t *testing.T) {
	r := newDefenderRig(t)
	if got := clearRuns(r.base, r.steps.cancel); got != leftNothing || len(r.calls) != 0 {
		t.Errorf("nothing left behind, yet: %v", r.calls)
	}
	old := filepath.Join(r.base, runPrefix+"old")
	if err := os.MkdirAll(old, 0o700); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(old, "defender.etl"), []byte("paths"), 0o600)
	if got := clearRuns(r.base, r.steps.cancel); got != leftNothing || len(r.calls) != 0 || len(r.runs(t)) != 0 {
		t.Errorf("a run that never recorded: %v, left %v", r.calls, r.runs(t))
	}
	if err := os.MkdirAll(old, 0o700); err != nil {
		t.Fatal(err)
	}
	markRecording(old)
	if _, err := r.steps.record(context.Background(), 5, func() {}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(r.calls, " "); got != "lock cancel watchdog script unlock" || len(r.runs(t)) != 0 {
		t.Errorf("%s, left %v", got, r.runs(t))
	}
}

func TestScriptOutput(t *testing.T) {
	n := 0
	o := &scriptOutput{limit: 40, started: func() { n++ }}
	for _, p := range []string{"WARNING\r\nunravis: rec", "ording\r\n", recordingMark, strings.Repeat("x", 100)} {
		if w, err := o.Write([]byte(p)); w != len(p) || err != nil {
			t.Errorf("write: %d %v", w, err)
		}
	}
	if n != 1 || len(o.bytes()) != 40 {
		t.Errorf("started %d times, kept %d bytes", n, len(o.bytes()))
	}
}

func TestDefenderListsAreMarked(t *testing.T) {
	row := func(n int) string {
		out := make([]string, n)
		for i := range out {
			out[i] = fmt.Sprintf(`{"name":"p%d.exe","count":1,"totalMs":%d}`, i, i)
		}
		return strings.Join(out, ",")
	}
	parse := func(n int) SavedCapture {
		return ParseDefender(SavedCapture{}, []byte(`{"stage":"done","cap":1000,"runningMode":"Normal","scans":1,"processes":[`+row(n)+`]}`))
	}
	if r := parse(maxResultRows); r.State != StateOK {
		t.Errorf("a full list is not a cut one: %+v", r)
	}
	if r := parse(maxResultRows + 1); r.State != StateIncomplete || r.Incomplete[0] != WhyRowsCut || len(r.Defender.Processes) != maxResultRows {
		t.Errorf("cut list: %+v", r)
	}
	unread := ParseDefender(SavedCapture{}, []byte(`{"stage":"done","runningMode":"Normal","scansFailed":true,"processes":[`+row(2)+`]}`))
	if unread.Defender.Scans != nil || len(unread.Defender.Processes) != 2 || !strings.Contains(FormatText(unread), "could not be read") || !strings.Contains(FormatText(unread), "Scans listed: unknown") {
		t.Errorf("unread scans: %s", FormatText(unread))
	}
	// A script that says its recording failed may have met somebody else's: that is not denied.
	if r := ParseDefender(SavedCapture{}, []byte(`{"stage":"record","failed":true,"errorId":"x"}`)); !strings.Contains(r.Say, "capture cleanup") {
		t.Errorf("record failed: %s", r.Say)
	}
}
