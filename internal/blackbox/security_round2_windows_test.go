//go:build windows

package blackbox

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unsafe"

	"api-audit-explorer/internal/bbsql"

	"golang.org/x/sys/windows"
)

// Real-descriptor tests for round 2. They never skip: where the answer depends on
// whether the test account is an elevated administrator, the test reads which it is
// and asserts the matching outcome.

func ownerText(t *testing.T, path string) string {
	t.Helper()
	o, err := ownerSIDFromWindows(path)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func userSID(t *testing.T) string {
	t.Helper()
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	return u.User.Sid.String()
}

func setProtectedDACL(t *testing.T, path, sddl string) {
	t.Helper()
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		t.Fatal(err)
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil); err != nil {
		t.Fatal(err)
	}
}

// B1: SecureDir is the product's lock again, not the additive path. A folder somebody
// loosened is re-locked (protected list, nothing extra, Administrators as owner);
// when this account cannot hand the folder to Administrators it is refused and
// left exactly as it was.
func TestSecureDirRelocksALoosenedFolderOrRefusesItUnchanged(t *testing.T) {
	dir := filepath.Join(longTempDir(t), "bb")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	giveBack(t, dir)
	setProtectedDACL(t, dir, "D:PAI(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA;;;WD)(A;OICI;FA;;;AU)(A;OICI;FA;;;"+userSID(t)+")")
	before := daclText(t, dir)

	err := OSEnv{}.SecureDir(dir, true)
	after := daclText(t, dir)
	if err != nil {
		if !errors.Is(err, ErrFolderChanged) {
			t.Fatalf("SecureDir failed for a reason that is not the folder's owner: %v", err)
		}
		if after != before {
			t.Fatalf("a refused folder was changed:\n%s\n%s", before, after)
		}
		return
	}
	if strings.Contains(after, ";;;WD)") || strings.Contains(after, ";;;AU)") {
		t.Fatalf("SecureDir left a loosened folder open (it was additive): %s", after)
	}
	if !strings.Contains(after, "D:P") || !strings.Contains(after, ";;;BU)") {
		t.Fatalf("not the protected list with users read: %s", after)
	}
	if o := ownerText(t, dir); o != bbsql.FolderOwnerSID() {
		t.Fatalf("the folder's owner is %s, want Administrators", o)
	}
}

// B1b: the additive path (program folder only) refuses an object owned by an account
// that is not SYSTEM, Administrators or TrustedInstaller and changes nothing.
func TestSecureExistingDirRefusesAFolderOwnedByAnotherAccount(t *testing.T) {
	dir := filepath.Join(longTempDir(t), "prog")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	giveBack(t, dir)
	// Missing the recorder entries on purpose, so success WOULD write.
	setProtectedDACL(t, dir, "D:PAI(A;OICI;FA;;;SY)(A;OICI;FA;;;"+userSID(t)+")")
	before := daclText(t, dir)
	trusted := trustedChainOwner(ownerText(t, dir))

	warnings, err := OSEnv{}.SecureExistingDir(dir, false)
	after := daclText(t, dir)
	if trusted {
		if err != nil {
			t.Fatalf("an Administrators-owned folder was refused: %v", err)
		}
		_ = warnings
		return
	}
	if err == nil {
		t.Fatalf("the additive path accepted a folder owned by %s and wrote to it: %s", ownerText(t, dir), after)
	}
	if !strings.Contains(err.Error(), dir) {
		t.Errorf("the refusal does not name the folder: %v", err)
	}
	if after != before {
		t.Fatalf("a refused folder was changed:\n%s\n%s", before, after)
	}
}

// The owner's uk-01 case, on a real descriptor: an extra full-control entry for another
// account on the program folder is a warning, the call succeeds and the descriptor is
// identical afterwards.
func TestSecureExistingDirKeepsAnExtraAdministratorEntryAndWarns(t *testing.T) {
	old := additiveOwnerCheck
	t.Cleanup(func() { additiveOwnerCheck = old })
	// This test is about the permission list, not the owner: the owner rule has its own tests above.
	additiveOwnerCheck = func(string, string, func(string) (string, bool)) error { return nil }

	dir := filepath.Join(longTempDir(t), "prog")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	giveBack(t, dir)
	setProtectedDACL(t, dir, "D:PAI(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA;;;PU)(A;OICI;FA;;;"+userSID(t)+")")
	before := daclText(t, dir)

	warnings, err := OSEnv{}.SecureExistingDir(dir, false)
	if err != nil {
		t.Fatalf("an extra entry refused the install: %v", err)
	}
	if len(warnings) == 0 {
		t.Fatal("an extra entry was not reported")
	}
	if after := daclText(t, dir); after != before {
		t.Fatalf("the descriptor changed:\n%s\n%s", before, after)
	}
}

