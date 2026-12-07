package blackbox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func sqlPC(f *fakeElev) *ThisPC {
	return &ThisPC{Elev: f, Program: filepath.Join(os.TempDir(), "unravis-blackbox.exe")}
}

// The login travels in a file; the command line holds only the file's path and hash, never the login.
func TestSetupSQLArgsCarryNoLogin(t *testing.T) {
	f := &fakeElev{answer: `{"ok":true,"installed":true,"loginSaved":true,"started":true}`}
	file := filepath.Join(t.TempDir(), "login.tmp")
	if err := os.WriteFile(file, []byte(`{"user":"bb_reader","password":"Hunter2"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := sqlPC(f).SetupSQL(t.Context(), file, strings.Repeat("a", 64), false, true)
	if err != nil || !out.Installed || !out.LoginSaved || !out.Started {
		t.Fatalf("%+v %v", out, err)
	}
	if len(f.calls) != 1 || !f.calls[0].elevated {
		t.Fatalf("calls %+v", f.calls)
	}
	line := strings.Join(f.calls[0].args, " ")
	for _, bad := range []string{"bb_reader", "Hunter2"} {
		if strings.Contains(line, bad) {
			t.Fatalf("the command line holds the login: %s", line)
		}
	}
	for _, want := range []string{"setup-sql", "--login-file " + file, "--login-sha256 " + strings.Repeat("a", 64), "--enable"} {
		if !strings.Contains(line, want) {
			t.Errorf("missing %q in %s", want, line)
		}
	}
	// The helper never read the file in this fake: the call still removes it.
	if _, err := os.Stat(file); err == nil {
		t.Error("the login file outlived the call")
	}
}

func TestSetupSQLWindowsSigninAndDeclinedPromptRemoveTheFile(t *testing.T) {
	f := &fakeElev{answer: `{"ok":true,"loginSaved":false,"grantScript":"GRANT x"}`}
	out, err := sqlPC(f).SetupSQL(t.Context(), "", "", true, false)
	if err != nil || out.LoginSaved || out.GrantScript != "GRANT x" || out.Started {
		t.Fatalf("%+v %v", out, err)
	}
	line := strings.Join(f.calls[0].args, " ")
	if !strings.Contains(line, "--windows-signin") || strings.Contains(line, "--login-file") || strings.Contains(line, "--enable") {
		t.Fatalf("args %s", line)
	}
	// Declined prompt: the file is still gone.
	file := filepath.Join(t.TempDir(), "login.tmp")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	d := &fakeElev{err: ErrDeclined}
	if _, err := sqlPC(d).SetupSQL(t.Context(), file, "h", false, false); err == nil {
		t.Fatal("declined prompt answered ok")
	}
	if _, err := os.Stat(file); err == nil {
		t.Error("the login file survived a declined prompt")
	}
}

// A login the key keeper holds goes by a one-time id: the command line holds the id and the pipe name and no file is touched.
func TestSetupSQLHandoverArgsCarryOnlyTheIdAndThePipe(t *testing.T) {
	f := &fakeElev{answer: `{"ok":true,"installed":true,"loginSaved":true,"started":true}`}
	tmp := t.TempDir()
	t.Setenv("TMP", tmp)
	t.Setenv("TEMP", tmp)
	out, err := sqlPC(f).SetupSQLHandover(t.Context(), "0123456789abcdef0123456789abcdef", `\\.\pipe\UnravisKeeper`, true)
	if err != nil || !out.Installed || !out.LoginSaved || !out.Started {
		t.Fatalf("%+v %v", out, err)
	}
	if len(f.calls) != 1 || !f.calls[0].elevated || f.calls[0].args[0] != "setup-sql" {
		t.Fatalf("calls %+v", f.calls)
	}
	line := strings.Join(f.calls[0].args, " ")
	for _, want := range []string{"--login-handover 0123456789abcdef0123456789abcdef", `--keeper-pipe \\.\pipe\UnravisKeeper`, "--enable"} {
		if !strings.Contains(line, want) {
			t.Errorf("missing %q in %s", want, line)
		}
	}
	for _, bad := range []string{"--login-file", "--login-sha256", "--windows-signin"} {
		if strings.Contains(line, bad) {
			t.Errorf("a file or Windows-sign-in flag on a hand-over: %s", line)
		}
	}
	if ents, _ := os.ReadDir(tmp); len(ents) != 0 {
		t.Errorf("the set-up left %d entries in the temp folder", len(ents))
	}
	if _, err := sqlPC(f).SetupSQLHandover(t.Context(), "", "x", false); err == nil || len(f.calls) != 1 {
		t.Errorf("an empty hand-over id started the helper: %v", err)
	}
}

func TestClearSQLLoginAndTheGuard(t *testing.T) {
	f := &fakeElev{answer: `{"ok":true}`}
	if err := sqlPC(f).ClearSQLLogin(t.Context()); err != nil || len(f.calls) != 1 || f.calls[0].args[0] != "clear-sql-login" || !f.calls[0].elevated {
		t.Fatalf("%v %+v", err, f.calls)
	}
	if !OpSQLSetup.NeedsGuard() || OpClearSQLLogin.NeedsGuard() {
		t.Error("setup-sql must be guarded (it carries a secret), clear need not be")
	}
}

// setup-sql prints when it sealed a SQL login. The app reads it leniently: a missing or bad value is the zero time and the set-up still
// counts as done, so an older helper (which prints none) is not refused.
func TestSetupSQLReadsLoginSavedAtLeniently(t *testing.T) {
	for name, tc := range map[string]struct {
		answer string
		want   string
	}{
		"good":    {`{"ok":true,"loginSaved":true,"loginSavedAt":"2026-12-06T10:15:30Z"}`, "2026-12-06T10:15:30Z"},
		"offset":  {`{"ok":true,"loginSaved":true,"loginSavedAt":"2026-12-06T11:15:30+01:00"}`, "2026-12-06T10:15:30Z"},
		"missing": {`{"ok":true,"loginSaved":true}`, ""},
		"bad":     {`{"ok":true,"loginSaved":true,"loginSavedAt":"yesterday"}`, ""},
		"empty":   {`{"ok":true,"loginSaved":true,"loginSavedAt":""}`, ""},
	} {
		out, err := sqlPC(&fakeElev{answer: tc.answer}).SetupSQL(t.Context(), "", "", true, false)
		if err != nil || !out.LoginSaved {
			t.Fatalf("%s: %+v %v", name, out, err)
		}
		got := ""
		if !out.LoginSavedAt.IsZero() {
			got = out.LoginSavedAt.Format(time.RFC3339)
		}
		if got != tc.want {
			t.Errorf("%s: LoginSavedAt = %q, want %q", name, got, tc.want)
		}
	}
	out, err := sqlPC(&fakeElev{answer: `{"ok":true,"loginSaved":true,"loginSavedAt":"2026-12-06T10:15:30Z"}`}).SetupSQLHandover(t.Context(), "0123456789abcdef0123456789abcdef", `\\.\pipe\UnravisKeeper`, true)
	if err != nil || out.LoginSavedAt.IsZero() {
		t.Fatalf("handover: %+v %v", out, err)
	}
}
