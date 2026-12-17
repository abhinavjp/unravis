package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

type fakeSQLHealthService struct {
	states []blackbox.SvcState
	errAt  int
	err    error
	calls  int
	names  []string
}

func (f *fakeSQLHealthService) State(name string) (blackbox.SvcState, error) {
	f.calls++
	f.names = append(f.names, name)
	if f.err != nil && (f.errAt == 0 || f.calls == f.errAt) {
		return blackbox.SvcNotInstalled, f.err
	}
	if len(f.states) == 0 {
		return blackbox.SvcRunning, nil
	}
	idx := f.calls - 1
	if idx >= len(f.states) {
		idx = len(f.states) - 1
	}
	return f.states[idx], nil
}

func (f *fakeSQLHealthService) Create(spec blackbox.ServiceSpec) error { return nil }
func (f *fakeSQLHealthService) Start(name string) error                { return nil }
func (f *fakeSQLHealthService) Stop(name string) error                 { return nil }
func (f *fakeSQLHealthService) Delete(name string) error               { return nil }
func (f *fakeSQLHealthService) Repair(string) (blackbox.RepairResult, error) {
	return blackbox.RepairResult{}, nil
}

func withFastSQLHealthTiming(t *testing.T, window, poll time.Duration) *int {
	t.Helper()
	origWindow := sqlHealthWindow
	origPoll := sqlHealthPoll
	origSleep := sqlHealthSleep
	sleeps := 0
	sqlHealthWindow = window
	sqlHealthPoll = poll
	sqlHealthSleep = func(d time.Duration) {
		sleeps++
	}
	t.Cleanup(func() {
		sqlHealthWindow = origWindow
		sqlHealthPoll = origPoll
		sqlHealthSleep = origSleep
	})
	return &sleeps
}

func TestSQLStaysUp_StaysRunningThroughWindow(t *testing.T) {
	sleeps := withFastSQLHealthTiming(t, 4*time.Millisecond, 500*time.Microsecond)
	svc := &fakeSQLHealthService{
		states: []blackbox.SvcState{
			blackbox.SvcStartPending,
			blackbox.SvcRunning,
		},
	}

	reason, ok := sqlStaysUp(svc)
	if !ok || reason != "" {
		t.Fatalf("sqlStaysUp() = (%q, %v), want (\"\", true)", reason, ok)
	}
	wantPolls := int(sqlHealthWindow / sqlHealthPoll)
	if svc.calls != wantPolls {
		t.Fatalf("State calls = %d, want %d", svc.calls, wantPolls)
	}
	if *sleeps != wantPolls {
		t.Fatalf("sleeps = %d, want %d", *sleeps, wantPolls)
	}
	for _, name := range svc.names {
		if name != blackbox.SQLServiceName {
			t.Fatalf("State called with %q, want %q", name, blackbox.SQLServiceName)
		}
	}
}

func TestSQLStaysUp_StopsOnThirdPollEvenIfLaterPollsRun(t *testing.T) {
	withFastSQLHealthTiming(t, 4*time.Millisecond, 500*time.Microsecond)
	svc := &fakeSQLHealthService{
		states: []blackbox.SvcState{
			blackbox.SvcRunning,
			blackbox.SvcRunning,
			blackbox.SvcStopped,
			blackbox.SvcRunning,
			blackbox.SvcRunning,
			blackbox.SvcRunning,
			blackbox.SvcRunning,
			blackbox.SvcRunning,
		},
	}

	reason, ok := sqlStaysUp(svc)
	if ok || reason != sqlReasonServiceExited {
		t.Fatalf("sqlStaysUp() = (%q, %v), want (%q, false)", reason, ok, sqlReasonServiceExited)
	}
	if svc.calls != 3 {
		t.Fatalf("State calls = %d, want 3 (must fail on first non-running poll)", svc.calls)
	}
}

func TestSQLStaysUp_TransientSingleError(t *testing.T) {
	withFastSQLHealthTiming(t, 4*time.Millisecond, 500*time.Microsecond)
	svc := &fakeSQLHealthService{
		errAt: 2,
		err:   errors.New("transient"),
	}

	reason, ok := sqlStaysUp(svc)
	if !ok || reason != "" {
		t.Fatalf("sqlStaysUp() = (%q, %v), want (\"\", true)", reason, ok)
	}
	wantPolls := int(sqlHealthWindow / sqlHealthPoll)
	if svc.calls != wantPolls {
		t.Fatalf("State calls = %d, want %d", svc.calls, wantPolls)
	}
}

