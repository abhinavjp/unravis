//go:build windows

package blackbox

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// Round 5, real descriptors. They never skip: a non-elevated account is refused where it cannot lock, and a refusal is the expected
// outcome; every test also reads the descriptors back and asserts nothing was changed.

func round5SettingsFile(t *testing.T) (dir, file string) {
	t.Helper()
	dir = longTempDir(t)
	file = filepath.Join(dir, "blackbox.json")
	if err := os.WriteFile(file, []byte(`{"name":"acl-test"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	giveBack(t, dir)
	return dir, file
}

// A: the settings FILE is the product's own and a SYSTEM service trusts it. A file another account can change is refused at every proof, and
// nothing is rewritten.
func TestSettingsFileAnotherAccountCanChangeIsRefusedAtEveryProof(t *testing.T) {
	dir, file := round5SettingsFile(t)
	me := userSID(t)
	strict := "D:PAI(A;;FA;;;SY)(A;;FA;;;BA)(A;;GR;;;" + me + ")"
	watchWrites(t, nil) // the owner reads as Administrators; the list is the real one

	// Control: the same file with a list nobody else can change passes the named proofs, so a refusal below is about the list.
	setProtectedDACLForTest(t, file, strict)
	if _, err := inspectSQLSettings(file); err != nil {
		t.Fatalf("control: a strict file was refused: %v", err)
	}
	if err := verifySettingsFileOnly(file); err != nil {
		t.Fatalf("control: a strict file was refused at start: %v", err)
	}

	setProtectedDACLForTest(t, file, strict+"(A;;FA;;;PU)")
	before := securityDescriptorText(t, file)
	if _, err := inspectSQLSettings(file); err == nil {
		t.Error("inspectSQLSettings (install, enable, confirm of a saved login) accepted a file Users can change")
	}
	if _, err := verifyAdminOnlyFileWarnings(file); err == nil {
		t.Error("verifyAdminOnlyFileWarnings accepted a file Users can change")
	}
	if err := verifySettingsFileOnly(file); err == nil {
		t.Error("VerifySettingsFileForStart accepted a file Users can change")
	}
	if err := (OSEnv{}).VerifySettingsFileForStart(file); err == nil {
		t.Error("OSEnv.VerifySettingsFileForStart accepted a file Users can change")
	}
	if _, err := (OSEnv{}).VerifySQLSettings(file); err == nil {
		t.Error("OSEnv.VerifySQLSettings accepted a file Users can change")
	}
	if err := grantSQLLaunchAccess(filepath.Join(dir, "x.exe"), file, sqlTestSID); err == nil {
		t.Error("the launch grant went ahead on a file Users can change")
	}
	// The service's own reader: no bytes, and a refusal whose word is the owner or the list.
	got, err := readOpenedSettings(file)
	mustRefuse(t, got, err, "a file Users can change, read at service start", WordOwner, WordList)
	if after := securityDescriptorText(t, file); after != before {
		t.Fatalf("a proof changed the file's permissions:\nbefore: %s\nafter:  %s", before, after)
	}
}

// A: an owner that is not SYSTEM or Administrators is refused at the named proofs, whatever the list says.
func TestSettingsFileWithAnUntrustedOwnerIsRefusedAtEveryProof(t *testing.T) {
	_, file := round5SettingsFile(t)
	setProtectedDACLForTest(t, file, "D:PAI(A;;FA;;;SY)(A;;FA;;;BA)(A;;GR;;;"+userSID(t)+")")
	watchWrites(t, map[string]string{file: sidOtherAccount})
	before := securityDescriptorText(t, file)
	if _, err := inspectSQLSettings(file); err == nil {
		t.Error("inspectSQLSettings accepted an untrusted owner")
	}
	if err := verifySettingsFileOnly(file); err == nil {
		t.Error("VerifySettingsFileForStart accepted an untrusted owner")
	}
	if _, err := verifyAdminOnlyFileWarnings(file); err == nil {
		t.Error("verifyAdminOnlyFileWarnings accepted an untrusted owner")
	}
	if after := securityDescriptorText(t, file); after != before {
		t.Fatalf("a proof changed the file: %s -> %s", before, after)
	}
}

// A: the service's reader refuses a file owned by an account that is not SYSTEM or Administrators, with the owner word, and a file with no
// way to prove it.
func TestReadOpenedSettingsRefusesAFileThatIsNotStrict(t *testing.T) {
	_, file := round5SettingsFile(t)
	me := userSID(t)
	for _, tc := range []struct{ name, sddl string }{
		{"Users and Everyone can change it", "D:PAI(A;;FA;;;SY)(A;;FA;;;BA)(A;;GR;;;" + me + ")(A;;FA;;;WD)"},
		{"this account can change it", "D:PAI(A;;FA;;;SY)(A;;FA;;;BA)(A;;FA;;;" + me + ")"},
	} {
		setProtectedDACLForTest(t, file, tc.sddl)
		before := securityDescriptorText(t, file)
		got, err := readOpenedSettings(file)
		mustRefuse(t, got, err, tc.name, WordOwner, WordList)
		if RefusalStage(err) != StageAfterOpen || FallbackAllowedFor(err) {
			t.Errorf("%s: stage %q, fallback %v; an after-open refusal never falls back", tc.name, RefusalStage(err), FallbackAllowedFor(err))
		}
		if after := securityDescriptorText(t, file); after != before {
			t.Fatalf("%s: the reader changed the file: %s -> %s", tc.name, before, after)
		}
	}
}

// B: a folder above the settings with a NULL access list is a loud warning, read from the real descriptor, and nothing is changed.
func TestAncestorWarningsReportANullListOnARealFolder(t *testing.T) {
	root := longTempDir(t)
	giveBack(t, root)
	child := filepath.Join(root, "open")
	if err := os.Mkdir(child, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := windows.SetNamedSecurityInfo(child, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, nil, nil); err != nil {
		t.Fatalf("this test could not give the folder a NULL list: %v", err)
	}
	before := securityDescriptorText(t, child)
	warnings := ancestorWarnings(filepath.Join(child, "blackbox.json"))
	var found *SetupWarning
	for i := range warnings {
		if warnings[i].Path == child {
			found = &warnings[i]
		}
	}
	if found == nil {
		t.Fatalf("no warning about the folder with a NULL list: %+v", warnings)
	}
	if found.Kind != "warning" || found.Account != "Everyone" || !strings.Contains(found.Text, "Everyone can change this folder") {
		t.Fatalf("a NULL list must be a loud warning, got %+v", *found)
	}
	for _, w := range warnings {
		requireNoStripAdvice(t, "warning text", strings.ReplaceAll(w.Text, root, ""))
	}
	if after := securityDescriptorText(t, child); after != before {
		t.Fatalf("the check changed the folder: %s -> %s", before, after)
	}
}

// D: a descriptor with no owner is an error, never a nil SID that is printed.
func TestOwnerFromDescriptorWithoutAnOwnerIsAnError(t *testing.T) {
	none, err := windows.SecurityDescriptorFromString("D:(A;;FA;;;SY)")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := ownerFromDescriptor(none); err == nil || got != "" {
		t.Fatalf("no owner gave %q, %v; want an error", got, err)
	}
	some, err := windows.SecurityDescriptorFromString("O:BAD:(A;;FA;;;SY)")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := ownerFromDescriptor(some); err != nil || got != sidAdministratorsSID {
		t.Fatalf("owner = %q, %v; want %s", got, err, sidAdministratorsSID)
	}
}

// E: a folder whose real path could not be read is its own error; ErrFolderChanged is only for a real mismatch.
func TestCheckedFolderPathSeparatesAnUnreadablePathFromAMismatch(t *testing.T) {
	cause := errors.New("handle closed")
	err := checkedFolderPath("", cause, `C:\a`)
	if err == nil || errors.Is(err, ErrFolderChanged) || !errors.Is(err, cause) || !strings.Contains(err.Error(), "could not verify the folder's path") {
		t.Fatalf("an unreadable path gave %v", err)
	}
	if err := checkedFolderPath(`C:\b`, nil, `C:\a`); !errors.Is(err, ErrFolderChanged) {
		t.Fatalf("a real mismatch gave %v", err)
	}
	if err := checkedFolderPath(`C:\A`, nil, `C:\a`); err != nil {
		t.Fatalf("the same folder was refused: %v", err)
	}
}

// A file with a second name (a real hard link) is refused by name-based proofs, with words that say nothing was changed and no advice
// to remove anything. The link check runs before the owner and list checks, so the refusal is about the link whatever account runs this.
func TestVerifySettingsFileResolvedRefusesAHardLinkedFile(t *testing.T) {
	dir, file := round5SettingsFile(t)
	if err := os.Link(file, filepath.Join(dir, "other-name.json")); err != nil {
		t.Fatalf("this volume cannot make a hard link: %v", err)
	}
	for name, run := range map[string]func() error{
		"verifySettingsFileResolved": func() error { return verifySettingsFileResolved(file) },
		"verifySettingsFileOnly":     func() error { return verifySettingsFileOnly(file) },
	} {
		err := run()
		if err == nil {
			t.Fatalf("%s accepted a hard-linked settings file", name)
		}
		msg := err.Error()
		if !strings.Contains(msg, "has more than one name") || !strings.Contains(msg, "nothing was changed") {
			t.Fatalf("%s: %q does not say the file has more than one name and nothing was changed", name, msg)
		}
		requireNoStripAdvice(t, name, msg)
	}
}

// The helper's cases: a failed query is its own error; a folder, a link and a second name are refused; one name passes.
func TestSettingsFileHandleProblemCases(t *testing.T) {
	boom := errors.New("access is denied")
	if err := settingsFileHandleProblem("f", nil, 0, 1); err != nil {
		t.Fatalf("one name: %v", err)
	}
	if err := settingsFileHandleProblem("f", boom, 0, 1); !errors.Is(err, boom) {
		t.Fatalf("query error: %v", err)
	}
	for name, c := range map[string]struct{ attrs, links uint32 }{
		"folder": {windows.FILE_ATTRIBUTE_DIRECTORY, 1},
		"link":   {windows.FILE_ATTRIBUTE_REPARSE_POINT, 1},
		"names":  {0, 2},
		"none":   {0, 0},
	} {
		if err := settingsFileHandleProblem("f", nil, c.attrs, c.links); err == nil || !strings.Contains(err.Error(), "nothing was changed") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
