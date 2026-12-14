package logread

import (
	"encoding/json"
	"errors"
	"os"
	"runtime"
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
		say   string // a part of the text the finding must carry
	}{
		{"recent, unreadable", KindStatus{Available: true, Readable: false, Newest: &recent}, "warn", "This account cannot open it"},
		{"recent, readable", KindStatus{Available: true, Readable: true, Newest: &recent}, "warn", "Read it with the crash log"},
		{"old, unreadable", KindStatus{Available: true, Readable: false, Newest: &old}, "ok", ""},
		{"old, readable", KindStatus{Available: true, Readable: true, Newest: &old}, "ok", ""},
		{"no reports", KindStatus{}, "", ""},
	}
	for _, c := range cases {
		f, ok := crashFinding(c.ks, now)
		if c.state == "" {
			if ok {
				t.Fatalf("%s: want no finding, got %+v", c.name, f)
			}
			continue
		}
		if !ok || f.Area != "crashes" || f.State != c.state || !strings.Contains(f.Say, c.say) {
			t.Fatalf("%s: want %s (%q), got %+v (ok %v)", c.name, c.state, c.say, f, ok)
		}
	}
}

// WO14-F01 through the status builder: a crash folder whose newest report this account cannot open still gives a
// recent-crash warn, and the warn does not tell the account to read a report it cannot open.
func TestStatusWarnsOfARecentCrashReportThisAccountCannotOpen(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes do not take read access away on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("root opens a file whatever its mode")
	}
	crash := t.TempDir()
	p := write(t, crash, "crash-20261209.txt", "boom\n")
	if err := os.Chmod(p, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(p, 0o600) })
	none := t.TempDir() + "/none"
	env := envWith(map[Kind]string{KindApp: none, KindBlackbox: none, KindCrash: crash, KindSetup: none})
	// The report's time is its file time (real now); put the clock an hour after it.
	env.Now = func() time.Time { return time.Now().Add(time.Hour) }
	st, err := BuildStatus(env, RouteUser, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if f := findingOf(st, "crash log"); f == nil || f.State != "warn" || !strings.Contains(f.Say, "not available to this account") {
		t.Fatalf("crash log finding = %+v (the file must list but not open)", f)
	}
	f := findingOf(st, "crashes")
	if f == nil || f.State != "warn" {
		t.Fatalf("crashes finding = %+v, want a warn for a report written an hour ago", f)
	}
	if strings.Contains(f.Say, "Read it with the crash log") || !strings.Contains(f.Say, "This account cannot open it") {
		t.Fatalf("crashes finding tells an account to read a report it cannot open: %q", f.Say)
	}
}