// B1b / S4: a file with a second name is refused before anything is read or written.
func TestOpenACLFileRefusesAHardLinkedFile(t *testing.T) {
	base := longTempDir(t)
	file := filepath.Join(base, "a.bin")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	h, err := openACLFile(file, windows.READ_CONTROL)
	if err != nil {
		t.Fatalf("a file with one name was refused: %v", err)
	}
	windows.CloseHandle(h)
	if err := os.Link(file, filepath.Join(base, "b.bin")); err != nil {
		t.Fatalf("this volume cannot make a hard link: %v", err)
	}
	if h, err := openACLFile(file, windows.READ_CONTROL); err == nil {
		windows.CloseHandle(h)
		t.Fatal("a hard-linked file was accepted")
	} else if !errors.Is(err, ErrFolderChanged) {
		t.Fatalf("err = %v", err)
	}
}

type writeRecord struct {
	path   string
	info   windows.SECURITY_INFORMATION
	owner  string
	trusts []string
}

// watchWrites stubs the three seams of the descriptor write, so the exact request can
// be read without elevation. owners answers ownerSID; paths not in it answer with
// the Administrators owner.
func watchWrites(t *testing.T, owners map[string]string) *[]writeRecord {
	t.Helper()
	oldPriv, oldSet, oldOwner := enablePrivilege, setNamedSecurityInfo, ownerSID
	t.Cleanup(func() { enablePrivilege, setNamedSecurityInfo, ownerSID = oldPriv, oldSet, oldOwner })
	var writes []writeRecord
	enablePrivilege = func(string) (func(), error) { return func() {}, nil }
	ownerSID = func(p string) (string, error) {
		if o, ok := owners[p]; ok {
			return o, nil
		}
		return bbsql.FolderOwnerSID(), nil
	}
	setNamedSecurityInfo = func(name string, _ windows.SE_OBJECT_TYPE, info windows.SECURITY_INFORMATION, owner, _ *windows.SID, dacl, _ *windows.ACL) error {
		w := writeRecord{path: name, info: info}
		if owner != nil {
			w.owner = owner.String()
		}
		if dacl != nil {
			for i := uint32(0); i < uint32(dacl.AceCount); i++ {
				var ace *windows.ACCESS_ALLOWED_ACE
				if err := windows.GetAce(dacl, i, &ace); err != nil {
					return err
				}
				w.trusts = append(w.trusts, (*windows.SID)(unsafe.Pointer(&ace.SidStart)).String())
			}
		}
		writes = append(writes, w)
		return nil
	}
	return &writes
}

const sqlTestSID = "S-1-5-80-0000000000-0000000000-0000000000-0000000010"

