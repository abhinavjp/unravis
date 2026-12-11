package bbsql

import (
	"strings"
	"testing"
	"time"
)

func noteRunner(t *testing.T, now time.Time, wide *bool) (*Runner, *recQuery) {
	t.Helper()
	q := &recQuery{replies: map[string][]Row{Statements["bb:waits"]: fakeWaitRows(1)}}
	q.errFor = func(text string) error {
		if text == Statements["bb:ceiling_role"] && *wide {
			return classified(CodeTooManyRights)
		}
		return nil
	}
	return newFakeRunner(t, q, runnerOpts{now: now, samplers: []Sampler{baseSampler("bb:waits", "waits")}}), q
}

// The wide-rights warning reaches the status file as an additive fixed note while it holds, and goes once a later connect proves
// the login is no longer wide. Recording is not interrupted either way.
func TestWideRightsWarningReachesStatusNoteAndClears(t *testing.T) {
	now := time.Date(2026, 3, 4, 9, 0, 0, 0, time.UTC)
	wide := true
	r, _ := noteRunner(t, now, &wide)

	if err := r.Tick(now); err != nil {
		t.Fatalf("tick with a wide login = %v, want nil", err)
	}
	st := readStatusRaw(t, r.Dir)
	if !st.Enabled || st.State == StateDenied || st.Code != "" {
		t.Fatalf("status = %+v, want enabled, no failure", st)
	}
	if st.Note != RightsWarning(ErrTooManyRights) || st.Note == "" {
		t.Fatalf("note = %q, want the fixed wide-rights sentence", st.Note)
	}
	for _, bad := range append([]string{"sysadmin", "password", "login name"}, ceilingRoleNames...) {
		if strings.Contains(strings.ToLower(st.Note), strings.ToLower(bad)) {
			t.Errorf("note %q names %q", st.Note, bad)
		}
	}

	// The login is fixed; the next connect (the connection has outlived its lifetime) proves it.
	wide = false
	if err := r.Tick(now.Add(ConnMaxLifetime + time.Minute)); err != nil {
		t.Fatalf("tick with a clean login = %v", err)
	}
	if st := readStatusRaw(t, r.Dir); st.Note != "" {
		t.Fatalf("note = %q after a clean connect, want none", st.Note)
	}
}

// A rights check that could not read everything is the other fixed sentence, still a note and not a failure.
func TestUnreadableRightsNoteIsTheFixedSentence(t *testing.T) {
	if !ValidRightsNote(RightsWarning(ErrTooManyRights)) || !ValidRightsNote(RightsWarning(errCeilingUnreadable)) {
		t.Fatal("a RightsWarning sentence is not a valid note")
	}
	if ValidRightsNote("") || ValidRightsNote("anything else") {
		t.Fatal("free text accepted as a note")
	}
}

// A real permission failure still latches denied and carries no note, even after a tick that did.
func TestPermissionFailureLatchesWithoutNote(t *testing.T) {
	now := time.Date(2026, 3, 4, 9, 0, 0, 0, time.UTC)
	wide := true
	r, q := noteRunner(t, now, &wide)
	if err := r.Tick(now); err != nil {
		t.Fatalf("first tick = %v", err)
	}
	if readStatusRaw(t, r.Dir).Note == "" {
		t.Fatal("setup: no note on the wide tick")
	}
	q.errFor = func(text string) error {
		if text == Statements["bb:ceiling_role"] {
			return classified(CodePermission)
		}
		return nil
	}
	if err := r.Tick(now.Add(ConnMaxLifetime + time.Minute)); err == nil {
		t.Fatal("a permission failure did not fail the tick")
	}
	st := readStatusRaw(t, r.Dir)
	if st.State != StateDenied || st.Enabled {
		t.Fatalf("status = %+v, want denied", st)
	}
	if st.Note != "" {
		t.Fatalf("note = %q on a denied status, want none", st.Note)
	}
}
