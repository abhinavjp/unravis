package cmdtree

import (
	"errors"
	"path/filepath"
	"testing"

	"api-audit-explorer/internal/datadir"
)

func TestSharedCasesRootIsTheInstallersFolderOnlyWhenTrusted(t *testing.T) {
	pd := t.TempDir()
	want := filepath.Join(pd, "Unravis", "cases")
	trusted := func(root string) error {
		if root != filepath.Join(pd, "Unravis") {
			t.Errorf("the trust check was asked about %q", root)
		}
		return nil
	}
	got, err := sharedCasesRootFrom(pd, trusted)
	if err != nil || got != want {
		t.Fatalf("trusted: %q, %v; want %q", got, err, want)
	}
}

func TestSharedCasesRootWithNoInstallerRecordIsRefused(t *testing.T) {
	pd := t.TempDir()
	for _, notShared := range []error{datadir.ErrNotShared} {
		if got, err := sharedCasesRootFrom(pd, func(string) error { return notShared }); !errors.Is(err, errNoSharedInstall) || got != "" {
			t.Errorf("no record: %q, %v", got, err)
		}
	}
	// No ProgramData folder at all (a platform with no shared install): nothing is read either.
	if got, err := sharedCasesRootFrom("", datadir.TrustInstalled); !errors.Is(err, errNoSharedInstall) || got != "" {
		t.Errorf("no ProgramData: %q, %v", got, err)
	}
}

func TestSharedCasesRootThatIsNotTrustedIsRefusedAndNeverFallsBackToAUserFolder(t *testing.T) {
	pd := t.TempDir()
	got, err := sharedCasesRootFrom(pd, func(string) error { return errors.New("owner is not an administrator") })
	if !errors.Is(err, errSharedUntrusted) || got != "" {
		t.Fatalf("untrusted: %q, %v", got, err)
	}
}

// The environment of the caller cannot move what the reader reads: UNRAVIS_DATA_DIR forces the shared layout in datadir.Resolve, and
// AUDIT_CONFIG_DIR forces the per-user one. The lookup gets an empty environment, so neither does anything here.
func TestSharedCasesRootIgnoresTheEnvironmentOfTheCaller(t *testing.T) {
	planted := t.TempDir()
	t.Setenv(datadir.EnvDataDir, planted)
	t.Setenv(datadir.EnvConfigDir, planted)
	t.Setenv(datadir.EnvKeeperDir, planted)
	got, err := sharedCasesRootFrom(t.TempDir(), func(string) error { return datadir.ErrNotShared })
	if !errors.Is(err, errNoSharedInstall) || got != "" {
		t.Fatalf("a planted environment changed the answer: %q, %v", got, err)
	}
	pd := t.TempDir()
	got, err = sharedCasesRootFrom(pd, func(string) error { return nil })
	if err != nil || got != filepath.Join(pd, "Unravis", "cases") {
		t.Fatalf("a planted environment changed the folder: %q, %v", got, err)
	}
}

func TestOpsCaseWithNoInstallIsNotFoundAndWithAnUntrustedFolderIsDenied(t *testing.T) {
	e := newOpsEnv(t).seed()
	_ = e
	old := casesRoot
	t.Cleanup(func() { casesRoot = old })
	casesRoot = func() (string, error) { return "", errNoSharedInstall }
	r := run(t, nil, "ops", "case", "list", "--json")
	if r.code != 5 || errCode(t, r) != "NOT_FOUND" || errMessage(t, r) != opsNoInstallWords {
		t.Errorf("no install: %+v", r)
	}
	casesRoot = func() (string, error) { return "", errSharedUntrusted }
	r = run(t, nil, "ops", "case", "show", "aaaaaaaaaaaaaaaaaaaaaaaaab", "--json")
	if r.code != 4 || errCode(t, r) != "PERMISSION_DENIED" || errMessage(t, r) != opsUntrustedInstallWords {
		t.Errorf("untrusted: %+v", r)
	}
}