// B4: the SQL data folder, a new one and an adopted one alike, gets ONE write of the
// Administrators owner and the protected list for the SQL SID, SYSTEM and
// Administrators, and nothing is written when what is inside belongs to someone else.
func TestSQLDataFolderIsCreatedLockedAndOwned(t *testing.T) {
	base := longTempDir(t)
	for _, withChild := range []bool{false, true} {
		dir := filepath.Join(base, map[bool]string{false: "new", true: "adopted"}[withChild], "sql")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if withChild {
			if err := os.WriteFile(filepath.Join(dir, "state.json"), []byte("{}"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		writes := watchWrites(t, nil)
		if err := secureSQLDir(dir, sqlTestSID); err != nil {
			t.Fatalf("withChild=%v: %v", withChild, err)
		}
		if len(*writes) != 1 {
			t.Fatalf("withChild=%v: %d descriptor writes, want exactly one", withChild, len(*writes))
		}
		w := (*writes)[0]
		wantInfo := windows.SECURITY_INFORMATION(windows.OWNER_SECURITY_INFORMATION | windows.DACL_SECURITY_INFORMATION | windows.PROTECTED_DACL_SECURITY_INFORMATION)
		if w.path != dir || w.info != wantInfo || w.owner != bbsql.FolderOwnerSID() {
			t.Fatalf("withChild=%v: write = %+v, want owner Administrators and a protected list on %s", withChild, w, dir)
		}
		if strings.Join(w.trusts, " ") != "S-1-5-18 S-1-5-32-544 "+sqlTestSID {
			t.Fatalf("withChild=%v: list trustees = %v, want SYSTEM, Administrators and the SQL SID only", withChild, w.trusts)
		}
	}

	// What is inside belongs to someone else: refused, nothing written.
	dir := filepath.Join(base, "foreign", "sql")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	child := filepath.Join(dir, "state.json")
	if err := os.WriteFile(child, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	writes := watchWrites(t, map[string]string{child: sidOtherAccount})
	if err := secureSQLDir(dir, sqlTestSID); err == nil {
		t.Fatal("a folder with a file owned by another account was adopted")
	}
	// ... and so does a folder above it.
	writes = watchWrites(t, map[string]string{filepath.Dir(dir): sidOtherAccount})
	if err := secureSQLDir(dir, sqlTestSID); err == nil {
		t.Fatal("a folder under another account's folder was adopted")
	}
	if len(*writes) != 0 {
		t.Fatalf("a refused folder was written to: %+v", *writes)
	}
}

// S3 (settings file): the lock writes the product's own settings FILE (owner
// Administrators, protected list for SYSTEM and Administrators) and never its folder.
func TestLockSQLSettingsFileLocksTheFileAndNotItsFolders(t *testing.T) {
	dir := longTempDir(t)
	file := filepath.Join(dir, "unravis-blackbox.json")
	if err := os.WriteFile(file, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	folderBefore := daclText(t, dir)
	writes := watchWrites(t, nil)
	if err := (OSEnv{}).LockSQLSettingsFile(file); err != nil {
		t.Fatal(err)
	}
	if len(*writes) != 1 || (*writes)[0].path != file {
		t.Fatalf("writes = %+v, want exactly one, on the file", *writes)
	}
	w := (*writes)[0]
	if w.owner != bbsql.FolderOwnerSID() || strings.Join(w.trusts, " ") != "S-1-5-18 S-1-5-32-544" ||
		w.info&windows.PROTECTED_DACL_SECURITY_INFORMATION == 0 || w.info&windows.OWNER_SECURITY_INFORMATION == 0 {
		t.Fatalf("the file was not locked to administrators: %+v", w)
	}
	if daclText(t, dir) != folderBefore {
		t.Fatal("the folder above the settings file was changed")
	}
	// A path that is not a plain local drive path is refused with nothing written.
	*writes = nil
	if err := (OSEnv{}).LockSQLSettingsFile(`\\server\share\unravis-blackbox.json`); err == nil || len(*writes) != 0 {
		t.Fatalf("a network path: err=%v writes=%v", err, *writes)
	}
}

// S3 (install record): the FILE keeps the original refusal; the folders above it
// only warn.
func TestSQLInstallRecordFoldersWarnButTheRecordFileIsStillRefused(t *testing.T) {
	dir := longTempDir(t)
	record := filepath.Join(dir, "sql-install.json")
	if err := os.WriteFile(record, []byte(`{"folder":"C:\\r"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	giveBack(t, dir)
	me := userSID(t)
	// This account keeps read on the record, which is allowed (read only), so the test can open it.
	lockedRecord := "D:PAI(A;;FA;;;SY)(A;;FA;;;BA)(A;;GR;;;" + me + ")"
	setProtectedDACL(t, record, lockedRecord)
	// The folder above the record keeps entries of accounts that can change it: warnings, never a refusal.
	setProtectedDACL(t, dir, "D:PAI(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA;;;PU)(A;OICI;FA;;;"+me+")")
	// The record is owned as the installer would own it.
	watchWrites(t, nil)
	warnings, err := verifyAdminOnlyFileWarnings(record)
	if err != nil {
		t.Fatalf("the record is locked to administrators but was refused: %v", err)
	}
	found := false
	for _, w := range warnings {
		if w.Path == dir {
			found = true
		}
	}
	if !found {
		t.Fatalf("no warning about the record's folder %s: %+v", dir, warnings)
	}

	// Anyone else able to change the record FILE: refused, as before.
	setProtectedDACL(t, record, lockedRecord+"(A;;FA;;;PU)")
	if _, err := verifyAdminOnlyFileWarnings(record); err == nil {
		t.Fatal("a record another account can change was accepted")
	}
	// An owner that is not trusted: refused, as before.
	setProtectedDACL(t, record, lockedRecord)
	watchWrites(t, map[string]string{record: sidOtherAccount})
	if _, err := verifyAdminOnlyFileWarnings(record); err == nil {
		t.Fatal("a record owned by another account was accepted")
	}
}
