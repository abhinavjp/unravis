//go:build !windows

package blackbox

import (
	"errors"
	"path/filepath"
	"testing"
)

type captureFolderEnv struct{ locked map[string]bool }

func (e captureFolderEnv) SecureDir(dir string, usersRead bool) error {
	e.locked[dir] = usersRead
	return nil
}

// The folder of a running capture is inside the locked public folder, is not readable by users, and does not follow %ProgramData%.
func TestCapturePrivateDir(t *testing.T) {
	t.Setenv("ProgramData", filepath.Join(t.TempDir(), "planted"))
	pd := t.TempDir()
	old := captureProgramData
	t.Cleanup(func() { captureProgramData = old })
	captureProgramData = func() (string, error) { return pd, nil }
	env := captureFolderEnv{map[string]bool{}}
	dir, err := PrepareCapturePrivateDir(env)
	parent := filepath.Join(pd, "Unravis Blackbox")
	if err != nil || dir != filepath.Join(parent, "capture-private") {
		t.Fatalf("%q %v", dir, err)
	}
	if users, ok := env.locked[dir]; !ok || users {
		t.Errorf("the private folder: locked %v, users read %v", ok, users)
	}
	if users, ok := env.locked[parent]; !ok || !users {
		t.Errorf("the parent: locked %v, users read %v", ok, users)
	}
	captureProgramData = func() (string, error) { return "", errors.New("no answer") }
	if _, err := PrepareCapturePrivateDir(env); err == nil {
		t.Error("a folder was made up")
	}
}
