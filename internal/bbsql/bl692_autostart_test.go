package bbsql

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type bl692Q struct {
	wide, unreadable, noView bool
	sent                     []string
}

func (q *bl692Q) Query(_ context.Context, text string) ([]Row, error) {
	q.sent = append(q.sent, text)
	role, _ := Statement("bb:ceiling_role")
	perms, _ := Statement("bb:ceiling_perms")
	switch text {
	case role:
		row := Row{}
		for _, n := range ceilingRoles {
			row[n] = int64(0)
		}
		for _, n := range ceilingProofFlags {
			row[n] = int64(0)
		}
		if q.wide {
			row[ceilingRoles[0]] = int64(1)
		}
		if q.unreadable {
			row[ceilingRoles[0]] = nil
		}
		return []Row{row}, nil
	case perms:
		return nil, nil
	}
	if q.noView {
		return nil, &Error{Code: CodePermission}
	}
	return nil, nil
}

func bl692Runner(t *testing.T, q *bl692Q, now *time.Time, tries *int) *Runner {
	t.Helper()
	dir := t.TempDir()
	if err := Save(filepath.Join(dir, "state.json"), NewWaitingGrantState(*now)); err != nil {
		t.Fatal(err)
	}
	return bl692Restart(dir, q, now, tries)
}

func bl692Restart(dir string, q *bl692Q, now *time.Time, tries *int) *Runner {
	r := NewRunner(dir, ConnConfig{})
	r.Now = func() time.Time { return *now }
	r.AutoStart = true
	r.ConnectContext = func(context.Context, ConnConfig) (Queryer, func() error, error) {
		*tries++
		return q, func() error { return nil }, nil
	}
	return r
}

func bl692Only(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != "state.json" && e.Name() != "status.json" {
			t.Errorf("BL-692: wrote %s while waiting", e.Name())
		}
	}
}

func TestBL692NeverArmsOnMissingWideOrUnreadableRights(t *testing.T) {
	for name, q := range map[string]*bl692Q{"no view state": {noView: true}, "wide": {wide: true}, "unreadable": {unreadable: true}} {
		now, tries := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), 0
		r := bl692Runner(t, q, &now, &tries)
		if r.grantStep(context.Background()) {
			t.Fatalf("%s: armed or latched", name)
		}
		s, err := Load(filepath.Join(r.Dir, "state.json"))
		if err != nil || s.State != StateWaitingGrant || !s.AutoOff || s.Failures != 0 {
			t.Fatalf("%s: state %+v %v", name, s, err)
		}
		if b, _ := os.ReadFile(filepath.Join(r.Dir, "status.json")); !containsAll(string(b), `"waiting-grant"`, `"enabled":false`) {
			t.Fatalf("%s: status %s", name, b)
		}
		bl692Only(t, r.Dir)
	}
}

func TestBL692HourlyLimitAndDeadlineSurviveRestart(t *testing.T) {
	q := &bl692Q{noView: true}
	now, tries := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), 0
	r := bl692Runner(t, q, &now, &tries)
	r.grantStep(context.Background())
	now = now.Add(59 * time.Minute)
	r = bl692Restart(r.Dir, q, &now, &tries)
	r.grantStep(context.Background())
	if tries != 1 {
		t.Fatalf("tries = %d, want 1 inside the hour", tries)
	}
	now = now.Add(time.Minute)
	r.grantStep(context.Background())
	if tries != 2 {
		t.Fatalf("tries = %d, want 2 after the hour", tries)
	}
	now = now.Add(GrantWaitFor)
	r = bl692Restart(r.Dir, q, &now, &tries)
	if !r.grantStep(context.Background()) || tries != 2 {
		t.Fatal("deadline did not end the wait without a try")
	}
	if s, _ := Load(filepath.Join(r.Dir, "state.json")); s.State != StateAutoOff || !s.AutoOff {
		t.Fatalf("state %+v, want the off latch", s)
	}
}

func TestBL692OffWithoutOptInOrWithAStoredLogin(t *testing.T) {
	for name, set := range map[string]func(*Runner){
		"not opted in": func(r *Runner) { r.AutoStart = false },
		"login in use": func(r *Runner) { r.Conn.Login = &Login{} },
		"login saved":  func(r *Runner) { _ = os.WriteFile(filepath.Join(r.Dir, LoginFile), []byte("x"), 0o600) },
	} {
		now, tries := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), 0
		r := bl692Runner(t, &bl692Q{}, &now, &tries)
		set(r)
		if !r.grantStep(context.Background()) || tries != 0 || !r.state.AutoOff || r.state.State != StateAutoOff {
			t.Fatalf("%s: tries %d state %+v", name, tries, r.state)
		}
	}
}

func TestBL692GoodProofStartsStandardOnly(t *testing.T) {
	now, tries := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), 0
	r := bl692Runner(t, &bl692Q{}, &now, &tries)
	r.EnabledExtras, r.QueryTextMaxChars, r.QueryStore = []string{"qhash"}, 1000, true
	if !r.grantStep(context.Background()) {
		t.Fatal("did not arm")
	}
	if r.EnabledExtras != nil || r.QueryTextMaxChars != 0 || r.QueryStore {
		t.Fatal("more than Standard after an automatic start")
	}
	if s, err := Load(filepath.Join(r.Dir, "state.json")); err != nil || s.AutoOff || !s.AutoStarted || s.State != StateOn {
		t.Fatalf("state %+v %v", s, err)
	}
}

func TestBL692EnableSQLDuringTheWaitIsNotOverwritten(t *testing.T) {
	now, tries := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), 0
	r := bl692Runner(t, &bl692Q{noView: true}, &now, &tries)
	if err := Save(filepath.Join(r.Dir, "state.json"), NewState()); err != nil {
		t.Fatal(err)
	}
	if !r.grantStep(context.Background()) || tries != 0 || r.state.AutoOff {
		t.Fatalf("tries %d state %+v", tries, r.state)
	}
}

func containsAll(s string, parts ...string) bool {
	for _, p := range parts {
		if !strings.Contains(s, p) {
			return false
		}
	}
	return true
}
