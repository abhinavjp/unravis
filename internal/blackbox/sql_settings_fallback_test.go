package blackbox

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestDoctorSQLReaderShowsSettingsFallback(t *testing.T) {
	now := time.Now()
	run := SQLStatus{Enabled: true, State: "on", LastOK: &now, SettingsFallback: true}
	c := evalSQLReader(nil, false, true, false, "", SvcRunning, nil, SQLStatus{State: "auto-off", SettingsFallback: true}, SQLFacts{}, 0, true, now)
	if c.Reason != DoctorReasonTurnedOff {
		t.Fatalf("a failing reader must keep its own reason, got %+v", c)
	}
	env := &fakeDoctorEnv{}
	c = evalSQLReader(env, false, true, false, "", SvcRunning, nil, run, SQLFacts{}, 0, true, now)
	if c.State != DoctorWarn || c.Reason != DoctorReasonSettingsFallback {
		t.Fatalf("check = %+v, want the settings-fallback warning", c)
	}
}

// With a damaged settings file the marker is found through the install record's folder, and the fix names the SQL service restart.
func TestDoctorFindsTheFallbackMarkerWithADamagedSettingsFile(t *testing.T) {
	now := time.Now()
	env := healthyFakeDoctorEnv(now)
	env.settings = DoctorConfigResult{ConfigPath: env.settings.ConfigPath, Err: ErrInvalidConfig}
	env.sqlStatus.SettingsFallback = true
	c := findCheck(t, RunDoctor(env, now), CheckSQLReader)
	if c.State != DoctorWarn || c.Reason != DoctorReasonSettingsFallback || !strings.Contains(c.Say, "started on the last settings that worked") {
		t.Fatalf("check = %+v, want the settings-fallback warning", c)
	}
	fix := strings.Join(c.Fix, "\n")
	if !strings.Contains(fix, "net stop "+SQLServiceName) || !strings.Contains(fix, "net start "+SQLServiceName) {
		t.Fatalf("fix = %q, want the SQL service restart", fix)
	}
	for name, change := range map[string]func(){
		"no marker": func() { env.sqlStatus.SettingsFallback = false },
		"no record": func() { env.sqlStatus.SettingsFallback = true; env.installRec = DoctorSQLInstallRecord{} },
		"not elevated": func() {
			env = healthyFakeDoctorEnv(now)
			env.admin = false
			env.settings.Err = ErrInvalidConfig
			env.sqlStatus.SettingsFallback = true
		},
	} {
		change()
		if c := findCheck(t, RunDoctor(env, now), CheckSQLReader); c.Reason == DoctorReasonSettingsFallback {
			t.Fatalf("%s: %+v", name, c)
		}
	}
}

// lastGoodRig is an installed host whose settings copy is there and, as a rename leaves it, owned by whoever wrote it.
func lastGoodRig(t *testing.T) (*sqlRig, string, fileACE) {
	t.Helper()
	g := newSQLRig(t)
	if err := WriteLastKnownGood(g.configPath(), g.cfg); err != nil {
		t.Fatal(err)
	}
	sid, err := sqlServiceSID(SQLServiceName)
	if err != nil {
		t.Fatal(err)
	}
	return g, g.configPath() + LastKnownGoodSuffix, sqlAllowACE(maskSQLSettings, sid)
}

// dropGrant is what replacing the file does to it: the owner and every entry of the old file are gone.
func (g *sqlRig) dropGrant(path string) {
	delete(g.env.dacls, path)
	delete(g.env.owners, path)
}

func (g *sqlRig) mustHoldOnlyRead(t *testing.T, step, path string, want fileACE) {
	t.Helper()
	var got []fileACE
	for _, a := range g.env.acl(path) {
		if a.Trustee == want.Trustee {
			got = append(got, a)
		}
	}
	if !slices.Equal(got, []fileACE{want}) || !trustedFileOwner(g.env.ownerOf(path)) {
		t.Fatalf("%s: SQL entries = %+v owner %s, want exactly read on a locked copy", step, got, g.env.ownerOf(path))
	}
}

