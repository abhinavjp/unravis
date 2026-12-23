//go:build windows

package blackbox

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// Real ACLs: the SQL service gets exactly read on the last-known-good copy, a rewrite of the copy drops it, securing it again puts it back
// without a second entry, the verified reader accepts the file, and the uninstall takes only that entry away (BL-1104).
func TestLastGoodCopyReadGrantOnRealACLs(t *testing.T) {
	cfg := Default()
	cfg.Name = "acl"
	data, err := cfg.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	config := lockedSettings(t, data)
	dir := filepath.Dir(config)
	lkg := config + LastKnownGoodSuffix
	exe := filepath.Join(dir, InstalledExeName)
	if err := os.WriteFile(exe, []byte("MZ"), 0o600); err != nil {
		t.Fatal(err)
	}
	sid, err := sqlServiceSID(SQLServiceName)
	if err != nil {
		t.Fatal(err)
	}
	want := sqlAllowACE(maskSQLSettings, sid)
	sqlEntries := func() (got []fileACE) {
		aces, err := describeGrantDACL(lkg)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range aces {
			if a.Trustee == sid {
				got = append(got, a)
			}
		}
		return got
	}
	secure := func(step string) {
		t.Helper()
		if err := secureSQLLastGood(OSEnv{}, dir, config, sid, cfg); err != nil {
			t.Fatalf("%s: %v", step, err)
		}
		if got := sqlEntries(); !slices.Equal(got, []fileACE{want}) {
			t.Fatalf("%s: SQL entries = %+v, want exactly %+v", step, got, want)
		}
		if _, err := ParseVerifiedSettings(OSEnv{}.ReadVerifiedSettings, lkg, nil); err != nil {
			t.Fatalf("%s: the verified reader refused the copy: %v", step, err)
		}
	}

	if err := secureSQLLastGood(OSEnv{}, dir, config, sid, cfg); err != nil {
		t.Fatalf("no copy must be nothing to do: %v", err)
	}
	if err := WriteLastKnownGood(config, cfg); err != nil {
		t.Fatal(err)
	}
	secure("first")
	secure("again")

	cfg.Name = "acl2"
	if err := WriteLastKnownGood(config, cfg); err != nil {
		t.Fatal(err)
	}
	if got := sqlEntries(); len(got) != 0 {
		t.Fatalf("the rewrite kept %+v; this test expects a rename to drop the entry", got)
	}
	secure("after a rewrite")

	if err := (OSEnv{}).RevokeSQLLaunchAccess(exe, config, sid); err != nil {
		t.Fatal(err)
	}
	if got := sqlEntries(); len(got) != 0 {
		t.Fatalf("the uninstall left %+v", got)
	}
	if err := verifyAdminOnlyFile(lkg); err != nil {
		t.Fatalf("the copy is no longer administrator-locked: %v", err)
	}
}

func TestLockSettingsFileRefusesASecondName(t *testing.T) {
	config := lockedSettings(t, []byte("{}"))
	if err := os.Link(config, config+".other"); err != nil {
		t.Fatal(err)
	}
	if err := lockSQLSettingsFile(config); err == nil {
		t.Fatal("a hard-linked file was locked")
	}
}
