package blackbox

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// BL-630 review round 3 (finding 2): install-sql and enable-sql adopt an existing sql\crash folder only when every check
// of verifySQLCrashFolder passed. A folder that failed any check (an unexpected child such as desktop.ini that Explorer
// drops, a file or folder owned by somebody else, a folder that could not be opened or read) used to fail the WHOLE SQL
// setup with "unsafe SQL crash storage". Now it is a setup warning: the folder is left as it is, never adopted, and crash
// capture stays off because the service's own SecureSQLCrashDir refuses the same folder at start. The decision is pure,
// so it is pinned here on every platform; the Windows wiring is in sqlcrash_setup_windows_test.go.
func TestSQLCrashFolderSetupAdoptsOnlyAVerifiedFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), SQLDataSubdir, CrashDirName)
	kids := []string{filepath.Join(dir, "crash-20261201T120000Z-101-go.txt")}

	crashDir, adopt, warning := sqlCrashFolderSetup(dir, kids, nil)
	if crashDir != dir || !slices.Equal(adopt, kids) || warning != nil {
		t.Fatalf("a verified folder: %q %v %+v", crashDir, adopt, warning)
	}

	for _, cause := range []error{
		errors.New("blackbox: unsafe SQL crash storage"),
		ErrFolderChanged,
		errors.New(`open C:\Recordings\sql\crash\SECRET-NAME: Access is denied.`),
	} {
		crashDir, adopt, warning := sqlCrashFolderSetup(dir, kids, cause)
		if crashDir != "" || adopt != nil {
			t.Fatalf("%v: a folder that failed verification was adopted: %q %v", cause, crashDir, adopt)
		}
		if warning == nil || warning.Code != "sql-crash-folder-left" || warning.Kind != "warning" || warning.Path != dir {
			t.Fatalf("%v: warning = %+v", cause, warning)
		}
		if !strings.Contains(warning.Text, "crash capture stays off") || !strings.Contains(warning.Text, dir) {
			t.Fatalf("%v: the warning does not say what happens: %q", cause, warning.Text)
		}
		// The text is fixed: the cause (which can name a file in the folder) is never copied into it.
		if strings.Contains(warning.Text, "SECRET") || strings.Contains(warning.Text, "unsafe") || strings.Contains(warning.Text, "denied") {
			t.Fatalf("%v: the cause leaked into the warning: %q", cause, warning.Text)
		}
	}
}
