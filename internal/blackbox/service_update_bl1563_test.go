package blackbox

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// leaveProgramCopy writes a file of the given age beside the installed program.
func leaveProgramCopy(t *testing.T, g *svcRig, suffix string, age time.Duration) string {
	t.Helper()
	p := g.installedExe() + suffix
	if err := os.WriteFile(p, []byte("MZ copy"), 0o600); err != nil {
		t.Fatal(err)
	}
	at := time.Now().Add(-age)
	if err := os.Chtimes(p, at, at); err != nil {
		t.Fatal(err)
	}
	return p
}

// BL-1563: a helper killed before the swap leaves its staged program; the next update clears it, and leaves a fresh one and other
// people's files alone.
func TestBL1563UpdateClearsStagedProgramsOfKilledHelpers(t *testing.T) {
	g := updateRig(t)
	stale := leaveProgramCopy(t, g, ".new-123", 2*time.Hour)
	fresh := leaveProgramCopy(t, g, ".new-456", 0)
	other := leaveProgramCopy(t, g, ".new-notes.txt", 2*time.Hour)
	if _, err := g.m.Update(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("the staged program of a killed helper is still there: %v", err)
	}
	for _, p := range []string{fresh, other} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s was removed: %v", filepath.Base(p), err)
		}
	}
}

// BL-1563: removing the Blackbox takes the program copies an update made with it, so its folder can go.
func TestBL1563RemoveTakesTheProgramCopies(t *testing.T) {
	g := updateRig(t)
	if _, err := g.m.Update(); err != nil {
		t.Fatal(err)
	}
	copies := []string{g.installedExe() + OldProgramSuffix, leaveProgramCopy(t, g, ".new-123", 0)}
	if _, err := os.Stat(copies[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := g.m.Remove(g.cfg, g.p.KeyPath, false, ""); err != nil {
		t.Fatal(err)
	}
	for _, p := range copies {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s was left behind: %v", filepath.Base(p), err)
		}
	}
}