func TestSQLStaysUp_TwoErrorsInARow(t *testing.T) {
	withFastSQLHealthTiming(t, 4*time.Millisecond, 500*time.Microsecond)
	svc := &fakeSQLHealthService{
		err: errors.New("access denied"),
	}

	reason, ok := sqlStaysUp(svc)
	if ok || reason != sqlReasonServiceUnreadable {
		t.Fatalf("sqlStaysUp() = (%q, %v), want (%q, false)", reason, ok, sqlReasonServiceUnreadable)
	}
	if svc.calls != 2 {
		t.Fatalf("State calls = %d, want 2", svc.calls)
	}
}

func TestSQLStaysUp_ErrorOnLastPoll(t *testing.T) {
	withFastSQLHealthTiming(t, 4*time.Millisecond, 500*time.Microsecond)
	wantPolls := int(sqlHealthWindow / sqlHealthPoll)
	svc := &fakeSQLHealthService{
		errAt: wantPolls,
		err:   errors.New("access denied"),
	}

	reason, ok := sqlStaysUp(svc)
	if ok || reason != sqlReasonServiceUnreadable {
		t.Fatalf("sqlStaysUp() = (%q, %v), want (%q, false)", reason, ok, sqlReasonServiceUnreadable)
	}
	if svc.calls != wantPolls {
		t.Fatalf("State calls = %d, want %d", svc.calls, wantPolls)
	}
}

func TestSQLStaysUp_StuckStartPending(t *testing.T) {
	withFastSQLHealthTiming(t, 4*time.Millisecond, 500*time.Microsecond)
	svc := &fakeSQLHealthService{
		states: []blackbox.SvcState{blackbox.SvcStartPending},
	}

	reason, ok := sqlStaysUp(svc)
	if ok || reason != sqlReasonServiceExited {
		t.Fatalf("sqlStaysUp() = (%q, %v), want (%q, false)", reason, ok, sqlReasonServiceExited)
	}
	if svc.calls != 3 {
		t.Fatalf("State calls = %d, want 3", svc.calls)
	}
}

func TestSQLStaysUp_NilService(t *testing.T) {
	sleeps := withFastSQLHealthTiming(t, 4*time.Millisecond, 500*time.Microsecond)

	reason, ok := sqlStaysUp(nil)
	if !ok || reason != "" {
		t.Fatalf("sqlStaysUp(nil) = (%q, %v), want (\"\", true)", reason, ok)
	}
	if *sleeps != 0 {
		t.Fatalf("sleeps = %d, want 0", *sleeps)
	}
}

