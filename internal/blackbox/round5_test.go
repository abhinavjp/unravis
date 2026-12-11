package blackbox

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Round 5. Pure decisions and the SQL manager flows, on every platform. The real-ACL checks are in round5_windows_test.go.

// The real Env carries the two richer seams on every build (off Windows they refuse).
var (
	_ interface {
		VerifyAdminOnlyFileWithWarnings(string) ([]SetupWarning, error)
	} = OSEnv{}
	_ interface {
		SecureSQLDirWithWarnings(string, string, bool) ([]SetupWarning, error)
	} = OSEnv{}
)

// round5Env is the warning-capable SQL environment plus the record proof that returns warnings, as the real Windows Env does.
type round5Env struct {
	*warnSQLEnv
	recordWarnings []SetupWarning
}

func (e *round5Env) VerifyAdminOnlyFileWithWarnings(path string) ([]SetupWarning, error) {
	if err := e.fakeSQLEnv.VerifyAdminOnlyFile(path); err != nil {
		return nil, err
	}
	return e.recordWarnings, nil
}

func newRound5Rig(t *testing.T, recordWarnings ...SetupWarning) (*sqlRig, *round5Env) {
	t.Helper()
	g := newSQLRig(t)
	env := &round5Env{warnSQLEnv: &warnSQLEnv{fakeSQLEnv: g.env}, recordWarnings: recordWarnings}
	g.m.Env = env
	return g, env
}

// B: a list that is NULL is its own error, and the folder above the settings is then a loud warning in its own words; an entry this program
// does not know stays "could not check".
func TestAncestorProblemWarningTellsANullListFromAnUnknownEntry(t *testing.T) {
	folder := `C:\Program Files\Unravis Blackbox`
	_, err := settingsPermissionFindings(folder, sidAdministratorsSID, false, nil, true)
	if !errors.Is(err, errNoAccessList) {
		t.Fatalf("a NULL list gave %v, want errNoAccessList", err)
	}
	loud := ancestorProblemWarning(folder, err)
	if loud.Kind != "warning" || loud.Path != folder || loud.Account != "Everyone" || loud.Code == "" || !strings.Contains(loud.Text, "Everyone can change this folder") {
		t.Fatalf("a NULL list on a folder must be a loud warning, got %+v", loud)
	}

	_, err = settingsPermissionFindings(folder, sidAdministratorsSID, true, []fileACE{{Type: 0x7F, Mask: 0x1F01FF, Trustee: sidBtlSupport}}, true)
	if err == nil || errors.Is(err, errNoAccessList) {
		t.Fatalf("an unknown entry gave %v, want a different error", err)
	}
	soft := ancestorProblemWarning(folder, err)
	if soft.Code != "sql-settings-access-unverified" || soft.Kind != "warning" || strings.Contains(soft.Text, "Everyone") {
		t.Fatalf("an unknown entry stays 'could not check', got %+v", soft)
	}
	requireWarningsClean(t, []SetupWarning{loud, soft})
	// A wrapped sentinel is still the NULL case.
	if w := ancestorProblemWarning(folder, errors.Join(errors.New("read"), errNoAccessList)); w.Account != "Everyone" {
		t.Fatalf("a wrapped NULL list was not recognised: %+v", w)
	}
}

// C: ConfirmLoginDir answers a settings problem the way InstallSQL and EnableSQL do.
func TestConfirmLoginDirWrapsAValidationError(t *testing.T) {
	g, _ := newRound5Rig(t)
	bad := g.cfg
	bad.Port = 0
	_, err := g.m.ConfirmLoginDir(bad, g.configPath())
	var ie *InstallError
	if !errors.As(err, &ie) || ie.Reason != ReasonInvalid || ie.Stage != "config-invalid" || ie.Message != sqlStageWords["config-invalid"] {
		t.Fatalf("want the config-invalid answer, got %#v", err)
	}
	if !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("the cause was lost: %v", err)
	}
}

