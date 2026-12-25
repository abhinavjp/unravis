//go:build windows

package blackbox

import (
	"strings"
	"testing"

	"api-audit-explorer/internal/bbsql"

	"golang.org/x/sys/windows"
)

// SWP-1123-1: the folder that holds a typed SQL password inherits nothing from the temp folder and names no ordinary group.
func TestSQLLoginFolderIsPrivate(t *testing.T) {
	s := bbsql.StoredLogin{Server: "localhost", Login: bbsql.Login{User: "reader", Password: "not-a-real-password"}}
	f, err := WriteSQLLoginFile(t.TempDir(), s)
	if err != nil {
		t.Fatal(err)
	}
	defer RemoveSQLLoginFile(f)
	for _, p := range []string{f.Dir, f.Path} {
		sd, err := windows.GetNamedSecurityInfo(p, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
		if err != nil {
			t.Fatal(err)
		}
		text := sd.String()
		for _, broad := range []string{";;;WD)", ";;;BU)", ";;;AU)"} {
			if strings.Contains(text, broad) {
				t.Fatalf("%s is readable by others: %s", p, text)
			}
		}
		if p == f.Dir && !strings.HasPrefix(text, "D:P") {
			t.Fatalf("%s still inherits permissions: %s", p, text)
		}
	}
}