func TestSQLServiceKeepsReadOnTheLastGoodCopy(t *testing.T) {
	g, lkg, read := lastGoodRig(t)
	if err := g.m.InstallSQL(g.cfg, g.configPath()); err != nil {
		t.Fatal(err)
	}
	g.mustHoldOnlyRead(t, "install", lkg, read)

	g.dropGrant(lkg)
	if err := g.m.ResecureSettings(g.configPath()); err != nil {
		t.Fatal(err)
	}
	g.mustHoldOnlyRead(t, "resecure", lkg, read)

	g.dropGrant(lkg)
	if err := g.m.EnableSQL(g.cfg, g.configPath()); err != nil {
		t.Fatal(err)
	}
	g.mustHoldOnlyRead(t, "enable", lkg, read)

	// The recorder's 90 second promotion replaces the file.
	g.dropGrant(lkg)
	done := make(chan struct{})
	s := StartSettings{Config: g.cfg, SecureCopy: func() error { defer close(done); return g.m.ResecureLastKnownGood(g.configPath(), g.cfg) }}
	defer s.PromoteWhenHealthy(g.configPath(), time.Millisecond, nil, func(m string) { t.Error(m) })()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the promotion did not secure the copy")
	}
	g.mustHoldOnlyRead(t, "promotion", lkg, read)

	if err := g.m.RemoveSQL(g.cfg, g.cfg.Name); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(g.env.acl(lkg), read) {
		t.Fatal("remove-sql left the read entry on the copy")
	}
}

func TestFailedInstallTakesTheLastGoodReadBack(t *testing.T) {
	g, lkg, read := lastGoodRig(t)
	g.m.Svc = &createFailSvc{fakeSvc: g.svc, err: errors.New("no")}
	if err := g.m.InstallSQL(g.cfg, g.configPath()); err == nil {
		t.Fatal("the install did not fail")
	}
	if slices.Contains(g.env.acl(lkg), read) {
		t.Fatal("a failed install left the read entry on the copy")
	}
}

// A copy that cannot be locked is never granted, and does not stop the install.
func TestUnlockableLastGoodCopyIsAWarningAndNeverGranted(t *testing.T) {
	g, lkg, read := lastGoodRig(t)
	g.env.verify = func(path string) error {
		if path == lkg {
			return errors.New("anyone may change it")
		}
		return nil
	}
	var warnings []SetupWarning
	if err := g.m.InstallSQL(g.cfg, g.configPath(), &warnings); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(g.env.acl(lkg), read) {
		t.Fatal("an unproven copy was granted")
	}
	if !slices.ContainsFunc(warnings, func(w SetupWarning) bool { return w.Code == "sql-last-good-unreadable" }) {
		t.Fatalf("warnings = %+v, want the copy named", warnings)
	}
}

// Only the copy of the installed settings file is ever in the plan.
func TestLastGoodGrantIsOnlyForTheInstalledSettings(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, InstalledExeName)
	if got := sqlLastGoodGrants(exe, filepath.Join(dir, "custom.json"), "S-1-5-80-1"); got != nil {
		t.Fatalf("custom settings: %+v", got)
	}
	if got := sqlLastGoodGrants(exe, filepath.Join(dir, "sub", ConfigFileName), "S-1-5-80-1"); got != nil {
		t.Fatalf("another folder: %+v", got)
	}
	got := sqlLastGoodGrants(exe, filepath.Join(dir, ConfigFileName), "S-1-5-80-1")
	if len(got) != 1 || got[0].ACE != sqlAllowACE(maskSQLSettings, "S-1-5-80-1") {
		t.Fatalf("installed settings: %+v", got)
	}
}