// C: ConfirmLoginDir and ResecureSettings fill a warnings list (the record's folders, then the settings file's folders), and still work with none.
func TestConfirmLoginDirAndResecureSettingsFillTheWarningsList(t *testing.T) {
	g, env := newRound5Rig(t)
	record := ancestorOwnerWarning(g.env.prog)
	env.recordWarnings = []SetupWarning{record}
	if err := g.m.InstallSQL(g.cfg, g.configPath()); err != nil {
		t.Fatal(err)
	}
	want := append([]SetupWarning{record}, btlsupportWarnings(t)...)

	var got []SetupWarning
	if _, err := g.m.ConfirmLoginDir(g.cfg, g.configPath(), &got); err != nil {
		t.Fatalf("an extra permission above the files must not refuse: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ConfirmLoginDir warnings = %+v, want %+v", got, want)
	}
	if _, err := g.m.ConfirmLoginDir(g.cfg, g.configPath()); err != nil {
		t.Fatalf("no list must still work: %v", err)
	}
	var none *[]SetupWarning
	if _, err := g.m.ConfirmLoginDir(g.cfg, g.configPath(), none); err != nil {
		t.Fatalf("a nil list must be ignored: %v", err)
	}

	var resecured []SetupWarning
	if err := g.m.ResecureSettings(g.configPath(), &resecured); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(resecured, btlsupportWarnings(t)) {
		t.Fatalf("ResecureSettings warnings = %+v, want %+v", resecured, btlsupportWarnings(t))
	}
	requireWarningsClean(t, append(got, resecured...))
}

// C: a data folder that cannot be deleted has its own stage and sentence, and keeps its cause.
func TestRemoveSQLDeleteDataFailureHasItsOwnStage(t *testing.T) {
	g := newSQLRig(t)
	if err := g.m.InstallSQL(g.cfg, g.configPath()); err != nil {
		t.Fatal(err)
	}
	g.m.DeleteData = true
	cause := errors.New("the folder is in use")
	old := removeSQLData
	removeSQLData = func(string) error { return cause }
	t.Cleanup(func() { removeSQLData = old })

	err := g.m.RemoveSQL(g.cfg, g.cfg.Name)
	var ie *InstallError
	if !errors.As(err, &ie) || ie.Stage != "delete-data" {
		t.Fatalf("want stage delete-data, got %#v", err)
	}
	words, ok := SQLStageWords("delete-data")
	if !ok || ie.Message != words || !errors.Is(err, cause) {
		t.Fatalf("message %q, cause kept %v", ie.Message, errors.Is(err, cause))
	}
	requireNoStripAdvice(t, "delete-data sentence", words)
}

// E: a program folder that cannot be read for a reason other than "not there" is refused with nothing changed, never created over.
func TestInstallRefusesAProgramFolderItCannotCheck(t *testing.T) {
	g := newSvcRig(t)
	old := lstatProgDir
	lstatProgDir = func(string) (os.FileInfo, error) {
		return nil, &fs.PathError{Op: "lstat", Path: g.prog, Err: fs.ErrPermission}
	}
	t.Cleanup(func() { lstatProgDir = old })

	_, err := g.m.Install(g.cfg)
	var ie *InstallError
	if !errors.As(err, &ie) {
		t.Fatalf("want a refusal, got %v", err)
	}
	if want := "Could not check " + g.prog + ": " + fs.ErrPermission.Error() + "."; !strings.HasPrefix(ie.Message, want) {
		t.Fatalf("message %q, want it to start %q", ie.Message, want)
	}
	if !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("the cause was lost: %v", err)
	}
	if _, serr := os.Stat(filepath.Join(g.prog, InstalledExeName)); serr == nil || g.svc.state != SvcNotInstalled {
		t.Fatal("something was installed after the program folder could not be checked")
	}
}