func TestSQLHealthSentencesSafe(t *testing.T) {
	for _, reason := range []string{sqlReasonServiceExited, sqlReasonServiceUnreadable} {
		msg, ok := sqlHealthFailure(reason)
		if !ok || msg == "" {
			t.Fatalf("sqlHealthFailure(%q) = (%q, %v), want non-empty true", reason, msg, ok)
		}
		if strings.Contains(msg, `\`) {
			t.Fatalf("sentence for %q contains backslash: %q", reason, msg)
		}
		if strings.Contains(msg, "Error") {
			t.Fatalf("sentence for %q contains Error: %q", reason, msg)
		}
		if strings.Contains(msg, "C:") || strings.Contains(msg, "/") {
			t.Fatalf("sentence for %q contains path-like text: %q", reason, msg)
		}
	}
	if msg, ok := sqlHealthFailure("unknown"); ok || msg != "" {
		t.Fatalf("sqlHealthFailure(unknown) = (%q, %v), want (\"\", false)", msg, ok)
	}
}

func TestAnswerFailSQLReason(t *testing.T) {
	var out, errBuf bytes.Buffer
	ans := answer{out: &out, err: &errBuf, asJSON: true}
	code := ans.failSQLReason(sqlReasonServiceExited, sqlSentenceServiceExited)
	if code != exitFail {
		t.Fatalf("failSQLReason(json) = %d, want %d", code, exitFail)
	}
	var got map[string]any
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if got["ok"] != false || got["reason"] != sqlReasonServiceExited || got["message"] != sqlSentenceServiceExited {
		t.Fatalf("json = %#v", got)
	}

	out.Reset()
	errBuf.Reset()
	ans = answer{out: &out, err: &errBuf, asJSON: false}
	code = ans.failSQLReason(sqlReasonServiceUnreadable, sqlSentenceServiceUnreadable)
	if code != exitFail {
		t.Fatalf("failSQLReason(text) = %d, want %d", code, exitFail)
	}
	if strings.TrimSpace(errBuf.String()) != sqlSentenceServiceUnreadable {
		t.Fatalf("stderr = %q, want %q", errBuf.String(), sqlSentenceServiceUnreadable)
	}
}

// TestMain removes the real waiting of the post-start health check from every test in this package.
func TestMain(m *testing.M) {
	sqlHealthSleep = func(time.Duration) {}
	sqlSampleWaitSleep = func(time.Duration) {}
	// keep every test off the real machine settings copy (%ProgramData%\Unravis Blackbox\this-pc.json)
	blackbox.PublicConfigDir = func() string { return "" }
	os.Exit(m.Run())
}

// exitingSQLSvc reports Running right after Start and Stopped afterwards: a service that dies a moment after the Service Control Manager said Running.
type exitingSQLSvc struct {
	*fakeSQLSvc
	started bool
	polls   int
}

func (s *exitingSQLSvc) Start(name string) error {
	s.started = true
	return s.fakeSQLSvc.Start(name)
}

func (s *exitingSQLSvc) State(name string) (blackbox.SvcState, error) {
	if s.started {
		s.polls++
		if s.polls > 1 {
			return blackbox.SvcStopped, nil
		}
	}
	return s.fakeSQLSvc.State(name)
}

// FM-013: enable-sql must not report success when the SQL service exits after it was started.
func TestEnableSQLFailsWhenServiceExitsAfterStart(t *testing.T) {
	skipWithoutWindowsRig(t)
	g := newSQLRig(t)
	if c, out, errs := g.do("install-sql"); c != 0 {
		t.Fatalf("install-sql: %d %s %s", c, out, errs)
	}
	g.d.sqlMgr.Svc = &exitingSQLSvc{fakeSQLSvc: g.svc}
	c, out, _ := g.do("enable-sql", "--json")
	if c != exitFail {
		t.Fatalf("enable-sql reported success for a service that stopped again: %d %s", c, out)
	}
	got := jsonAnswer(t, out)
	if got["ok"] != false || got["reason"] != sqlReasonServiceExited || got["message"] != sqlSentenceServiceExited {
		t.Fatalf("wrong answer: %v", got)
	}
}

// A service that stays up keeps the old success answer (the check must not break the good case).
func TestEnableSQLSucceedsWhenServiceStaysUp(t *testing.T) {
	skipWithoutWindowsRig(t)
	g := newSQLRig(t)
	if c, out, errs := g.do("install-sql"); c != 0 {
		t.Fatalf("install-sql: %d %s %s", c, out, errs)
	}
	c, out, errs := g.do("enable-sql", "--json")
	if c != 0 {
		t.Fatalf("enable-sql: %d %s %s", c, out, errs)
	}
	if got := jsonAnswer(t, out); got["ok"] != true {
		t.Fatalf("not ok: %v", got)
	}
}

func TestSetupSQLEnableFailsWhenServiceExitsAfterStart(t *testing.T) {
	skipWithoutWindowsRig(t)
	g := newSQLRig(t)
	if c, out, errs := g.do("install-sql"); c != 0 {
		t.Fatalf("install-sql: %d %s %s", c, out, errs)
	}
	g.d.sqlMgr.Svc = &exitingSQLSvc{fakeSQLSvc: g.svc}
	c, out, _ := g.do("setup-sql", "--windows-signin", "--enable", "--json")
	if c != exitFail {
		t.Fatalf("setup-sql --enable-sql reported success for a service that stopped again: %d %s", c, out)
	}
	got := jsonAnswer(t, out)
	msg, _ := got["message"].(string)
	if got["ok"] != false || got["reason"] != sqlReasonServiceExited || !strings.HasPrefix(msg, "The login was saved.") {
		t.Fatalf("wrong answer: %v", got)
	}
}

func TestRestartSQLRunningHealthGate(t *testing.T) {
	skipWithoutWindowsRig(t)
	g := newSQLRig(t)
	if c, out, errs := g.do("install-sql"); c != 0 {
		t.Fatalf("install-sql: %d %s %s", c, out, errs)
	}
	if c, out, errs := g.do("enable-sql"); c != 0 {
		t.Fatalf("enable-sql: %d %s %s", c, out, errs)
	}
	cfgPath := filepath.Join(g.env.prog, defaultConfigName)

	restarted, note := restartSQLRunning(g.d, cfgPath)
	if !restarted || !strings.Contains(note, "restarted so it uses the new setting") {
		t.Fatalf("healthy restartSQLRunning() = (%v, %q), want (true, ...)", restarted, note)
	}

	g.d.sqlMgr.Svc = &exitingSQLSvc{fakeSQLSvc: g.svc}
	restarted, note = restartSQLRunning(g.d, cfgPath)
	if restarted || !strings.Contains(note, "stopped again") {
		t.Fatalf("exiting restartSQLRunning() = (%v, %q), want (false, ...stopped again...)", restarted, note)
	}
}

// skipWithoutWindowsRig: the SQL rig installs the host with the default log folders, which are Windows folders and are refused as "not a full path" on Linux (the same reason every other rig test in this package fails there and sits in the Linux baseline). The pure tests above run everywhere.
func skipWithoutWindowsRig(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "windows" {
		t.Skip("the SQL rig needs Windows default folders (known Linux baseline)")
	}
}

func withFastSampleWaitTiming(t *testing.T, window, poll time.Duration) *int {
	t.Helper()
	origWindow := sqlSampleWaitWindow
	origPoll := sqlSampleWaitPoll
	origSleep := sqlSampleWaitSleep
	sleeps := 0
	sqlSampleWaitWindow = window
	sqlSampleWaitPoll = poll
	sqlSampleWaitSleep = func(time.Duration) {
		sleeps++
	}
	t.Cleanup(func() {
		sqlSampleWaitWindow = origWindow
		sqlSampleWaitPoll = origPoll
		sqlSampleWaitSleep = origSleep
	})
	return &sleeps
}

func TestSQLWaitsForSample_SucceedsAfterPolls(t *testing.T) {
	sleeps := withFastSampleWaitTiming(t, 5*time.Second, time.Second)
	svc := &fakeSQLHealthService{states: []blackbox.SvcState{blackbox.SvcRunning}}
	checks := 0
	reason, ok := sqlWaitsForSample(svc, t.TempDir(), time.Now, func(string, time.Time) bool {
		checks++
		return checks >= 3
	})
	if !ok || reason != "" {
		t.Fatalf("sqlWaitsForSample() = (%q, %v), want (\"\", true)", reason, ok)
	}
	if *sleeps != 2 {
		t.Fatalf("sleeps = %d, want 2", *sleeps)
	}
}

func TestSQLWaitsForSample_TimeoutReturnsSampleWait(t *testing.T) {
	sleeps := withFastSampleWaitTiming(t, 3*time.Second, time.Second)
	svc := &fakeSQLHealthService{states: []blackbox.SvcState{blackbox.SvcRunning}}
	reason, ok := sqlWaitsForSample(svc, t.TempDir(), time.Now, func(string, time.Time) bool {
		return false
	})
	if ok || reason != sqlReasonSampleWait {
		t.Fatalf("sqlWaitsForSample() = (%q, %v), want (%q, false)", reason, ok, sqlReasonSampleWait)
	}
	if *sleeps != 3 {
		t.Fatalf("sleeps = %d, want 3", *sleeps)
	}
	msg, found := sqlHealthFailure(reason)
	want, _ := blackbox.SQLStageWords(sqlReasonSampleWait)
	if !found || msg != want {
		t.Fatalf("sqlHealthFailure(%q) = (%q, %v), want (%q, true)", reason, msg, found, want)
	}
	for _, substr := range []string{"running", "not written a reading", "grant", "sql-status"} {
		if !strings.Contains(msg, substr) {
			t.Errorf("sample-wait sentence %q missing %q", msg, substr)
		}
	}
}

func TestSQLWaitsForSample_ServiceExitsDuringWait(t *testing.T) {
	withFastSampleWaitTiming(t, 5*time.Second, time.Second)
	svc := &fakeSQLHealthService{states: []blackbox.SvcState{blackbox.SvcStopped}}
	reason, ok := sqlWaitsForSample(svc, t.TempDir(), time.Now, func(string, time.Time) bool {
		return false
	})
	if ok || reason != sqlReasonServiceExited {
		t.Fatalf("sqlWaitsForSample() = (%q, %v), want (%q, false)", reason, ok, sqlReasonServiceExited)
	}
}

func TestEnableSQLSampleWait_SuccessAndTimeout(t *testing.T) {
	skipWithoutWindowsRig(t)
	g := newSQLRig(t)
	if c, out, errs := g.do("install-sql"); c != 0 {
		t.Fatalf("install-sql: %d %s %s", c, out, errs)
	}
	withFastSampleWaitTiming(t, 3*time.Second, time.Second)

	polls := 0
	g.d.sqlSampleCheck = func(string, time.Time) bool {
		polls++
		return polls >= 2
	}
	c, out, errs := g.do("enable-sql", "--json")
	if c != 0 {
		t.Fatalf("enable-sql: %d %s %s", c, out, errs)
	}
	if got := jsonAnswer(t, out); got["ok"] != true {
		t.Fatalf("not ok: %v", got)
	}

	g.d.sqlSampleCheck = func(string, time.Time) bool { return false }
	c, out, _ = g.do("enable-sql", "--json")
	if c != exitFail {
		t.Fatalf("enable-sql timeout code = %d, want %d: %s", c, exitFail, out)
	}
	got := jsonAnswer(t, out)
	want, _ := blackbox.SQLStageWords(sqlReasonSampleWait)
	if got["ok"] != false || got["reason"] != sqlReasonSampleWait || got["message"] != want {
		t.Fatalf("wrong timeout answer: %v", got)
	}
}
