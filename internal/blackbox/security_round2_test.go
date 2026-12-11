package blackbox

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-audit-explorer/internal/bbsql"
)

// Round 2 of the rc.90 "warn, never block" review. The owner's rule is about the
// folders the USER owns; the folders the PRODUCT creates keep their original lock.
// These tests pin both halves.

const (
	sidSomeUser     = "S-1-5-21-1004-1005-1006-1001"
	sidOtherAccount = "S-1-5-21-1004-1005-1006-1002"
)

func mustSQLSID(t *testing.T) string {
	t.Helper()
	sid, err := sqlServiceSID(SQLServiceName)
	if err != nil {
		t.Fatal(err)
	}
	return sid
}

// B1b: the additive path refuses, before writing, an object an ordinary account owns.
func TestAdditivePathRefusesAnObjectOwnedByAnotherAccount(t *testing.T) {
	name := func(sid string) (string, bool) { return `PC\mallory`, false }
	for _, owner := range []string{sidSystemSID, sidAdministratorsSID, sidTrustedInstallerSID, strings.ToLower(sidTrustedInstallerSID)} {
		if err := additiveOwnerProblem(`C:\Program Files\Unravis Blackbox`, owner, name); err != nil {
			t.Errorf("owner %s was refused: %v", owner, err)
		}
	}
	for _, owner := range []string{sidSomeUser, "S-1-1-0", "S-1-5-32-545", ""} {
		err := additiveOwnerProblem(`C:\Program Files\Unravis Blackbox`, owner, name)
		if err == nil {
			t.Fatalf("owner %q was accepted by the additive path", owner)
		}
		if owner != "" && (!strings.Contains(err.Error(), `C:\Program Files\Unravis Blackbox`) || !strings.Contains(err.Error(), `PC\mallory`)) {
			t.Errorf("the refusal does not name the folder and who owns it: %v", err)
		}
	}
	// With no account lookup the SID itself is named.
	if err := additiveOwnerProblem(`C:\x`, sidSomeUser, nil); err == nil || !strings.Contains(err.Error(), sidSomeUser) {
		t.Errorf("no lookup: %v", err)
	}
}

// B1b / S4: a hard-linked file is refused.
func TestAdditivePathRefusesAHardLinkedFile(t *testing.T) {
	if err := additiveLinkProblem(`C:\x\a.bin`, 1); err != nil {
		t.Fatalf("a file with one name was refused: %v", err)
	}
	for _, links := range []uint32{0, 2, 7} {
		err := additiveLinkProblem(`C:\x\a.bin`, links)
		if !errors.Is(err, ErrFolderChanged) {
			t.Errorf("links=%d: err = %v, want a refusal", links, err)
		}
	}
}

