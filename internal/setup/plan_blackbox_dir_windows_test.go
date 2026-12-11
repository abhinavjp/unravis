//go:build windows

package setup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

// stubExistingProgramDir replaces the Windows additive call and records the folders it was asked about.
func stubExistingProgramDir(t *testing.T, warnings []blackbox.SetupWarning) *[]string {
	t.Helper()
	var calls []string
	old := secureExistingProgramDir
	secureExistingProgramDir = func(dir string) ([]blackbox.SetupWarning, error) {
		calls = append(calls, dir)
		return warnings, nil
	}
	t.Cleanup(func() { secureExistingProgramDir = old })
	return &calls
}

func snapshotHas(e *testEnv, dir string) bool {
	return strings.Contains(strings.ToLower(e.f.Sec.Snapshot()), strings.ToLower(filepath.Clean(dir))+" ")
}

// A program folder that was already there is only added to: the additive method runs, the
// strict replace (SetSDDL) does not, and what it found reaches the result notes.
func TestBlackboxInstallKeepsAnExistingProgramFolderAdditive(t *testing.T) {
	e := newEnv(t, "1.2.0")
	o := e.withBlackbox(e.machineOpts(), true)
	l := NewLayout(o, e.dirs)
	if err := os.MkdirAll(l.BlackboxDir, 0o750); err != nil {
		t.Fatal(err)
	}
	warn := blackbox.SetupWarning{Code: "permissions-left-as-is", Kind: "administrator", Account: `PC\extra`,
		Text: `PC\extra is an administrator and can change this; any program that account starts without elevation can too. Nothing was changed.`}
	calls := stubExistingProgramDir(t, []blackbox.SetupWarning{warn})
	res := e.mustRun(OpInstall, o, UninstallOptions{})
	if len(*calls) != 1 || (*calls)[0] != l.BlackboxDir {
		t.Fatalf("additive calls = %v, want one for %s", *calls, l.BlackboxDir)
	}
	if snapshotHas(e, l.BlackboxDir) {
		t.Fatalf("the program folder was given a replacement list:\n%s", e.f.Sec.Snapshot())
	}
	found := false
	for _, n := range res.Notes {
		if n == warn.Text {
			found = true
		}
	}
	if !found {
		t.Fatalf("notes = %v, want the warning", res.Notes)
	}
}

// A program folder setup makes itself keeps the strict journalled lock, and the additive
// method is not used.
func TestBlackboxInstallLocksAProgramFolderItCreated(t *testing.T) {
	e := newEnv(t, "1.2.0")
	o := e.withBlackbox(e.machineOpts(), true)
	l := NewLayout(o, e.dirs)
	calls := stubExistingProgramDir(t, nil)
	e.mustRun(OpInstall, o, UninstallOptions{})
	if len(*calls) != 0 {
		t.Fatalf("additive calls = %v for a folder setup made", *calls)
	}
	if !snapshotHas(e, l.BlackboxDir) {
		t.Fatalf("the new program folder was not locked:\n%s", e.f.Sec.Snapshot())
	}
}
