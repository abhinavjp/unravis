package setup

import (
	"os"
	"strings"
	"testing"
	"time"
)

// The rc.94 release smoke failed with "unravis-blackbox.exe (could not be removed)": Windows reported the service stopped while its
// process still held the program. An open handle without delete sharing (os.Open) refuses the delete the same way.
func TestUninstallWaitsForTheStoppedRecorderToLetGoOfItsProgram(t *testing.T) {
	e, _, l := setupInstalledWithBlackbox(t, "1.0.0")
	exe, _, _ := l.BlackboxPaths()
	held, err := os.Open(exe)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = held.Close() })
	sleeps := 0
	e.sys.Sleep = func(time.Duration) {
		if sleeps++; sleeps == 3 {
			_ = held.Close()
		}
	}

	res := e.mustRun(OpUninstall, Options{}, UninstallOptions{})
	if len(res.Left) != 0 {
		t.Fatalf("unexpected leftovers: %v", res.Left)
	}
	if exists(exe) {
		t.Fatal("the recorder program survived uninstall")
	}
}

func TestUninstallListsAProgramThatStaysHeld(t *testing.T) {
	e, _, l := setupInstalledWithBlackbox(t, "1.0.0")
	exe, _, _ := l.BlackboxPaths()
	held, err := os.Open(exe)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = held.Close() })
	var waited time.Duration
	e.sys.Sleep = func(d time.Duration) { waited += d }

	res := e.run(OpUninstall, Options{}, UninstallOptions{})
	if len(res.Left) != 1 || !strings.Contains(res.Left[0], exe) {
		t.Fatalf("expected the held program as the only leftover, got %v", res.Left)
	}
	if waited < 15*time.Second || waited > 20*time.Second {
		t.Fatalf("waited %s before giving up", waited)
	}
}
