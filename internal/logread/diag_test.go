package logread

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func findingOf(st *Status, area string) *Finding {
	for i := range st.Findings {
		if st.Findings[i].Area == area {
			return &st.Findings[i]
		}
	}
	return nil
}

func TestStatusCountsRecentErrorsAndLabelsThemAsClaims(t *testing.T) {
	app, bb := t.TempDir(), t.TempDir()
	// "now" in envWith is 2026-12-09T12:00Z; these lines are at 06:xx Z (10:xx +04:00), inside the last 24 hours.
	write(t, app, "unravis.log", slog(1, "INFO", "a")+slog(2, "ERROR", "b")+slog(3, "WARN", "c")+slog(4, "ERROR", "d"))
	p := write(t, bb, "diagnostics.log", "2026-12-09T05:00:00.000Z start run=1\n")
	old := time.Date(2026, 12, 9, 11, 0, 0, 0, time.UTC)
	_ = old
	env := envWith(map[Kind]string{KindApp: app, KindBlackbox: bb, KindCrash: t.TempDir() + "/none", KindSetup: t.TempDir() + "/none"})
	st, err := BuildStatus(env, RouteUser, Options{})
	if err != nil {
		t.Fatal(err)
	}
	f := findingOf(st, "app errors")
	if f == nil || f.State != "warn" || !strings.Contains(f.Say, "2 error and 1 warn") || !strings.Contains(f.Say, "parsed from the log text") {
		t.Fatalf("app errors finding = %+v", f)
	}
	if !strings.Contains(st.Note, "untrusted") {
		t.Fatalf("note: %s", st.Note)
	}
	// The recorder log was last written (file mtime = real now) long after the fake clock: not stale from the fake clock's view
	// unless the fake clock is far ahead; make it so.
	env.Now = func() time.Time { return time.Now().Add(2 * time.Hour) }
	st, _ = BuildStatus(env, RouteUser, Options{})
	if f := findingOf(st, "recorder"); f == nil || f.State != "warn" {
		t.Fatalf("recorder finding = %+v (file %s)", f, p)
	}
	if f := findingOf(st, "crash log"); f == nil || f.State != "unknown" {
		t.Fatalf("a missing crash folder must read unknown, not ok: %+v", f)
	}
}

func TestBundleHasTailsScrubbedAndSharesTheBudget(t *testing.T) {
	app := t.TempDir()
	write(t, app, "unravis.log", slog(1, "INFO", "password=Hunter5SECRET")+slog(2, "INFO", "ok"))
	env := envWith(map[Kind]string{KindApp: app, KindCrash: app + "/none", KindSetup: app + "/none", KindBlackbox: app + "/none"})
	b, err := BuildBundle(env, RouteUser, 10, Options{})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(b)
	if strings.Contains(string(raw), "Hunter5SECRET") || b.Tails["app"] == nil || len(b.Tails["app"].Lines) != 2 {
		t.Fatalf("bundle = %s", raw)
	}
	if _, err := BuildBundle(env, RouteUser, 201, Options{}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("201 lines per log: %v", err)
	}
	b, _ = BuildBundle(env, RouteUser, 10, Options{MaxBytesRead: 10})
	if b.Tails["app"] != nil && len(b.Tails["app"].Lines) > 0 {
		t.Fatalf("a 10 byte budget still returned lines")
	}
}

// WO14-F01: the newest crash report's time comes from the folder listing, so a recent report that this account cannot
// open is still a recent report. The old code said "No crash report in the last 7 days" for it.
func TestCrashFindingDoesNotHideARecentUnreadableReport(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	recent, old := now.Add(-3*time.Hour), now.Add(-30*24*time.Hour)
	cases := []struct {
		name  string
		ks    KindStatus
		state string // "" = no finding
	}{
		{"recent, unreadable", KindStatus{Available: true, Readable: false, Newest: &recent}, "warn"},
		{"recent, readable", KindStatus{Available: true, Readable: true, Newest: &recent}, "warn"},
		{"old, unreadable", KindStatus{Available: true, Readable: false, Newest: &old}, "ok"},
		{"old, readable", KindStatus{Available: true, Readable: true, Newest: &old}, "ok"},
		{"no reports", KindStatus{}, ""},
	}
	for _, c := range cases {
		f, ok := crashFinding(c.ks, now)
		if c.state == "" {
			if ok {
				t.Fatalf("%s: want no finding, got %+v", c.name, f)
			}
			continue
		}
		if !ok || f.Area != "crashes" || f.State != c.state {
			t.Fatalf("%s: want %s, got %+v (ok %v)", c.name, c.state, f, ok)
		}
	}
}
