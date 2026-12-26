package blackbox

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// updateRig is an installed, running recorder and a newer program on the app side.
func updateRig(t *testing.T) *svcRig {
	t.Helper()
	g := newSvcRig(t)
	g.cfg.LogPaths = []string{filepath.Join(g.root, "logs")} // the default is a Windows path
	if _, err := g.m.Install(g.cfg); err != nil {
		t.Fatal(err)
	}
	g.m.Svc = &twoSvc{host: g.svc, sql: &fakeSvc{}}
	if err := os.WriteFile(g.env.exe, []byte("MZ program, newer"), 0o755); err != nil {
		t.Fatal(err)
	}
	return g
}

func (g *svcRig) installedExe() string { return filepath.Join(g.prog, InstalledExeName) }

func updText(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

type updateSQLControl struct {
	*twoSvc
	stateCalls int
	stopErr    error
}

func (s *updateSQLControl) State(name string) (SvcState, error) {
	if name == SQLServiceName {
		s.stateCalls++
	}
	return s.twoSvc.State(name)
}

func (s *updateSQLControl) Stop(name string) error {
	if name == SQLServiceName && s.stopErr != nil {
		s.sql.calls = append(s.sql.calls, "stop")
		return s.stopErr
	}
	return s.twoSvc.Stop(name)
}

// installedGrants are the launch grants made on the installed program itself, without those made on a staged copy before the swap (BL-1562).
func installedGrants(g *svcRig, env *fakeSQLEnv) []string {
	var out []string
	for _, call := range env.sqlGranted {
		if strings.HasPrefix(call, g.installedExe()+" ") {
			out = append(out, call)
		}
	}
	return out
}

func TestUpdateSQLService(t *testing.T) {
	const skippedGrantNote = "The SQL service could not be restarted because its launch permission was not restored (custom or missing install record). Run install-sql again."
	for _, tc := range []struct {
		name                          string
		initial, final                SvcState
		fault, record, note           string
		updated, restarted            bool
		states, stops, starts, grants int
	}{
		{name: "running", initial: SvcRunning, final: SvcRunning, updated: true, restarted: true, states: 2, stops: 1, starts: 1, grants: 1},
		{name: "stopped", initial: SvcStopped, final: SvcStopped, updated: true, states: 1, grants: 1},
		{name: "not installed", updated: true, states: 1},
		{name: "already current", initial: SvcRunning, final: SvcRunning, fault: "current"},
		{name: "stop fails", initial: SvcRunning, final: SvcRunning, fault: "stop", states: 1, stops: 1},
		{name: "staging fails", initial: SvcRunning, final: SvcRunning, fault: "stage", restarted: true, states: 2, stops: 1, starts: 1},
		{name: "swap retries exhausted", initial: SvcRunning, final: SvcRunning, fault: "swap", restarted: true, states: 2, stops: 1, starts: 1},
		{name: "recorder rollback replaces executable", initial: SvcRunning, final: SvcRunning, fault: "rollback", restarted: true, states: 2, stops: 1, starts: 1, grants: 1},
		{name: "rollback SQL restart fails", initial: SvcRunning, final: SvcStopped, fault: "rollback start", note: "could not be restarted", states: 2, stops: 1, starts: 1, grants: 1},
		{name: "grant fails", initial: SvcRunning, final: SvcStopped, fault: "grant", note: "launch permissions could not be restored", updated: true, states: 2, stops: 1, grants: 1},
		{name: "start fails", initial: SvcRunning, final: SvcStopped, fault: "start", note: "could not be restarted", updated: true, states: 2, stops: 1, starts: 1, grants: 1},
		{name: "missing record", initial: SvcRunning, final: SvcRunning, record: "missing", updated: true, restarted: true, states: 2, stops: 1, starts: 1},
		{name: "missing record, restart refused", initial: SvcRunning, final: SvcStopped, fault: "start", record: "missing", note: skippedGrantNote, updated: true, states: 2, stops: 1, starts: 1},
		{name: "other settings", initial: SvcRunning, final: SvcStopped, fault: "start", record: "custom", note: skippedGrantNote, updated: true, states: 2, stops: 1, starts: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := updateRig(t)
			sql := &fakeSvc{state: tc.initial}
			svc := &updateSQLControl{twoSvc: &twoSvc{host: g.svc, sql: sql}}
			env := &fakeSQLEnv{fakeEnv: g.env}
			g.m.Svc, g.m.Env = svc, env
			config := g.p.ConfigPath
			if tc.record == "custom" {
				config = filepath.Join(g.root, "custom.json")
			}
			if tc.initial != SvcNotInstalled && tc.record != "missing" {
				if err := writeSQLInstallMarker(sqlInstallMarkerPath(g.prog), g.cfg.Folder, config); err != nil {
					t.Fatal(err)
				}
			}
			wantProgram := "MZ program"
			if tc.updated {
				wantProgram = "MZ program, newer"
			}
			sql.onStart = func() {
				if g.svc.state != SvcRunning || (tc.updated && g.env.alive != 1) ||
					updText(t, g.installedExe()) != wantProgram || len(installedGrants(g, env)) != tc.grants {
					t.Fatal("SQL start preceded recorder recovery, verification, or its launch grant")
				}
			}
			renameAttempts := 0
			g.m.rename = func(from, to string) error {
				renameAttempts++
				if sql.state != SvcStopped && sql.state != SvcNotInstalled {
					t.Fatal("swapped before SQL stopped")
				}
				if tc.fault == "swap" {
					return errors.New("access denied")
				}
				return os.Rename(from, to) //nolint:gosec // test paths
			}
			switch tc.fault {
			case "current":
				g.env.exe = g.installedExe()
			case "stop":
				svc.stopErr = errors.New(g.root)
			case "stage":
				g.env.hashErr = func(path string) error {
					if strings.Contains(filepath.Base(path), ".new-") {
						return errors.New("cannot read staged program")
					}
					return nil
				}
			case "rollback", "rollback start":
				g.env.aliveFails = answerRounds
			case "grant":
				env.grantErr = errors.New(g.root)
			}
			if tc.fault == "start" || tc.fault == "rollback start" {
				sql.startErr = errors.New(g.root)
			}
			hostCalls := len(g.svc.calls)
			res, err := g.m.Update()
			wantErr := !tc.updated && tc.fault != "current"
			if (err != nil) != wantErr || res.Updated != tc.updated || res.SQLRestarted != tc.restarted {
				t.Fatalf("update = %+v, %v", res, err)
			}
			if tc.fault == "stop" {
				if err.Error() != "The SQL service could not be stopped, so nothing was changed." || len(g.svc.calls) != hostCalls || renameAttempts != 0 {
					t.Fatalf("stop failure changed the recorder: %v, calls %v, swaps %d", err, g.svc.calls, renameAttempts)
				}
				if _, err := os.Stat(g.installedExe() + OldProgramSuffix); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("unexpected backup after failed stop: %v", err)
				}
			}
			if tc.fault == "swap" && renameAttempts != swapAttempts {
				t.Fatalf("rename attempts = %d, want %d", renameAttempts, swapAttempts)
			}
			if g.svc.state != SvcRunning || sql.state != tc.final || updText(t, g.installedExe()) != wantProgram {
				t.Fatalf("recorder %s, SQL %s, program %q", g.svc.state, sql.state, updText(t, g.installedExe()))
			}
			if svc.stateCalls != tc.states || sql.did("stop") != tc.stops || sql.did("start") != tc.starts || len(installedGrants(g, env)) != tc.grants {
				t.Fatalf("SQL calls: state %d, stop %d, start %d, grant %d", svc.stateCalls, sql.did("stop"), sql.did("start"), len(installedGrants(g, env)))
			}
			if tc.grants != 0 {
				sid, err := sqlServiceSID(SQLServiceName)
				if err != nil {
					t.Fatal(err)
				}
				if want := strings.Join([]string{g.installedExe(), g.p.ConfigPath, sid}, " "); installedGrants(g, env)[0] != want {
					t.Fatalf("grant = %q, want %q", installedGrants(g, env)[0], want)
				}
			}
			if tc.note == "" {
				if res.SQLNote != "" {
					t.Fatalf("unexpected SQL note %q", res.SQLNote)
				}
				return
			}
			if !strings.Contains(res.SQLNote, tc.note) || strings.ContainsAny(res.SQLNote, "\\/") ||
				(err != nil && !strings.Contains(err.Error(), res.SQLNote)) {
				t.Fatalf("SQL note = %q, error = %v", res.SQLNote, err)
			}
			diag := updText(t, filepath.Join(g.cfg.Folder, DiagFileName))
			if strings.Count(diag, " update ") != 1 || !strings.Contains(diag, "sqlNote=") || strings.Contains(diag, g.root) {
				t.Fatalf("diagnostics log:\n%s", diag)
			}
		})
	}
}

