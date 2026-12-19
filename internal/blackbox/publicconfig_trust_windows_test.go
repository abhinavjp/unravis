//go:build windows

package blackbox

import "testing"

// The real check refuses a folder a person made: t.TempDir() lives in the person's profile, whose access list gives that person full
// control (and so the rights to change permissions and delete what is inside), which is the planted folder of SWP-1213-1.
func TestPublicFolderCheckRefusesAFolderAPersonControls(t *testing.T) {
	if err := publicFolderCheck(t.TempDir()); err == nil {
		t.Fatal("a folder in the person's profile must not be trusted to hold the settings copy")
	}
}

func TestPublicFolderCheckRefusesAMissingFolder(t *testing.T) {
	if err := publicFolderCheck(t.TempDir() + `\no-such-folder`); err == nil {
		t.Fatal("a missing folder must not be trusted")
	}
}