// E: the owner refusal says nothing was changed and carries no remedy.
func TestAdditiveOwnerProblemCarriesNoRemedy(t *testing.T) {
	err := additiveOwnerProblem(`C:\Program Files\Unravis Blackbox`, sidSomeUser, func(string) (string, bool) { return `PC\someone`, false })
	if err == nil {
		t.Fatal("an ordinary owner was accepted")
	}
	msg := err.Error()
	if !strings.Contains(msg, "its permissions were left unchanged and nothing was installed") {
		t.Fatalf("the message does not say nothing was changed or installed: %q", msg)
	}
	if strings.Contains(msg, "Give it") || strings.Contains(msg, "run the install again") {
		t.Fatalf("the message still carries a remedy: %q", msg)
	}
}

// strictFileEnv answers the settings proof the way the real Windows Env does: the FILE is judged strictly (a trusted owner, and nobody
// else able to change it) and only the folders above it come back as warnings.
type strictFileEnv struct{ *round5Env }

func (e *strictFileEnv) VerifySQLSettings(path string) ([]SetupWarning, error) {
	e.verifySettingsCalls = append(e.verifySettingsCalls, path)
	if err := e.fakeSQLEnv.VerifyAdminOnlyFile(path); err != nil {
		return nil, err
	}
	if err := adminOnlyDACL(true, e.fakeSQLEnv.acl(path)); err != nil {
		return nil, err
	}
	return btlsupportWarnings(nil), nil
}

// A: the owner's own case. The installed settings file belongs to whoever saved it and the program folder has an extra administrator:
// the lock makes the FILE strict first, the proof passes, the folder is only a warning, and the install goes ahead.
func TestInstallSQLLocksTheFileThenProvesItAndOnlyWarnsAboutTheFolder(t *testing.T) {
	g, env := newRound5Rig(t)
	g.m.Env = &strictFileEnv{env}
	var got []SetupWarning
	if err := g.m.InstallSQL(g.cfg, g.configPath(), &got); err != nil {
		t.Fatalf("an extra administrator on the program folder must not refuse: %v", err)
	}
	if len(g.env.settingsLocks) != 1 || g.env.settingsLocks[0] != g.configPath() {
		t.Fatalf("the settings file was not locked before it was proved: %v", g.env.settingsLocks)
	}
	if !reflect.DeepEqual(got, btlsupportWarnings(t)) {
		t.Fatalf("warnings = %+v", got)
	}
}

// A: a --config of the user's own is never locked by the installer, so it must already be strict: an untrusted owner, or an entry that
// lets another account change it, is refused at install-sql with nothing registered or locked.
func TestInstallSQLRefusesACustomSettingsFileThatIsNotStrict(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(env *fakeSQLEnv, path string)
	}{
		{"untrusted owner", func(env *fakeSQLEnv, path string) { _ = env.ownerOf(path) }},
		{"another account can change it", func(env *fakeSQLEnv, path string) {
			env.pinOwner(path)
			env.setACL(path, append(env.acl(path), fullControlACE(sidSomeUser, 0)))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g, env := newRound5Rig(t)
			g.m.Env = &strictFileEnv{env}
			other := filepath.Join(t.TempDir(), "other-blackbox.json")
			if err := SaveConfig(other, g.cfg, false); err != nil {
				t.Fatal(err)
			}
			tc.setup(g.env, other)
			var got []SetupWarning
			err := g.m.InstallSQL(g.cfg, other, &got)
			var ie *InstallError
			if !errors.As(err, &ie) || ie.Stage != "config-lock" {
				t.Fatalf("want a config-lock refusal, got %v", err)
			}
			if len(g.env.settingsLocks) != 0 || g.svc.did("create") != 0 || len(g.env.sqlGranted) != 0 || len(got) != 0 {
				t.Fatalf("something moved on a refused install: %v %v %v %v", g.env.settingsLocks, g.svc.calls, g.env.sqlGranted, got)
			}
		})
	}
}