type asyncUpdateSQLControl struct {
	*updateSQLControl
	query func(SvcState) SvcState
}

func (s *asyncUpdateSQLControl) waitForUpdateService(_ string, want SvcState, within time.Duration, sleep func(time.Duration)) error {
	return waitForService(want, within, sleep, func() (SvcState, error) { return s.query(want), nil })
}

func TestUpdateSQLServiceWaitsForAsynchronousTransitions(t *testing.T) {
	for _, tc := range []struct {
		name         string
		timeoutState SvcState
	}{
		{name: "stop and start complete"},
		{name: "stop times out", timeoutState: SvcStopped},
		{name: "start times out", timeoutState: SvcRunning},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fail := tc.timeoutState
			g := updateRig(t)
			sql := &fakeSvc{state: SvcRunning}
			svc := &updateSQLControl{twoSvc: &twoSvc{host: g.svc, sql: sql}}
			queries := make(map[SvcState]int)
			g.m.Svc = &asyncUpdateSQLControl{updateSQLControl: svc, query: func(want SvcState) SvcState {
				queries[want]++
				if fail == want || queries[want] == 1 {
					if want == SvcStopped {
						return SvcStopPending
					}
					return SvcStartPending
				}
				return sql.state
			}}
			res, err := g.m.Update()
			if (err != nil) != (fail == SvcStopped) || res.Updated != (fail != SvcStopped) ||
				res.SQLRestarted != (fail != SvcRunning) || (res.SQLNote != "") != (fail == SvcRunning) {
				t.Fatalf("update = %+v, %v", res, err)
			}
			if fail == SvcStopped && (g.svc.did("stop") != 0 || updText(t, g.installedExe()) != "MZ program") {
				t.Fatal("a pending SQL stop changed the recorder")
			}
			wantWait := 500 * time.Millisecond
			switch fail {
			case SvcStopped:
				wantWait = updateStopTimeout + 250*time.Millisecond
			case SvcRunning:
				wantWait = updateStartTimeout + 250*time.Millisecond
			}
			if g.env.slept != wantWait || svc.stateCalls != 1 || sql.did("stop") != 1 || sql.did("start") != 1 {
				t.Fatalf("wait %v, state calls %d, SQL calls %v", g.env.slept, svc.stateCalls, sql.calls)
			}
		})
	}
}

