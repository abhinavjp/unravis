package blackbox

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

// BL-1550: an update helper that is killed at any point must leave every service that ran before either running or about to be
// started again by Windows. scmFake stands for the Windows service manager and for the two service programs: a program that
// understands the "program replaced" control ends itself with an error when its file was replaced, and Windows then starts it
// again (pending). A requested stop is never started again.

type helperKilled struct{}

type scmFake struct {
	exe      string
	state    map[string]SvcState
	image    map[string]string // the program text each service runs
	pending  map[string]bool   // Windows will start it again after a failure
	calls    []string
	oldKnows bool // the program installed before the update understands the control
	// noRecovery is the service whose recovery actions are not the ones Install sets.
	noRecovery string
	// kill: the helper dies just before step killAt (0: never). step counts every change the helper makes.
	step, killAt int
}

func (s *scmFake) tick(what string) {
	s.step++
	if s.killAt != 0 && s.step == s.killAt {
		panic(helperKilled{})
	}
	s.calls = append(s.calls, what)
}

func (s *scmFake) knows(name string) bool {
	return s.oldKnows || strings.HasPrefix(s.image[name], "MZ program, ")
}

func (s *scmFake) State(name string) (SvcState, error) {
	if st, ok := s.state[name]; ok {
		return st, nil
	}
	return SvcNotInstalled, nil
}
func (s *scmFake) Create(ServiceSpec) error { return errors.New("not in this test") }
func (s *scmFake) Start(name string) error {
	s.tick("start " + name)
	return s.launch(name)
}

// launch is what both a helper's Start and Windows' own restart do.
func (s *scmFake) launch(name string) error {
	b, err := os.ReadFile(s.exe)
	if err != nil {
		return err
	}
	s.image[name], s.state[name], s.pending[name] = string(b), SvcRunning, false
	return nil
}
func (s *scmFake) Stop(name string) error {
	s.tick("stop " + name)
	s.state[name], s.pending[name] = SvcStopped, false
	return nil
}
func (s *scmFake) Delete(string) error                 { return errors.New("not in this test") }
func (s *scmFake) Repair(string) (RepairResult, error) { return RepairResult{}, nil }

func (s *scmFake) prepareSelfRestart(name string) error {
	if name == s.noRecovery {
		return errors.New("recovery actions differ")
	}
	return nil
}

func (s *scmFake) askSelfRestart(name string) error {
	s.tick("ask " + name)
	if s.state[name] != SvcRunning {
		return errors.New("the service is not running")
	}
	b, _ := os.ReadFile(s.exe)
	if !s.knows(name) || len(b) == 0 || string(b) == s.image[name] {
		return nil // an older program ignores the control; a newer one obeys only when its file was replaced
	}
	s.state[name], s.pending[name] = SvcStopped, true
	return nil
}

type bl1550Case struct {
	oldKnows      bool
	refuseReplace bool // Windows refuses a rename over the program
	rollback      bool // the new program's status page never answers
	sqlStopped    bool
	noRecovery    string
}

// run1550 runs one update with a helper that dies before step killAt, and returns the fake, whether the helper was killed,
// and the result.
func run1550(t *testing.T, c bl1550Case, killAt int) (g *svcRig, s *scmFake, killed bool, res UpdateResult, err error) {
	t.Helper()
	g = updateRig(t)
	env := &fakeSQLEnv{fakeEnv: g.env}
	s = &scmFake{exe: g.installedExe(), oldKnows: c.oldKnows, noRecovery: c.noRecovery, killAt: killAt,
		state:   map[string]SvcState{ServiceName: SvcRunning, SQLServiceName: SvcRunning},
		image:   map[string]string{ServiceName: "MZ program", SQLServiceName: "MZ program"},
		pending: map[string]bool{}}
	if c.sqlStopped {
		s.state[SQLServiceName] = SvcStopped
	}
	g.m.Svc, g.m.Env = s, env
	if e := writeSQLInstallMarker(sqlInstallMarkerPath(g.prog), g.cfg.Folder, g.p.ConfigPath); e != nil {
		t.Fatal(e)
	}
	if c.rollback {
		g.env.aliveFails = 1 << 20
	}
	sid, e := sqlServiceSID(SQLServiceName)
	if e != nil {
		t.Fatal(e)
	}
	g.m.rename = func(from, to string) error {
		if _, e := os.Stat(to); c.refuseReplace && to == s.exe && e == nil {
			return errors.New("access is denied")
		}
		s.tick("rename")
		if to == s.exe && aceGrantNeeded(env.acl(from), sqlAllowACE(maskSQLProgram, sid)) {
			t.Errorf("a program was put in place that the SQL service may not start (BL-1562)")
		}
		if e := os.Rename(from, to); e != nil { //nolint:gosec // test paths
			return e
		}
		env.setACL(to, env.acl(from)) // as Windows does
		return nil
	}
	g.m.link = func(from, to string) error {
		s.tick("link")
		return os.Link(from, to)
	}
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(helperKilled); !ok {
				panic(r)
			}
			killed = true
		}
	}()
	res, err = g.m.Update()
	return g, s, false, res, err
}

