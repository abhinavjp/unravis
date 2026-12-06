//go:build windows

package sqlite

import (
	"testing"

	"golang.org/x/sys/windows"
)

// aclText is the DACL of path as SDDL, so a test can prove that a read did not rewrite it.
func aclText(t *testing.T, path string) string {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	return sd.String()
}
