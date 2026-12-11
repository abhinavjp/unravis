package blackbox

import (
	"errors"
	"os"
	"reflect"
	"testing"
)

// warnSQLEnv is the fake SQL environment plus the two optional seams the real
// OSEnv has on Windows: VerifySQLSettings (returns warnings with the proof) and
// SecureSQLDirWithWarnings (a thin wrapper over the SAME lock SecureSQLDir
// applies: the SQL data folder is the product's own and is never handled
// additively). It records how the data folder was reached.
type warnSQLEnv struct {
	*fakeSQLEnv
	// verify answers VerifySQLSettings. Nil means the btlsupport1 list.
	verify func(path string) ([]SetupWarning, error)
	// secureWarnings is what the additive folder path reports.
	secureWarnings []SetupWarning
	secureErr      error

	verifySettingsCalls []string
	secureCalls         []warnSecureCall
}

type warnSecureCall struct {
	dir, sid string
	created  bool
}

func (e *warnSQLEnv) VerifySQLSettings(path string) ([]SetupWarning, error) {
	e.verifySettingsCalls = append(e.verifySettingsCalls, path)
	if e.verify != nil {
		return e.verify(path)
	}
	return btlsupportWarnings(nil), nil
}

func (e *warnSQLEnv) SecureSQLDirWithWarnings(dir, sid string, created bool) ([]SetupWarning, error) {
	e.secureCalls = append(e.secureCalls, warnSecureCall{dir, sid, created})
	// Like the real wrapper, the lock itself is the one SecureSQLDir applies.
	_ = e.fakeSQLEnv.SecureSQLDir(dir, sid)
	return e.secureWarnings, e.secureErr
}

// btlsupportWarnings builds the warning list the real rules produce for the
// owner's incident: one extra full-control entry for a local administrator on
// the program folder. It goes through the production functions, so the fixture
// cannot drift from the real wording.
func btlsupportWarnings(t *testing.T) []SetupWarning {
	if t != nil {
		t.Helper()
	}
	findings, err := settingsPermissionFindings(warnTestFolder, sidAdministratorsSID, true,
		[]fileACE{fullControlACE(sidBtlSupport, 0x03)}, true)
	if err != nil {
		if t != nil {
			t.Fatal(err)
		}
		panic(err)
	}
	return settingsWarnings(findings, func(string) (string, bool) { return nameBtlSupport, true })
}

// warnRig is the existing SQL rig with the warning-capable environment swapped
// in. The rig's own fake env stays the embedded base, so every other answer is
// the one the existing tests rely on.
func newWarnRig(t *testing.T) (*sqlRig, *warnSQLEnv) {
	t.Helper()
	g := newSQLRig(t)
	env := &warnSQLEnv{fakeSQLEnv: g.env}
	g.m.Env = env
	return g, env
}

// The owner's incident: an extra administrator on the program folder is a
// warning, and install-sql still installs.
func TestInstallSQLWithAnExtraPermissionWarnsAndInstalls(t *testing.T) {
	g, env := newWarnRig(t)
	want := btlsupportWarnings(t)
	if len(want) != 1 || want[0].Kind != "administrator" {
		t.Fatalf("fixture is not the btlsupport1 case: %+v", want)
	}
	// A data folder from an earlier install already exists.
	dir := SQLDataDir(g.cfg.Folder)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}

	var got []SetupWarning
	if err := g.m.InstallSQL(g.cfg, g.configPath(), &got); err != nil {
		t.Fatalf("an extra permission must not refuse install-sql: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("warnings = %+v, want exactly %+v", got, want)
	}
	requireWarningsClean(t, got)

	// The settings proof was asked of the bound settings file.
	if len(env.verifySettingsCalls) != 1 || env.verifySettingsCalls[0] != g.configPath() {
		t.Fatalf("settings inspected = %v, want [%s]", env.verifySettingsCalls, g.configPath())
	}
	// The service was created, stopped and unarmed, as on a clean host.
	if g.svc.did("create") != 1 || g.svc.state != SvcStopped {
		t.Fatalf("the service was not created and left stopped: %v %s", g.svc.calls, g.svc.state)
	}
	// The pre-existing data folder is adopted (created=false) through the same
	// full lock a new one gets: the product's own folder is never left additive.
	if len(env.secureCalls) != 1 {
		t.Fatalf("data folder lock calls = %+v, want one", env.secureCalls)
	}
	call := env.secureCalls[0]
	if call.created || call.dir != dir {
		t.Fatalf("the existing folder was reached as %+v, want created=false for %s", call, dir)
	}
	if len(env.sqlLocked) != 1 || env.sqlLocked[0] != dir+" "+mustSQLSID(t) {
		t.Fatalf("the existing SQL data folder was not locked to the SQL service, SYSTEM and Administrators: %v", env.sqlLocked)
	}
}

// A brand-new data folder is the one case the folder is created and locked.
func TestInstallSQLMarksANewDataFolderAsCreated(t *testing.T) {
	g, env := newWarnRig(t)
	if err := g.m.InstallSQL(g.cfg, g.configPath()); err != nil {
		t.Fatal(err)
	}
	if len(env.secureCalls) != 1 || !env.secureCalls[0].created {
		t.Fatalf("a folder install-sql made itself must be reported created=true: %+v", env.secureCalls)
	}
}