func TestUpdateHappyPathRestartsARunningRecorder(t *testing.T) {
	g := updateRig(t)
	cfgBefore, keyBefore := updText(t, g.p.ConfigPath), updText(t, g.p.KeyPath)
	res, err := g.m.Update()
	if err != nil {
		t.Fatal(err)
	}
	if !res.Updated || !res.WasRunning || !res.Restarted || res.OldHash == "" || res.NewHash == "" || res.OldHash == res.NewHash {
		t.Fatalf("%+v", res)
	}
	if updText(t, g.installedExe()) != "MZ program, newer" {
		t.Fatal("the installed program was not replaced")
	}
	if updText(t, g.installedExe()+OldProgramSuffix) != "MZ program" {
		t.Fatal("the previous program was not kept as .old")
	}
	if g.svc.state != SvcRunning || g.svc.did("stop") != 1 || g.svc.did("start") != 2 { // install start + update start
		t.Fatalf("state %s calls %v", g.svc.state, g.svc.calls)
	}
	if g.env.alive != 1 {
		t.Fatalf("status page asked %d times", g.env.alive)
	}
	if updText(t, g.p.ConfigPath) != cfgBefore || updText(t, g.p.KeyPath) != keyBefore {
		t.Fatal("settings or key changed")
	}
	left, _ := filepath.Glob(g.installedExe() + ".new-*")
	if len(left) != 0 {
		t.Fatalf("temporary files left: %v", left)
	}
}

func TestUpdateAlreadyCurrentChangesNothing(t *testing.T) {
	g := updateRig(t)
	if err := os.WriteFile(g.env.exe, []byte(updText(t, g.installedExe())), 0o600); err != nil {
		t.Fatal(err)
	}
	calls := len(g.svc.calls)
	res, err := g.m.Update()
	if err != nil || res.Updated || res.Restarted || res.OldHash == "" || res.OldHash != res.NewHash {
		t.Fatalf("%+v %v", res, err)
	}
	if len(g.svc.calls) != calls || g.svc.state != SvcRunning {
		t.Fatalf("the service was touched: %v", g.svc.calls)
	}
	if _, err := os.Stat(g.installedExe() + OldProgramSuffix); err == nil {
		t.Fatal("made an .old copy for nothing")
	}
}

