package blackbox

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestRunDoctorElevatedSuccess(t *testing.T) {
	want := `{"version":"1","verdict":"healthy","checks":[{"id":"elevation","state":"ok","say":"Running as administrator."}]}`
	f := &fakeElev{answer: want}
	tp := newThisPC(f, t)

	out, err := tp.RunDoctorElevated(t.Context())
	if err != nil {
		t.Fatalf("RunDoctorElevated() error = %v", err)
	}
	if string(out) != want {
		t.Fatalf("got %q, want %q", string(out), want)
	}
	if len(f.calls) != 1 {
		t.Fatalf("calls = %d, want 1", len(f.calls))
	}
	c := f.calls[0]
	if !c.elevated || c.exe != tp.Program || !slices.Equal(c.args, []string{"doctor", "--json"}) {
		t.Fatalf("unexpected call: %+v", c)
	}
}

func TestRunDoctorElevatedGuardRefusalStopsBeforePrompt(t *testing.T) {
	f := &guardElev{fakeElev: fakeElev{answer: `{"version":"1","verdict":"healthy","checks":[]}`}}
	tp := &ThisPC{
		Elev:     f,
		Program:  `C:\Unravis\unravis-blackbox.exe`, // winok: fake elevator, the path is never opened
		TempRoot: t.TempDir(),
		Guard:    func(string) (func(), error) { return nil, errors.New("guard refused") },
	}

	_, err := tp.RunDoctorElevated(t.Context())
	var te *ThisPCError
	if !errors.As(err, &te) || te.Reason != ReasonHelperChanged {
		t.Fatalf("got err = %v, want ReasonHelperChanged", err)
	}
	if f.ran {
		t.Fatal("elevator was called despite guard refusal")
	}
	if res := MapElevatedDoctorError(err); res.Outcome != FixFailed || res.Reason != ReasonHelperChanged {
		t.Fatalf("unexpected mapped result: %+v", res)
	}
}

func TestRunDoctorElevatedGuardReleasedOnSuccess(t *testing.T) {
	f := &guardElev{fakeElev: fakeElev{answer: `{"version":"1","verdict":"healthy","checks":[]}`}}
	checked, released := 0, 0
	tp := &ThisPC{
		Elev:     f,
		Program:  `C:\Unravis\unravis-blackbox.exe`, // winok: fake elevator, the path is never opened
		TempRoot: t.TempDir(),
		Guard: func(string) (func(), error) {
			checked++
			return func() { released++ }, nil
		},
	}

	if _, err := tp.RunDoctorElevated(t.Context()); err != nil {
		t.Fatalf("RunDoctorElevated() error = %v", err)
	}
	if checked != 1 || released != 1 {
		t.Fatalf("checked=%d released=%d, want 1, 1", checked, released)
	}
}

func TestRunDoctorElevatedDeclinedMapsToCancelled(t *testing.T) {
	f := &fakeElev{err: ErrDeclined}
	_, err := newThisPC(f, t).RunDoctorElevated(t.Context())
	var te *ThisPCError
	if !errors.As(err, &te) || te.Reason != ReasonDeclined || !errors.Is(err, ErrDeclined) {
		t.Fatalf("got err = %v, want ReasonDeclined", err)
	}
	res := MapElevatedDoctorError(err)
	if res.Outcome != FixCancelled || res.Reason != ReasonDeclined || res.Say == "" || res.Next == "" {
		t.Fatalf("unexpected mapped result: %+v", res)
	}
}

func TestRunDoctorElevatedDeadlineMapsToTimedOut(t *testing.T) {
	f := &fakeElev{err: context.DeadlineExceeded}
	_, err := newThisPC(f, t).RunDoctorElevated(t.Context())
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got err = %v, want DeadlineExceeded", err)
	}
	res := MapElevatedDoctorError(err)
	if res.Outcome != FixTimedOut || res.Reason != "timed-out" || res.Say == "" || res.Next == "" {
		t.Fatalf("unexpected mapped result: %+v", res)
	}
}

func TestRunDoctorElevatedRejectsGarbageAndOversizedOutput(t *testing.T) {
	cases := []struct {
		name   string
		answer string
	}{
		{"empty", ""},
		{"whitespace", "   \n"},
		{"plain text", "doctor failed"},
		{"broken json", "{broken"},
		{"json array", "[1,2,3]"},
		{"oversized", strings.Repeat(" ", doctorMaxOutput) + `{"verdict":"healthy"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeElev{answer: tc.answer}
			_, err := newThisPC(f, t).RunDoctorElevated(t.Context())
			if err == nil {
				t.Fatal("expected error, got nil")
			}
			if res := MapElevatedDoctorError(err); res.Outcome != FixFailed {
				t.Fatalf("got outcome %q, want %q", res.Outcome, FixFailed)
			}
		})
	}
}

func TestRunDoctorElevatedNilReceiverElevAndProgram(t *testing.T) {
	cases := []struct {
		name string
		tp   *ThisPC
	}{
		{"nil receiver", nil},
		{"nil elevator", &ThisPC{Program: `C:\Unravis\unravis-blackbox.exe`}}, // winok: fake elevator, the path is never opened
		{"empty program", &ThisPC{Elev: &fakeElev{}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tc.tp.RunDoctorElevated(t.Context())
			var te *ThisPCError
			if !errors.As(err, &te) || te.Reason != ReasonNoProgram {
				t.Fatalf("got err = %v, want ReasonNoProgram", err)
			}
		})
	}
}

func TestRunDoctorElevatedCallsElevatorEveryPress(t *testing.T) {
	f := &fakeElev{answer: `{"version":"1","verdict":"healthy","checks":[]}`}
	tp := newThisPC(f, t)

	for i := range 2 {
		if _, err := tp.RunDoctorElevated(t.Context()); err != nil {
			t.Fatalf("call %d error = %v", i+1, err)
		}
	}
	if len(f.calls) != 2 {
		t.Fatalf("calls = %d, want 2", len(f.calls))
	}
	for i, c := range f.calls {
		if !c.elevated || !slices.Equal(c.args, []string{"doctor", "--json"}) {
			t.Fatalf("call %d unexpected: %+v", i+1, c)
		}
	}
}

func TestMapElevatedDoctorErrorNotPermitted(t *testing.T) {
	for _, reason := range []string{string(ReasonNoAdmin), "denied", "access-denied"} {
		res := MapElevatedDoctorError(&ThisPCError{Reason: reason, Message: "no admin"})
		if res.Outcome != FixNotPermitted || res.Reason != reason || res.Say == "" || res.Next == "" {
			t.Fatalf("reason %q: unexpected result %+v", reason, res)
		}
	}
}

func TestElevatedDoctorConsent(t *testing.T) {
	want := "Unravis will ask Windows for administrator approval, then run the full health check with administrator rights, so the two checks that were skipped can run. The check only reads; nothing is changed."
	if ElevatedDoctorConsent != want {
		t.Fatalf("got %q, want %q", ElevatedDoctorConsent, want)
	}
}
