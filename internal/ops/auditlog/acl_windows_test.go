//go:build windows

package auditlog

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func daclOf(t *testing.T, path string) string {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	return sd.String()
}

func TestFolderACLIsProtectedAndHasOnlyTheThreeAccounts(t *testing.T) {
	dir := auditDir(t)
	l, err := Open(dir)
	if err != nil || l == nil {
		t.Fatalf("Open: %v", err)
	}
	me, err := currentUser()
	if err != nil {
		t.Fatal(err)
	}
	sddl := daclOf(t, dir)
	if !strings.Contains(sddl, "D:P") {
		t.Errorf("the DACL is not protected (inheritance still on): %s", sddl)
	}
	want := []string{"(A;OICI;FA;;;SY)", "(A;OICI;FA;;;BA)"}
	if !me.IsWellKnown(windows.WinLocalSystemSid) {
		want = append(want, "(A;OICI;FA;;;"+sddlTrustee(me)+")")
	}
	for _, w := range want {
		if !strings.Contains(sddl, w) {
			t.Errorf("%s missing from %s", w, sddl)
		}
	}
	// SYSTEM, Administrators and the current user: exactly these entries and no other.
	if n := strings.Count(sddl, "("); n != len(want) {
		t.Errorf("%d entries in %s, want exactly %d", n, sddl, len(want))
	}
	for _, bad := range []string{";;;WD)", ";;;BU)", ";;;AU)", ";;;IU)", ";;;S-1-1-0)", "(D;"} {
		if strings.Contains(sddl, bad) {
			t.Errorf("%s in %s", bad, sddl)
		}
	}
	// Opening it again changes nothing and is accepted.
	if _, err := Open(dir); err != nil {
		t.Fatalf("second Open: %v", err)
	}
	if got := daclOf(t, dir); got != sddl {
		t.Errorf("the DACL changed by a second Open:\n%s\n%s", sddl, got)
	}
}

// F12: a folder that already exists with a wrong DACL is REFUSED and left as it is. It is not silently repaired.
func TestExistingFolderWithAWrongDACLIsRefusedAndNotFixed(t *testing.T) {
	dir := auditDir(t)
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	me, err := currentUser()
	if err != nil {
		t.Fatal(err)
	}
	sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA;;;" + me.String() + ")(A;OICI;FW;;;BU)")
	if err != nil {
		t.Fatal(err)
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil); err != nil {
		t.Fatal(err)
	}
	before := daclOf(t, dir)
	if !strings.Contains(before, ";;;BU)") {
		t.Fatalf("the test folder does not have the extra entry: %s", before)
	}
	_, err = Open(dir)
	var ue *UnsafeDirError
	if !errors.Is(err, ErrUnsafeDir) || !errors.As(err, &ue) || !strings.Contains(ue.Action(), "administrator") {
		t.Fatalf("Open = %v, want ErrUnsafeDir with an action for an administrator", err)
	}
	if strings.Contains(err.Error(), dir) || strings.Contains(err.Error(), me.String()) {
		t.Errorf("the refusal holds a path or a SID: %v", err)
	}
	if after := daclOf(t, dir); after != before {
		t.Errorf("the DACL was changed:\n%s\n%s", before, after)
	}
	if _, err := OpenExisting(dir); !errors.Is(err, ErrUnsafeDir) {
		t.Errorf("OpenExisting = %v, want ErrUnsafeDir", err)
	}
}

// F2: a junction that someone made at the place of the log folder (or above it) is never followed and the folder it points to is not
// touched.
func TestJunctionAtTheFolderOrAboveItIsRefusedAndTheTargetIsUntouched(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "target")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil { //nolint:gosec // G204: test-only helper runs a fixed command or a binary the test built itself
		t.Skipf("cannot make a junction here: %v %s", err, out)
	}
	t.Cleanup(func() { _ = os.Remove(link) }) // removes the junction, not the target
	before := daclOf(t, target)

	for name, dir := range map[string]string{"leaf is the junction": link, "junction above the folder": filepath.Join(link, "ops-audit")} {
		_, err := Open(dir)
		if !errors.Is(err, ErrUnsafeDir) {
			t.Errorf("%s: Open = %v, want ErrUnsafeDir", name, err)
		}
		if _, err := OpenExisting(dir); !errors.Is(err, ErrUnsafeDir) {
			t.Errorf("%s: OpenExisting = %v, want ErrUnsafeDir", name, err)
		}
		if after := daclOf(t, target); after != before {
			t.Errorf("%s: the ACL of the target changed:\n%s\n%s", name, before, after)
		}
	}
	if entries, _ := os.ReadDir(target); len(entries) != 0 {
		t.Errorf("something was made inside the target: %v", entries)
	}
}