func TestUpdateRunFromTheInstalledProgramIsCurrent(t *testing.T) {
	g := updateRig(t)
	g.env.exe = g.installedExe()
	res, err := g.m.Update()
	if err != nil || res.Updated {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestUpdateNotInstalledRefuses(t *testing.T) {
	g := newSvcRig(t)
	_, err := g.m.Update()
	if !errors.Is(err, ErrNotInstalled) || len(g.svc.calls) != 0 {
		t.Fatalf("%v %v", err, g.svc.calls)
	}
}

func TestUpdateNeedsAdmin(t *testing.T) {
	g := updateRig(t)
	g.env.admin = false
	if _, err := g.m.Update(); !errors.Is(err, ErrNotAdmin) {
		t.Fatal(err)
	}
	if updText(t, g.installedExe()) != "MZ program" {
		t.Fatal("changed the program without administrator rights")
	}
}

func TestUpdateStoppedRecorderStaysStopped(t *testing.T) {
	g := updateRig(t)
	g.svc.state = SvcStopped
	starts := g.svc.did("start")
	res, err := g.m.Update()
	if err != nil || !res.Updated || res.WasRunning || res.Restarted {
		t.Fatalf("%+v %v", res, err)
	}
	if g.svc.state != SvcStopped || g.svc.did("start") != starts || g.svc.did("stop") != 0 {
		t.Fatalf("state %s calls %v", g.svc.state, g.svc.calls)
	}
	if updText(t, g.installedExe()) != "MZ program, newer" {
		t.Fatal("not replaced")
	}
}

func TestUpdateCopyMismatchChangesNothingAndRestarts(t *testing.T) {
	g := updateRig(t)
	g.env.hashFor = func(p string) (string, bool) {
		if strings.Contains(filepath.Base(p), ".new-") {
			return strings.Repeat("0", 64), true // the staged copy is not the program
		}
		return "", false
	}
	_, err := g.m.Update()
	var ue *UpdateError
	if !errors.As(err, &ue) || ue.Reason != ReasonUpdateFailed || ue.RolledBack || !ue.Running {
		t.Fatalf("%#v", err)
	}
	if !strings.Contains(ue.Message, "did not match") || !strings.Contains(ue.Message, "running with the previous program") {
		t.Fatal(ue.Message)
	}
	if updText(t, g.installedExe()) != "MZ program" || g.svc.state != SvcRunning {
		t.Fatal("the old recorder was not left in place and running")
	}
	left, _ := filepath.Glob(g.installedExe() + ".new-*")
	if len(left) != 0 {
		t.Fatalf("temporary files left: %v", left)
	}
}

func TestUpdateStartFailureRollsBack(t *testing.T) {
	g := updateRig(t)
	g.svc.failStarts = 1 // the new program does not start; the old one does
	_, err := g.m.Update()
	var ue *UpdateError
	if !errors.As(err, &ue) || !ue.RolledBack || !ue.Running {
		t.Fatalf("%#v", err)
	}
	if !strings.Contains(ue.Message, "did not start") || !strings.Contains(ue.Message, "running with it again") {
		t.Fatal(ue.Message)
	}
	if updText(t, g.installedExe()) != "MZ program" || g.svc.state != SvcRunning {
		t.Fatal("not rolled back")
	}
}

func TestUpdateStatusProbeFailureRollsBack(t *testing.T) {
	g := updateRig(t)
	g.env.aliveFails = answerRounds // it never answers within the window
	_, err := g.m.Update()
	var ue *UpdateError
	if !errors.As(err, &ue) || !ue.RolledBack || !ue.Running {
		t.Fatalf("%#v", err)
	}
	if !strings.Contains(ue.Message, "status page did not answer") {
		t.Fatal(ue.Message)
	}
	if updText(t, g.installedExe()) != "MZ program" || g.svc.state != SvcRunning {
		t.Fatal("not rolled back")
	}
	// The rollback restarted the old program: one more start than the update's own.
	if g.svc.did("start") != 3 {
		t.Fatalf("calls %v", g.svc.calls)
	}
}

// A busy server opens the status port later than one probe lasts (this rolled back rc.93 and rc.94 on a real PC).
func TestUpdateSlowStatusPageIsNotRolledBack(t *testing.T) {
	g := updateRig(t)
	g.env.aliveFails = 4
	res, err := g.m.Update()
	if err != nil || !res.Updated || !res.Restarted {
		t.Fatalf("%+v %v", res, err)
	}
	if updText(t, g.installedExe()) != "MZ program, newer" || g.env.alive != 5 {
		t.Fatalf("probes %d", g.env.alive)
	}
}

// A new program that stops again is rolled back at once, without using up the window.
func TestUpdateStoppedWhileWaitingRollsBackAtOnce(t *testing.T) {
	g := updateRig(t)
	g.env.aliveFails = answerRounds
	probe := &stoppingEnv{fakeEnv: g.env, svc: g.svc}
	m := *g.m
	m.Env = probe
	_, err := m.Update()
	var ue *UpdateError
	if !errors.As(err, &ue) || !ue.RolledBack || !ue.Running {
		t.Fatalf("%#v", err)
	}
	if g.env.alive != 1 {
		t.Fatalf("probes %d, want 1", g.env.alive)
	}
}

// stoppingEnv stops the service during the first probe.
type stoppingEnv struct {
	*fakeEnv
	svc *fakeSvc
}

func (e *stoppingEnv) ProbeAlive(h string, p int) error {
	if !e.baseSeen { // the look before the update: the previous program answers
		return e.fakeEnv.ProbeAlive(h, p)
	}
	e.svc.state = SvcStopped
	return e.fakeEnv.ProbeAlive(h, p)
}

func TestUpdateRollbackThatCannotRestartSaysSo(t *testing.T) {
	g := updateRig(t)
	g.svc.failStarts = 2 // the new and the old program both fail to start
	_, err := g.m.Update()
	var ue *UpdateError
	if !errors.As(err, &ue) || !ue.RolledBack || ue.Running {
		t.Fatalf("%#v", err)
	}
	if !strings.Contains(ue.Message, "recorder is stopped") {
		t.Fatal(ue.Message)
	}
}

func TestUpdateRollbackHashMismatchIsReported(t *testing.T) {
	g := updateRig(t)
	g.svc.failStarts = 1
	oldSum, _ := g.env.real.FileSHA256(g.installedExe())
	// After the swap every read of the installed program looks wrong, so the
	// rollback cannot prove the old program is back.
	armed := false
	g.svc.onStart = func() { armed = true } // from the first start of the new program on
	g.env.hashFor = func(p string) (string, bool) {
		if armed && p == g.installedExe() {
			if h, _ := g.env.real.FileSHA256(p); h == oldSum {
				return strings.Repeat("1", 64), true
			}
		}
		return "", false
	}
	_, err := g.m.Update()
	var ue *UpdateError
	if err == nil || !errors.As(err, &ue) {
		t.Fatalf("%v", err)
	}
	if ue.RolledBack || !strings.Contains(ue.Message, "could not be put back") {
		t.Fatalf("%#v", ue)
	}
}

func TestUpdateWithoutAliveProberWatchesTheState(t *testing.T) {
	g := updateRig(t)
	m := *g.m
	m.Env = bareEnv{g.env}
	res, err := m.Update()
	if err != nil || !res.Restarted {
		t.Fatalf("%+v %v", res, err)
	}
	if g.env.slept == 0 {
		t.Fatal("did not wait before trusting the new recorder")
	}
}

// bareEnv hides the optional AliveProber of the fake.
type bareEnv struct{ e *fakeEnv }

func (b bareEnv) IsAdmin() bool                               { return b.e.IsAdmin() }
func (b bareEnv) ExePath() (string, error)                    { return b.e.ExePath() }
func (b bareEnv) ProgramDir() (string, error)                 { return b.e.ProgramDir() }
func (b bareEnv) SecureDir(d string, r bool) error            { return b.e.SecureDir(d, r) }
func (b bareEnv) PortFree(h string, p int) error              { return b.e.PortFree(h, p) }
func (b bareEnv) FolderWritable(d string) error               { return b.e.FolderWritable(d) }
func (b bareEnv) FileSHA256(p string) (string, error)         { return b.e.FileSHA256(p) }
func (b bareEnv) ProbeStatus(h string, p int, k string) error { return b.e.ProbeStatus(h, p, k) }
func (b bareEnv) Sleep(d time.Duration)                       { b.e.Sleep(d) }

// refuseRenames makes the swap's rename fail the first n times it is called (all
// times when n < 0), then lets the real rename through. It returns the call count.
func refuseRenames(g *svcRig, n int, err error) *int {
	calls := new(int)
	g.m.rename = func(from, to string) error {
		*calls++
		if n < 0 || *calls <= n {
			return &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
		}
		return os.Rename(from, to) //nolint:gosec // test paths
	}
	return calls
}

func TestUpdateRenameFailsTwiceThenSucceeds(t *testing.T) {
	g := updateRig(t)
	calls := refuseRenames(g, 2, errors.New("Access is denied."))
	res, err := g.m.Update()
	if err != nil || !res.Updated || !res.Restarted {
		t.Fatalf("%+v %v", res, err)
	}
	if *calls != 3 {
		t.Fatalf("rename tried %d times", *calls)
	}
	if g.svc.state != SvcRunning || updText(t, g.installedExe()) != "MZ program, newer" {
		t.Fatal("not updated and running")
	}
	if g.env.slept < swapFirstWait+2*swapFirstWait {
		t.Fatalf("slept %v: no backoff", g.env.slept)
	}
}

func TestUpdateRenameAlwaysFailsKeepsTheOldProgramRunning(t *testing.T) {
	g := updateRig(t)
	calls := refuseRenames(g, -1, errors.New("Access is denied."))
	_, err := g.m.Update()
	var ue *UpdateError
	if !errors.As(err, &ue) || ue.Reason != ReasonUpdateFailed || !ue.RolledBack || !ue.Running {
		t.Fatalf("%#v", err)
	}
	if !strings.Contains(ue.Message, "could not be put in place") || !strings.Contains(ue.Message, "running with the previous program") {
		t.Fatal(ue.Message)
	}
	if updText(t, g.installedExe()) != "MZ program" || g.svc.state != SvcRunning {
		t.Fatal("the old recorder was not left in place and running")
	}
	if !strings.Contains(ue.Detail(), "Access is denied.") {
		t.Fatalf("detail %q", ue.Detail())
	}
	// Footprint: a bounded retry, once, and nothing more to wait for.
	if *calls > 12 || g.env.slept > 16*time.Second {
		t.Fatalf("%d rename attempts, slept %v", *calls, g.env.slept)
	}
	left, _ := filepath.Glob(g.installedExe() + ".*-*")
	if len(left) != 0 {
		t.Fatalf("temporary files left: %v", left)
	}
	// The failure is in the diagnostics log, with file names only.
	diag := updText(t, filepath.Join(g.cfg.Folder, DiagFileName))
	if !strings.Contains(diag, " update result=failed rolledBack=true running=true detail=rename_") || !strings.Contains(diag, "Access_is_denied.") {
		t.Fatalf("diagnostics log:\n%s", diag)
	}
	if strings.Contains(diag, g.root) {
		t.Fatalf("a folder path is in the diagnostics log:\n%s", diag)
	}
}

func TestUpdateRenameAlwaysFailsAndTheOldProgramIsStillInPlace(t *testing.T) {
	g := updateRig(t)
	calls := refuseRenames(g, -1, errors.New("Access is denied."))
	_, err := g.m.Update()
	var ue *UpdateError
	if !errors.As(err, &ue) || !ue.RolledBack || !ue.Running {
		t.Fatalf("%#v", err)
	}
	if g.svc.state != SvcRunning || updText(t, g.installedExe()) != "MZ program" {
		t.Fatal("the recorder was left stopped")
	}
	// The installed program was proven to be the old one, so no write-back was tried.
	if *calls > swapAttempts {
		t.Fatalf("%d rename calls: a rollback write was tried", *calls)
	}
}

func TestUpdateRefusedSwapRetriesTheHashReadAntivirusRefused(t *testing.T) {
	g := updateRig(t)
	refuseRenames(g, -1, errors.New("Access is denied."))
	// From the first refused rename on, the first 3 reads of the installed program
	// are refused too, then they work.
	refusedLeft, armed, reads := 3, false, 0
	swap := g.m.rename
	g.m.rename = func(from, to string) error {
		armed = true
		return swap(from, to)
	}
	g.env.hashErr = func(p string) error {
		if !armed || p != g.installedExe() {
			return nil
		}
		reads++
		if refusedLeft > 0 {
			refusedLeft--
			return &os.PathError{Op: "open", Path: p, Err: errors.New("Access is denied.")}
		}
		return nil
	}
	_, err := g.m.Update()
	var ue *UpdateError
	if !errors.As(err, &ue) || !ue.RolledBack || !ue.Running {
		t.Fatalf("%#v", err)
	}
	if !strings.Contains(ue.Message, "could not be put in place") || !strings.Contains(ue.Message, "running with the previous program") {
		t.Fatal(ue.Message)
	}
	if g.svc.state != SvcRunning || updText(t, g.installedExe()) != "MZ program" {
		t.Fatal("the old recorder was not left in place and running")
	}
	if reads != 4 {
		t.Fatalf("installed program read %d times, want 3 refused then 1 good", reads)
	}
	// The 10 waits between 11 refused renames, then 250 ms + 500 ms + 1 s for the 3 refused reads.
	if want := 15750*time.Millisecond + 1750*time.Millisecond; g.env.slept < want {
		t.Fatalf("slept %v: the hash reads were not retried with backoff", g.env.slept)
	}
}

func TestUpdateReplacedByBadProgramAndRollbackWriteFailsStaysStopped(t *testing.T) {
	g := updateRig(t)
	g.svc.failStarts = 1 // the new program does not start
	done := false
	g.m.rename = func(from, to string) error {
		if !done { // the swap itself works
			done = true
			return os.Rename(from, to) //nolint:gosec // test paths
		}
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: errors.New("Access is denied.")}
	}
	_, err := g.m.Update()
	var ue *UpdateError
	if !errors.As(err, &ue) || ue.RolledBack || ue.Running {
		t.Fatalf("%#v", err)
	}
	if !strings.Contains(ue.Message, "Remove the Blackbox and place it again") {
		t.Fatal(ue.Message)
	}
	if g.svc.state == SvcRunning {
		t.Fatal("a bad program was left running")
	}
}

func TestUpdateFailureCauseIsPlainAndHasNoFolders(t *testing.T) {
	link := &UpdateError{Cause: &os.LinkError{Op: "rename", Old: `C:\Program Files\Unravis Blackbox\unravis-blackbox.exe.new-123`, New: `C:\Program Files\Unravis Blackbox\unravis-blackbox.exe`, Err: errors.New("Access is denied.")}} // winok: only builds an error text, no file access
	if got := link.Detail(); got != "rename unravis-blackbox.exe.new-123 unravis-blackbox.exe: Access is denied." {
		t.Fatalf("%q", got)
	}
	plain := &UpdateError{Cause: errors.New(`open C:\data\x.exe: nope`)} // winok: tests path redaction in an error string
	if got := plain.Detail(); got != "open x.exe: nope" {
		t.Fatalf("%q", got)
	}
	if (&UpdateError{}).Detail() != "" {
		t.Fatal("a failure with no cause has no detail")
	}
}

// BL-1541: a recorder whose status port is taken by another program still records ("still recording, will try again"). Its
// status page was silent before the update, so a silent page after it says nothing about the new program: the update must
// stay, not be rolled back (a rollback also puts the version on the list of versions that are never offered again).
func TestUpdateIsNotRolledBackWhenTheStatusPageWasSilentBefore(t *testing.T) {
	g := updateRig(t)
	g.env.silentBefore = true
	g.env.aliveFails = answerRounds // and it stays silent with the new program
	res, err := g.m.Update()
	if err != nil {
		t.Fatalf("rolled back: %v", err)
	}
	if !res.Updated || !res.Restarted || !res.StatusSilent {
		t.Fatalf("%+v", res)
	}
	if updText(t, g.installedExe()) != "MZ program, newer" || g.svc.state != SvcRunning {
		t.Fatal("the new program is not the one running")
	}
}

// BL-1541: silence before the update forgives silence after it, never a recorder that stops.
func TestUpdateSilentBeforeStillRollsBackAStoppedRecorder(t *testing.T) {
	g := updateRig(t)
	g.env.silentBefore = true
	g.env.aliveFails = answerRounds
	probe := &stoppingEnv{fakeEnv: g.env, svc: g.svc}
	m := *g.m
	m.Env = probe
	_, err := m.Update()
	var ue *UpdateError
	if !errors.As(err, &ue) || !ue.RolledBack || !ue.Running {
		t.Fatalf("%#v", err)
	}
	if updText(t, g.installedExe()) != "MZ program" {
		t.Fatal("not rolled back")
	}
}
