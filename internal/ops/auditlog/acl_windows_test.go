//go:build windows

package auditlog

import (
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestFolderACLIsProtectedAndHasOnlyTheThreeAccounts(t *testing.T) {
	dir := t.TempDir()
	l, err := Open(dir)
	if err != nil || l == nil {
		t.Fatalf("Open: %v", err)
	}
	sd, err := windows.GetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	sddl := sd.String()
	if !strings.Contains(sddl, "D:P") {
		t.Errorf("the DACL is not protected (inheritance still on): %s", sddl)
	}
	for _, want := range []string{"(A;OICI;FA;;;SY)", "(A;OICI;FA;;;BA)"} {
		if !strings.Contains(sddl, want) {
			t.Errorf("%s missing from %s", want, sddl)
		}
	}
	// SYSTEM, Administrators and the current user: three entries, or two when the process is itself SYSTEM or an Administrators member.
	if n := strings.Count(sddl, "(A;"); n < 2 || n > 3 {
		t.Errorf("%d allow entries in %s", n, sddl)
	}
	for _, bad := range []string{";;;WD)", ";;;BU)", ";;;AU)", ";;;IU)", ";;;S-1-1-0)", "(D;"} {
		if strings.Contains(sddl, bad) {
			t.Errorf("%s in %s", bad, sddl)
		}
	}
}
