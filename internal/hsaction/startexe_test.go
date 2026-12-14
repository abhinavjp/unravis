package hsaction

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"api-audit-explorer/internal/localci"
)

// goodStartExe makes a file that passes checkStartExe: a regular file named unravis-ci.
func goodStartExe(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "unravis-ci.exe")
	if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCheckStartExe(t *testing.T) {
	good := goodStartExe(t)
	if err := checkStartExe(good); err != nil {
		t.Fatalf("good: %v", err)
	}
	dir := t.TempDir()
	other := filepath.Join(dir, "cmd.exe")
	hs := filepath.Join(dir, "Homestretch.EXE")
	for _, p := range []string{other, hs} {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := checkStartExe(hs); err != nil {
		t.Fatalf("homestretch: %v", err)
	}
	if err := checkStartExe(other); err == nil {
		t.Fatal("a program with another name must be refused")
	}
	// the running program is allowed whatever it is called
	old := selfExe
	selfExe = func() (string, error) { return other, nil }
	if err := checkStartExe(other); err != nil {
		t.Fatalf("running program: %v", err)
	}
	selfExe = old
	// not a file: a folder named like the program
	folder := filepath.Join(dir, "sub", "unravis-ci.exe")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, p := range map[string]string{
		"empty":     "",
		"relative":  "unravis-ci.exe",
		"relative2": filepath.Join("..", "unravis-ci.exe"),
		"unc":       `\server\share\unravis-ci.exe`,
		"unc-slash": "//server/share/unravis-ci.exe",
		"extended":  `\?\` + good,
		"missing":   filepath.Join(dir, "gone", "unravis-ci.exe"),
		"folder":    folder,
		"dotdot":    filepath.Dir(good) + string(filepath.Separator) + "x" + string(filepath.Separator) + ".." + string(filepath.Separator) + "unravis-ci.exe",
		"system":    `C:\Windows\System32\cmd.exe`,
	} {
		if err := checkStartExe(p); err == nil {
			t.Errorf("%s: %q must be refused", name, p)
		}
	}
	if runtime.GOOS == "windows" {
		if err := checkStartExe(`C:\Windows\System32\cmd.exe`); err == nil {
			t.Error("cmd.exe exists on Windows and must still be refused by name")
		}
	}
}

func TestStartRefusesAnUnsafeStartFile(t *testing.T) {
	forgetStarts(t)
	dir, _ := store(t, "m1")
	b, _ := json.Marshal(localci.Heartbeat{Name: "m1", LastSeen: time.Now().Add(-time.Hour)})
	if err := os.WriteFile(filepath.Join(localci.AgentsDir(dir), "m1.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	calls := 0
	env := Env{Dir: dir, Actor: "cli", Host: func() (string, error) { return "local", nil }, Spawn: func(string, []string, string) error { calls++; return nil }}
	for _, exe := range []string{"fake", `C:\Windows\System32\cmd.exe`, `\evil\share\unravis-ci.exe`, ""} {
		if err := localci.WriteStart(dir, "m1", localci.StartInfo{Host: "local", Exe: exe}); err != nil {
			t.Fatal(err)
		}
		startMu.Lock()
		delete(lastStart, "m1")
		startMu.Unlock()
		r := Run(env, "machines.start", MachineArgs{Name: "m1"})
		if r.Data.(Started).Outcome != "no-start-info" || r.Status != Refused || r.Changed || calls != 0 {
			t.Fatalf("%q: %+v calls %d", exe, r, calls)
		}
	}
	// a refused file does not start the rate limit: the good one goes straight through
	if err := localci.WriteStart(dir, "m1", localci.StartInfo{Host: "local", Exe: goodStartExe(t), At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if r := Run(env, "machines.start", MachineArgs{Name: "m1"}); r.Data.(Started).Outcome != "started" || calls != 1 {
		t.Fatalf("%+v calls %d", r, calls)
	}
}

func TestCheckStartInfo(t *testing.T) {
	good := goodStartExe(t)
	if err := checkStartInfo(good, []string{"serve", "--repo", "o/r", "--name", "m1"}, t.TempDir()); err != nil {
		t.Fatalf("plain start: %v", err)
	}
	state := t.TempDir()
	inside := filepath.Join(state, "agents", "unravis-ci.exe")
	if err := os.MkdirAll(filepath.Dir(inside), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(inside, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := checkStartInfo(inside, nil, state); err == nil {
		t.Error("a program inside the state folder must be refused")
	}
	for _, a := range []string{"--origin", "-origin", "--origin=C:/x", "--trusted-base", "--workflow-for=develop=x.yml", "--ORIGIN"} {
		if err := checkStartInfo(good, []string{"serve", "--repo", "o/r", a, "v"}, t.TempDir()); err == nil {
			t.Errorf("argument %q must be refused", a)
		}
	}
	// a value that merely looks like a flag name is not a flag
	if err := checkStartInfo(good, []string{"serve", "--repo", "origin/trusted-base"}, t.TempDir()); err != nil {
		t.Errorf("a value is not a flag: %v", err)
	}
}

// WO10-F01: the state folder reached by another spelling of its path (here a symbolic link; on Windows also an 8.3 short
// name or a junction) is still the state folder, so a program put in it is refused.
func TestCheckStartInfoSeesTheStateFolderUnderAnotherPath(t *testing.T) {
	state := t.TempDir()
	if err := os.WriteFile(filepath.Join(state, "unravis-ci.exe"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(state, alias); err != nil {
		t.Skipf("symbolic links cannot be made here: %v", err)
	}
	if err := checkStartInfo(filepath.Join(alias, "unravis-ci.exe"), nil, state); err == nil {
		t.Error("a program in the state folder named through a link to it must be refused")
	}
	if err := checkStartInfo(filepath.Join(state, "unravis-ci.exe"), nil, alias); err == nil {
		t.Error("a program in the state folder must be refused when the state folder is given through a link")
	}
	// a link to a folder inside the state folder, and a link to the program file itself
	if err := os.MkdirAll(filepath.Join(state, "agents"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state, "agents", "unravis-ci.exe"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(t.TempDir(), "agents-link")
	if err := os.Symlink(filepath.Join(state, "agents"), sub); err != nil {
		t.Fatal(err)
	}
	if err := checkStartInfo(filepath.Join(sub, "unravis-ci.exe"), nil, state); err == nil {
		t.Error("a program named through a link to a folder inside the state folder must be refused")
	}
	file := filepath.Join(t.TempDir(), "unravis-ci.exe")
	if err := os.Symlink(filepath.Join(state, "agents", "unravis-ci.exe"), file); err != nil {
		t.Fatal(err)
	}
	if err := checkStartInfo(file, nil, state); err == nil {
		t.Error("a link to a program inside the state folder must be refused")
	}
	// a program outside the state folder still passes
	if err := checkStartInfo(goodStartExe(t), nil, alias); err != nil {
		t.Errorf("outside: %v", err)
	}
}

// WO10-F02: on Windows a program path without .exe would run whatever PATHEXT finds next to it, not the file checked.
func TestCheckStartExeWantsAnExeOnWindows(t *testing.T) {
	p := filepath.Join(t.TempDir(), "unravis-ci")
	if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := checkStartExe(p)
	if runtime.GOOS == "windows" && err == nil {
		t.Error("a program path without .exe must be refused on Windows")
	}
	if runtime.GOOS != "windows" && err != nil {
		t.Errorf("elsewhere a program has no extension: %v", err)
	}
}