// everyKill runs the update once for every step the helper can die before, and hands each outcome to check.
func everyKill(t *testing.T, c bl1550Case, check func(t *testing.T, g *svcRig, s *scmFake)) {
	t.Helper()
	for killAt := 1; ; killAt++ {
		g, s, killed, _, _ := run1550(t, c, killAt)
		if !killed {
			if killAt < 4 {
				t.Fatalf("the update made only %d changes: %v", killAt-1, s.calls)
			}
			return
		}
		check(t, g, s)
		if t.Failed() {
			t.Fatalf("helper killed before step %d, after %v", killAt, s.calls)
		}
	}
}

// neverLeftStopped: every service that ran is running, or Windows starts it again and a program is there to start.
func neverLeftStopped(names ...string) func(*testing.T, *svcRig, *scmFake) {
	return func(t *testing.T, g *svcRig, s *scmFake) {
		t.Helper()
		_, exeErr := os.Stat(g.installedExe())
		for _, name := range names {
			switch {
			case s.state[name] == SvcRunning:
			case s.pending[name] && exeErr == nil:
				if e := s.launch(name); e != nil {
					t.Errorf("%s could not be started again: %v", name, e)
				}
			default:
				t.Errorf("%s is left %s and nothing starts it again", name, s.state[name])
			}
		}
	}
}

func programInPlace(t *testing.T, g *svcRig) {
	t.Helper()
	if got, e := os.ReadFile(g.installedExe()); e != nil || (string(got) != "MZ program" && string(got) != "MZ program, newer") {
		t.Errorf("the installed program is %q, %v", got, e)
	}
}

func TestBL1550KilledHelperLeavesTheServicesRunning(t *testing.T) {
	for _, tc := range []struct {
		name string
		c    bl1550Case
	}{
		{"update", bl1550Case{oldKnows: true}},
		{"update that is rolled back", bl1550Case{oldKnows: true, rollback: true}},
		{"SQL service stopped", bl1550Case{oldKnows: true, sqlStopped: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			names := []string{ServiceName, SQLServiceName}
			if tc.c.sqlStopped {
				names = names[:1]
			}
			everyKill(t, tc.c, func(t *testing.T, g *svcRig, s *scmFake) {
				for _, call := range s.calls {
					if strings.HasPrefix(call, "stop ") {
						t.Errorf("a stop was requested: %s", call)
					}
				}
				programInPlace(t, g) // a rename over the program leaves no moment without one
				neverLeftStopped(names...)(t, g, s)
				if tc.c.sqlStopped && s.state[SQLServiceName] != SvcStopped {
					t.Errorf("the SQL service was stopped and must stay stopped")
				}
			})
		})
	}
}

// Windows may refuse a rename over a program that runs. The program is then moved aside first: a helper killed between the two
// renames leaves no program in place, but both services still run.
func TestBL1550RefusedReplaceMovesTheRunningProgramAside(t *testing.T) {
	for _, rollback := range []bool{false, true} {
		noProgram := 0
		everyKill(t, bl1550Case{oldKnows: true, refuseReplace: true, rollback: rollback}, func(t *testing.T, g *svcRig, s *scmFake) {
			if _, e := os.Stat(g.installedExe()); e != nil {
				noProgram++
				if s.state[ServiceName] != SvcRunning || s.state[SQLServiceName] != SvcRunning {
					t.Errorf("no program in place and a service is not running")
				}
				return
			}
			programInPlace(t, g)
			neverLeftStopped(ServiceName, SQLServiceName)(t, g, s)
		})
		if want := map[bool]int{false: 1, true: 2}[rollback]; noProgram != want {
			t.Fatalf("rollback %v: %d kill points without a program, want %d (one per swap)", rollback, noProgram, want)
		}
	}
}