// B4: the rule that decides whether an existing SQL data folder may be adopted
// (and so locked) looks at the chain, the folder and what is inside, and refuses
// on any account that is not trusted.
func TestSQLDataFolderAdoptionRefusesAnUntrustedOwner(t *testing.T) {
	sid := mustSQLSID(t)
	self := sidSomeUser
	good := func() sqlOwnership {
		return sqlOwnership{
			Dir: `D:\Rec\sql`, DirOwner: bbsql.FolderOwnerSID(),
			Chain: []sqlOwnedPath{
				{`D:\Rec`, self},
				{`D:\`, sidTrustedInstallerSID},
			},
			Children: []sqlOwnedPath{{`D:\Rec\sql\samples.db`, sid}, {`D:\Rec\sql\state.json`, sidSystemSID}},
		}
	}
	if err := sqlAdoptionProblem(good(), self, sid); err != nil {
		t.Fatalf("a healthy folder was refused: %v", err)
	}
	cases := map[string]func(o *sqlOwnership){
		"a folder above owned by another account": func(o *sqlOwnership) { o.Chain[0].Owner = sidOtherAccount },
		"the folder owned by another account":     func(o *sqlOwnership) { o.DirOwner = sidOtherAccount },
		"a child owned by another account":        func(o *sqlOwnership) { o.Children[1].Owner = sidOtherAccount },
		"a child with no owner":                   func(o *sqlOwnership) { o.Children[0].Owner = "" },
	}
	for name, mutate := range cases {
		o := good()
		mutate(&o)
		if err := sqlAdoptionProblem(o, self, sid); err == nil {
			t.Errorf("%s was adopted", name)
		}
	}
	// An empty installer SID never matches an empty owner.
	o := good()
	o.Chain[0].Owner = ""
	if err := sqlAdoptionProblem(o, "", sid); err == nil {
		t.Error("an empty owner matched an empty installer SID")
	}
}

// B4: both a brand-new and a pre-existing SQL data folder reach the full lock
// (SQL service SID, SYSTEM, Administrators; protected; Administrators owner) with the
// SQL service SID; nothing additive is used and no warnings come from it.
func TestSQLDataFolderIsCreatedLocked(t *testing.T) {
	for _, existing := range []bool{false, true} {
		g, env := newWarnRig(t)
		dir := SQLDataDir(g.cfg.Folder)
		if existing {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		var got []SetupWarning
		if err := g.m.InstallSQL(g.cfg, g.configPath(), &got); err != nil {
			t.Fatal(err)
		}
		if len(env.secureCalls) != 1 || env.secureCalls[0].created == existing {
			t.Fatalf("existing=%v: created flag = %+v", existing, env.secureCalls)
		}
		if len(env.sqlLocked) != 1 || env.sqlLocked[0] != dir+" "+mustSQLSID(t) {
			t.Fatalf("existing=%v: the data folder was not locked: %v", existing, env.sqlLocked)
		}
		if len(got) != 0 && !strings.HasPrefix(got[0].Code, "sql-settings-access") {
			t.Errorf("existing=%v: unexpected warnings %+v", existing, got)
		}
	}
}

// recordWarnEnv answers the record proof the way the real Windows Env does: the
// FILE is judged (err), the folders above it only warn.
type recordWarnEnv struct {
	*fakeSQLEnv
	recordWarnings []SetupWarning
	recordErr      error
	recordCalls    []string
}

func (e *recordWarnEnv) VerifyAdminOnlyFileWithWarnings(path string) ([]SetupWarning, error) {
	e.recordCalls = append(e.recordCalls, path)
	if e.recordErr != nil {
		return nil, e.recordErr
	}
	if err := e.fakeSQLEnv.VerifyAdminOnlyFile(path); err != nil {
		return nil, err
	}
	return e.recordWarnings, nil
}

func ancestorOwnerWarning(path string) SetupWarning {
	return SetupWarning{Code: "sql-settings-access", Path: path, Account: `PC\other-admin`, Kind: "administrator",
		Text: `PC\other-admin can change the program the SQL service runs; only administrators should be able to. (` + path + `)`}
}

// S3: an extra owner or change entry on a folder above the install record is a
// warning returned to the caller; the record FILE keeps the original refusal.
func TestSQLInstallRecordFoldersWarnButTheRecordFileStillRefuses(t *testing.T) {
	g := newSQLRig(t)
	env := &recordWarnEnv{fakeSQLEnv: g.env, recordWarnings: []SetupWarning{ancestorOwnerWarning(g.env.prog)}}
	g.m.Env = env

	var got []SetupWarning
	if err := g.m.InstallSQL(g.cfg, g.configPath(), &got); err != nil {
		t.Fatalf("a warning about a folder above the record refused install-sql: %v", err)
	}
	if len(got) != 1 || got[0].Path != g.env.prog || got[0].Kind != "administrator" {
		t.Fatalf("install-sql warnings = %+v, want the ancestor warning", got)
	}
	if len(env.recordCalls) != 1 || env.recordCalls[0] != sqlInstallMarkerPath(g.env.prog) {
		t.Fatalf("record proofs = %v", env.recordCalls)
	}
	var enabled []SetupWarning
	if err := g.m.EnableSQL(g.cfg, g.configPath(), &enabled); err != nil {
		t.Fatalf("enable-sql: %v", err)
	}
	if len(enabled) != 1 || enabled[0].Path != g.env.prog {
		t.Fatalf("enable-sql warnings = %+v", enabled)
	}

	// The record FILE itself: a refusal stays a refusal, with its own stage.
	g2 := newSQLRig(t)
	env2 := &recordWarnEnv{fakeSQLEnv: g2.env, recordErr: errors.New("the settings file allows a non-administrator to change it")}
	g2.m.Env = env2
	err := g2.m.InstallSQL(g2.cfg, g2.configPath())
	var ie *InstallError
	if !errors.As(err, &ie) || ie.Stage != "record-lock" {
		t.Fatalf("a record anybody could change was not refused at record-lock: %v", err)
	}
	if g2.svc.state != SvcNotInstalled {
		t.Fatalf("the service was registered on a refused record: %s", g2.svc.state)
	}
}

// B5a: the SQL service refuses to start for a folder the install did not record.
func TestSQLServiceRefusesAFolderTheInstallDidNotRecord(t *testing.T) {
	g := newSQLRig(t)
	if err := g.m.InstallSQL(g.cfg, g.configPath()); err != nil {
		t.Fatal(err)
	}
	if err := CheckSQLFolderBound(g.m.Env, g.cfg); err != nil {
		t.Fatalf("the folder the install recorded was refused: %v", err)
	}

	redirected := g.cfg
	redirected.Folder = filepath.Join(filepath.Dir(g.cfg.Folder), "elsewhere")
	err := CheckSQLFolderBound(g.m.Env, redirected)
	var ie *InstallError
	if !errors.As(err, &ie) || ie.Stage != "folder-mismatch" || ie.Message != "The SQL service was installed for a different recordings folder than the settings now name. Run install-sql again." {
		t.Fatalf("a redirected folder: err = %v", err)
	}
	if strings.Contains(ie.Message, redirected.Folder) {
		t.Error("the sentence carries a path")
	}

	// No record, or a record that is not locked, is a refusal too.
	if err := os.Remove(sqlInstallMarkerPath(g.env.prog)); err != nil {
		t.Fatal(err)
	}
	if err := CheckSQLFolderBound(g.m.Env, g.cfg); !errors.As(err, &ie) || ie.Stage != "record-read" {
		t.Fatalf("a missing record: err = %v", err)
	}
	g.env.verify = func(string) error { return errors.New("the settings file allows a non-administrator to change it") }
	if err := CheckSQLFolderBound(g.m.Env, g.cfg); !errors.As(err, &ie) || ie.Stage != "record-lock" {
		t.Fatalf("an unlocked record: err = %v", err)
	}
}