func TestReplaceLastKnownGoodDeletesAStaleCopyWhenTheWriteFails(t *testing.T) {
	path := filepath.Join(t.TempDir(), ConfigFileName)
	lkg := path + LastKnownGoodSuffix
	if err := os.WriteFile(lkg, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeLastKnownGood = func(string, Config) error { return errors.New("disk full") }
	defer func() { writeLastKnownGood = WriteLastKnownGood }()
	replaceLastKnownGood(path, Default())
	if _, err := os.Stat(lkg); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the stale copy stayed: %v", err)
	}
}

func TestSettingsFallbackFolderNeedsTheMarkerAndTheProvenRecord(t *testing.T) {
	g, _, _ := lastGoodRig(t)
	if err := g.m.InstallSQL(g.cfg, g.configPath()); err != nil {
		t.Fatal(err)
	}
	g.svc.state = SvcRunning
	if _, ok := g.m.SettingsFallbackFolder(g.configPath()); ok {
		t.Fatal("found a fallback with no marker")
	}
	if err := PublishSQLSettingsFallback(g.cfg.Folder, true); err != nil {
		t.Fatal(err)
	}
	if folder, ok := g.m.SettingsFallbackFolder(g.configPath()); !ok || folder != g.cfg.Folder {
		t.Fatalf("folder = %q %v", folder, ok)
	}
	if _, ok := g.m.SettingsFallbackFolder(filepath.Join(t.TempDir(), "other.json")); ok {
		t.Fatal("answered for settings the service is not bound to")
	}
	g.env.verify = func(string) error { return errors.New("not locked") }
	if _, ok := g.m.SettingsFallbackFolder(g.configPath()); ok {
		t.Fatal("trusted an unproven record")
	}
}

// Nothing vouches for the content of an unproven copy, so it is replaced, never locked as it stands, even when the owner is all that is wrong.
func TestUnprovenLastGoodCopyIsRewrittenNotLocked(t *testing.T) {
	g, lkg, read := lastGoodRig(t)
	if err := g.m.InstallSQL(g.cfg, g.configPath()); err != nil {
		t.Fatal(err)
	}
	want, err := g.cfg.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lkg, []byte("planted"), 0o600); err != nil {
		t.Fatal(err)
	}
	g.dropGrant(lkg)
	g.env.verify = func(path string) error {
		if data, err := os.ReadFile(path); path == lkg && (err != nil || (string(data) == "planted" && g.env.ownerOf(path) == sidInstallingUser)) { //nolint:gosec // a test reading its own temp file
			return errors.New("not locked")
		}
		if !trustedFileOwner(g.env.ownerOf(path)) && path == lkg {
			g.env.verify = nil // the rewritten copy is proven from here on, by the owner model
		}
		return nil
	}
	if err := g.m.ResecureLastKnownGood(g.configPath(), g.cfg); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(lkg); err != nil || !bytes.Equal(got, want) { //nolint:gosec // a test reading its own temp file
		t.Fatalf("copy = %q %v, want the settings held in memory", got, err)
	}
	g.mustHoldOnlyRead(t, "rewrite", lkg, read)

	// Settings that are not valid leave no copy at all.
	g.dropGrant(lkg)
	g.env.verify = nil
	if err := g.m.ResecureLastKnownGood(g.configPath(), Config{}); err == nil {
		t.Fatal("an invalid config was accepted")
	}
	if _, err := os.Lstat(lkg); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the unproven copy stayed: %v", err)
	}
}

func TestRevokeCopySeparatelyRunsBothSidesAndJoinsErrors(t *testing.T) {
	copyErr, restErr := errors.New("copy"), errors.New("rest")
	grants := []sqlLaunchGrant{{Path: "program.exe"}, {Path: ConfigFileName + LastKnownGoodSuffix}, {Path: ConfigFileName}}
	var seen []int
	err := revokeCopySeparately(grants, func(g []sqlLaunchGrant) error {
		seen = append(seen, len(g))
		if len(g) == 1 {
			return copyErr
		}
		return restErr
	})
	if !slices.Equal(seen, []int{2, 1}) || !errors.Is(err, copyErr) || !errors.Is(err, restErr) {
		t.Fatalf("seen=%v err=%v", seen, err)
	}
}