// F2: a folder that belongs to another account is refused. The owner is read through readOwner, so the test stands in for the other
// account (making one needs rights a test does not have).
func TestFolderOwnedByAnotherAccountIsRefused(t *testing.T) {
	dir := auditDir(t)
	if _, err := Open(dir); err != nil {
		t.Fatal(err)
	}
	stranger, err := windows.StringToSid("S-1-5-21-1111111111-2222222222-3333333333-1500")
	if err != nil {
		t.Fatal(err)
	}
	old := readOwner
	readOwner = func(string) (*windows.SID, error) { return stranger, nil }
	defer func() { readOwner = old }()
	before := daclOf(t, dir)
	if _, err := Open(dir); !errors.Is(err, ErrUnsafeDir) {
		t.Fatalf("Open = %v, want ErrUnsafeDir", err)
	}
	if _, err := OpenExisting(dir); !errors.Is(err, ErrUnsafeDir) {
		t.Fatalf("OpenExisting = %v, want ErrUnsafeDir", err)
	}
	if daclOf(t, dir) != before {
		t.Error("the DACL was changed")
	}
	readOwner = old
	if _, err := Open(dir); err != nil {
		t.Errorf("the real owner is this user and must be accepted: %v", err)
	}
}

func TestOwnerAllowedIsSystemAdministratorsOrMe(t *testing.T) {
	me, err := currentUser()
	if err != nil {
		t.Fatal(err)
	}
	sid := func(s string) *windows.SID {
		v, err := windows.StringToSid(s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for s, want := range map[string]bool{
		"S-1-5-18": true, "S-1-5-32-544": true, me.String(): true,
		"S-1-5-32-545": false, "S-1-1-0": false, "S-1-5-21-1-2-3-1500": false, "S-1-5-11": false,
	} {
		if got := ownerAllowed(sid(s), me); got != want {
			t.Errorf("owner %s: %v, want %v", s, got, want)
		}
	}
	if ownerAllowed(nil, me) {
		t.Error("no owner is allowed")
	}
}

// F2(d): the files take the DACL of the folder; no ACL is applied to them on Open or Append.
func TestFilesInheritTheFolderACLAndAreNotRewritten(t *testing.T) {
	clock(t, day1)
	dir := auditDir(t)
	l, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Append(rec(1)); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, dayName(day1))
	got := daclOf(t, file)
	// Inherited means: not protected (no "D:P") and every ACE carries the ID (inherited) flag.
	if strings.Contains(got, "D:P") || !strings.Contains(got, ";ID;") || strings.Contains(got, "(A;;") {
		t.Errorf("the file has an explicit protected DACL, it must inherit: %s", got)
	}
	if _, err := Open(dir); err != nil {
		t.Fatal(err)
	}
	if again := daclOf(t, file); again != got {
		t.Errorf("Open rewrote the ACL of the file:\n%s\n%s", got, again)
	}
	for _, bad := range []string{";;;BU)", ";;;AU)", ";;;WD)"} {
		if strings.Contains(got, bad) {
			t.Errorf("%s in %s", bad, got)
		}
	}
}

// The folder check must accept the account the way the system writes it back. The machine's own Administrator (RID 500) is "LA" in the DACL
// text: GitHub's Windows runners run as it, and before this the check called its own folder unsafe ("another account can write").
func TestFolderOfTheMachineAdministratorAccountIsAccepted(t *testing.T) {
	real, err := currentUser()
	if err != nil {
		t.Fatal(err)
	}
	long := real.String()
	admin, err := windows.StringToSid(long[:strings.LastIndex(long, "-")] + "-500")
	if err != nil {
		t.Fatal(err)
	}
	oldUser, oldOwner := currentUser, readOwner
	currentUser = func() (*windows.SID, error) { return admin, nil }
	readOwner = func(string) (*windows.SID, error) { return admin, nil }
	t.Cleanup(func() { currentUser, readOwner = oldUser, oldOwner })
	if got := sddlTrustee(admin); got != "LA" {
		t.Fatalf("the system writes RID 500 as %q, want LA", got)
	}
	dir := auditDir(t)
	// The folder checks only (the file lock the real Open takes is the real user's, which this stand-in account does not own).
	if err := ensureDir(dir); err != nil {
		t.Fatalf("the folder made for the machine Administrator: %v", err)
	}
	if err := checkDir(dir); err != nil {
		t.Fatalf("checking it again: %v", err)
	}
	// A different local account is still refused.
	guest, _ := windows.StringToSid(long[:strings.LastIndex(long, "-")] + "-501")
	currentUser = func() (*windows.SID, error) { return guest, nil }
	if err := checkDir(dir); err == nil {
		t.Fatal("a folder that grants the Administrator account was accepted for the Guest account")
	}
}
