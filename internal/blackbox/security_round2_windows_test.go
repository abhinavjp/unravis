//go:build windows

package blackbox

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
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

func setProtectedDACLForTest(t *testing.T, path, sddl string) {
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

// isInvalidOwnerRefusal reports whether err is Windows' ERROR_INVALID_OWNER (1307),
// the way a non-elevated account is refused when it tries to make Administrators the
// owner. It looks through wrapping, and falls back to the system message text.
func isInvalidOwnerRefusal(err error) bool {
	if errors.Is(err, windows.ERROR_INVALID_OWNER) {
		return true
	}
	var en syscall.Errno
	if errors.As(err, &en) && en == syscall.Errno(1307) {
		return true
	}
	return strings.Contains(err.Error(), "may not be assigned as the owner")
}

// sortedSIDSet joins SID strings in a fixed order, so lists compare as unordered sets.
func sortedSIDSet(sids []string) string {
	c := append([]string(nil), sids...)
	sort.Strings(c)
	return strings.Join(c, " ")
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
	setProtectedDACLForTest(t, dir, "D:PAI(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA;;;WD)(A;OICI;FA;;;AU)(A;OICI;FA;;;"+userSID(t)+")")
	before, beforeOwner := daclText(t, dir), ownerText(t, dir)

	err := OSEnv{}.SecureDir(dir, true)
	after, afterOwner := daclText(t, dir), ownerText(t, dir)
	if err != nil {
		if !errors.Is(err, ErrFolderChanged) && !isInvalidOwnerRefusal(err) {
			t.Fatalf("SecureDir failed for a reason that is not the folder's owner: %v", err)
		}
		if after != before || afterOwner != beforeOwner {
			t.Fatalf("a refused folder was changed:\n%s %s\n%s %s", beforeOwner, before, afterOwner, after)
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
	setProtectedDACLForTest(t, dir, "D:PAI(A;OICI;FA;;;SY)(A;OICI;FA;;;"+userSID(t)+")")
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
	setProtectedDACLForTest(t, dir, "D:PAI(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA;;;PU)(A;OICI;FA;;;"+userSID(t)+")")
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

// B4 (seams): the ORIGINAL lock. The folder gets ONE write of the Administrators
// owner and the protected list for the SQL SID, SYSTEM and Administrators; each file
// already inside is then re-locked with the same protected list (a DACL-only write,
// its owner untouched). Nothing is written when the folder, a folder above it or
// anything inside it belongs to an account that is not trusted.
func TestSQLDataFolderIsCreatedLockedAndOwned(t *testing.T) {
	base := longTempDir(t)
	wantInfo := windows.SECURITY_INFORMATION(windows.OWNER_SECURITY_INFORMATION | windows.DACL_SECURITY_INFORMATION | windows.PROTECTED_DACL_SECURITY_INFORMATION)
	wantChildInfo := windows.SECURITY_INFORMATION(windows.DACL_SECURITY_INFORMATION | windows.PROTECTED_DACL_SECURITY_INFORMATION)
	// Windows prints the SQL SID canonically (S-1-5-80-0-0-0-10), not with the
	// zero-padded sub-authorities sqlTestSID is written with, so normalise it first.
	sqlSID, err := windows.StringToSid(sqlTestSID)
	if err != nil {
		t.Fatal(err)
	}
	wantTrusts := sortedSIDSet([]string{"S-1-5-18", "S-1-5-32-544", sqlSID.String()})
	for _, withChild := range []bool{false, true} {
		dir := filepath.Join(base, map[bool]string{false: "new", true: "adopted"}[withChild], "sql")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		child := filepath.Join(dir, "state.json")
		if withChild {
			if err := os.WriteFile(child, []byte("{}"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		writes := watchWrites(t, nil)
		if err := secureSQLDir(dir, sqlTestSID); err != nil {
			t.Fatalf("withChild=%v: %v", withChild, err)
		}
		wantWrites := 1
		if withChild {
			wantWrites = 2
		}
		if len(*writes) != wantWrites {
			t.Fatalf("withChild=%v: %d descriptor writes, want %d: %+v", withChild, len(*writes), wantWrites, *writes)
		}
		w := (*writes)[0]
		if w.path != dir || w.info != wantInfo || w.owner != bbsql.FolderOwnerSID() {
			t.Fatalf("withChild=%v: write = %+v, want owner Administrators and a protected list on %s", withChild, w, dir)
		}
		if sortedSIDSet(w.trusts) != wantTrusts {
			t.Fatalf("withChild=%v: list trustees = %v, want SYSTEM, Administrators and the SQL SID only", withChild, w.trusts)
		}
		if withChild {
			c := (*writes)[1]
			if c.path != child || c.info != wantChildInfo || c.owner != "" || sortedSIDSet(c.trusts) != wantTrusts {
				t.Fatalf("the existing file was not re-locked with the protected list alone: %+v", c)
			}
		}
	}

	// Refusals: an untrusted owner on the folder, on a folder above it, or on
	// anything inside it (including an owner that cannot be read as a SID) writes nothing.
	type refusal struct {
		name   string
		child  bool
		owners func(dir, child string) map[string]string
	}
	refusals := []refusal{
		{
			name:  "a file inside owned by another account",
			child: true,
			owners: func(_, c string) map[string]string {
				return map[string]string{c: sidOtherAccount}
			},
		},
		{
			name:  "a file inside with no owner",
			child: true,
			owners: func(_, c string) map[string]string {
				return map[string]string{c: ""}
			},
		},
		{
			name: "the folder owned by another account",
			owners: func(d, _ string) map[string]string {
				return map[string]string{d: sidOtherAccount}
			},
		},
		{
			name: "a folder above owned by another account",
			owners: func(d, _ string) map[string]string {
				return map[string]string{filepath.Dir(d): sidOtherAccount}
			},
		},
	}
	for i, tc := range refusals {
		name := tc.name
		dir := filepath.Join(base, "refused-"+string(rune('a'+i)), "sql")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		child := filepath.Join(dir, "state.json")
		if tc.child {
			if err := os.WriteFile(child, []byte("{}"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		writes := watchWrites(t, tc.owners(dir, child))
		if err := secureSQLDir(dir, sqlTestSID); err == nil {
			t.Errorf("%s was adopted", name)
		}
		if len(*writes) != 0 {
			t.Errorf("%s: a refused folder was written to: %+v", name, *writes)
		}
	}
}

// A folder above the data folder owned by NETWORK SERVICE or LOCAL SERVICE is a
// warning, not a refusal: the lock is written as usual and nothing above the
// folder is touched.
func TestSecureSQLDirWarnsForAServiceAccountOwnerAboveTheFolder(t *testing.T) {
	dir := filepath.Join(longTempDir(t), "above", "sql")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	parent := filepath.Dir(dir)
	grand := filepath.Dir(parent)
	writes := watchWrites(t, map[string]string{parent: sidNetworkServiceSID, grand: sidLocalServiceSID})
	warnings, err := OSEnv{}.SecureSQLDirWithWarnings(dir, sqlTestSID, true)
	if err != nil {
		t.Fatalf("a service account owner above the folder refused: %v", err)
	}
	if len(warnings) != 2 {
		t.Fatalf("got %d warnings, want one per folder above: %+v", len(warnings), warnings)
	}
	for i, folder := range []string{parent, grand} {
		w := warnings[i]
		if w.Code != "sql-data-folder-owner" || w.Kind != "warning" || w.Path != folder || w.Account == "" || !strings.Contains(w.Text, w.Account) {
			t.Fatalf("warning %d = %+v, want a sql-data-folder-owner warning for %s", i, w, folder)
		}
	}
	if len(*writes) != 1 {
		t.Fatalf("%d descriptor writes, want the folder's one: %+v", len(*writes), *writes)
	}
	wantInfo := windows.SECURITY_INFORMATION(windows.OWNER_SECURITY_INFORMATION | windows.DACL_SECURITY_INFORMATION | windows.PROTECTED_DACL_SECURITY_INFORMATION)
	if w := (*writes)[0]; w.info != wantInfo || w.owner != bbsql.FolderOwnerSID() {
		t.Fatalf("the folder write = %+v, want owner Administrators and a protected list", w)
	}
	for _, w := range *writes {
		if w.path != dir && filepath.Dir(w.path) != dir {
			t.Fatalf("a folder above the data folder was written to: %+v", w)
		}
	}
	// The enable/confirm path no longer refuses either.
	watchWrites(t, map[string]string{parent: sidNetworkServiceSID})
	if err := secureSQLDir(dir, sqlTestSID); err != nil {
		t.Fatalf("secureSQLDir refused a service account owner above the folder: %v", err)
	}
}

// TrustedInstaller owns Windows' own folders and drive roots: above the data
// folder it is accepted without a warning.
func TestSecureSQLDirAcceptsTrustedInstallerAboveTheFolderSilently(t *testing.T) {
	dir := filepath.Join(longTempDir(t), "above", "sql")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	parent := filepath.Dir(dir)
	writes := watchWrites(t, map[string]string{parent: sidTrustedInstallerSID})
	warnings, err := OSEnv{}.SecureSQLDirWithWarnings(dir, sqlTestSID, true)
	if err != nil {
		t.Fatalf("a TrustedInstaller owner above the folder refused: %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("a TrustedInstaller owner above the folder warned: %+v", warnings)
	}
	if len(*writes) != 1 {
		t.Fatalf("%d descriptor writes, want the folder's one: %+v", len(*writes), *writes)
	}
}

// A service account owner does not excuse an ordinary account's folder: the
// whole install refuses and writes nothing.
func TestSecureSQLDirRefusesWhenAnOrdinaryOwnerSitsBesideAServiceOwner(t *testing.T) {
	dir := filepath.Join(longTempDir(t), "above", "sql")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	parent := filepath.Dir(dir)
	grand := filepath.Dir(parent)
	writes := watchWrites(t, map[string]string{parent: sidNetworkServiceSID, grand: sidOtherAccount})
	warnings, err := OSEnv{}.SecureSQLDirWithWarnings(dir, sqlTestSID, true)
	if err == nil {
		t.Fatal("an ordinary owner above the folder was adopted")
	}
	if len(warnings) != 0 {
		t.Fatalf("a refusal returned warnings: %+v", warnings)
	}
	if len(*writes) != 0 {
		t.Fatalf("a refused folder was written to: %+v", *writes)
	}
}

// The data folder itself, an unreadable owner and a file inside still refuse and write nothing.
func TestSecureSQLDirStillRefusesTheFolderOwnerAndTheChain(t *testing.T) {
	base := longTempDir(t)
	type refusal struct {
		name   string
		owners func(dir string) map[string]string
	}
	for i, tc := range []refusal{
		{"the folder owned by another account", func(d string) map[string]string { return map[string]string{d: sidOtherAccount} }},
		{"the folder with no owner", func(d string) map[string]string { return map[string]string{d: ""} }},
	} {
		dir := filepath.Join(base, "refused-"+string(rune('a'+i)), "sql")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		writes := watchWrites(t, tc.owners(dir))
		warnings, err := OSEnv{}.SecureSQLDirWithWarnings(dir, sqlTestSID, true)
		if err == nil {
			t.Errorf("%s was adopted", tc.name)
		}
		if len(warnings) != 0 {
			t.Errorf("%s: a refusal returned warnings: %+v", tc.name, warnings)
		}
		if len(*writes) != 0 {
			t.Errorf("%s: a refused folder was written to: %+v", tc.name, *writes)
		}
	}
}

// sddlTrustees lists, sorted, the trustee of every access entry in an SDDL string.
func sddlTrustees(t *testing.T, sddl string) []string {
	t.Helper()
	var out []string
	for _, part := range strings.Split(sddl, "(")[1:] {
		fields := strings.Split(strings.TrimSuffix(part, ")"), ";")
		if len(fields) < 6 || fields[0] != "A" {
			t.Fatalf("not a plain allow entry: (%s in %s", part, sddl)
		}
		out = append(out, fields[5])
	}
	sort.Strings(out)
	return out
}

// B4 (real descriptor): the product creates the SQL data folder through the
// original lock. Either this account may hand a folder to Administrators, and the
// folder ends up with a protected list for SYSTEM, Administrators and the SQL
// service SID alone, owned by Administrators; or it may not, and the refusal is the
// owner/chain refusal with the folder's descriptor exactly as it was. The wrapper
// the install calls reports no warnings either way.
func TestSQLDataFolderRealLockOrUnchangedRefusal(t *testing.T) {
	dir := filepath.Join(longTempDir(t), "sql")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	giveBack(t, dir)
	sid := mustSQLSID(t)
	beforeDACL, beforeOwner := daclText(t, dir), ownerText(t, dir)

	warnings, err := OSEnv{}.SecureSQLDirWithWarnings(dir, sid, true)
	if len(warnings) != 0 {
		t.Fatalf("the data folder lock reported warnings: %+v", warnings)
	}
	afterDACL, afterOwner := daclText(t, dir), ownerText(t, dir)
	if err != nil {
		if !errors.Is(err, errSQLFolderOwner) && !strings.Contains(err.Error(), "untrusted owner") {
			t.Fatalf("the lock failed for a reason that is not an owner refusal: %v", err)
		}
		if afterDACL != beforeDACL || afterOwner != beforeOwner {
			t.Fatalf("a refused data folder was changed:\n%s %s\n%s %s", beforeOwner, beforeDACL, afterOwner, afterDACL)
		}
		return
	}
	if !strings.HasPrefix(afterDACL, "D:P") {
		t.Fatalf("the data folder list is not protected: %s", afterDACL)
	}
	want, err := windows.SecurityDescriptorFromString(sqlSDDL(sid))
	if err != nil {
		t.Fatal(err)
	}
	if got, exp := sddlTrustees(t, afterDACL), sddlTrustees(t, want.String()); strings.Join(got, " ") != strings.Join(exp, " ") || len(got) != 3 {
		t.Fatalf("data folder trustees = %v, want exactly SYSTEM, Administrators and the SQL service SID %v", got, exp)
	}
	if !strings.EqualFold(afterOwner, bbsql.FolderOwnerSID()) {
		t.Fatalf("the data folder's owner is %s, want Administrators", afterOwner)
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
	setProtectedDACLForTest(t, record, lockedRecord)
	// The folder above the record keeps entries of accounts that can change it: warnings, never a refusal.
	setProtectedDACLForTest(t, dir, "D:PAI(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA;;;PU)(A;OICI;FA;;;"+me+")")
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
	setProtectedDACLForTest(t, record, lockedRecord+"(A;;FA;;;PU)")
	if _, err := verifyAdminOnlyFileWarnings(record); err == nil {
		t.Fatal("a record another account can change was accepted")
	}
	// An owner that is not trusted: refused, as before.
	setProtectedDACLForTest(t, record, lockedRecord)
	watchWrites(t, map[string]string{record: sidOtherAccount})
	if _, err := verifyAdminOnlyFileWarnings(record); err == nil {
		t.Fatal("a record owned by another account was accepted")
	}
}