// Warnings from the settings proof and from the data folder are both carried,
// and the same warning twice is reported once.
func TestInstallSQLCollectsAndDeduplicatesWarnings(t *testing.T) {
	g, env := newWarnRig(t)
	btl := btlsupportWarnings(t)
	notice := SetupWarning{Code: "permissions-left-as-is", Kind: "notice", Path: SQLDataDir(g.cfg.Folder), Account: nameBtlSupport,
		Text: "Existing permissions for " + nameBtlSupport + " were left as they were. (" + SQLDataDir(g.cfg.Folder) + ")"}
	env.secureWarnings = []SetupWarning{notice, btl[0]}
	if err := os.MkdirAll(SQLDataDir(g.cfg.Folder), 0o750); err != nil {
		t.Fatal(err)
	}

	// The warnings were already gathered by an earlier check; install-sql adds
	// nothing twice, whether the same list is passed once or twice.
	got, err := g.m.CheckSQLSettings(g.configPath())
	if err != nil {
		t.Fatal(err)
	}
	if err := g.m.InstallSQL(g.cfg, g.configPath(), &got, &got); err != nil {
		t.Fatal(err)
	}
	want := []SetupWarning{btl[0], notice}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("warnings = %+v, want %+v", got, want)
	}
	requireWarningsClean(t, got)
}

// A caller that passes no list, or a nil list, still installs.
func TestInstallSQLWarningsAreOptional(t *testing.T) {
	g, _ := newWarnRig(t)
	var none *[]SetupWarning
	if err := g.m.InstallSQL(g.cfg, g.configPath(), none); err != nil {
		t.Fatalf("a nil warnings list must be ignored: %v", err)
	}
}

// CheckSQLSettings is the read-only check: warnings come back, no error, and
// nothing is created.
func TestCheckSQLSettingsReturnsWarningsWithoutError(t *testing.T) {
	g, env := newWarnRig(t)
	warnings, err := g.m.CheckSQLSettings(g.configPath())
	if err != nil {
		t.Fatalf("an extra permission must not be an error: %v", err)
	}
	if !reflect.DeepEqual(warnings, btlsupportWarnings(t)) {
		t.Fatalf("warnings = %+v", warnings)
	}
	requireWarningsClean(t, warnings)
	if len(g.svc.calls) != 0 || len(env.secureCalls) != 0 || len(g.env.sqlLocked) != 0 || len(g.env.sqlGranted) != 0 {
		t.Fatalf("the check changed something: %v %v %v %v", g.svc.calls, env.secureCalls, g.env.sqlLocked, g.env.sqlGranted)
	}
}

// A real problem is still a refusal with its own reason and stage, never a
// warning: here the settings object has no access list at all, and in the
// second case the settings cannot be read.
func TestInstallSQLStillFailsOnARealSettingsError(t *testing.T) {
	for _, tc := range []struct {
		name   string
		verify func(path string) ([]SetupWarning, error)
		want   error
	}{
		{
			name: "no access list (real rule)",
			verify: func(path string) ([]SetupWarning, error) {
				findings, err := settingsPermissionFindings(path, sidAdministratorsSID, false, nil, false)
				return settingsWarnings(findings, func(s string) (string, bool) { return s, false }), err
			},
		},
		{
			name: "unrecognized access entry (real rule)",
			verify: func(path string) ([]SetupWarning, error) {
				findings, err := settingsPermissionFindings(path, sidAdministratorsSID, true,
					[]fileACE{{Type: 0x7F, Mask: 0x1F01FF, Trustee: sidBtlSupport}}, false)
				return settingsWarnings(findings, func(s string) (string, bool) { return s, false }), err
			},
		},
		{
			name:   "settings file unreadable",
			want:   errors.New("access denied"),
			verify: nil, // set below
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g, env := newWarnRig(t)
			env.verify = tc.verify
			if tc.want != nil {
				env.verify = func(string) ([]SetupWarning, error) { return nil, tc.want }
			}
			var got []SetupWarning
			err := g.m.InstallSQL(g.cfg, g.configPath(), &got)
			if err == nil {
				t.Fatal("a real settings error must still refuse install-sql")
			}
			var ie *InstallError
			if !errors.As(err, &ie) {
				t.Fatalf("not an InstallError: %v", err)
			}
			if ie.Reason != ReasonOther || ie.Stage != "config-lock" {
				t.Fatalf("reason/stage = %s/%s, want other/config-lock", ie.Reason, ie.Stage)
			}
			if ie.Cause == nil {
				t.Fatal("the refusal lost its cause")
			}
			if tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatalf("the refusal does not carry the real cause: %v", err)
			}
			if len(got) != 0 {
				t.Fatalf("a refusal must not also report warnings: %+v", got)
			}
			// Nothing was registered, locked or granted.
			if len(g.svc.calls) != 0 || len(env.secureCalls) != 0 || len(g.env.sqlLocked) != 0 || len(g.env.sqlGranted) != 0 || len(g.env.markerLocks) != 0 {
				t.Fatalf("something changed on a refused install: %v %v %v %v %v",
					g.svc.calls, env.secureCalls, g.env.sqlLocked, g.env.sqlGranted, g.env.markerLocks)
			}
		})
	}
}

// A data-folder failure keeps its own stage; a warning from the same call does
// not hide it.
func TestInstallSQLDataFolderErrorKeepsItsOwnStage(t *testing.T) {
	g, env := newWarnRig(t)
	env.secureErr = errors.New("an SQL data entry is a directory or reparse point")
	if err := os.MkdirAll(SQLDataDir(g.cfg.Folder), 0o750); err != nil {
		t.Fatal(err)
	}
	err := g.m.InstallSQL(g.cfg, g.configPath())
	var ie *InstallError
	if !errors.As(err, &ie) || ie.Reason != ReasonFolder || ie.Stage != "data-folder" {
		t.Fatalf("want a data-folder refusal, got %v", err)
	}
	if g.svc.did("create") != 0 {
		t.Fatalf("a service was created after the folder failed: %v", g.svc.calls)
	}
}
