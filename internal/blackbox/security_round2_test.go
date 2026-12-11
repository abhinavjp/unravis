package blackbox

import (
	"errors"
	"os"
	"strings"
	"testing"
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

// B4: both a brand-new and a pre-existing SQL data folder reach the ORIGINAL full
// lock (SQL service SID, SYSTEM, Administrators; protected; Administrators owner)
// exactly once, with the SQL service SID; nothing additive is used, the folder-lock
// call itself produces no warnings, and created is true only for a folder the
// install made. (The real descriptor is proved by the windows tests.)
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
		if len(env.secureCalls) != 1 {
			t.Fatalf("existing=%v: the data folder lock was called %d times, want exactly once: %+v", existing, len(env.secureCalls), env.secureCalls)
		}
		call := env.secureCalls[0]
		if call.dir != dir || call.sid != mustSQLSID(t) || call.created == existing {
			t.Fatalf("existing=%v: lock call = %+v, want dir %s, the SQL service SID and created=%v", existing, call, dir, !existing)
		}
		if len(env.sqlLocked) != 1 || env.sqlLocked[0] != dir+" "+mustSQLSID(t) {
			t.Fatalf("existing=%v: the data folder was not locked exactly once: %v", existing, env.sqlLocked)
		}
		if len(env.secureWarnings) != 0 || env.secureErr != nil {
			t.Fatalf("existing=%v: the folder lock reported warnings %+v / error %v", existing, env.secureWarnings, env.secureErr)
		}
		for _, w := range got {
			if w.Path == dir {
				t.Errorf("existing=%v: a warning about the SQL data folder itself: %+v", existing, w)
			}
			if !strings.HasPrefix(w.Code, "sql-settings-access") {
				t.Errorf("existing=%v: unexpected warning %+v", existing, w)
			}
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

// ancestorOwnerWarning is built the way production builds it, through settingsWarnings, so the wording cannot go stale.
func ancestorOwnerWarning(path string) SetupWarning {
	return settingsWarnings([]permissionFinding{{Path: path, Trustee: "S-1-5-21-1-2-3-500", Kind: "change", Folder: true}},
		func(string) (string, bool) { return `PC\other-admin`, true })[0]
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
