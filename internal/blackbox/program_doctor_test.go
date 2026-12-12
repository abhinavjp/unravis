package blackbox

import (
	"bytes"
	"context"
	"errors"
	"testing"
)

type doctorFakeElev struct {
	args     []string
	elevated bool
	out      []byte
	err      error
	calls    int
}

func (f *doctorFakeElev) Run(_ context.Context, _ string, args []string, elevated bool) ([]byte, error) {
	f.calls++
	f.args, f.elevated = args, elevated
	return f.out, f.err
}

type fakeExitError struct {
	code int
}

func (e fakeExitError) Error() string { return "exit status" }
func (e fakeExitError) ExitCode() int { return e.code }

func TestDoctorAskerRunsWithoutElevationAndReturnsJSONOnExit1(t *testing.T) {
	const want = `{"version":"1.0","verdict":"degraded","checks":[]}`
	fe := &doctorFakeElev{
		out: []byte(want),
		err: fakeExitError{code: 1},
	}
	out, err := (&DoctorAsker{Elev: fe, Program: "x.exe"}).Doctor(context.Background())
	if err != nil {
		t.Fatalf("exit 1 with JSON must not error, got err=%v", err)
	}
	if string(out) != want {
		t.Fatalf("out=%q, want %q", out, want)
	}
	if fe.elevated || len(fe.args) != 2 || fe.args[0] != "doctor" || fe.args[1] != "--json" {
		t.Fatalf("args=%v elevated=%v", fe.args, fe.elevated)
	}
}

func TestDoctorAskerRefusesWhenGuardRefuses(t *testing.T) {
	fe := &doctorFakeElev{out: []byte(`{"verdict":"healthy"}`)}
	a := &DoctorAsker{
		Elev:    fe,
		Program: "x.exe",
		Guard:   func(string) (func(), error) { return nil, context.Canceled },
	}
	_, err := a.Doctor(context.Background())
	if err == nil || fe.calls != 0 {
		t.Fatalf("a refused guard must stop the run: calls=%d err=%v", fe.calls, err)
	}
	var guardErr *ErrDoctorGuard
	if !errors.As(err, &guardErr) {
		t.Fatalf("got err=%v, want *ErrDoctorGuard", err)
	}
}

func TestDoctorAskerUnsupportedReturnsTypedError(t *testing.T) {
	for name, fe := range map[string]*doctorFakeElev{
		"unknown command": {out: []byte("unknown command \"doctor\"\nUsage: unravis-blackbox <cmd>"), err: fakeExitError{code: 2}},
		"usage text":      {out: []byte("Usage: unravis-blackbox <command>\n  status"), err: fakeExitError{code: 1}},
	} {
		_, err := (&DoctorAsker{Elev: fe, Program: "x.exe"}).Doctor(context.Background())
		if !errors.Is(err, ErrDoctorUnsupported) {
			t.Errorf("%s: got err=%v, want ErrDoctorUnsupported", name, err)
		}
	}
}

func TestDoctorAskerExit2WithoutJSONIsErrorNotUnsupported(t *testing.T) {
	for name, fe := range map[string]*doctorFakeElev{
		"panic exit 2": {out: []byte("panic: runtime error: index out of range"), err: fakeExitError{code: 2}},
		"no such verb": {out: []byte("no such verb"), err: fakeExitError{code: 2}},
		"empty exit 2": {out: nil, err: fakeExitError{code: 2}},
	} {
		_, err := (&DoctorAsker{Elev: fe, Program: "x.exe"}).Doctor(context.Background())
		if err == nil {
			t.Errorf("%s: expected error", name)
		}
		if errors.Is(err, ErrDoctorUnsupported) {
			t.Errorf("%s: got ErrDoctorUnsupported, want plain error", name)
		}
	}
}

func TestDoctorAskerNonJSONReturnsError(t *testing.T) {
	for name, fe := range map[string]*doctorFakeElev{
		"plain text exit 0": {out: []byte("hello world"), err: nil},
		"plain text exit 1": {out: []byte("fatal error"), err: fakeExitError{code: 1}},
		"json array":        {out: []byte(`[1, 2, 3]`), err: nil},
		"empty":             {out: nil, err: nil},
	} {
		_, err := (&DoctorAsker{Elev: fe, Program: "x.exe"}).Doctor(context.Background())
		if err == nil {
			t.Errorf("%s: expected error for non-JSON output", name)
		}
		if errors.Is(err, ErrDoctorUnsupported) {
			t.Errorf("%s: got ErrDoctorUnsupported, want generic non-JSON error", name)
		}
	}
}

func TestDoctorAskerCapsOutputAt128KiB(t *testing.T) {
	oversized := append([]byte(`{"verdict":"healthy","pad":"`), bytes.Repeat([]byte("a"), doctorMaxOutput)...)
	oversized = append(oversized, []byte(`"}`)...)
	fe := &doctorFakeElev{out: oversized}
	if _, err := (&DoctorAsker{Elev: fe, Program: "x.exe"}).Doctor(context.Background()); err == nil {
		t.Fatal("expected error for output exceeding 128 KiB")
	}
}

func TestDoctorAskerTimeout(t *testing.T) {
	fe := &doctorFakeElev{err: context.DeadlineExceeded}
	_, err := (&DoctorAsker{Elev: fe, Program: "x.exe"}).Doctor(context.Background())
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got err=%v, want DeadlineExceeded", err)
	}
}

func TestDoctorAskerKilledChildWithCtxDoneIsTimeout(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	fe := &doctorFakeElev{out: nil, err: fakeExitError{code: 1}}
	_, err := (&DoctorAsker{Elev: fe, Program: "x.exe"}).Doctor(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got err=%v, want context.Canceled", err)
	}
}

func TestDoctorAskerReusesRecentAnswerAndFreshSkipsCache(t *testing.T) {
	const want = `{"version":"1.0","verdict":"healthy","checks":[]}`
	fe := &doctorFakeElev{out: []byte(want)}
	a := &DoctorAsker{Elev: fe, Program: "x.exe"}

	out1, err := a.Doctor(context.Background())
	if err != nil {
		t.Fatalf("first call: %v", err)
	}
	out2, err := a.Doctor(context.Background())
	if err != nil {
		t.Fatalf("second call: %v", err)
	}
	if fe.calls != 1 {
		t.Fatalf("calls=%d, want 1 (second call should reuse cache)", fe.calls)
	}
	if string(out1) != want || string(out2) != want {
		t.Fatalf("out1=%q out2=%q, want %q", out1, out2, want)
	}

	if _, err := a.Doctor(FreshSQLStatus(context.Background())); err != nil {
		t.Fatalf("fresh call: %v", err)
	}
	if fe.calls != 2 {
		t.Fatalf("calls=%d, want 2 after FreshSQLStatus", fe.calls)
	}
}
