//go:build windows

package blackbox

import (
	"os"
	"path/filepath"
	"testing"
)

// The real check refuses a copy in a folder a person made: t.TempDir() lives in the person's profile, whose access list gives that
// person full control, which is the planted folder of SWP-1213-1.
func TestPublicConfigCheckRefusesACopyInAFolderAPersonControls(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, PublicConfigName)
	if err := SaveConfig(p, packCfg(), false); err != nil {
		t.Fatal(err)
	}
	if err := publicConfigCheck(p); err == nil {
		t.Fatal("a copy in a folder in the person's profile must not be trusted")
	}
	if err := publicConfigCheck(filepath.Join(dir, "no-such-folder", PublicConfigName)); err == nil {
		t.Fatal("a missing folder must not be trusted")
	}
}

// The folder and the copy PublishThisPC writes (CreateSecureDir, SecureDir with Users reading, then the copy given to the
// Administrators group) pass, also when the elevated account that writes it would own the file itself. Needs an elevated test run,
// as the recorder's install is; skipped otherwise.
func TestPublicConfigCheckAcceptsTheCopyTheRecorderWrites(t *testing.T) {
	if !(&OSDoctorEnv{}).IsAdmin() {
		t.Skip("needs an elevated test run to lock a folder as the installer does")
	}
	// The long spelling of the temporary folder: the lock checks the real path of the folder it opened (a runner's TEMP can be an 8.3
	// short name such as RUNNER~1).
	dir := filepath.Join(longTempDir(t), "Unravis Blackbox")
	old := PublicConfigDir
	PublicConfigDir = func() string { return dir }
	t.Cleanup(func() { PublicConfigDir = old })
	err := PublishThisPC(OSEnv{}, packCfg())
	if _, serr := os.Stat(dir); serr == nil {
		giveBack(t, dir)
	}
	if err != nil {
		if isInvalidOwnerRefusal(err) {
			t.Skipf("this account cannot hand the folder to Administrators: %v", err)
		}
		t.Fatal(err)
	}
	p := filepath.Join(dir, PublicConfigName)
	t.Cleanup(func() { _ = os.Remove(p) })
	if err := publicConfigCheck(p); err != nil {
		t.Fatalf("the recorder's own folder and copy must be trusted: %v", err)
	}
	if err := publicConfigCheck(filepath.Join(dir, "missing.json")); err == nil {
		t.Fatal("a missing copy must not be trusted")
	}
}