func TestBL1550UpdateWithoutAStop(t *testing.T) {
	g, s, _, res, err := run1550(t, bl1550Case{oldKnows: true}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Updated || !res.Restarted || !res.SQLRestarted || res.SQLNote != "" {
		t.Fatalf("%+v", res)
	}
	for _, name := range []string{ServiceName, SQLServiceName} {
		if s.state[name] != SvcRunning || s.image[name] != "MZ program, newer" {
			t.Fatalf("%s: %s running %q", name, s.state[name], s.image[name])
		}
	}
	if strings.Contains(strings.Join(s.calls, ";"), "stop ") {
		t.Fatalf("a stop was requested: %v", s.calls)
	}
	if updText(t, g.installedExe()+OldProgramSuffix) != "MZ program" {
		t.Fatal("the previous program was not kept")
	}
	if left, _ := os.ReadDir(g.prog); len(left) == 0 {
		t.Fatal("program folder is empty")
	} else {
		for _, e := range left {
			if strings.Contains(e.Name(), ".new-") {
				t.Fatalf("left behind: %s", e.Name())
			}
		}
	}
}

func TestBL1550RollbackWithoutAStopLeavesSQLAlone(t *testing.T) {
	g, s, _, res, err := run1550(t, bl1550Case{oldKnows: true, rollback: true}, 0)
	var ue *UpdateError
	if !errors.As(err, &ue) || !ue.RolledBack || !ue.Running {
		t.Fatalf("%v %+v", err, ue)
	}
	if res.SQLRestarted || res.SQLNote != "" {
		t.Fatalf("%+v", res)
	}
	if updText(t, g.installedExe()) != "MZ program" || s.image[ServiceName] != "MZ program" || s.state[ServiceName] != SvcRunning {
		t.Fatalf("recorder %s running %q", s.state[ServiceName], s.image[ServiceName])
	}
	joined := strings.Join(s.calls, ";")
	if strings.Contains(joined, "stop ") || strings.Contains(joined, SQLServiceName) {
		t.Fatalf("the SQL service never left the previous program and must not be touched: %v", s.calls)
	}
}

// The first update from a program that does not know the control: it ignores it, so the helper stops and starts each service
// as before, but only after the new program is in place. A kill between that stop and start still leaves the service stopped
// (with the new program ready for the next start); no other kill point does.
func TestBL1550OlderProgramIsStoppedOnlyAfterTheSwap(t *testing.T) {
	_, s, _, res, err := run1550(t, bl1550Case{}, 0)
	if err != nil || !res.Updated || !res.Restarted || !res.SQLRestarted {
		t.Fatalf("%v %+v", err, res)
	}
	if s.image[ServiceName] != "MZ program, newer" || s.image[SQLServiceName] != "MZ program, newer" {
		t.Fatalf("%v", s.image)
	}
	stopped := 0
	everyKill(t, bl1550Case{}, func(t *testing.T, g *svcRig, s *scmFake) {
		for _, name := range []string{ServiceName, SQLServiceName} {
			if s.state[name] == SvcRunning {
				continue
			}
			stopped++
			if last := s.calls[len(s.calls)-1]; last != "stop "+name {
				t.Errorf("%s is stopped but the last step was %q", name, last)
			}
			if updText(t, g.installedExe()) != "MZ program, newer" {
				t.Errorf("%s was stopped before the new program was in place", name)
			}
		}
	})
	if stopped != 2 {
		t.Fatalf("%d kill points with a stopped service, want 2 (one per service)", stopped)
	}
}

// Recovery actions an administrator changed are not relied on, and not changed: the update stops and starts as before.
func TestBL1550ChangedRecoveryActionsKeepTheStopAndStart(t *testing.T) {
	_, s, _, res, err := run1550(t, bl1550Case{oldKnows: true, noRecovery: SQLServiceName}, 0)
	if err != nil || !res.Updated || !res.SQLRestarted {
		t.Fatalf("%v %+v", err, res)
	}
	joined := strings.Join(s.calls, ";")
	if strings.Contains(joined, "ask ") || !strings.HasPrefix(joined, "stop "+SQLServiceName+";stop "+ServiceName) {
		t.Fatalf("%v", s.calls)
	}
}

// A helper that was killed after the swap left services on the previous program. The next update finds the program current
// and tells them; a service obeys only when its own file was replaced.
func TestBL1550CurrentProgramTellsServicesThatMissedTheSwap(t *testing.T) {
	g := updateRig(t)
	if err := os.WriteFile(g.installedExe(), []byte("MZ program, newer"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := &scmFake{exe: g.installedExe(), oldKnows: true,
		state:   map[string]SvcState{ServiceName: SvcRunning, SQLServiceName: SvcRunning},
		image:   map[string]string{ServiceName: "MZ program", SQLServiceName: "MZ program, newer"},
		pending: map[string]bool{}}
	g.m.Svc = s
	res, err := g.m.Update()
	if err != nil || res.Updated {
		t.Fatalf("%v %+v", err, res)
	}
	if !s.pending[ServiceName] || s.pending[SQLServiceName] || s.state[SQLServiceName] != SvcRunning {
		t.Fatalf("pending %v state %v calls %v", s.pending, s.state, s.calls)
	}
}

func TestBL1550ProgramWatch(t *testing.T) {
	p := t.TempDir() + "/prog.exe"
	if err := os.WriteFile(p, []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	w := WatchProgram(p)
	if w.Replaced() {
		t.Fatal("the same program counts as replaced")
	}
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if w.Replaced() {
		t.Fatal("a missing program counts as replaced: the service would end with nothing to start")
	}
	if err := os.WriteFile(p, []byte("two"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !w.Replaced() {
		t.Fatal("another program in place is not noticed")
	}
	if WatchProgram(p + ".missing").Replaced() {
		t.Fatal("a program that could not be read at the start must never count as replaced")
	}
}

// scriptedSvc answers State from a script (its last entry repeats) until a Start, and refuses a Stop as Windows does for a
// service that is already ending.
type scriptedSvc struct {
	*scmFake
	script  []SvcState
	started bool
}

func (s *scriptedSvc) State(string) (SvcState, error) {
	if s.started {
		return SvcRunning, nil
	}
	st := s.script[0]
	if len(s.script) > 1 {
		s.script = s.script[1:]
	}
	return st, nil
}

func (s *scriptedSvc) Start(string) error { s.started = true; return nil }
func (s *scriptedSvc) Stop(string) error {
	return errors.New("the service cannot accept control messages at this time")
}
func (s *scriptedSvc) askSelfRestart(string) error { s.calls = append(s.calls, "ask"); return nil }

// A slow service can act on the control just when the helper gives up waiting. Windows then refuses the stop, which is no reason
// to roll a good update back.
func TestBL1550StopRefusedBecauseTheServiceIsAlreadyEnding(t *testing.T) {
	g := updateRig(t)
	script := []SvcState{}
	for range int(selfRestartGrace/(250*time.Millisecond)) + 2 { // cycleService's own look and every look of leftRunning
		script = append(script, SvcRunning)
	}
	s := &scriptedSvc{scmFake: &scmFake{}, script: append(script, SvcStopPending, SvcStopped)}
	g.m.Svc = s
	if err := g.m.cycleService(ServiceName); err != nil || !s.started {
		t.Fatalf("started %v, %v", s.started, err)
	}
}

// Windows may just be starting the service on the previous program when the helper looks. It is told once it runs; waiting for
// it to stop by itself would fail, and a rollback would then report the failed program as the previous one.
func TestBL1550AStartingServiceIsToldOnceItRuns(t *testing.T) {
	g := updateRig(t)
	s := &scriptedSvc{scmFake: &scmFake{}, script: []SvcState{SvcStartPending, SvcStartPending, SvcRunning, SvcRunning, SvcStopped}}
	g.m.Svc = s
	if err := g.m.cycleService(ServiceName); err != nil || !s.started || len(s.calls) != 1 {
		t.Fatalf("started %v, calls %v, %v", s.started, s.calls, err)
	}
}

// A swap that Windows refuses no longer restarts the recorder, so nothing reads the helper's "never-started" at a start. The
// running updater must read it itself, or it would try the same version at every check for ever.
func TestBL1550AnUpdateThatNeverSwapsIsTriedTwiceOnly(t *testing.T) {
	r := newSURig(t, UpdateInstall)
	apply := r.u.Apply
	r.u.Apply = func(p, s string) error {
		mark, ok := readPendingMarker(r.u.Dir)
		if !ok {
			t.Fatal("no marker")
		}
		if err := writeUpdateResult(r.u.Dir, mark, UpdateNeverStarted, time.Now()); err != nil {
			t.Fatal(err)
		}
		return apply(p, s)
	}
	for range 5 {
		r.u.CheckOnce(context.Background())
	}
	if r.applies != 2 || r.u.Status().State != "skipped" {
		t.Fatalf("%d tries, status %+v", r.applies, r.u.Status())
	}
}

// In a live update the SQL service was never stopped, so a grant that fails must not be reported as a stopped service.
func TestBL1550FailedGrantDoesNotSayTheRunningSQLServiceIsStopped(t *testing.T) {
	g := updateRig(t) // its Env cannot grant
	if e := writeSQLInstallMarker(sqlInstallMarkerPath(g.prog), g.cfg.Folder, g.p.ConfigPath); e != nil {
		t.Fatal(e)
	}
	if ok, note := g.m.finishSQLUpdate(g.prog, true, true, true, true, true); ok || !strings.Contains(note, "goes on with the previous program") {
		t.Fatalf("%v %q", ok, note)
	}
}
