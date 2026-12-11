package blackbox

import (
	"reflect"
	"testing"
)

// warnProgEnv is the install fake plus the additive program-folder method the Windows
// environment has. It records each call and answers with fixed warnings.
type warnProgEnv struct {
	*fakeEnv
	warnings []SetupWarning
	calls    []string
}

func (e *warnProgEnv) SecureExistingDir(dir string, usersRead bool) ([]SetupWarning, error) {
	e.calls = append(e.calls, dir)
	return e.warnings, nil
}

// The program folder's warnings must come back in the install answer, not be dropped
// when the result is built at the end.
func TestInstallReturnsTheProgramFolderWarnings(t *testing.T) {
	g := newSvcRig(t)
	want := []SetupWarning{{Code: "permissions-left-as-is", Kind: "administrator", Path: g.prog, Account: nameBtlSupport,
		Text: administratorRiskText(nameBtlSupport)}}
	env := &warnProgEnv{fakeEnv: g.env, warnings: want}
	g.m.Env = env
	res, err := g.m.Install(g.cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(env.calls) != 1 || env.calls[0] != g.prog {
		t.Fatalf("SecureExistingDir calls = %v, want one for %s", env.calls, g.prog)
	}
	if !reflect.DeepEqual(res.Warnings, want) {
		t.Fatalf("Install warnings = %+v, want %+v", res.Warnings, want)
	}
	if len(g.env.secured) != 1 || g.env.secured[0] != g.cfg.Folder {
		t.Fatalf("SecureDir was called for %v; only the recordings folder should be", g.env.secured)
	}
}
