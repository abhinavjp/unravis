package blackbox

import (
	"os"
	"testing"
)

// createdProgEnv is the install fake plus both program-folder methods; it records which one was used. When refuseAdditive is set the
// additive method refuses, as it does for a folder owned by the installing account.
type createdProgEnv struct {
	*fakeEnv
	secureExisting []string
	refuseAdditive bool
}

func (e *createdProgEnv) SecureExistingDir(dir string, usersRead bool) ([]SetupWarning, error) {
	e.secureExisting = append(e.secureExisting, dir)
	if e.refuseAdditive {
		return nil, os.ErrPermission
	}
	return nil, nil
}

func countOf(list []string, want string) int {
	n := 0
	for _, s := range list {
		if s == want {
			n++
		}
	}
	return n
}

// A program folder Install creates gets the original strict lock; the additive path is not reached, so a folder owned by the installing
// account is not refused.
func TestInstallLocksAFolderItCreatedStrictly(t *testing.T) {
	g := newSvcRig(t)
	if err := os.Remove(g.prog); err != nil {
		t.Fatal(err)
	}
	env := &createdProgEnv{fakeEnv: g.env, refuseAdditive: true}
	g.m.Env = env
	if _, err := g.m.Install(g.cfg); err != nil {
		t.Fatalf("a fresh install was refused: %v", err)
	}
	if countOf(g.env.secured, g.prog) != 1 {
		t.Fatalf("SecureDir calls = %v, want one for the program folder %s", g.env.secured, g.prog)
	}
	if len(env.secureExisting) != 0 {
		t.Fatalf("SecureExistingDir was called for a folder Install made: %v", env.secureExisting)
	}
}

// A program folder that was already there takes the additive path and not the strict lock.
func TestInstallUsesTheAdditivePathForAnExistingFolder(t *testing.T) {
	g := newSvcRig(t)
	env := &createdProgEnv{fakeEnv: g.env}
	g.m.Env = env
	if _, err := g.m.Install(g.cfg); err != nil {
		t.Fatal(err)
	}
	if len(env.secureExisting) != 1 || env.secureExisting[0] != g.prog {
		t.Fatalf("SecureExistingDir calls = %v, want one for %s", env.secureExisting, g.prog)
	}
	if countOf(g.env.secured, g.prog) != 0 {
		t.Fatalf("SecureDir was called for the existing program folder: %v", g.env.secured)
	}
}
